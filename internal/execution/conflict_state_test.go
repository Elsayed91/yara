package execution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setupConflictTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".yara"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNewConflictState_EmptyDir(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, err := NewConflictState(dir)
	if err != nil {
		t.Fatalf("NewConflictState: %v", err)
	}
	if cs.HasPending() {
		t.Error("new state should have no pending conflicts")
	}
	all := cs.GetAll()
	if len(all) != 0 {
		t.Errorf("GetAll = %d, want 0", len(all))
	}
}

func TestConflictState_AddAndGet(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, err := NewConflictState(dir)
	if err != nil {
		t.Fatal(err)
	}

	entry, err := cs.AddConflict(ConflictEntry{
		Branch:          "yara/agent-1-abc",
		TargetBranch:    "main",
		ConflictedFiles: []string{"src/auth.go", "src/routes.go"},
		TaskTitle:       "Implement auth API",
		TaskID:          "3",
		Pipeline:        "backend",
		AIAttempted:     true,
		AIError:         "Could not resolve function signature conflict",
		BlockedTasks: []BlockedTask{
			{TaskID: "4", Title: "Write API tests", Pipeline: "backend", Reason: "blocked by conflict"},
		},
	})
	if err != nil {
		t.Fatalf("AddConflict: %v", err)
	}

	if entry.ID == "" {
		t.Error("entry.ID should be auto-generated")
	}
	if entry.Status != "pending" {
		t.Errorf("Status = %q, want pending", entry.Status)
	}
	if entry.CreatedAt.IsZero() {
		t.Error("CreatedAt should be set")
	}

	// Get by ID.
	got := cs.GetConflict(entry.ID)
	if got == nil {
		t.Fatal("GetConflict returned nil")
	}
	if got.TaskTitle != "Implement auth API" {
		t.Errorf("TaskTitle = %q", got.TaskTitle)
	}
	if got.Pipeline != "backend" {
		t.Errorf("Pipeline = %q", got.Pipeline)
	}
	if !got.AIAttempted {
		t.Error("AIAttempted should be true")
	}
	if len(got.BlockedTasks) != 1 {
		t.Errorf("BlockedTasks = %d, want 1", len(got.BlockedTasks))
	}

	// Pending check.
	if !cs.HasPending() {
		t.Error("should have pending conflict")
	}
	pending := cs.GetPending()
	if len(pending) != 1 {
		t.Errorf("GetPending = %d, want 1", len(pending))
	}
}

func TestConflictState_Persistence(t *testing.T) {
	dir := setupConflictTestDir(t)

	// Write a conflict.
	cs1, _ := NewConflictState(dir)
	entry, _ := cs1.AddConflict(ConflictEntry{
		Branch:          "yara/agent-1",
		TargetBranch:    "main",
		ConflictedFiles: []string{"file.go"},
		TaskTitle:       "Task A",
	})

	// Load from fresh instance — should see the same conflict.
	cs2, err := NewConflictState(dir)
	if err != nil {
		t.Fatalf("NewConflictState (reload): %v", err)
	}
	got := cs2.GetConflict(entry.ID)
	if got == nil {
		t.Fatal("persisted conflict not found after reload")
	}
	if got.Branch != "yara/agent-1" {
		t.Errorf("Branch = %q", got.Branch)
	}
	if got.TaskTitle != "Task A" {
		t.Errorf("TaskTitle = %q", got.TaskTitle)
	}

	// Verify JSON file structure.
	data, _ := os.ReadFile(filepath.Join(dir, ".yara", "conflicts.json"))
	var file conflictStateFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(file.Conflicts) != 1 {
		t.Errorf("file has %d conflicts, want 1", len(file.Conflicts))
	}
}

func TestConflictState_Resolve(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, _ := NewConflictState(dir)

	entry, _ := cs.AddConflict(ConflictEntry{
		Branch:       "yara/agent-1",
		TargetBranch: "main",
		TaskTitle:    "Task A",
	})

	if err := cs.ResolveConflict(entry.ID); err != nil {
		t.Fatalf("ResolveConflict: %v", err)
	}

	got := cs.GetConflict(entry.ID)
	if got.Status != "resolved" {
		t.Errorf("Status = %q, want resolved", got.Status)
	}
	if got.ResolvedAt == nil {
		t.Error("ResolvedAt should be set")
	}
	if cs.HasPending() {
		t.Error("should not have pending conflicts after resolve")
	}
}

