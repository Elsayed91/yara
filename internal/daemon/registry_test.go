package daemon

import (
	"sync"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/events"
)

func makeEvent(typ events.EventType, loopID string, payload any) events.Event {
	return events.Event{
		ID:        "test-" + string(typ),
		Type:      typ,
		LoopID:    loopID,
		Timestamp: time.Now(),
		Payload:   payload,
	}
}

func TestRegistry_RegisterAndGet(t *testing.T) {
	reg := NewRegistry()
	session := &LoopSession{
		ID:          "loop-1",
		ProjectName: "test-project",
		Engine:      "claude",
		Mode:        "sequential",
		State:       LoopStateRunning,
		TasksTotal:  5,
	}

	reg.Register(session)

	got, ok := reg.Get("loop-1")
	if !ok {
		t.Fatal("expected to find session")
	}
	if got.ProjectName != "test-project" {
		t.Errorf("expected 'test-project', got %q", got.ProjectName)
	}
}

func TestRegistry_GetAll(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "a"})
	reg.Register(&LoopSession{ID: "b"})

	all := reg.GetAll()
	if len(all) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(all))
	}
}

func TestRegistry_Deregister(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning})
	reg.Deregister("loop-1")

	// Session should still exist but be marked stopped (interrupted) with a disconnect time.
	session, ok := reg.Get("loop-1")
	if !ok {
		t.Fatal("expected session to be kept after deregister")
	}
	if session.State != LoopStateStopped {
		t.Fatalf("expected state stopped, got %s", session.State)
	}
	if session.DisconnectedAt.IsZero() {
		t.Fatal("expected DisconnectedAt to be set")
	}

	// DeleteLoop should soft-delete (set DeletedAt, keep in registry).
	reg.DeleteLoop("loop-1")
	session, ok = reg.Get("loop-1")
	if !ok {
		t.Fatal("expected session to still exist after soft-delete")
	}
	if session.DeletedAt.IsZero() {
		t.Fatal("expected DeletedAt to be set after soft-delete")
	}
}

func TestRegistry_DeregisterZeroTaskLoopPreservesHistory(t *testing.T) {
	// Regression: a loop that deregisters with 0/0 counters MUST NOT be
	// auto-deleted. 0/0 can occur transiently (scanner parse error during
	// a user's file save, bridge reconnect blip, brownfield run) and
	// wiping event history on that signal destroys unrelated past runs
	// that share the same derived loop_id.
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-zero", State: LoopStateRunning, TasksTotal: 0, TasksDone: 0})

	reg.UpdateFromEvent(makeEvent(events.EventLoopDeregistered, "loop-zero", nil))

	s, ok := reg.Get("loop-zero")
	if !ok {
		t.Fatal("expected 0/0 loop to be preserved after deregister, not deleted")
	}
	if s.State != LoopStateStopped {
		t.Fatalf("expected state stopped, got %s", s.State)
	}
	if s.DisconnectedAt.IsZero() {
		t.Fatal("expected DisconnectedAt to be set")
	}
}

func TestRegistry_SyncFileTaskCounts_IgnoresZeroZero(t *testing.T) {
	// A zero/zero read from the scanner is treated as "no information"
	// (parse error, editor save race, missing file). It must never
	// overwrite a running loop's known counts.
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning, TasksTotal: 10, TasksDone: 3})

	changed := reg.SyncFileTaskCounts("loop-1", 0, 0)
	if changed {
		t.Fatal("expected zero/zero sync to be a no-op")
	}

	s, _ := reg.Get("loop-1")
	if s.TasksTotal != 10 || s.TasksDone != 3 {
		t.Fatalf("expected counts preserved, got total=%d done=%d", s.TasksTotal, s.TasksDone)
	}
}

