package events

import (
	"log/slog"
	"sync"
)

const defaultBufferSize = 256

// Subscriber receives events from the bus.
type Subscriber struct {
	ID     string
	Ch     chan Event
	Filter func(Event) bool // nil means accept all events
}

// Bus is a channel-based publish/subscribe event bus.
// Publish is non-blocking: if a subscriber's channel is full, the event
// is dropped for that subscriber (slow consumer protection).
type Bus struct {
	mu          sync.RWMutex
	subscribers map[string]*Subscriber
}

// NewBus creates a new event bus.
func NewBus() *Bus {
	return &Bus{
		subscribers: make(map[string]*Subscriber),
	}
}

// Subscribe registers a subscriber with an optional filter.
// Returns the Subscriber; the caller reads from subscriber.Ch.
func (b *Bus) Subscribe(id string, filter func(Event) bool) *Subscriber {
	b.mu.Lock()
	defer b.mu.Unlock()

	// If subscriber already exists, unsubscribe first.
	if existing, ok := b.subscribers[id]; ok {
		close(existing.Ch)
		delete(b.subscribers, id)
	}

	sub := &Subscriber{
		ID:     id,
		Ch:     make(chan Event, defaultBufferSize),
		Filter: filter,
	}
	b.subscribers[id] = sub
	return sub
}

// Unsubscribe removes a subscriber and closes its channel.
func (b *Bus) Unsubscribe(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if sub, ok := b.subscribers[id]; ok {
		close(sub.Ch)
		delete(b.subscribers, id)
	}
}

// Publish sends an event to all matching subscribers.
// Non-blocking: if a subscriber's buffer is full, the event is dropped
// for that subscriber.
func (b *Bus) Publish(evt Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, sub := range b.subscribers {
		if sub.Filter != nil && !sub.Filter(evt) {
			continue
		}
		select {
		case sub.Ch <- evt:
		default:
			// Slow consumer — drop event. Log lifecycle drops (they break state).
			if evt.Type.IsSummaryEvent() {
				slog.Warn("bus: DROPPED lifecycle event for slow consumer", "subscriber", sub.ID, "type", string(evt.Type), "loopId", evt.LoopID)
			}
		}
	}
}

// SubscriberCount returns the number of active subscribers.
func (b *Bus) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subscribers)
}
