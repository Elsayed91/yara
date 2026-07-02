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

// TestBus_PersisterRunsSynchronously verifies that the persister callback
// fires for every published event, BEFORE fan-out, and independent of
// subscriber health. This is the durability contract.
func TestBus_PersisterRunsSynchronously(t *testing.T) {
	bus := NewBus()

	var mu sync.Mutex
	persisted := []string{}
	bus.SetPersister(func(e Event) {
		mu.Lock()
		persisted = append(persisted, e.ID)
		mu.Unlock()
	})

	// No subscribers at all — persister must still fire.
	bus.Publish(Event{ID: "a", Type: EventTaskCompleted})
	bus.Publish(Event{ID: "b", Type: EventStreamText})

	mu.Lock()
	defer mu.Unlock()
	if len(persisted) != 2 || persisted[0] != "a" || persisted[1] != "b" {
		t.Fatalf("expected [a b], got %v", persisted)
	}
}

// TestBus_PersisterFiresEvenWhenSubscriberBufferFull: the point of sync
// persistence is exactly this — a slow consumer cannot cause data loss.
func TestBus_PersisterFiresEvenWhenSubscriberBufferFull(t *testing.T) {
	bus := NewBus()
	// Subscriber never drains.
	_ = bus.Subscribe("slow", nil)

	persisted := 0
	bus.SetPersister(func(_ Event) { persisted++ })

	// Fill buffer with stream events so fan-out drops; persister still runs.
	for i := 0; i < defaultBufferSize+50; i++ {
		bus.Publish(Event{ID: "x", Type: EventStreamText})
	}

	if persisted != defaultBufferSize+50 {
		t.Errorf("expected all events persisted, got %d of %d", persisted, defaultBufferSize+50)
	}
}

// TestBus_LifecycleEventsBlockOnFullSubscriber: under the old "drop on full"
// policy, a slow subscriber could silently lose task.completed and thereby
// leave the dashboard thinking a task was still running. The new policy
// blocks lifecycle sends until the subscriber catches up.
func TestBus_LifecycleEventsBlockOnFullSubscriber(t *testing.T) {
	bus := NewBus()
	sub := bus.Subscribe("slow", nil)

	// Background goroutine drains slowly.
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for i := 0; i < defaultBufferSize+1; i++ {
			<-sub.Ch
		}
	}()

	// Fill the buffer with lifecycle events, plus one extra. Under the old
	// code the extra was silently dropped; here Publish blocks briefly
	// until the drainer reads, and every event is delivered.
	done := make(chan struct{})
	go func() {
		for i := 0; i < defaultBufferSize+1; i++ {
			bus.Publish(Event{ID: "lc", Type: EventTaskCompleted})
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("lifecycle Publish stalled — drainer should have unblocked it")
	}
	<-drained
}

// TestBus_ConcurrentPublishUnsubscribe reproduces the "send on closed
// channel" panic: Publish snapshots subscribers under RLock then sends
// outside the lock, racing a concurrent Unsubscribe/Subscribe that used to
// close(sub.Ch). Run with -race; the fix must never close Ch.
func TestBus_ConcurrentPublishUnsubscribe(t *testing.T) {
	bus := NewBus()

	var publishers, churners sync.WaitGroup
	stop := make(chan struct{})

	// Publishers hammering both lifecycle and stream event types.
	for i := 0; i < 4; i++ {
		publishers.Add(1)
		go func() {
			defer publishers.Done()
			for {
				select {
				case <-stop:
					return
				default:
					bus.Publish(Event{Type: EventTaskCompleted})
					bus.Publish(Event{Type: EventStreamText})
				}
			}
		}()
	}

	// Subscribers repeatedly subscribing/unsubscribing under the same ID.
	for i := 0; i < 4; i++ {
		churners.Add(1)
		go func(n int) {
			defer churners.Done()
			id := "churn"
			for j := 0; j < 200; j++ {
				sub := bus.Subscribe(id, nil)
				// Drain a little so lifecycle sends can make progress.
				select {
				case <-sub.Ch:
				default:
				}
				bus.Unsubscribe(id)
			}
		}(i)
	}

	churners.Wait()
	close(stop)
	publishers.Wait()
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
