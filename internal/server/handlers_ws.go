package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// handleDashboardWS upgrades to WebSocket for React dashboard clients.
func (s *Server) handleDashboardWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Debug("ws upgrade failed", "error", err)
		return
	}

	client := &WSClient{
		conn: conn,
		send: make(chan []byte, 256),
		hub:  s.hub,
	}

	s.hub.register <- client

	// Send initial snapshot.
	loops := s.registry.GetAll()
	summaries := make([]*loopSummary, len(loops))
	for i, l := range loops {
		ls := &loopSummary{
			ID:          l.ID,
			ProjectDir:  l.ProjectDir,
			ProjectName: l.ProjectName,
			Engine:      l.Engine,
			Mode:        l.Mode,
			State:       string(l.State),
			TasksDone:   l.TasksDone,
			TasksTotal:  l.TasksTotal,
			TaskFile:    l.TaskFile,
			FileState:   string(l.FileState),
			CostUSD:     l.CostUSD,
		}
		if !l.RegisteredAt.IsZero() {
			ls.RegisteredAt = l.RegisteredAt.Format(time.RFC3339)
		}
		if !l.DisconnectedAt.IsZero() {
			ls.DisconnectedAt = l.DisconnectedAt.Format(time.RFC3339)
		}
		if !l.DeletedAt.IsZero() {
			ls.DeletedAt = l.DeletedAt.Format(time.RFC3339)
		}
		summaries[i] = ls
	}

	snapshot := wsServerMessage{
		Type:         "snapshot",
		Loops:        summaries,
		ServerUptime: int64(time.Since(serverStartTime).Seconds()),
	}

	data, _ := json.Marshal(snapshot)
	select {
	case client.send <- data:
	default:
	}

	// Send current discovered task files so the client doesn't have to wait
	// for the next scanner tick (up to 5 s) to see them.
	if discovered := s.scanner.GetDiscovered(); len(discovered) > 0 {
		discoveredMsg := map[string]any{
			"type":       "discovered",
			"discovered": discovered,
		}
		if dData, err := json.Marshal(discoveredMsg); err == nil {
			select {
			case client.send <- dData:
			default:
			}
		}
	}

	go client.writePump()
	go client.readPump()
}

