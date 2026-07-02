package execution

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Elsayed91/yara/internal/tasks"
)

// stationaryMockTaskSource simulates a real file-backed task source where
// GetNextTask always returns the first non-completed task (re-reads the "file").
// Without a real MarkComplete call, it returns the same task forever —
// reproducing the real-world dry-run infinite loop bug. MarkComplete calls
// are counted so tests can assert dry-run never calls it for real (that
// would mutate the task file / close a GitHub issue for a run that didn't
// actually do anything).
type stationaryMockTaskSource struct {
	tasks             []tasks.Task
	srcType           tasks.TaskSourceType
	markCompleteCalls int
}

func (m *stationaryMockTaskSource) Type() tasks.TaskSourceType { return m.srcType }

func (m *stationaryMockTaskSource) GetNextTask() (*tasks.Task, error) {
	for i := range m.tasks {
		if !m.tasks[i].Completed {
			return &m.tasks[i], nil
		}
	}
	return nil, nil
}

func (m *stationaryMockTaskSource) MarkComplete(id string) error {
	m.markCompleteCalls++
	for i := range m.tasks {
		if m.tasks[i].ID == id {
			m.tasks[i].Completed = true
		}
	}
	return nil
}

func (m *stationaryMockTaskSource) GetAllTasks() ([]tasks.Task, error) {
	out := make([]tasks.Task, len(m.tasks))
	copy(out, m.tasks)
	return out, nil
}

func (m *stationaryMockTaskSource) CountRemaining() (int, error) {
	n := 0
	for _, t := range m.tasks {
		if !t.Completed {
			n++
		}
	}
	return n, nil
}

func (m *stationaryMockTaskSource) CountCompleted() (int, error) {
	n := 0
	for _, t := range m.tasks {
		if t.Completed {
			n++
		}
	}
	return n, nil
}

func (m *stationaryMockTaskSource) Dispose() {}

// recordingSink captures "task.started" taskIds emitted during a run, so
// tests can verify which tasks were actually visited without relying on
// TaskSource mutation (which dry-run must not perform).
type recordingSink struct {
	startedTaskIDs []string
}

func (r *recordingSink) Emit(eventType string, _ string, payload any) {
	if eventType != "task.started" {
		return
	}
	if m, ok := payload.(map[string]any); ok {
		if id, ok := m["taskId"].(string); ok {
			r.startedTaskIDs = append(r.startedTaskIDs, id)
		}
	}
}

// TestRunSequential_DryRunTerminates verifies that dry-run mode visits each
// task exactly once and terminates, even with a stationary task source whose
// cursor never advances without a real MarkComplete call — and that it does
// so WITHOUT ever calling the real TaskSource.MarkComplete (which would
// mutate a task file or close a GitHub issue for a run that didn't do
// anything).
//
// Bug: the old code called the real MarkComplete during dry-run (mutating
// the task source); a since-superseded fix instead skipped MarkComplete
// entirely but never tracked progress in memory, so GetNextTask returned the
// same task forever. Both properties must hold now.
func TestRunSequential_DryRunTerminates(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := &stationaryMockTaskSource{
		tasks: []tasks.Task{
			{ID: "1", Title: "Task A"},
			{ID: "2", Title: "Task B"},
			{ID: "3", Title: "Task C"},
		},
		srcType: tasks.TaskSourceYAML,
	}
	eng := newSeqMockEngine(nil, nil)

	sink := &recordingSink{}
	SetEventSink(sink, "test-loop")
	defer SetEventSink(noopSink{}, "")

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		DryRun:     true,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Engine should never be called in dry-run.
	if eng.callCount != 0 {
		t.Errorf("engine called %d times, want 0", eng.callCount)
	}
	// The real MarkComplete must never be called during dry-run.
	if ts.markCompleteCalls != 0 {
		t.Errorf("markCompleteCalls = %d, want 0 (dry-run must not mutate the task source)", ts.markCompleteCalls)
	}
	// Every task must still be reported incomplete by the source.
	for _, task := range ts.tasks {
		if task.Completed {
			t.Errorf("task %q was marked completed on the source, want untouched", task.ID)
		}
	}
	// All 3 tasks should have been visited exactly once each (not stuck on
	// task 1, and not skipped) — this is the anti-infinite-loop assertion.
	want := []string{"1", "2", "3"}
	if len(sink.startedTaskIDs) != len(want) {
		t.Fatalf("started task ids = %v, want %v", sink.startedTaskIDs, want)
	}
	for i, id := range want {
		if sink.startedTaskIDs[i] != id {
			t.Errorf("started task ids = %v, want %v", sink.startedTaskIDs, want)
			break
		}
	}
	if result.TasksCompleted != 3 {
		t.Errorf("TasksCompleted = %d, want 3", result.TasksCompleted)
	}
}

// TestRunSequential_DryRunWithCachedSourceDoesNotFlush reproduces the
// real-world CRITICAL bug: --dry-run with a CachedTaskSource (as used by the
// CLI) must not mutate the on-disk task file. Flush() is called
// unconditionally after a loop finishes, so the only way to guarantee no
// mutation is for dry-run to never call the real MarkComplete in the first
// place — Flush() then has nothing pending to write.
func TestRunSequential_DryRunWithCachedSourceDoesNotFlush(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	yamlPath := filepath.Join(t.TempDir(), "tasks.yaml")
	original := "tasks:\n  - id: \"1\"\n    title: Task A\n  - id: \"2\"\n    title: Task B\n"
	if err := os.WriteFile(yamlPath, []byte(original), 0644); err != nil {
		t.Fatalf("write task file: %v", err)
	}

	cached := tasks.NewCachedTaskSource(tasks.NewYamlTaskSource(yamlPath), nil)
	defer cached.Dispose()
	eng := newSeqMockEngine(nil, nil)

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: cached,
		WorkDir:    workDir,
		DryRun:     true,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}

	// Flush is called unconditionally at the end of a real CLI run
	// (internal/cli/commands/run.go). It must be a no-op here.
	if err := cached.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	after, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(after) != original {
		t.Errorf("task file mutated by dry-run + Flush:\ngot:  %q\nwant: %q", after, original)
	}
}
