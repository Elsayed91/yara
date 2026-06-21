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
