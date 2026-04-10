package daemon

import (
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

	// DeleteLoop should permanently remove it.
	reg.DeleteLoop("loop-1")
	_, ok = reg.Get("loop-1")
	if ok {
		t.Fatal("expected session to be removed after DeleteLoop")
	}
}

func TestRegistry_DeregisterPhantomLoop(t *testing.T) {
	reg := NewRegistry()
	// Register a loop with 0 tasks (phantom loop scenario).
	reg.Register(&LoopSession{ID: "loop-phantom", State: LoopStateRunning, TasksTotal: 0, TasksDone: 0})

	reg.UpdateFromEvent(makeEvent(events.EventLoopDeregistered, "loop-phantom", nil))

	// Phantom loop should be fully removed, not marked completed.
	_, ok := reg.Get("loop-phantom")
	if ok {
		t.Fatal("expected phantom loop (0 tasks) to be removed on deregister")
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