func TestConflictState_Abort(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, _ := NewConflictState(dir)

	entry, _ := cs.AddConflict(ConflictEntry{
		Branch:       "yara/agent-1",
		TargetBranch: "main",
		TaskTitle:    "Task A",
	})

	if err := cs.AbortConflict(entry.ID); err != nil {
		t.Fatalf("AbortConflict: %v", err)
	}

	got := cs.GetConflict(entry.ID)
	if got.Status != "aborted" {
		t.Errorf("Status = %q, want aborted", got.Status)
	}
	if cs.HasPending() {
		t.Error("should not have pending conflicts after abort")
	}
}

func TestConflictState_Remove(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, _ := NewConflictState(dir)

	entry, _ := cs.AddConflict(ConflictEntry{
		Branch:       "yara/agent-1",
		TargetBranch: "main",
		TaskTitle:    "Task A",
	})

	if err := cs.RemoveConflict(entry.ID); err != nil {
		t.Fatalf("RemoveConflict: %v", err)
	}
	if cs.GetConflict(entry.ID) != nil {
		t.Error("conflict should be removed")
	}
	if len(cs.GetAll()) != 0 {
		t.Error("GetAll should be empty")
	}
}

func TestConflictState_IsTaskBlocked(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, _ := NewConflictState(dir)

	_, _ = cs.AddConflict(ConflictEntry{
		Branch:       "yara/agent-1",
		TargetBranch: "main",
		TaskTitle:    "Task A",
		BlockedTasks: []BlockedTask{
			{TaskID: "2", Title: "Task B", Reason: "blocked"},
			{TaskID: "3", Title: "Task C", Reason: "blocked"},
		},
	})

	if !cs.IsTaskBlocked("Task B") {
		t.Error("Task B should be blocked")
	}
	if !cs.IsTaskBlocked("Task C") {
		t.Error("Task C should be blocked")
	}
	if cs.IsTaskBlocked("Task A") {
		t.Error("Task A should not be blocked (it's the conflicting task, not a dependent)")
	}
	if cs.IsTaskBlocked("Task D") {
		t.Error("Task D should not be blocked")
	}
}

func TestConflictState_IsTaskBlocked_ResolvedNotBlocking(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, _ := NewConflictState(dir)

	entry, _ := cs.AddConflict(ConflictEntry{
		Branch:       "yara/agent-1",
		TargetBranch: "main",
		TaskTitle:    "Task A",
		BlockedTasks: []BlockedTask{
			{TaskID: "2", Title: "Task B", Reason: "blocked"},
		},
	})

	// Resolve the conflict — blocked tasks should no longer be blocked.
	_ = cs.ResolveConflict(entry.ID)

	if cs.IsTaskBlocked("Task B") {
		t.Error("Task B should not be blocked after conflict is resolved")
	}
}

func TestConflictState_ResolveNotFound(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, _ := NewConflictState(dir)

	err := cs.ResolveConflict("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent conflict")
	}
}

func TestConflictState_MultipleConflicts(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, _ := NewConflictState(dir)

	_, _ = cs.AddConflict(ConflictEntry{Branch: "b1", TargetBranch: "main", TaskTitle: "T1"})
	_, _ = cs.AddConflict(ConflictEntry{Branch: "b2", TargetBranch: "main", TaskTitle: "T2"})
	_, _ = cs.AddConflict(ConflictEntry{Branch: "b3", TargetBranch: "main", TaskTitle: "T3"})

	all := cs.GetAll()
	if len(all) != 3 {
		t.Errorf("GetAll = %d, want 3", len(all))
	}

	pending := cs.GetPending()
	if len(pending) != 3 {
		t.Errorf("GetPending = %d, want 3", len(pending))
	}
}

// -- ComputeBlockedTasks tests --

func TestComputeBlockedTasks_Sequential(t *testing.T) {
	tasks := []BlockedTaskCandidate{
		{ID: "1", Title: "A"},
		{ID: "2", Title: "B"},
		{ID: "3", Title: "C"},
		{ID: "4", Title: "D"},
	}

	blocked := ComputeBlockedTasks("B", "", tasks, "sequential")
	if len(blocked) != 2 {
		t.Fatalf("got %d blocked, want 2", len(blocked))
	}
	if blocked[0].Title != "C" || blocked[1].Title != "D" {
		t.Errorf("blocked = %v", blocked)
	}
}