// internalWSMessage is the wire format between yara loops and the server.
type internalWSMessage struct {
	Type    string          `json:"type"`
	LoopID  string          `json:"loopId,omitempty"`
	Event   *events.Event   `json:"event,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Command string          `json:"command,omitempty"`
}

// handleInternalWS handles connections from yara loop processes.
func (s *Server) handleInternalWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Debug("internal ws upgrade failed", "error", err)
		return
	}
	defer func() { _ = conn.Close() }()
	// wc serializes writes; the forwarding goroutine and REST handlers share it.
	wc := &wsConn{Conn: conn}

	// Wait for registration message.
	var regMsg internalWSMessage
	if err := conn.ReadJSON(&regMsg); err != nil {
		slog.Debug("internal ws: failed to read registration", "error", err)
		return
	}

	if regMsg.Type != "register" {
		slog.Debug("internal ws: expected register message", "got", regMsg.Type)
		return
	}

	// Parse registration payload.
	var regPayload events.LoopRegisteredPayload
	if regMsg.Payload != nil {
		if err := json.Unmarshal(regMsg.Payload, &regPayload); err != nil {
			slog.Debug("internal ws: bad registration payload", "error", err)
			return
		}
	} else if regMsg.Event != nil {
		// Legacy format: payload inside Event.
		if p, ok := regMsg.Event.Payload.(events.LoopRegisteredPayload); ok {
			regPayload = p
		}
	}

	// Assign loop ID. If this is a continuation of a stopped loop, reuse
	// the original ID so the dashboard shows a single unified loop.
	loopID := regPayload.ContinueLoopID
	if loopID == "" {
		loopID = deriveLoopID(regPayload.TaskFile, regPayload.ProjectDir, s.registry)
	}

	// For continued or pending loops, update the existing session.
	// For new loops, register a fresh session.
	if existing, ok := s.registry.Get(loopID); ok && (regPayload.ContinueLoopID != "" || existing.State == daemon.LoopStatePending) {
		existing.State = daemon.LoopStateRunning
		existing.Engine = regPayload.Engine
		existing.Mode = regPayload.Mode
		existing.MaxParallel = regPayload.MaxParallel
		existing.TasksTotal = regPayload.TaskCount
		existing.TaskFile = regPayload.TaskFile
		existing.RegisteredAt = time.Now()
		s.registry.Register(existing)
	} else {
		s.registry.Register(&daemon.LoopSession{
			ID:           loopID,
			ProjectDir:   regPayload.ProjectDir,
			ProjectName:  regPayload.ProjectName,
			Engine:       regPayload.Engine,
			Mode:         regPayload.Mode,
			MaxParallel:  regPayload.MaxParallel,
			TasksTotal:   regPayload.TaskCount,
			TaskFile:     regPayload.TaskFile,
			State:        daemon.LoopStateRunning,
			RegisteredAt: time.Now(),
		})
	}

	// Get command channel (guaranteed to exist after Register).
	cmdCh := s.registry.CommandChan(loopID)

	// Track connection for terminate support (before publishing event so
	// terminate requests arriving immediately after registration find it).
	// If a connection is already registered for this loopID, it's being
	// displaced (e.g. Register above minted a fresh command channel) — close
	// it so exactly one connection ever owns the command channel; otherwise
	// the old process becomes an unreachable zombie still holding a stale
	// cmdCh reference. Its own read loop will exit and run cleanup, which
	// no-ops on connMap since this new wc has already replaced it there
	// (see the reconnect comment near the bottom of this handler).
	s.connMu.Lock()
	if old, ok := s.connMap[loopID]; ok && old != wc {
		_ = old.Close()
	}
	s.connMap[loopID] = wc
	s.connMu.Unlock()

	// Publish event for other subscribers (dashboard broadcast, persistence, etc.).
	regEvt := events.Event{
		ID:        fmt.Sprintf("reg-%d", time.Now().UnixNano()),
		Type:      events.EventLoopRegistered,
		LoopID:    loopID,
		Timestamp: time.Now(),
		Payload:   regPayload,
	}
	s.bus.Publish(regEvt)

	// Send back the assigned loopID.
	resp := map[string]string{"type": "registered", "loopId": loopID}
	if err := wc.WriteJSON(resp); err != nil {
		return
	}

	slog.Info("loop registered", "loopId", loopID, "project", regPayload.ProjectName, "tasks", regPayload.TaskCount)

	// Forward commands to the loop in a goroutine.
	done := make(chan struct{})
	go func() {
		defer close(done)
		if cmdCh == nil {
			return
		}
		for cmd := range cmdCh {
			msg := map[string]string{
				"type":    "command",
				"loopId":  loopID,
				"command": string(cmd),
			}
			if err := wc.WriteJSON(msg); err != nil {
				return
			}
		}
	}()

	// Read events from the loop.
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Debug("internal ws: read error", "loopId", loopID, "error", err)
			}
			break
		}

		var msg struct {
			Type  string          `json:"type"`
			Event json.RawMessage `json:"event"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}

		if msg.Type == "event" && len(msg.Event) > 0 {
			// Parse the event — payload comes as raw JSON.
			var evt events.Event
			if err := json.Unmarshal(msg.Event, &evt); err != nil {
				slog.Error("server unmarshal event failed", "error", err, "loopId", loopID)
				continue
			}
			evt.LoopID = loopID
			if evt.Type.IsSummaryEvent() {
				slog.Debug("server received", "event", string(evt.Type), "loop", loopID, "id", evt.ID)
			}
			s.bus.Publish(evt)
		}
	}

	// Close the command channel so the write goroutine exits, then wait for it
	// to finish before closing the connection (avoids concurrent write race).
	// Guarded: if a newer registration already replaced this loop's command
	// channel (see Register), that channel was already closed there and this
	// is a no-op rather than closing the newer connection's channel.
	s.registry.CloseCommandChanIfCurrent(loopID, cmdCh)
	<-done

	// Clean up connection tracking. Only delete if the stored connection is still
	// ours — a continued loop can reconnect under the same loopID during teardown
	// and overwrite connMap; deleting unconditionally would orphan that new conn.
	s.connMu.Lock()
	if s.connMap[loopID] == wc {
		delete(s.connMap, loopID)
	}
	s.connMu.Unlock()

	// Loop disconnected — emit deregistration.
	s.bus.Publish(events.Event{
		ID:        fmt.Sprintf("dereg-%d", time.Now().UnixNano()),
		Type:      events.EventLoopDeregistered,
		LoopID:    loopID,
		Timestamp: time.Now(),
	})

	slog.Info("loop deregistered", "loopId", loopID)
}

// handleResolveConflictAI triggers AI-based conflict resolution.
func (s *Server) handleResolveConflictAI(w http.ResponseWriter, r *http.Request) {
	conflictID := r.PathValue("id")

	if err := s.registry.ResolveConflict(conflictID, daemon.ConflictResolution{
		ConflictID: conflictID,
		Method:     "ai_auto",
		Success:    true,
	}); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// deriveLoopID builds a human-readable loop ID from the task file name
// (e.g. "features/auth.yaml" → "auth"). Reuses an existing ID if it belongs
// to the same project (pending or stopped). Appends a suffix on cross-project collision.
func deriveLoopID(taskFile, projectDir string, registry *daemon.Registry) string {
	base := ""
	if taskFile != "" {
		base = filepath.Base(taskFile)
		ext := filepath.Ext(base)
		if ext != "" {
			base = strings.TrimSuffix(base, ext)
		}
		base = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(base), "-"), "-")
	}
	if base == "" {
		base = "loop"
	}

	// No collision → use as-is.
	existing, exists := registry.Get(base)
	if !exists {
		return base
	}
	// Reuse if existing session belongs to the same project (pending or restarting).
	if existing.ProjectDir == projectDir {
		return base
	}

	// Cross-project collision — find a unique suffix, preferring same-project reuse.
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		ex, exists := registry.Get(candidate)
		if !exists {
			return candidate
		}
		if ex.ProjectDir == projectDir {
			return candidate
		}
	}
}
