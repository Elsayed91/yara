package server

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
	"github.com/gorilla/websocket"
)

// Server is the yara dashboard HTTP server.
type Server struct {
	bus            *events.Bus
	registry       *daemon.Registry
	hub            *Hub
	scanner        *Scanner
	mux            *http.ServeMux
	srv            *http.Server
	addr           string
	webhookHandler http.HandlerFunc // optional HITL webhook callback handler

	// connMap tracks internal WS connections per loopID for terminate support.
	connMu  sync.RWMutex
	connMap map[string]*wsConn // loopID -> internal WS connection
}

// wsConn wraps a websocket connection with a write mutex. gorilla/websocket
// permits only one concurrent writer; the command-forwarding goroutine and the
// REST handlers (answer-question, send-message) all write to the same connection,
// so every WriteJSON must serialize through writeMu. Reads stay single-goroutine
// (the handleInternalWS read loop) and need no lock. Close is intentionally not
// guarded — it's used to interrupt a blocked write during teardown.
type wsConn struct {
	*websocket.Conn
	writeMu sync.Mutex
}

func (c *wsConn) WriteJSON(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.Conn.WriteJSON(v)
}

// New creates a new dashboard server.
func New(addr string) *Server {
	bus := events.NewBus()

	// Initialize SQLite persistence.
	dbPath, _ := config.GetDBPath()
	store, storeErr := daemon.NewStore(dbPath)
	var registry *daemon.Registry
	if storeErr != nil {
		slog.Warn("failed to open SQLite store, running without persistence", "error", storeErr)
		registry = daemon.NewRegistry()
	} else {
		var err error
		registry, err = daemon.NewRegistryWithStore(store)
		if err != nil {
			slog.Warn("failed to load from store, running fresh", "error", err)
			registry = daemon.NewRegistry()
		} else {
			slog.Info("loaded persisted state from SQLite", "path", dbPath)
		}
	}

	hub := NewHub()

	scanner := NewScanner(registry, hub)

	s := &Server{
		bus:      bus,
		registry: registry,
		hub:      hub,
		scanner:  scanner,
		mux:      http.NewServeMux(),
		addr:     addr,
		connMap:  make(map[string]*wsConn),
	}

	s.registerRoutes()
	return s
}

// Bus returns the event bus (for wiring InProcess sinks).
func (s *Server) Bus() *events.Bus {
	return s.bus
}

// Registry returns the session registry.
func (s *Server) Registry() *daemon.Registry {
	return s.registry
}

// SetWebhookHandler registers an HTTP handler for HITL webhook callbacks.
// Must be called before Start(). The handler is mounted at the given path.
func (s *Server) SetWebhookHandler(path string, handler http.HandlerFunc) {
	s.webhookHandler = handler
	s.mux.HandleFunc("POST "+path, handler)
}

func (s *Server) registerRoutes() {
	// REST API
	s.mux.HandleFunc("GET /api/v1/projects", s.handleGetProjects)
	s.mux.HandleFunc("GET /api/v1/loops", s.handleGetLoops)
	s.mux.HandleFunc("GET /api/v1/loops/{id}", s.handleGetLoop)
	s.mux.HandleFunc("GET /api/v1/loops/{id}/events", s.handleGetLoopEvents)
	s.mux.HandleFunc("GET /api/v1/loops/{id}/file-tasks", s.handleGetFileTasksForLoop)
	s.mux.HandleFunc("POST /api/v1/loops/{id}/pause", s.handlePauseLoop)
	s.mux.HandleFunc("POST /api/v1/loops/{id}/resume", s.handleResumeLoop)
	s.mux.HandleFunc("POST /api/v1/loops/{id}/stop", s.handleStopLoop)
	s.mux.HandleFunc("POST /api/v1/loops/{id}/continue", s.handleContinueLoop)
	s.mux.HandleFunc("DELETE /api/v1/loops/{id}", s.handleDeleteLoop)
	s.mux.HandleFunc("POST /api/v1/loops/{id}/terminate", s.handleTerminateLoop)
	s.mux.HandleFunc("POST /api/v1/loops/start", s.handleStartLoop)
	s.mux.HandleFunc("GET /api/v1/discovered", s.handleGetDiscovered)
	s.mux.HandleFunc("GET /api/v1/file-tasks", s.handleGetFileTasks)
	s.mux.HandleFunc("GET /api/v1/conflicts", s.handleGetConflicts)
	s.mux.HandleFunc("GET /api/v1/conflicts/{id}", s.handleGetConflict)
	s.mux.HandleFunc("POST /api/v1/conflicts/{id}/resolve", s.handleResolveConflict)
	s.mux.HandleFunc("POST /api/v1/conflicts/{id}/resolve-ai", s.handleResolveConflictAI)
	s.mux.HandleFunc("POST /api/v1/conflicts/{id}/abort", s.handleAbortConflict)
	s.mux.HandleFunc("GET /api/v1/server/status", s.handleServerStatus)
	s.mux.HandleFunc("GET /api/v1/profile", s.handleGetProfile)

	// Human-in-the-loop (HITL) endpoints
	s.mux.HandleFunc("POST /api/v1/questions/{id}/answer", s.handleAnswerQuestion)
	s.mux.HandleFunc("GET /api/v1/questions/pending", s.handleGetPendingQuestions)
	s.mux.HandleFunc("POST /api/v1/loops/{id}/message", s.handleSendMessage)
	s.mux.HandleFunc("GET /api/v1/loops/{id}/questions", s.handleGetLoopQuestions)

	// WebSocket endpoints
	s.mux.HandleFunc("/ws", s.handleDashboardWS)
	s.mux.HandleFunc("/internal/ws", s.handleInternalWS)
}

