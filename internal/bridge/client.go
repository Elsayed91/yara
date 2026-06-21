package bridge

import (
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
	"github.com/gorilla/websocket"
)

// HumanMessage represents a human-in-the-loop message received from the server.
type HumanMessage struct {
	Type       string `json:"type"` // "human_response" or "human_guidance"
	QuestionID string `json:"questionId,omitempty"`
	Response   string `json:"response,omitempty"`
	Decision   string `json:"decision,omitempty"`
	Text       string `json:"text,omitempty"`
	Source     string `json:"source,omitempty"`
}

// Client connects to a running yara server and pushes events over WebSocket.
// It also receives control commands (pause/stop/resume) from the server.
type Client struct {
	conn      *websocket.Conn
	loopID    string
	cmdCh     chan daemon.LoopCommand
	humanCh   chan HumanMessage
	done      chan struct{}
	mu        sync.Mutex
	closeOnce sync.Once

	// Reconnection state.
	serverAddr   string
	registration events.LoopRegisteredPayload
	dead         atomic.Bool // true after permanent failure (no more sends)
	reconnecting atomic.Bool // true while reconnection is in progress
	warnOnce     sync.Once   // log the disconnection warning once
}

var _ EventSink = (*Client)(nil)

// internalWSMessage is the wire format for loop-to-server messages.
type internalWSMessage struct {
	Type    string        `json:"type"`
	LoopID  string        `json:"loopId,omitempty"`
	Event   *events.Event `json:"event,omitempty"`
	Command string        `json:"command,omitempty"`
}

// DefaultServerAddr is the default address for the yara dashboard server.
const DefaultServerAddr = "localhost:9876"

// Connect establishes a WebSocket connection to the yara server's internal
// endpoint and registers this loop.
func Connect(serverAddr string, registration events.LoopRegisteredPayload) (*Client, error) {
	conn, loopID, err := dial(serverAddr, registration)
	if err != nil {
		return nil, err
	}

	c := &Client{
		conn:         conn,
		loopID:       loopID,
		cmdCh:        make(chan daemon.LoopCommand, 8),
		humanCh:      make(chan HumanMessage, 16),
		done:         make(chan struct{}),
		serverAddr:   serverAddr,
		registration: registration,
	}

	slog.Info("bridge connected", "loopId", loopID, "server", serverAddr)
	go c.readPump()
	return c, nil
}

// dial connects to the server and performs the registration handshake.
func dial(serverAddr string, registration events.LoopRegisteredPayload) (*websocket.Conn, string, error) {
	url := fmt.Sprintf("ws://%s/internal/ws", serverAddr)
	dialer := websocket.Dialer{
		HandshakeTimeout: 2 * time.Second,
		NetDial: func(network, addr string) (net.Conn, error) {
			return net.DialTimeout(network, addr, 2*time.Second)
		},
	}
	conn, _, err := dialer.Dial(url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("connect to yara server: %w", err)
	}

	regMsg := map[string]any{
		"type":    "register",
		"payload": registration,
	}
	if err := conn.WriteJSON(regMsg); err != nil {
		_ = conn.Close()
		return nil, "", fmt.Errorf("send registration: %w", err)
	}

	var resp map[string]string
	if err := conn.ReadJSON(&resp); err != nil {
		_ = conn.Close()
		return nil, "", fmt.Errorf("read registration response: %w", err)
	}

	return conn, resp["loopId"], nil
}

const (
	maxReconnectAttempts = 5
	reconnectBaseDelay   = 500 * time.Millisecond
)

// reconnect tries to re-establish the WebSocket connection.
// On success it swaps the connection and starts a new readPump.
// On failure it marks the client as permanently dead.
func (c *Client) reconnect() {
	defer c.reconnecting.Store(false)

	for attempt := 1; attempt <= maxReconnectAttempts; attempt++ {
		delay := reconnectBaseDelay * time.Duration(1<<(attempt-1)) // exponential: 500ms, 1s, 2s, 4s, 8s
		time.Sleep(delay)

		select {
		case <-c.done:
			return
		default:
		}

		conn, newLoopID, err := dial(c.serverAddr, c.registration)
		if err != nil {
			slog.Warn("bridge: reconnect attempt failed", "attempt", attempt, "error", err)
			continue
		}

		c.mu.Lock()
		c.conn = conn
		c.loopID = newLoopID
		c.mu.Unlock()

		// Reset warnOnce so future disconnects are also logged.
		c.warnOnce = sync.Once{}

		slog.Info("bridge reconnected", "loopId", newLoopID)
		go c.readPump()
		return
	}

	// Permanent failure.
	c.dead.Store(true)
	slog.Warn("bridge permanently disconnected after all retries")
}

