package server

import (
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/events"
	"github.com/gorilla/websocket"
)

// summaryBlockTimeout bounds how long BroadcastEvent will block trying to
// deliver a summary/lifecycle event to one slow client before giving up.
// Summary events must never be silently dropped for a connected client, but
// a broadcast holds the hub's read lock across all clients, so the wait is
// kept short rather than unbounded.
const summaryBlockTimeout = 200 * time.Millisecond

// Hub manages WebSocket client connections and broadcasts events.
type Hub struct {
	mu         sync.RWMutex
	clients    map[*WSClient]bool
	register   chan *WSClient
	unregister chan *WSClient
}

// WSClient represents a connected WebSocket client.
type WSClient struct {
	conn *websocket.Conn
	send chan []byte
	hub  *Hub

	// rooms: if empty, client is in "dashboard" mode (receives summary events only).
	// If non-empty, client receives all events for those loopIDs.
	mu    sync.RWMutex
	rooms map[string]bool

	// droppedLoopID is set when an event for that loop was dropped because
	// this client's send buffer was full. The next successful send flushes a
	// synthetic "events.gap" message first, so the frontend knows to refetch
	// that loop's events via REST backfill instead of silently missing them.
	// ponytail: tracks one dropped loop at a time; a second loop's drop while
	// one gap is still pending overwrites it. Fine for the common case (one
	// loop detail page open per client) — switch to a set if that changes.
	droppedLoopID string
}

// NewHub creates a new WebSocket hub.
func NewHub() *Hub {
	return &Hub{
		clients:    make(map[*WSClient]bool),
		register:   make(chan *WSClient),
		unregister: make(chan *WSClient),
	}
}

// Run processes hub register/unregister operations. Must be called as a goroutine.
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = true
			h.mu.Unlock()

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
			}
			h.mu.Unlock()
		}
	}
}

// BroadcastEvent sends an event to all connected dashboard clients, respecting
// room subscriptions and summary/detail filtering.
func (h *Hub) BroadcastEvent(evt events.Event) {
	msg := wsServerMessage{
		Type:  "event",
		Event: &evt,
	}

	data, err := json.Marshal(msg)
	if err != nil {
		slog.Debug("hub: failed to marshal event", "error", err)
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	isSummary := evt.Type.IsSummaryEvent()
	for client := range h.clients {
		if client.shouldReceive(evt) {
			client.deliver(data, evt.LoopID, isSummary)
		}
	}
}

// deliver sends data to the client's buffer, flushing any pending gap notice
// first. Stream events are best-effort: if the buffer is full they're
// dropped and a gap is recorded. Summary/lifecycle events get one bounded
// blocking retry instead — they must never be silently dropped for a
// connected client — and only count as a gap if that retry also fails.
func (c *WSClient) deliver(data []byte, loopID string, isSummary bool) {
	c.flushGap()

	select {
	case c.send <- data:
		return
	default:
	}

	if isSummary {
		timer := time.NewTimer(summaryBlockTimeout)
		defer timer.Stop()
		select {
		case c.send <- data:
			return
		case <-timer.C:
		}
	}

	c.mu.Lock()
	c.droppedLoopID = loopID
	c.mu.Unlock()
}

// flushGap delivers a pending "events.gap" notice, if any, so the frontend
// resyncs before processing further live events. Best-effort and
// non-blocking: if the buffer is still full it's retried on the next event.
func (c *WSClient) flushGap() {
	c.mu.Lock()
	loopID := c.droppedLoopID
	c.mu.Unlock()
	if loopID == "" {
		return
	}

	gap, err := json.Marshal(map[string]string{"type": "events.gap", "loopId": loopID})
	if err != nil {
		return
	}

	select {
	case c.send <- gap:
		c.mu.Lock()
		if c.droppedLoopID == loopID {
			c.droppedLoopID = ""
		}
		c.mu.Unlock()
	default:
	}
}

// BroadcastRaw sends pre-serialized data to all connected dashboard clients.
func (h *Hub) BroadcastRaw(data []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for client := range h.clients {
		select {
		case client.send <- data:
		default:
		}
	}
}

// wsServerMessage is the wire format for server-to-dashboard-client messages.
type wsServerMessage struct {
	Type         string         `json:"type"`
	Event        *events.Event  `json:"event,omitempty"`
	Loops        []*loopSummary `json:"loops,omitempty"`
	ServerUptime int64          `json:"serverUptime,omitempty"`
}

type loopSummary struct {
	ID             string  `json:"id"`
	ProjectDir     string  `json:"projectDir,omitempty"`
	ProjectName    string  `json:"projectName"`
	Engine         string  `json:"engine"`
	Mode           string  `json:"mode"`
	State          string  `json:"state"`
	TasksDone      int     `json:"tasksDone"`
	TasksTotal     int     `json:"tasksTotal"`
	TaskFile       string  `json:"taskFile,omitempty"`
	FileState      string  `json:"fileState,omitempty"`
	CostUSD        float64 `json:"costUSD,omitempty"`
	RegisteredAt   string  `json:"registeredAt,omitempty"`
	DisconnectedAt string  `json:"disconnectedAt,omitempty"`
	DeletedAt      string  `json:"deletedAt,omitempty"`
}

// wsClientMessage is the wire format for dashboard-client-to-server messages.
type wsClientMessage struct {
	Type   string `json:"type"` // "subscribe", "unsubscribe", "ping"
	LoopID string `json:"loopId,omitempty"`
}

func (c *WSClient) shouldReceive(evt events.Event) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	// Summary/lifecycle events go to every client regardless of room
	// membership — a client viewing one loop's detail page must still see
	// other loops' summary events (dashboard list, notifications, etc).
	if evt.Type.IsSummaryEvent() {
		return true
	}

	// Otherwise (detail-only stream events), only deliver to clients
	// subscribed to that loop's room.
	return c.rooms[evt.LoopID]
}

func (c *WSClient) subscribe(loopID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rooms == nil {
		c.rooms = make(map[string]bool)
	}
	c.rooms[loopID] = true
}

func (c *WSClient) unsubscribe(loopID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.rooms, loopID)
}

// writePump sends messages from the send channel to the WebSocket connection.
func (c *WSClient) writePump() {
	defer func() { _ = c.conn.Close() }()

	for msg := range c.send {
		if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
}

// readPump reads messages from the WebSocket connection and processes them.
func (c *WSClient) readPump() {
	defer func() {
		c.hub.unregister <- c
		_ = c.conn.Close()
	}()

	for {
		var msg wsClientMessage
		if err := c.conn.ReadJSON(&msg); err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Debug("hub: client read error", "error", err)
			}
			return
		}

		switch msg.Type {
		case "subscribe":
			c.subscribe(msg.LoopID)
		case "unsubscribe":
			c.unsubscribe(msg.LoopID)
		case "ping":
			pong, _ := json.Marshal(wsServerMessage{Type: "pong"})
			select {
			case c.send <- pong:
			default:
			}
		}
	}
}
