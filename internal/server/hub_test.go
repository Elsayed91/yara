package server

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/events"
)

// TestWSClient_ShouldReceive_SummaryEventsCrossRoom reproduces the bug where a
// client viewing one loop's detail page (subscribed to room "loop-A") never
// received summary/lifecycle events for other loops, because shouldReceive
// returned c.rooms[evt.LoopID] unconditionally once rooms was non-empty.
// Summary events must reach every client regardless of room membership.
func TestWSClient_ShouldReceive_SummaryEventsCrossRoom(t *testing.T) {
	client := &WSClient{send: make(chan []byte, 8)}
	client.subscribe("loop-A")

	summaryOtherLoop := events.Event{Type: events.EventTaskCompleted, LoopID: "loop-B"}
	if !client.shouldReceive(summaryOtherLoop) {
		t.Error("expected summary event for a different loop to be delivered")
	}

	streamOtherLoop := events.Event{Type: events.EventStreamText, LoopID: "loop-B"}
	if client.shouldReceive(streamOtherLoop) {
		t.Error("expected stream event for a different loop to be filtered out")
	}

	streamOwnRoom := events.Event{Type: events.EventStreamText, LoopID: "loop-A"}
	if !client.shouldReceive(streamOwnRoom) {
		t.Error("expected stream event for the subscribed room to be delivered")
	}
}

// TestHub_BroadcastEvent_OverflowProducesGapEvent verifies that once a
// client's buffer overflows and a stream event is dropped, the next event
// that finds room in the buffer is preceded by a synthetic "events.gap"
// message identifying the affected loop, so the frontend can refetch.
func TestHub_BroadcastEvent_OverflowProducesGapEvent(t *testing.T) {
	client := &WSClient{send: make(chan []byte, 1)}
	client.subscribe("loop-1")
	hub := &Hub{clients: map[*WSClient]bool{client: true}}

	hub.BroadcastEvent(events.Event{Type: events.EventStreamText, LoopID: "loop-1", ID: "a"})
	// Buffer now full (cap 1). This one must be dropped, non-blocking.
	hub.BroadcastEvent(events.Event{Type: events.EventStreamText, LoopID: "loop-1", ID: "b"})

	// Drain "a" to make room, then broadcast again — the gap notice must be
	// flushed before any further event data.
	<-client.send
	hub.BroadcastEvent(events.Event{Type: events.EventStreamText, LoopID: "loop-1", ID: "c"})

	var gap struct {
		Type   string `json:"type"`
		LoopID string `json:"loopId"`
	}
	select {
	case data := <-client.send:
		if err := json.Unmarshal(data, &gap); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
	default:
		t.Fatal("expected a gap message in the buffer")
	}
	if gap.Type != "events.gap" || gap.LoopID != "loop-1" {
		t.Errorf("expected events.gap for loop-1, got %+v", gap)
	}
}

// TestHub_BroadcastEvent_SummaryEventNotDroppedOnTransientFullBuffer verifies
// that a summary/lifecycle event gets a bounded blocking retry instead of
// being dropped outright like a stream event, so a briefly-full buffer that
// drains in time still delivers it.
func TestHub_BroadcastEvent_SummaryEventNotDroppedOnTransientFullBuffer(t *testing.T) {
	client := &WSClient{send: make(chan []byte, 1)}
	client.subscribe("loop-1")
	hub := &Hub{clients: map[*WSClient]bool{client: true}}

	// Fill the buffer.
	hub.BroadcastEvent(events.Event{Type: events.EventStreamText, LoopID: "loop-1", ID: "filler"})

	// Drain shortly after, well within summaryBlockTimeout, simulating a slow
	// but alive client catching up mid-broadcast.
	go func() {
		time.Sleep(20 * time.Millisecond)
		<-client.send
	}()

	hub.BroadcastEvent(events.Event{Type: events.EventTaskCompleted, LoopID: "loop-1", ID: "summary-1"})

	select {
	case data := <-client.send:
		var evt struct {
			Type  string `json:"type"`
			Event struct {
				ID string `json:"id"`
			} `json:"event"`
		}
		if err := json.Unmarshal(data, &evt); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if evt.Event.ID != "summary-1" {
			t.Errorf("expected the summary event to be delivered, got %+v", evt)
		}
	default:
		t.Fatal("expected the summary event to be delivered via blocking retry, not dropped")
	}

	client.mu.RLock()
	dropped := client.droppedLoopID
	client.mu.RUnlock()
	if dropped != "" {
		t.Errorf("expected no pending gap after successful blocking retry, got %q", dropped)
	}
}