func TestRegistry_SyncFileTaskCounts_ClampsTotalToDone(t *testing.T) {
	// User removes pending tasks from the file: fileTotal drops below what
	// we've already completed. TasksTotal must be clamped so we never
	// report "completed > total".
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning, TasksTotal: 10, TasksDone: 7})

	reg.SyncFileTaskCounts("loop-1", 5, 7)

	s, _ := reg.Get("loop-1")
	if s.TasksDone != 7 {
		t.Errorf("expected TasksDone=7 (unchanged), got %d", s.TasksDone)
	}
	if s.TasksTotal < s.TasksDone {
		t.Errorf("invariant violated: TasksTotal=%d < TasksDone=%d", s.TasksTotal, s.TasksDone)
	}
	if s.TasksTotal != 7 {
		t.Errorf("expected TasksTotal clamped to 7, got %d", s.TasksTotal)
	}
}

func TestRegistry_SyncFileTaskCounts_ActiveLoopNeverRegressesDone(t *testing.T) {
	// User unchecks completed tasks in the file while the loop is running
	// (or the file is re-read mid-save). TasksDone is authoritative from
	// events for active loops and must not regress.
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning, TasksTotal: 10, TasksDone: 5})

	reg.SyncFileTaskCounts("loop-1", 10, 2)

	s, _ := reg.Get("loop-1")
	if s.TasksDone != 5 {
		t.Errorf("expected TasksDone=5 (max of 5,2), got %d", s.TasksDone)
	}
	if s.TasksTotal != 10 {
		t.Errorf("expected TasksTotal=10, got %d", s.TasksTotal)
	}
}

func TestRegistry_SyncFileTaskCounts_PendingLoopSyncsExact(t *testing.T) {
	// Pending loops have no events yet; they mirror the file exactly
	// (no max-guard). Sync must propagate file changes, but still respect
	// the TasksTotal ≥ TasksDone invariant.
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStatePending, TasksTotal: 10, TasksDone: 3})

	reg.SyncFileTaskCounts("loop-1", 8, 2)

	s, _ := reg.Get("loop-1")
	if s.TasksDone != 2 {
		t.Errorf("expected TasksDone=2 for pending loop, got %d", s.TasksDone)
	}
	if s.TasksTotal != 8 {
		t.Errorf("expected TasksTotal=8, got %d", s.TasksTotal)
	}
}

func TestRegistry_SyncFileTaskCounts_TerminalLoopImmutable(t *testing.T) {
	// Terminal loops (completed/stopped/failed) are historical facts.
	// Scanner sync after a re-edit must not change their counters.
	for _, state := range []LoopState{LoopStateCompleted, LoopStateStopped, LoopStateFailed} {
		reg := NewRegistry()
		reg.Register(&LoopSession{ID: "loop-1", State: state, TasksTotal: 10, TasksDone: 10})

		changed := reg.SyncFileTaskCounts("loop-1", 0, 0)
		if changed {
			t.Errorf("state=%s: terminal loop must not accept sync", state)
		}
		changed = reg.SyncFileTaskCounts("loop-1", 20, 5)
		if changed {
			t.Errorf("state=%s: terminal loop must not accept sync", state)
		}

		s, _ := reg.Get("loop-1")
		if s.TasksTotal != 10 || s.TasksDone != 10 {
			t.Errorf("state=%s: counters mutated (total=%d done=%d)", state, s.TasksTotal, s.TasksDone)
		}
	}
}

func TestRegistry_TokenUpdateNeverRegresses(t *testing.T) {
	// A token.update event with stale or zeroed cumulative totals must not
	// roll back counters established by task.completed events.
	reg := NewRegistry()
	reg.Register(&LoopSession{
		ID: "loop-1", State: LoopStateRunning,
		TasksTotal: 10, TasksDone: 5, TasksFailed: 1,
		InputTokens: 1000, OutputTokens: 500,
	})

	reg.UpdateFromEvent(makeEvent(events.EventTokenUpdate, "loop-1", events.TokenUpdatePayload{
		TotalInputTokens:  0,
		TotalOutputTokens: 0,
		TasksCompleted:    0,
		TasksFailed:       0,
	}))

	s, _ := reg.Get("loop-1")
	if s.TasksDone != 5 || s.TasksFailed != 1 || s.InputTokens != 1000 || s.OutputTokens != 500 {
		t.Errorf("counters regressed: done=%d failed=%d in=%d out=%d",
			s.TasksDone, s.TasksFailed, s.InputTokens, s.OutputTokens)
	}
}

