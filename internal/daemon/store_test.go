package daemon

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/events"
)

func newTempStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := NewStore(filepath.Join(dir, "yara.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestStore_EventsSurviveZeroZeroDeregister drives the full bug scenario:
//  1. A loop runs and accumulates many persisted events.
//  2. The loop is re-registered (same loop_id — a re-run against the same
//     task file) and its counters are transiently reset to 0/0 — the state
//     that used to trigger the phantom-cleanup DeleteLoop.
//  3. The loop deregisters.
//
// Every persisted event from the original run MUST still be loadable. If this
// test fails, the 40-sessions-vanish regression is back.
func TestStore_EventsSurviveZeroZeroDeregister(t *testing.T) {
	store := newTempStore(t)
	reg, err := NewRegistryWithStore(store)
	if err != nil {
		t.Fatalf("create registry: %v", err)
	}

	const loopID = "shared-file"

	// --- First run: produces real history. ---
	reg.Register(&LoopSession{
		ID: loopID, ProjectDir: "/tmp/p", ProjectName: "p",
		State: LoopStateRunning, TasksTotal: 3,
	})
	history := []events.Event{
		{ID: "e1", Type: events.EventTaskStarted, LoopID: loopID, Timestamp: time.Now()},
		{ID: "e2", Type: events.EventStreamText, LoopID: loopID, Timestamp: time.Now()},
		{ID: "e3", Type: events.EventStreamToolUse, LoopID: loopID, Timestamp: time.Now()},
		{ID: "e4", Type: events.EventTaskCompleted, LoopID: loopID, Timestamp: time.Now()},
		{ID: "e5", Type: events.EventTaskStarted, LoopID: loopID, Timestamp: time.Now()},
		{ID: "e6", Type: events.EventStreamText, LoopID: loopID, Timestamp: time.Now()},
		{ID: "e7", Type: events.EventTaskCompleted, LoopID: loopID, Timestamp: time.Now()},
	}
	for _, e := range history {
		reg.UpdateFromEvent(e)
	}

	got, err := store.LoadEvents(loopID, 0)
	if err != nil {
		t.Fatalf("load events (initial): %v", err)
	}
	if len(got) != len(history) {
		t.Fatalf("initial event count: want %d got %d", len(history), len(got))
	}

	// --- Simulate a re-run that transiently zeroes counters. ---
	// This mirrors the handleInternalWS ELSE branch: new session object
	// with the same ID, before any task.completed events have fired.
	reg.Register(&LoopSession{
		ID: loopID, ProjectDir: "/tmp/p", ProjectName: "p",
		State: LoopStateRunning, TasksTotal: 0, TasksDone: 0,
	})

	// Simulate the scanner hitting a parse-error moment (user saving file):
	// even if this somehow tried to sync zeroes, the fix makes it a no-op.
	reg.SyncFileTaskCounts(loopID, 0, 0)

	// The CLI disconnects (bridge blip, crash, whatever). Deregister fires
	// with the session still at 0/0.
	reg.UpdateFromEvent(events.Event{
		ID: "dereg-1", Type: events.EventLoopDeregistered, LoopID: loopID,
		Timestamp: time.Now(),
	})

	// --- The verdict: every event from the original run must still exist. ---
	after, err := store.LoadEvents(loopID, 0)
	if err != nil {
		t.Fatalf("load events (after): %v", err)
	}
	if len(after) < len(history) {
		t.Fatalf("EVENT HISTORY LOST: before=%d after=%d", len(history), len(after))
	}

	seen := make(map[string]bool, len(after))
	for _, e := range after {
		seen[e.ID] = true
	}
	for _, h := range history {
		if !seen[h.ID] {
			t.Errorf("original event %q (%s) was wiped", h.ID, h.Type)
		}
	}

	// And the loop itself must still exist for the dashboard to render.
	if _, ok := reg.Get(loopID); !ok {
		t.Fatal("loop session was removed; must persist alongside events")
	}
}

// TestRegistry_RepairsTotalOnLoad verifies the 50/43-style inconsistency
// (TasksDone > TasksTotal, a legacy scar from earlier race conditions) is
// clamped on startup rather than bleeding into the UI forever. Repair
// requires the SaveLoop fix that now updates tasks_total on conflict.
func TestRegistry_RepairsTotalOnLoad(t *testing.T) {
	store := newTempStore(t)
	// Seed a corrupt row directly (simulating a pre-fix DB).
	_, err := store.db.Exec(`
		INSERT INTO loops (id, project_dir, project_name, engine, mode, max_parallel, state, registered_at, tasks_total, tasks_done, tasks_failed, input_tokens, output_tokens, disconnected_at, task_file)
		VALUES ('legacy', '/tmp/p', 'p', 'claude', 'sequential', 0, 'completed', ?, 43, 50, 0, 0, 0, '', '')
	`, time.Now().Format(time.RFC3339))
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Loading must detect and repair.
	reg, err := NewRegistryWithStore(store)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	s, ok := reg.Get("legacy")
	if !ok {
		t.Fatal("expected legacy session loaded")
	}
	if s.TasksTotal < s.TasksDone {
		t.Fatalf("invariant still violated after load: total=%d done=%d", s.TasksTotal, s.TasksDone)
	}
	if s.TasksTotal != 50 || s.TasksDone != 50 {
		t.Errorf("expected 50/50 after repair, got %d/%d", s.TasksTotal, s.TasksDone)
	}

	// And the repair was persisted — a subsequent reload stays clean.
	var tot, done int
	_ = store.db.QueryRow(`SELECT tasks_total, tasks_done FROM loops WHERE id='legacy'`).Scan(&tot, &done)
	if tot != 50 || done != 50 {
		t.Errorf("repair not persisted: db has %d/%d", tot, done)
	}
}

// TestStore_ExplicitDeleteStillWorks: the single supported destructive path
// (user-initiated DELETE) must continue to work.
func TestStore_ExplicitDeleteStillWorks(t *testing.T) {
	store := newTempStore(t)
	reg, err := NewRegistryWithStore(store)
	if err != nil {
		t.Fatalf("create registry: %v", err)
	}

	const loopID = "doomed"
	reg.Register(&LoopSession{ID: loopID, State: LoopStateCompleted, TasksTotal: 1, TasksDone: 1})
	reg.UpdateFromEvent(events.Event{
		ID: "e1", Type: events.EventTaskCompleted, LoopID: loopID, Timestamp: time.Now(),
	})

	reg.DeleteLoop(loopID)

	session, ok := reg.Get(loopID)
	if !ok {
		t.Fatal("expected session to still exist after soft-delete")
	}
	if session.DeletedAt.IsZero() {
		t.Fatal("expected DeletedAt to be set after soft-delete")
	}
	// Events are preserved with soft-delete.
	evts, _ := store.LoadEvents(loopID, 0)
	if len(evts) != 1 {
		t.Fatalf("expected 1 event after soft-delete, got %d", len(evts))
	}
}
