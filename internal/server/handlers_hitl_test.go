package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

func newTestBus() *events.Bus {
	return events.NewBus()
}

func setupTestServer() *Server {
	s := &Server{
		registry: daemon.NewRegistry(),
		bus:      newTestBus(),
		mux:      http.NewServeMux(),
	}
	// Register a test loop.
	s.registry.Register(&daemon.LoopSession{
		ID:           "loop-test",
		State:        daemon.LoopStateRunning,
		ProjectName:  "test-project",
		RegisteredAt: time.Now(),
	})
	return s
}

func TestHandleGetPendingQuestions(t *testing.T) {
	s := setupTestServer()

	// Register a pending question.
	s.registry.RegisterQuestion("q-1", daemon.PendingQuestion{
		QuestionID: "q-1",
		LoopID:     "loop-test",
		Question:   "Continue?",
		AskedAt:    time.Now(),
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/questions/pending", nil)
	s.handleGetPendingQuestions(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var questions []daemon.PendingQuestion
	_ = json.NewDecoder(w.Body).Decode(&questions)
	if len(questions) != 1 {
		t.Fatalf("expected 1 question, got %d", len(questions))
	}
	if questions[0].QuestionID != "q-1" {
		t.Fatalf("expected question q-1, got %s", questions[0].QuestionID)
	}
}

func TestHandleAnswerQuestion(t *testing.T) {
	s := setupTestServer()

	ch := s.registry.RegisterQuestion("q-2", daemon.PendingQuestion{
		QuestionID: "q-2",
		LoopID:     "loop-test",
		Question:   "Approve?",
		AskedAt:    time.Now(),
	})

	// Answer via HTTP in a goroutine, check the channel.
	go func() {
		body := `{"response":"approved","decision":"approve","respondedBy":"tester"}`
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/v1/questions/q-2/answer", bytes.NewBufferString(body))
		r.SetPathValue("id", "q-2")
		s.handleAnswerQuestion(w, r)

		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", w.Code)
		}
	}()

	select {
	case resp := <-ch:
		if resp.Response != "approved" {
			t.Fatalf("expected response 'approved', got '%s'", resp.Response)
		}
		if resp.Decision != "approve" {
			t.Fatalf("expected decision 'approve', got '%s'", resp.Decision)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for answer")
	}
}

// Answering must also broadcast a human.response on the bus so dashboard
// clients clear the question panel — the connMap write only reaches the loop
// process, not the UI. Without this the answered question stays on screen.
func TestHandleAnswerQuestionBroadcastsResponse(t *testing.T) {
	s := setupTestServer()
	sub := s.bus.Subscribe("test-dashboard", nil)
	defer s.bus.Unsubscribe("test-dashboard")

	s.registry.RegisterQuestion("q-bcast", daemon.PendingQuestion{
		QuestionID: "q-bcast",
		LoopID:     "loop-test",
		Question:   "Proceed?",
		AskedAt:    time.Now(),
	})

	body := `{"response":"Yes","decision":"approve","respondedBy":"dashboard"}`
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/questions/q-bcast/answer", bytes.NewBufferString(body))
	r.SetPathValue("id", "q-bcast")
	s.handleAnswerQuestion(w, r)

	select {
	case evt := <-sub.Ch:
		if evt.Type != events.EventHumanResponse {
			t.Fatalf("expected %s broadcast, got %s", events.EventHumanResponse, evt.Type)
		}
		p, ok := evt.Payload.(events.HumanResponsePayload)
		if !ok {
			t.Fatalf("expected HumanResponsePayload, got %T", evt.Payload)
		}
		if p.QuestionID != "q-bcast" || p.Response != "Yes" {
			t.Fatalf("unexpected payload: %+v", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no human.response broadcast — dashboard question panel would stay stale")
	}
}

func TestHandleAnswerQuestionNotFound(t *testing.T) {
	s := setupTestServer()

	body := `{"response":"test"}`
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/questions/nonexistent/answer", bytes.NewBufferString(body))
	r.SetPathValue("id", "nonexistent")
	s.handleAnswerQuestion(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestHandleGetLoopQuestions(t *testing.T) {
	s := setupTestServer()

	s.registry.RegisterQuestion("q-a", daemon.PendingQuestion{
		QuestionID: "q-a",
		LoopID:     "loop-test",
		Question:   "Q for loop-test",
		AskedAt:    time.Now(),
	})
	s.registry.RegisterQuestion("q-b", daemon.PendingQuestion{
		QuestionID: "q-b",
		LoopID:     "loop-other",
		Question:   "Q for loop-other",
		AskedAt:    time.Now(),
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/loops/loop-test/questions", nil)
	r.SetPathValue("id", "loop-test")
	s.handleGetLoopQuestions(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var questions []daemon.PendingQuestion
	_ = json.NewDecoder(w.Body).Decode(&questions)
	if len(questions) != 1 {
		t.Fatalf("expected 1 question for loop-test, got %d", len(questions))
	}
}

func TestHandleSendMessageNoText(t *testing.T) {
	s := setupTestServer()

	body := `{"text":""}`
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/loops/loop-test/message", bytes.NewBufferString(body))
	r.SetPathValue("id", "loop-test")
	s.handleSendMessage(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty text, got %d", w.Code)
	}
}
