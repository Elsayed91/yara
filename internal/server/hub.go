package server

import (
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/Elsayed91/yara/internal/events"
	"github.com/gorilla/websocket"
)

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

	for client := range h.clients {
		if client.shouldReceive(evt) {
			select {
			case client.send <- data:
			default:
				// Slow client — skip.
			}
		}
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

	// If subscribed to specific rooms, check if event matches.
	if len(c.rooms) > 0 {
		return c.rooms[evt.LoopID]
	}

	// Dashboard mode: only summary events.
	return evt.Type.IsSummaryEvent()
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
