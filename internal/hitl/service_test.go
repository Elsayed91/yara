package hitl

import (
	"context"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

// mockEmitter records emitted events for test assertions.
type mockEmitter struct {
	events []events.Event
}

func (m *mockEmitter) Emit(evt events.Event) {
	m.events = append(m.events, evt)
}

func TestDashboardServiceAskQuestion(t *testing.T) {
	registry := daemon.NewRegistry()
	emitter := &mockEmitter{}
	svc := NewDashboardService(registry, emitter, "loop-test")

	// Start the service (no-op for dashboard).
	if err := svc.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Ask a question in a goroutine and answer it.
	done := make(chan struct{})
	var resp Response
	var askErr error

	go func() {
		defer close(done)
		resp, askErr = svc.AskQuestion(context.Background(), Question{
			ID:      "q-test-1",
			LoopID:  "loop-test",
			Text:    "Should I proceed?",
			Urgency: UrgencyNormal,
			Timeout: 5 * time.Second,
		})
	}()

	// Give the goroutine time to register the question.
	time.Sleep(50 * time.Millisecond)

	// Answer via the registry (simulates REST API call).
	err := registry.AnswerQuestion("q-test-1", daemon.HumanResponse{
		QuestionID: "q-test-1",
		Response:   "yes, go ahead",
		Decision:   "approve",
	})
	if err != nil {
		t.Fatalf("AnswerQuestion failed: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for question to resolve")
	}

	if askErr != nil {
		t.Fatalf("AskQuestion returned error: %v", askErr)
	}
	if resp.Text != "yes, go ahead" {
		t.Fatalf("expected response 'yes, go ahead', got '%s'", resp.Text)
	}
	if resp.Decision != DecisionApprove {
		t.Fatalf("expected decision approve, got %s", resp.Decision)
	}

	// Verify events were emitted.
	if len(emitter.events) < 2 {
		t.Fatalf("expected at least 2 events (question + response), got %d", len(emitter.events))
	}
	if emitter.events[0].Type != events.EventHumanQuestion {
		t.Fatalf("expected first event to be human.question, got %s", emitter.events[0].Type)
	}
	if emitter.events[1].Type != events.EventHumanResponse {
		t.Fatalf("expected second event to be human.response, got %s", emitter.events[1].Type)
	}
}

func TestDashboardServiceTimeout(t *testing.T) {
	registry := daemon.NewRegistry()
	emitter := &mockEmitter{}
	svc := NewDashboardService(registry, emitter, "loop-test")

	resp, err := svc.AskQuestion(context.Background(), Question{
		ID:      "q-timeout",
		LoopID:  "loop-test",
		Text:    "Will this timeout?",
		Timeout: 100 * time.Millisecond,
	})

	if err == nil {
		t.Fatal("expected timeout error")
	}
	if resp.Text != "" {
		t.Fatalf("expected empty response on timeout, got '%s'", resp.Text)
	}

	// Should have emitted question + timeout events.
	questionCount := 0
	timeoutCount := 0
	for _, evt := range emitter.events {
		switch evt.Type {
		case events.EventHumanQuestion:
			questionCount++
		case events.EventHumanTimeout:
			timeoutCount++
		}
	}
	if questionCount != 1 {
		t.Fatalf("expected 1 question event, got %d", questionCount)
	}
	if timeoutCount != 1 {
		t.Fatalf("expected 1 timeout event, got %d", timeoutCount)
	}
}

func TestDashboardServiceGuidance(t *testing.T) {
	registry := daemon.NewRegistry()
	emitter := &mockEmitter{}
	svc := NewDashboardService(registry, emitter, "loop-test")

	// No guidance initially.
	if g := svc.InjectGuidance(); len(g) != 0 {
		t.Fatalf("expected no guidance, got %d", len(g))
	}

	// Accumulate guidance.
	svc.AccumulateGuidance(Guidance{
		LoopID: "loop-test",
		Text:   "Focus on error handling",
		Source: "dashboard",
	})
	svc.AccumulateGuidance(Guidance{
		LoopID: "loop-test",
		Text:   "Skip the logging task",
		Source: "telegram",
	})

	// Drain guidance.
	g := svc.InjectGuidance()
	if len(g) != 2 {
		t.Fatalf("expected 2 guidance messages, got %d", len(g))
	}
	if g[0].Text != "Focus on error handling" {
		t.Fatalf("unexpected guidance text: %s", g[0].Text)
	}

	// Should be empty after drain.
	if g2 := svc.InjectGuidance(); len(g2) != 0 {
		t.Fatalf("expected guidance to be drained, got %d", len(g2))
	}
}

func TestDashboardServiceCheckin(t *testing.T) {
	registry := daemon.NewRegistry()
	emitter := &mockEmitter{}
	svc := NewDashboardService(registry, emitter, "loop-test")

	err := svc.SendCheckin(context.Background(), Checkin{
		LoopID:       "loop-test",
		Iteration:    5,
		TaskProgress: "5/10 completed",
		CurrentTask:  "Implement feature X",
		CostSoFar:    "$1.23",
		Duration:     10 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(emitter.events) != 1 {
		t.Fatalf("expected 1 checkin event, got %d", len(emitter.events))
	}
	if emitter.events[0].Type != events.EventHumanCheckin {
		t.Fatalf("expected human.checkin event, got %s", emitter.events[0].Type)
	}
}