func (c *Client) Emit(evt events.Event) {
	if c.dead.Load() || c.reconnecting.Load() {
		return // drop events while disconnected or reconnecting
	}

	evt.LoopID = c.loopID
	msg := map[string]any{
		"type": "event",
		"event": map[string]any{
			"id":        evt.ID,
			"type":      string(evt.Type),
			"loopId":    evt.LoopID,
			"timestamp": evt.Timestamp.Format(time.RFC3339Nano),
			"payload":   evt.Payload,
		},
	}

	// Log lifecycle events (not stream events — those are too noisy).
	if evt.Type.IsSummaryEvent() {
		slog.Debug("emit", "event", string(evt.Type), "loop", evt.LoopID, "id", evt.ID)
	}

	c.mu.Lock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	err := c.conn.WriteJSON(msg)
	_ = c.conn.SetWriteDeadline(time.Time{})
	c.mu.Unlock()

	if err != nil {
		slog.Error("bridge write failed", "error", err, "eventType", string(evt.Type), "loopId", evt.LoopID)

		// Only one goroutine should trigger reconnection.
		// Skip if dead (e.g. stop command received — no point reconnecting).
		if !c.dead.Load() && c.reconnecting.CompareAndSwap(false, true) {
			c.warnOnce.Do(func() {
				slog.Warn("bridge lost connection, attempting reconnect", "error", err)
			})

			c.mu.Lock()
			_ = c.conn.Close()
			c.mu.Unlock()

			go c.reconnect()
		}
	}
}

func (c *Client) CommandChan() <-chan daemon.LoopCommand {
	return c.cmdCh
}

// HumanChan returns the channel for receiving human-in-the-loop messages.
func (c *Client) HumanChan() <-chan HumanMessage {
	return c.humanCh
}

func (c *Client) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
		c.mu.Lock()
		defer c.mu.Unlock()
		_ = c.conn.Close()
	})
}

func (c *Client) LoopID() string {
	return c.loopID
}

func (c *Client) readPump() {
	for {
		select {
		case <-c.done:
			return
		default:
		}

		var msg internalWSMessage
		if err := c.conn.ReadJSON(&msg); err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Debug("bridge: connection closed", "error", err)
			}
			// Graceful shutdown — don't reconnect.
			select {
			case <-c.done:
				return
			default:
			}
			// Reconnect from the read side too. The write side (Emit) only notices
			// a drop on the next event; during an idle window (between tasks, or a
			// 30-min quota wait) there may be none, leaving the loop uncontrollable
			// (pause/stop lost) until something is emitted. Same CAS guard as Emit
			// ensures only one reconnect runs.
			if !c.dead.Load() && c.reconnecting.CompareAndSwap(false, true) {
				c.warnOnce.Do(func() {
					slog.Warn("bridge lost connection (read side), attempting reconnect", "error", err)
				})
				c.mu.Lock()
				_ = c.conn.Close()
				c.mu.Unlock()
				go c.reconnect()
			}
			return
		}

		switch msg.Type {
		case "command":
			cmd := daemon.LoopCommand(msg.Command)
			// On stop/terminate, mark dead to prevent auto-reconnect.
			if cmd == daemon.CmdStop {
				c.dead.Store(true)
			}
			select {
			case c.cmdCh <- cmd:
			default:
				slog.Warn("bridge: command channel full, dropping", "command", string(cmd))
			}
		case "human_response", "human_guidance":
			hm := HumanMessage{Type: msg.Type}
			if msg.Event != nil {
				if p, ok := msg.Event.Payload.(map[string]any); ok {
					if v, ok := p["questionId"].(string); ok {
						hm.QuestionID = v
					}
					if v, ok := p["response"].(string); ok {
						hm.Response = v
					}
					if v, ok := p["decision"].(string); ok {
						hm.Decision = v
					}
					if v, ok := p["text"].(string); ok {
						hm.Text = v
					}
					if v, ok := p["source"].(string); ok {
						hm.Source = v
					}
				}
			}
			select {
			case c.humanCh <- hm:
			default:
				slog.Warn("bridge: human channel full, dropping", "type", msg.Type)
			}
		}
	}
}

// MustConnect is like Connect but returns a Noop sink on failure, logging
// a warning instead of returning an error.
func MustConnect(serverAddr string, registration events.LoopRegisteredPayload) EventSink {
	client, err := Connect(serverAddr, registration)
	if err != nil {
		slog.Warn("could not connect to yara server, running without dashboard", "error", err)
		return &Noop{}
	}
	return client
}

// AutoConnect connects to the dashboard server. If envAddr is empty, it tries
// the default address (localhost:9876). Returns Noop if no server is reachable.
func AutoConnect(envAddr string, registration events.LoopRegisteredPayload) EventSink {
	if envAddr == "" {
		envAddr = DefaultServerAddr
	}
	return MustConnect(envAddr, registration)
}

// IsConnected returns true if the sink is a connected Client (not Noop).
func IsConnected(sink EventSink) bool {
	_, ok := sink.(*Client)
	return ok
}

// EmitHelper creates an Event with auto-populated ID and timestamp, then emits it.
func EmitHelper(sink EventSink, loopID string, typ events.EventType, payload any) {
	sink.Emit(events.Event{
		ID:        fmt.Sprintf("%s-%d", typ, time.Now().UnixNano()),
		Type:      typ,
		LoopID:    loopID,
		Timestamp: time.Now(),
		Payload:   payload,
	})
}
