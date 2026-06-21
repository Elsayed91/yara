package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/gorilla/websocket"
)

// TestInternalWS_ConcurrentWritesNoRace proves the WebSocket write path is safe
// under concurrent writers: the command-forwarding goroutine inside handleInternalWS
// and the REST handlers (handleSendMessage) both write the same connection. Without
// the per-connection write mutex this trips the race detector / corrupts the gorilla
// connection. Run with -race.
func TestInternalWS_ConcurrentWritesNoRace(t *testing.T) {
	s := &Server{
		registry: daemon.NewRegistry(),
		bus:      newTestBus(),
		mux:      http.NewServeMux(),
		connMap:  make(map[string]*wsConn),
	}

	srv := httptest.NewServer(http.HandlerFunc(s.handleInternalWS))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = c.Close() }()

	// Register as a loop process.
	reg := map[string]any{
		"type": "register",
		"payload": map[string]any{
			"taskFile":    "tasks.yaml",
			"projectDir":  "/tmp/proj",
			"projectName": "proj",
			"taskCount":   1,
		},
	}
	if err := c.WriteJSON(reg); err != nil {
		t.Fatalf("write register: %v", err)
	}

	// Read the "registered" reply to learn the assigned loopID.
	var resp struct {
		Type   string `json:"type"`
		LoopID string `json:"loopId"`
	}
	if err := c.ReadJSON(&resp); err != nil {
		t.Fatalf("read registered: %v", err)
	}
	if resp.LoopID == "" {
		t.Fatal("server did not return a loopID")
	}
	loopID := resp.LoopID

	// Drain server->client messages so the forwarder's writes never block on TCP.
	go func() {
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()

	// Wait for connMap to be populated (handleInternalWS registers it just before
	// the read loop). Then hammer both writers at the same connection.
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.connMu.RLock()
		_, ok := s.connMap[loopID]
		s.connMu.RUnlock()
		if ok || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		// Writer A: the command-forwarding goroutine (driven via the registry).
		go func() {
			defer wg.Done()
			_ = s.registry.SendCommand(loopID, daemon.CmdPause)
		}()
		// Writer B: a REST handler writing guidance to the same connection.
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("POST", "/x", strings.NewReader(`{"text":"hi","source":"dashboard"}`))
			r.SetPathValue("id", loopID)
			s.handleSendMessage(httptest.NewRecorder(), r)
		}()
	}
	wg.Wait()
}