func TestRegistry_SendCommand(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1"})

	err := reg.SendCommand("loop-1", CmdPause)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ch := reg.CommandChan("loop-1")
	select {
	case cmd := <-ch:
		if cmd != CmdPause {
			t.Errorf("expected CmdPause, got %q", cmd)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timed out waiting for command")
	}
}

func TestRegistry_SendCommandCloseRace(_ *testing.T) {
	// SendCommand must not panic with "send on closed channel" when the command
	// channel is closed concurrently — the dashboard sending a command (stop/pause)
	// while the loop disconnects and the WS teardown closes the channel. Run -race.
	for i := 0; i < 200; i++ {
		reg := NewRegistry()
		reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning})
		cmdCh := reg.CommandChan("loop-1")

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = reg.SendCommand("loop-1", CmdStop)
		}()
		go func() {
			defer wg.Done()
			reg.CloseCommandChanIfCurrent("loop-1", cmdCh)
		}()
		wg.Wait()
	}
}

func TestRegistry_SendCommandNotFound(t *testing.T) {
	reg := NewRegistry()
	err := reg.SendCommand("nonexistent", CmdStop)
	if err != ErrLoopNotFound {
		t.Errorf("expected ErrLoopNotFound, got %v", err)
	}
}

func TestRegistry_UpdateFromEvent_TaskCompleted(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning})

	reg.UpdateFromEvent(makeEvent(events.EventTaskCompleted, "loop-1", events.TaskCompletedPayload{
		InputTokens:  1000,
		OutputTokens: 500,
	}))

	s, _ := reg.Get("loop-1")
	if s.TasksDone != 1 {
		t.Errorf("expected TasksDone=1, got %d", s.TasksDone)
	}
	if s.InputTokens != 1000 {
		t.Errorf("expected InputTokens=1000, got %d", s.InputTokens)
	}
}

func TestRegistry_UpdateFromEvent_StateChanged(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning})

	reg.UpdateFromEvent(makeEvent(events.EventLoopStateChanged, "loop-1", events.LoopStateChangedPayload{
		NewState: "paused",
	}))

	s, _ := reg.Get("loop-1")
	if s.State != LoopStatePaused {
		t.Errorf("expected paused, got %q", s.State)
	}
}

func TestRegistry_UpdateFromEvent_AgentLifecycle(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning})

	reg.UpdateFromEvent(makeEvent(events.EventAgentSpawned, "loop-1", events.AgentSpawnedPayload{
		AgentID:   "agent-1",
		AgentNum:  1,
		TaskTitle: "fix bug",
	}))

	s, _ := reg.Get("loop-1")
	if len(s.ActiveAgents) != 1 {
		t.Fatalf("expected 1 active agent, got %d", len(s.ActiveAgents))
	}
	if s.ActiveAgents[0].Status != "running" {
		t.Errorf("expected running, got %q", s.ActiveAgents[0].Status)
	}

	reg.UpdateFromEvent(makeEvent(events.EventAgentProgress, "loop-1", events.AgentProgressPayload{
		AgentID: "agent-1",
		Step:    "reading files",
	}))

	s, _ = reg.Get("loop-1")
	if s.ActiveAgents[0].Step != "reading files" {
		t.Errorf("expected step 'reading files', got %q", s.ActiveAgents[0].Step)
	}

	reg.UpdateFromEvent(makeEvent(events.EventAgentDone, "loop-1", events.AgentDonePayload{
		AgentID: "agent-1",
	}))

	s, _ = reg.Get("loop-1")
	if s.ActiveAgents[0].Status != "done" {
		t.Errorf("expected done, got %q", s.ActiveAgents[0].Status)
	}
}