func TestComputeBlockedTasks_Sequential_LastTask(t *testing.T) {
	tasks := []BlockedTaskCandidate{
		{ID: "1", Title: "A"},
		{ID: "2", Title: "B"},
	}

	blocked := ComputeBlockedTasks("B", "", tasks, "sequential")
	if len(blocked) != 0 {
		t.Errorf("last task should block nothing, got %d", len(blocked))
	}
}

func TestComputeBlockedTasks_Parallel(t *testing.T) {
	tasks := []BlockedTaskCandidate{
		{ID: "1", Title: "A", ParallelGroup: 1},
		{ID: "2", Title: "B", ParallelGroup: 1},
		{ID: "3", Title: "C", ParallelGroup: 2},
		{ID: "4", Title: "D", ParallelGroup: 2},
		{ID: "5", Title: "E", ParallelGroup: 3},
	}

	// Conflict in group 1 blocks groups 2 and 3.
	blocked := ComputeBlockedTasks("A", "", tasks, "parallel")
	if len(blocked) != 3 {
		t.Fatalf("got %d blocked, want 3", len(blocked))
	}
	titles := make([]string, len(blocked))
	for i, b := range blocked {
		titles[i] = b.Title
	}
	// C, D (group 2) and E (group 3) should be blocked.
	for _, want := range []string{"C", "D", "E"} {
		found := false
		for _, got := range titles {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected %q to be blocked", want)
		}
	}
}

func TestComputeBlockedTasks_Pipeline(t *testing.T) {
	tasks := []BlockedTaskCandidate{
		{ID: "1", Title: "BE-1", Pipeline: "backend"},
		{ID: "2", Title: "BE-2", Pipeline: "backend"},
		{ID: "3", Title: "BE-3", Pipeline: "backend"},
		{ID: "4", Title: "FE-1", Pipeline: "frontend"},
		{ID: "5", Title: "FE-2", Pipeline: "frontend"},
	}

	// Conflict in backend pipeline at BE-1 blocks BE-2, BE-3 but NOT frontend.
	blocked := ComputeBlockedTasks("BE-1", "backend", tasks, "pipeline")
	if len(blocked) != 2 {
		t.Fatalf("got %d blocked, want 2", len(blocked))
	}
	if blocked[0].Title != "BE-2" || blocked[1].Title != "BE-3" {
		t.Errorf("blocked = %v", blocked)
	}
	for _, b := range blocked {
		if b.Pipeline != "backend" {
			t.Errorf("blocked task %q has pipeline %q, want backend", b.Title, b.Pipeline)
		}
	}
}

func TestComputeBlockedTasks_Pipeline_DifferentPipelineUnaffected(t *testing.T) {
	tasks := []BlockedTaskCandidate{
		{ID: "1", Title: "BE-1", Pipeline: "backend"},
		{ID: "2", Title: "FE-1", Pipeline: "frontend"},
		{ID: "3", Title: "FE-2", Pipeline: "frontend"},
	}

	// Conflict in backend should not block frontend tasks.
	blocked := ComputeBlockedTasks("BE-1", "backend", tasks, "pipeline")
	if len(blocked) != 0 {
		t.Errorf("frontend tasks should not be blocked, got %d", len(blocked))
	}
}

func TestComputeBlockedTasks_UnknownMode(t *testing.T) {
	tasks := []BlockedTaskCandidate{
		{ID: "1", Title: "A"},
		{ID: "2", Title: "B"},
		{ID: "3", Title: "C"},
	}

	// Unknown mode falls through to sequential behavior.
	blocked := ComputeBlockedTasks("A", "", tasks, "something-else")
	if len(blocked) != 2 {
		t.Fatalf("unknown mode should use sequential fallback, got %d blocked", len(blocked))
	}
}

// Verify ConflictEntry timestamps are set correctly.
func TestConflictEntry_Timestamps(t *testing.T) {
	dir := setupConflictTestDir(t)
	cs, _ := NewConflictState(dir)

	before := time.Now()
	entry, _ := cs.AddConflict(ConflictEntry{
		Branch:       "b1",
		TargetBranch: "main",
		TaskTitle:    "T1",
	})
	after := time.Now()

	if entry.CreatedAt.Before(before) || entry.CreatedAt.After(after) {
		t.Errorf("CreatedAt %v not between %v and %v", entry.CreatedAt, before, after)
	}
	if entry.ResolvedAt != nil {
		t.Error("ResolvedAt should be nil for pending conflict")
	}

	_ = cs.ResolveConflict(entry.ID)
	got := cs.GetConflict(entry.ID)
	if got.ResolvedAt == nil {
		t.Error("ResolvedAt should be set after resolve")
	}
}
