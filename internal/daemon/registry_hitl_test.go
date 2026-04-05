package daemon

import (
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/events"
)

func TestRegisterAndAnswerQuestion(t *testing.T) {
	r := NewRegistry()

	pq := PendingQuestion{
		QuestionID: "q-1",
		LoopID:     "loop-1",
		Question:   "Continue?",
		Urgency:    "normal",
		AskedAt:    time.Now(),
	}
	ch := r.RegisterQuestion("q-1", pq)

	// Verify it appears in pending.
	pending := r.PendingQuestions()
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending question, got %d", len(pending))
	}
	if pending[0].QuestionID != "q-1" {
		t.Fatalf("expected question ID q-1, got %s", pending[0].QuestionID)
	}

	// Answer in a goroutine.
	go func() {
		time.Sleep(10 * time.Millisecond)
		err := r.AnswerQuestion("q-1", HumanResponse{
			QuestionID: "q-1",
			Response:   "yes",
			Decision:   "approve",
		})
		if err != nil {
			t.Errorf("AnswerQuestion failed: %v", err)
		}
	}()

	// Block on channel.
	select {
	case resp := <-ch:
		if resp.Response != "yes" {
			t.Fatalf("expected response 'yes', got '%s'", resp.Response)
		}
		if resp.Decision != "approve" {
			t.Fatalf("expected decision 'approve', got '%s'", resp.Decision)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for answer")
	}

	// Verify it's no longer pending.
	pending = r.PendingQuestions()
	if len(pending) != 0 {
		t.Fatalf("expected 0 pending questions after answer, got %d", len(pending))
	}
}

func TestAnswerQuestionNotFound(t *testing.T) {
	r := NewRegistry()

	err := r.AnswerQuestion("nonexistent", HumanResponse{})
	if err != ErrQuestionNotFound {
		t.Fatalf("expected ErrQuestionNotFound, got %v", err)
	}
}

func TestPendingQuestionsForLoop(t *testing.T) {
	r := NewRegistry()

	r.RegisterQuestion("q-1", PendingQuestion{QuestionID: "q-1", LoopID: "loop-1", Question: "Q1", AskedAt: time.Now()})
	r.RegisterQuestion("q-2", PendingQuestion{QuestionID: "q-2", LoopID: "loop-2", Question: "Q2", AskedAt: time.Now()})
	r.RegisterQuestion("q-3", PendingQuestion{QuestionID: "q-3", LoopID: "loop-1", Question: "Q3", AskedAt: time.Now()})

	loop1 := r.PendingQuestionsForLoop("loop-1")
	if len(loop1) != 2 {
		t.Fatalf("expected 2 questions for loop-1, got %d", len(loop1))
	}

	loop2 := r.PendingQuestionsForLoop("loop-2")
	if len(loop2) != 1 {
		t.Fatalf("expected 1 question for loop-2, got %d", len(loop2))
	}
}

func TestUpdateFromEventHumanQuestion(t *testing.T) {
	r := NewRegistry()

	// Register a session first.
	r.Register(&LoopSession{
		ID:    "loop-1",
		State: LoopStateRunning,
	})

	// Emit a human.question event.
	r.UpdateFromEvent(events.Event{
		ID:        "evt-1",
		Type:      events.EventHumanQuestion,
		LoopID:    "loop-1",
		Timestamp: time.Now(),
		Payload: map[string]any{
			"questionId": "q-1",
			"loopId":     "loop-1",
			"question":   "Should I continue?",
			"urgency":    "high",
		},
	})

	s, ok := r.Get("loop-1")
	if !ok {
		t.Fatal("session not found")
	}
	if s.State != LoopStateWaitingHuman {
		t.Fatalf("expected state waiting_human, got %s", s.State)
	}

	// Verify pending question was auto-registered.
	pending := r.PendingQuestions()
	if len(pending) != 1 || pending[0].QuestionID != "q-1" {
		t.Fatalf("expected pending question q-1, got %v", pending)
	}

	// Emit response event.
	r.UpdateFromEvent(events.Event{
		ID:        "evt-2",
		Type:      events.EventHumanResponse,
		LoopID:    "loop-1",
		Timestamp: time.Now(),
		Payload: map[string]any{
			"questionId": "q-1",
			"response":   "yes",
		},
	})

	s, _ = r.Get("loop-1")
	if s.State != LoopStateRunning {
		t.Fatalf("expected state running after response, got %s", s.State)
	}
}