func TestRegistry_UpdateFromEvent_Conflict(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning})

	reg.UpdateFromEvent(makeEvent(events.EventConflictDetected, "loop-1", events.ConflictDetectedPayload{
		ConflictID:      "c1",
		Branch:          "feat/x",
		TargetBranch:    "main",
		ConflictedFiles: []string{"file.go"},
	}))

	s, _ := reg.Get("loop-1")
	if len(s.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d", len(s.Conflicts))
	}
	if s.Conflicts[0].Status != "pending" {
		t.Errorf("expected pending, got %q", s.Conflicts[0].Status)
	}

	reg.UpdateFromEvent(makeEvent(events.EventConflictResolved, "loop-1", events.ConflictResolvedPayload{
		ConflictID: "c1",
	}))

	s, _ = reg.Get("loop-1")
	if s.Conflicts[0].Status != "resolved" {
		t.Errorf("expected resolved, got %q", s.Conflicts[0].Status)
	}
}

func TestRegistry_ConflictResolutionChannel(t *testing.T) {
	reg := NewRegistry()

	ch := reg.RegisterConflict("c1")

	go func() {
		time.Sleep(10 * time.Millisecond)
		err := reg.ResolveConflict("c1", ConflictResolution{
			ConflictID: "c1",
			Method:     "ai_auto",
			Success:    true,
		})
		if err != nil {
			t.Errorf("unexpected resolve error: %v", err)
		}
	}()

	select {
	case res := <-ch:
		if res.Method != "ai_auto" {
			t.Errorf("expected ai_auto, got %q", res.Method)
		}
		if !res.Success {
			t.Error("expected success=true")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for resolution")
	}
}

func TestRegistry_RecentEvents(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1"})

	for i := range 10 {
		reg.UpdateFromEvent(events.Event{
			ID:     string(rune('a' + i)),
			Type:   events.EventTaskStarted,
			LoopID: "loop-1",
		})
	}

	recent := reg.RecentEvents("loop-1")
	if len(recent) != 10 {
		t.Errorf("expected 10 recent events, got %d", len(recent))
	}
}

func TestRegistry_UpdateFromEvent_LoopRegistered(t *testing.T) {
	reg := NewRegistry()

	// UpdateFromEvent with a registration event for an unknown loop should create it.
	reg.UpdateFromEvent(makeEvent(events.EventLoopRegistered, "auto-loop", events.LoopRegisteredPayload{
		ProjectDir:  "/tmp/project",
		ProjectName: "auto-project",
		Engine:      "claude",
		Mode:        "parallel",
		MaxParallel: 3,
		TaskCount:   10,
	}))

	s, ok := reg.Get("auto-loop")
	if !ok {
		t.Fatal("expected auto-registered session")
	}
	if s.ProjectName != "auto-project" {
		t.Errorf("expected 'auto-project', got %q", s.ProjectName)
	}
	if s.State != LoopStateRunning {
		t.Errorf("expected running, got %q", s.State)
	}
}

// TestRegistry_GetDoesNotAliasLiveSlices reproduces the data race where
// Get's shallow `cp := *s` aliased the session's ActiveAgents/Conflicts
// backing arrays, so a caller reading a "copy" raced UpdateFromEvent
// mutating those slice elements in place. Run with -race.
func TestRegistry_GetDoesNotAliasLiveSlices(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&LoopSession{ID: "loop-1", State: LoopStateRunning})
	reg.UpdateFromEvent(makeEvent(events.EventAgentSpawned, "loop-1", events.AgentSpawnedPayload{
		AgentID:   "agent-1",
		AgentNum:  1,
		TaskTitle: "fix bug",
	}))

	snapshot, ok := reg.Get("loop-1")
	if !ok {
		t.Fatal("expected to find session")
	}

	var wg sync.WaitGroup
	wg.Add(2)

	// Concurrently mutate the live session's ActiveAgents in place...
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			reg.UpdateFromEvent(makeEvent(events.EventAgentProgress, "loop-1", events.AgentProgressPayload{
				AgentID: "agent-1",
				Step:    "reading files",
			}))
		}
	}()

	// ...while reading the earlier snapshot. A correct deep copy means this
	// read never touches the live backing array, so -race stays clean.
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_ = snapshot.ActiveAgents[0].Step
		}
	}()

	wg.Wait()
}
