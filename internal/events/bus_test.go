package events

import (
	"sync"
	"testing"
	"time"
)

func TestBus_PublishSubscribe(t *testing.T) {
	bus := NewBus()
	sub := bus.Subscribe("test", nil)

	evt := Event{
		ID:        "1",
		Type:      EventTaskStarted,
		LoopID:    "loop-1",
		Timestamp: time.Now(),
		Payload:   TaskStartedPayload{TaskID: "t1", TaskTitle: "test task"},
	}

	bus.Publish(evt)

	select {
	case received := <-sub.Ch:
		if received.ID != "1" {
			t.Errorf("expected event ID '1', got %q", received.ID)
		}
		if received.Type != EventTaskStarted {
			t.Errorf("expected type %q, got %q", EventTaskStarted, received.Type)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timed out waiting for event")
	}
}

func TestBus_Filter(t *testing.T) {
	bus := NewBus()

	// Only accept task events.
	sub := bus.Subscribe("filtered", func(e Event) bool {
		return e.Type == EventTaskStarted || e.Type == EventTaskCompleted
	})

	bus.Publish(Event{ID: "1", Type: EventLoopRegistered})
	bus.Publish(Event{ID: "2", Type: EventTaskStarted})

	select {
	case received := <-sub.Ch:
		if received.ID != "2" {
			t.Errorf("expected event ID '2', got %q", received.ID)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timed out waiting for filtered event")
	}
}

func TestBus_Unsubscribe(t *testing.T) {
	bus := NewBus()
	bus.Subscribe("test", nil)

	if bus.SubscriberCount() != 1 {
		t.Fatalf("expected 1 subscriber, got %d", bus.SubscriberCount())
	}

	bus.Unsubscribe("test")

	if bus.SubscriberCount() != 0 {
		t.Fatalf("expected 0 subscribers, got %d", bus.SubscriberCount())
	}
}

func TestBus_SlowConsumerDropsEvents(t *testing.T) {
	bus := NewBus()
	sub := bus.Subscribe("slow", nil)

	// Fill the buffer.
	for i := 0; i < defaultBufferSize+10; i++ {
		bus.Publish(Event{ID: "overflow", Type: EventStreamText})
	}

	// Should have exactly defaultBufferSize events (extras dropped).
	count := len(sub.Ch)
	if count != defaultBufferSize {
		t.Errorf("expected %d buffered events, got %d", defaultBufferSize, count)
	}
}

func TestBus_ConcurrentPublish(t *testing.T) {
	bus := NewBus()
	sub := bus.Subscribe("concurrent", nil)

	var wg sync.WaitGroup
	n := 100
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			bus.Publish(Event{Type: EventTaskStarted})
		}()
	}
	wg.Wait()

	received := len(sub.Ch)
	if received != n {
		t.Errorf("expected %d events, got %d", n, received)
	}
}

func TestBus_MultipleSubscribers(t *testing.T) {
	bus := NewBus()
	sub1 := bus.Subscribe("s1", nil)
	sub2 := bus.Subscribe("s2", nil)

	bus.Publish(Event{ID: "shared", Type: EventLoopRegistered})

	for _, sub := range []*Subscriber{sub1, sub2} {
		select {
		case evt := <-sub.Ch:
			if evt.ID != "shared" {
				t.Errorf("subscriber %s: expected ID 'shared', got %q", sub.ID, evt.ID)
			}
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("subscriber %s: timed out", sub.ID)
		}
	}
}

func TestEventType_IsSummaryEvent(t *testing.T) {
	if !EventTaskStarted.IsSummaryEvent() {
		t.Error("EventTaskStarted should be a summary event")
	}
	if EventStreamText.IsSummaryEvent() {
		t.Error("EventStreamText should NOT be a summary event")
	}
	if EventAgentProgress.IsSummaryEvent() {
		t.Error("EventAgentProgress should NOT be a summary event")
	}
}
