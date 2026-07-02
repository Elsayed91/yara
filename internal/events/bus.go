package events

import (
	"log/slog"
	"sync"
	"time"
)

const (
	// Larger buffer so bursts of stream events don't back up lifecycle events.
	defaultBufferSize = 1024
	// Max time Publish will wait for a slow subscriber to accept a lifecycle
	// event. Beyond this we log an error and move on — but persistence has
	// already happened synchronously, so nothing is lost durably.
	lifecycleSendTimeout = 5 * time.Second
)

// Subscriber receives events from the bus.
type Subscriber struct {
	ID     string
	Ch     chan Event
	Filter func(Event) bool // nil means accept all events
	// Done is closed when the subscriber is unsubscribed or replaced by a
	// re-Subscribe with the same ID. Ch itself is never closed — Publish may
	// race with Unsubscribe, and sending on a closed channel would panic.
	// Consumers must select on Done (draining any buffered Ch events) instead
	// of ranging over Ch until it closes.
	Done chan struct{}
}

// Bus is a channel-based publish/subscribe event bus.
//
// Publish is structured so event durability (persistence) is decoupled from
// subscriber health:
//   - An optional Persister (SetPersister) runs synchronously inside Publish
//     before any fan-out. This is the canonical durability path — once
//     Publish returns, the event is on disk regardless of subscriber state.
//   - Lifecycle/summary events block on subscriber sends with a deadline, so
//     a single slow consumer cannot silently drop state-transition signals.
//   - Non-lifecycle (stream) events remain best-effort: dropped if the
//     subscriber's buffer is full. They're still persisted via Persister.
type Bus struct {
	mu          sync.RWMutex
	subscribers map[string]*Subscriber
	persister   func(Event)
}

// NewBus creates a new event bus.
func NewBus() *Bus {
	return &Bus{
		subscribers: make(map[string]*Subscriber),
	}
}

// SetPersister installs a synchronous persistence callback. Pass nil to
// disable. The callback runs before fan-out on every Publish and must be
// safe for concurrent invocation. It should be idempotent — the same event
// may be replayed on reconnect or retry paths.
func (b *Bus) SetPersister(fn func(Event)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.persister = fn
}

// Subscribe registers a subscriber with an optional filter.
// Returns the Subscriber; the caller reads from subscriber.Ch.
func (b *Bus) Subscribe(id string, filter func(Event) bool) *Subscriber {
	b.mu.Lock()
	defer b.mu.Unlock()

	// If subscriber already exists, unsubscribe first.
	if existing, ok := b.subscribers[id]; ok {
		close(existing.Done)
		delete(b.subscribers, id)
	}

	sub := &Subscriber{
		ID:     id,
		Ch:     make(chan Event, defaultBufferSize),
		Filter: filter,
		Done:   make(chan struct{}),
	}
	b.subscribers[id] = sub
	return sub
}

// Unsubscribe removes a subscriber and signals it to stop via Done.
func (b *Bus) Unsubscribe(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if sub, ok := b.subscribers[id]; ok {
		close(sub.Done)
		delete(b.subscribers, id)
	}
}

// Publish persists the event synchronously (if a persister is configured),
// then fans out to subscribers. Lifecycle events block with a timeout to
// prevent silent state loss; stream events drop under back-pressure.
func (b *Bus) Publish(evt Event) {
	// 1. Durable first. If persistence fails, that's an operational issue
	//    but we must still deliver to live subscribers.
	b.mu.RLock()
	persister := b.persister
	// Snapshot subscribers so we can release the read lock before performing
	// potentially blocking sends (Subscribe/Unsubscribe must not be starved).
	subs := make([]*Subscriber, 0, len(b.subscribers))
	for _, sub := range b.subscribers {
		subs = append(subs, sub)
	}
	b.mu.RUnlock()

	if persister != nil {
		persister(evt)
	}

	// 2. Fan out.
	isLifecycle := evt.Type.IsSummaryEvent()
	for _, sub := range subs {
		if sub.Filter != nil && !sub.Filter(evt) {
			continue
		}

		if isLifecycle {
			// Try a fast-path send first. Only pay the timer cost if full.
			select {
			case sub.Ch <- evt:
				continue
			case <-sub.Done:
				continue
			default:
			}
			timer := time.NewTimer(lifecycleSendTimeout)
			select {
			case sub.Ch <- evt:
				timer.Stop()
			case <-sub.Done:
				timer.Stop()
			case <-timer.C:
				slog.Error("bus: lifecycle event timed out waiting for subscriber",
					"subscriber", sub.ID, "type", string(evt.Type), "loopId", evt.LoopID)
			}
			continue
		}

		// Stream events: non-blocking, best-effort. Durability already ensured.
		select {
		case sub.Ch <- evt:
		case <-sub.Done:
		default:
		}
	}
}

// SubscriberCount returns the number of active subscribers.
func (b *Bus) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subscribers)
}