// SetWebAssets configures the embedded SPA assets to serve.
func (s *Server) SetWebAssets(assets fs.FS) {
	// Serve SPA: try the file, fall back to index.html for client-side routing.
	fileServer := http.FileServer(http.FS(assets))
	s.mux.Handle("/", spaHandler{assets: assets, fileServer: fileServer})
}

// drainSubscriber runs handle for every event received on sub.Ch until
// sub.Done is closed, then drains any events still buffered in Ch before
// returning. Ch is never closed by the bus (see events.Subscriber), so this
// must select on Done rather than ranging over Ch.
func drainSubscriber(sub *events.Subscriber, handle func(events.Event)) {
	for {
		select {
		case evt := <-sub.Ch:
			handle(evt)
		case <-sub.Done:
			for {
				select {
				case evt := <-sub.Ch:
					handle(evt)
				default:
					return
				}
			}
		}
	}
}

// Start runs the HTTP server and event wiring. Blocks until shutdown.
func (s *Server) Start() error {
	// Durability first: every published event is persisted synchronously in
	// Bus.Publish before fan-out. This guarantees that even if a subscriber
	// (e.g. the registry materializer below) stalls or drops a message, the
	// event is on disk and recoverable via the REST event API.
	if store := s.registry.Store(); store != nil {
		s.bus.SetPersister(func(evt events.Event) {
			if err := store.SaveEvent(evt); err != nil {
				slog.Error("bus persister: SaveEvent failed", "error", err, "eventId", evt.ID, "type", string(evt.Type))
			}
		})
	}

	// Wire event bus to registry materializer.
	registrySub := s.bus.Subscribe("registry", nil)
	go drainSubscriber(registrySub, s.registry.UpdateFromEvent)

	// Wire event bus to WebSocket hub.
	hubSub := s.bus.Subscribe("ws-hub", nil)
	go drainSubscriber(hubSub, s.hub.BroadcastEvent)

	go s.hub.Run()

	// Auto-prune completed loops: keep max 50, remove after 7 days.
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			pruned := s.registry.PruneCompleted(50, 7*24*time.Hour)
			if pruned > 0 {
				slog.Info("pruned completed loops", "count", pruned)
			}
		}
	}()

	// Start task file scanner (polls every 5 seconds).
	s.scanner.Start(5 * time.Second)

	s.srv = &http.Server{
		Addr:         s.addr,
		Handler:      corsMiddleware(s.mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	slog.Info("yara server starting", "addr", s.addr)
	if err := s.srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("server: %w", err)
	}
	return nil
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	s.scanner.Stop()
	s.bus.Unsubscribe("registry")
	s.bus.Unsubscribe("ws-hub")
	return s.srv.Shutdown(ctx)
}

// spaHandler serves static files and falls back to index.html for SPA routing.
type spaHandler struct {
	assets     fs.FS
	fileServer http.Handler
}

func (h spaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Strip leading slash for fs.Stat lookup.
	path := r.URL.Path
	if len(path) > 0 && path[0] == '/' {
		path = path[1:]
	}
	if path == "" {
		path = "index.html"
	}

	// If the file exists in the embedded FS, serve it directly.
	if _, err := fs.Stat(h.assets, path); err == nil {
		h.fileServer.ServeHTTP(w, r)
		return
	}

	// File doesn't exist — serve index.html for SPA client-side routing.
	indexFile, err := h.assets.Open("index.html")
	if err != nil {
		http.Error(w, "index.html not found", http.StatusInternalServerError)
		return
	}
	defer func() { _ = indexFile.Close() }()

	stat, err := indexFile.Stat()
	if err != nil {
		http.Error(w, "stat error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, "index.html", stat.ModTime(), indexFile.(io.ReadSeeker))
}
