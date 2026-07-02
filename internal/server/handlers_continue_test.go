package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/gorilla/websocket"
)

// TestHandleContinueLoop_RejectsPaused reproduces the zombie-process bug:
// Continue used to accept a Paused loop, spawning a second process/connection
// under the same loop ID while the original (paused, still connected) process
// was silently orphaned. Continue must now reject Paused loops with 409 and
// point the caller at Resume instead.
func TestHandleContinueLoop_RejectsPaused(t *testing.T) {
	s := setupTestServer()
	s.registry.Register(&daemon.LoopSession{
		ID:           "loop-paused",
		State:        daemon.LoopStatePaused,
		ProjectName:  "test-project",
		TaskFile:     "tasks.yaml",
		RegisteredAt: time.Now(),
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/loops/loop-paused/continue", nil)
	r.SetPathValue("id", "loop-paused")
	s.handleContinueLoop(w, r)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for paused loop, got %d: %s", w.Code, w.Body.String())
	}
}

// TestInternalWS_ReRegisterClosesOldConnection is the defense-in-depth check:
// even if something re-registers a loop ID that already has a live
// connection, the old connection must be closed and command routing must
// move entirely to the new connection — not silently lost on a channel
// nobody forwards from anymore.
func TestInternalWS_ReRegisterClosesOldConnection(t *testing.T) {
	s := &Server{
		registry: daemon.NewRegistry(),
		bus:      newTestBus(),
		mux:      http.NewServeMux(),
		connMap:  make(map[string]*wsConn),
	}

	srv := httptest.NewServer(http.HandlerFunc(s.handleInternalWS))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	dialAndRegister := func(continueLoopID string) (*websocket.Conn, string) {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		payload := map[string]any{
			"taskFile":    "tasks.yaml",
			"projectDir":  "/tmp/proj",
			"projectName": "proj",
			"taskCount":   1,
		}
		if continueLoopID != "" {
			payload["continueLoopId"] = continueLoopID
		}
		reg := map[string]any{"type": "register", "payload": payload}
		if err := c.WriteJSON(reg); err != nil {
			t.Fatalf("write register: %v", err)
		}
		var resp struct {
			Type   string `json:"type"`
			LoopID string `json:"loopId"`
		}
		if err := c.ReadJSON(&resp); err != nil {
			t.Fatalf("read registered: %v", err)
		}
		return c, resp.LoopID
	}

	oldConn, loopID := dialAndRegister("")
	defer func() { _ = oldConn.Close() }()

	// Give the old connection's registration goroutine time to populate connMap
	// and start its blocking read loop.
	waitForConn := func() {
		deadline := time.Now().Add(2 * time.Second)
		for {
			s.connMu.RLock()
			_, ok := s.connMap[loopID]
			s.connMu.RUnlock()
			if ok || time.Now().After(deadline) {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
	waitForConn()

	// A second connection registers under the same loop ID (the "continue"
	// scenario). The old connection must be forced closed as a result.
	newConn, loopID2 := dialAndRegister(loopID)
	defer func() { _ = newConn.Close() }()
	if loopID2 != loopID {
		t.Fatalf("expected same loopID, got %q vs %q", loopID, loopID2)
	}

	oldConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := oldConn.ReadMessage(); err == nil {
		t.Fatal("expected old connection to be closed by re-registration, but read succeeded")
	}

	// Command routing must now go to the new connection only.
	if err := s.registry.SendCommand(loopID, daemon.CmdPause); err != nil {
		t.Fatalf("SendCommand after re-registration: %v", err)
	}
	newConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var cmdMsg struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	}
	if err := newConn.ReadJSON(&cmdMsg); err != nil {
		t.Fatalf("expected new connection to receive forwarded command: %v", err)
	}
	if cmdMsg.Command != string(daemon.CmdPause) {
		t.Errorf("expected command %q, got %q", daemon.CmdPause, cmdMsg.Command)
	}
}
