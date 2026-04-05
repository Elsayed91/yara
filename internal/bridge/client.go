package bridge

import (
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
	"github.com/gorilla/websocket"
)

// HumanMessage represents a human-in-the-loop message received from the server.
type HumanMessage struct {
	Type       string `json:"type"`       // "human_response" or "human_guidance"
	QuestionID string `json:"questionId,omitempty"`
	Response   string `json:"response,omitempty"`
	Decision   string `json:"decision,omitempty"`
	Text       string `json:"text,omitempty"`
	Source     string `json:"source,omitempty"`
}

// Client connects to a running yara server and pushes events over WebSocket.
// It also receives control commands (pause/stop/resume) from the server.
type Client struct {
	conn    *websocket.Conn
	loopID  string
	cmdCh   chan daemon.LoopCommand
	humanCh chan HumanMessage
	done    chan struct{}
	mu      sync.Mutex
}

var _ EventSink = (*Client)(nil)

// internalWSMessage is the wire format for loop-to-server messages.
type internalWSMessage struct {
	Type    string `json:"type"`
	LoopID  string `json:"loopId,omitempty"`
	Event   *events.Event `json:"event,omitempty"`
	Command string `json:"command,omitempty"`
}

// DefaultServerAddr is the default address for the yara dashboard server.
const DefaultServerAddr = "localhost:9876"

// Connect establishes a WebSocket connection to the yara server's internal
// endpoint and registers this loop.
func Connect(serverAddr string, registration events.LoopRegisteredPayload) (*Client, error) {
	url := fmt.Sprintf("ws://%s/internal/ws", serverAddr)
	dialer := websocket.Dialer{
		HandshakeTimeout: 2 * time.Second,
		NetDial: func(network, addr string) (net.Conn, error) {
			return net.DialTimeout(network, addr, 2*time.Second)
		},
	}
	conn, _, err := dialer.Dial(url, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to yara server: %w", err)
	}

	c := &Client{
		conn:    conn,
		cmdCh:   make(chan daemon.LoopCommand, 8),
		humanCh: make(chan HumanMessage, 16),
		done:    make(chan struct{}),
	}

	// Send registration message with payload (not Event) to match server format.
	regMsg := map[string]any{
		"type":    "register",
		"payload": registration,
	}
	if err := conn.WriteJSON(regMsg); err != nil {
		conn.Close()
		return nil, fmt.Errorf("send registration: %w", err)
	}

	// Read the registration response to get our assigned loopID.
	var resp map[string]string
	if err := conn.ReadJSON(&resp); err != nil {
		conn.Close()
		return nil, fmt.Errorf("read registration response: %w", err)
	}
	c.loopID = resp["loopId"]

	// Start reading commands from the server.
	go c.readPump()

	return c, nil
}

func (c *Client) Emit(evt events.Event) {
	evt.LoopID = c.loopID
	// Use the same wire format as the simulator: {"type": "event", "event": {...}}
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

	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.conn.WriteJSON(msg); err != nil {
		slog.Debug("bridge: failed to send event", "error", err)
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
	close(c.done)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn.Close()
}

func (c *Client) LoopID() string {
	return c.loopID
}

func (c *Client) readPump() {
	defer close(c.cmdCh)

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
			return
		}

		switch msg.Type {
		case "command":
			cmd := daemon.LoopCommand(msg.Command)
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
