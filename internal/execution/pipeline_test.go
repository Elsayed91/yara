package execution

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/tasks"
)

// pipelineMockTaskSource implements TaskSource, PipelineTaskSource, and
// GroupableTaskSource for testing pipeline execution.
type pipelineMockTaskSource struct {
	mu        sync.Mutex
	tasks     []tasks.Task
	completed []string
}

func newPipelineMockTaskSource(ts []tasks.Task) *pipelineMockTaskSource {
	return &pipelineMockTaskSource{tasks: ts}
}

func (m *pipelineMockTaskSource) Type() tasks.TaskSourceType { return tasks.TaskSourceYAML }

func (m *pipelineMockTaskSource) GetNextTask() (*tasks.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.tasks {
		if !m.tasks[i].Completed {
			return &m.tasks[i], nil
		}
	}
	return nil, nil
}

func (m *pipelineMockTaskSource) GetAllTasks() ([]tasks.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []tasks.Task
	for _, t := range m.tasks {
		if !t.Completed {
			result = append(result, t)
		}
	}
	return result, nil
}

func (m *pipelineMockTaskSource) MarkComplete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.completed = append(m.completed, id)
	for i := range m.tasks {
		if m.tasks[i].ID == id {
			m.tasks[i].Completed = true
			return nil
		}
	}
	return fmt.Errorf("task %q not found", id)
}

func (m *pipelineMockTaskSource) CountRemaining() (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, t := range m.tasks {
		if !t.Completed {
			count++
		}
	}
	return count, nil
}

func (m *pipelineMockTaskSource) CountCompleted() (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, t := range m.tasks {
		if t.Completed {
			count++
		}
	}
	return count, nil
}

func (m *pipelineMockTaskSource) GetTasksInGroup(group int) ([]tasks.Task, error) {
	return nil, nil
}

func (m *pipelineMockTaskSource) GetPipelineNames() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := make(map[string]bool)
	var names []string
	for _, t := range m.tasks {
		if t.Pipeline != "" && !seen[t.Pipeline] {
			seen[t.Pipeline] = true
			names = append(names, t.Pipeline)
		}
	}
	return names, nil
}

func (m *pipelineMockTaskSource) GetTasksInPipeline(pipeline string) ([]tasks.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []tasks.Task
	for _, t := range m.tasks {
		if !t.Completed && t.Pipeline == pipeline {
			result = append(result, t)
		}
	}
	return result, nil
}

// pipelineMockEngine records calls per-goroutine to verify sequential
// execution within pipelines and parallel execution across pipelines.
type pipelineMockEngine struct {
	mu         sync.Mutex
	calls      []pipelineEngineCall
	results    map[string]*engine.AIResult // title -> result
	defaultRes *engine.AIResult
}

type pipelineEngineCall struct {
	Prompt    string
	WorkDir   string
	Timestamp time.Time
}

func newPipelineMockEngine() *pipelineMockEngine {
	return &pipelineMockEngine{
		results:    make(map[string]*engine.AIResult),
		defaultRes: &engine.AIResult{Success: true, InputTokens: 100, OutputTokens: 200},
	}
}

func (m *pipelineMockEngine) Name() string               { return "pipeline-mock" }
func (m *pipelineMockEngine) CLICommand() string          { return "mock" }
func (m *pipelineMockEngine) IsAvailable() (bool, error)  { return true, nil }

func (m *pipelineMockEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	m.mu.Lock()
	m.calls = append(m.calls, pipelineEngineCall{
		Prompt:    prompt,
		WorkDir:   workDir,
		Timestamp: time.Now(),
	})
	m.mu.Unlock()

	// Check for per-task results.
	for title, res := range m.results {
		if len(prompt) > 0 && containsSubstring(prompt, title) {
			return res, nil
		}
	}
	return m.defaultRes, nil
}

func (m *pipelineMockEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}

func (m *pipelineMockEngine) callCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

func containsSubstring(s, substr string) bool {
	return len(s) >= len(substr) && findSubstring(s, substr)
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// setupPipelineTestWorkDir creates a temp dir with .yara, git init, and an
// initial commit so worktrees can be created.
func setupPipelineTestWorkDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	yarDir := filepath.Join(dir, config.YarDir)
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Initialize a git repo with an initial commit.
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@test.com"},
		{"git", "config", "user.name", "Test"},
		{"git", "checkout", "-b", "main"},
	}
	for _, args := range cmds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("setup %v: %s\n%s", args, err, out)
		}
	}

	// Create a file and commit so we have a base commit.
	if err := os.WriteFile(filepath.Join(dir, "init.txt"), []byte("init"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"git", "add", "."},
		{"git", "commit", "-m", "initial"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("setup %v: %s\n%s", args, err, out)
		}
	}

	return dir
}

// Compile-time interface checks for the mock.
var (
	_ tasks.TaskSource         = (*pipelineMockTaskSource)(nil)
	_ tasks.PipelineTaskSource = (*pipelineMockTaskSource)(nil)
	_ tasks.GroupableTaskSource = (*pipelineMockTaskSource)(nil)
)

func TestRunPipeline_RejectsNonPipelineSource(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupPipelineTestWorkDir(t)

	// seqMockTaskSource does NOT implement PipelineTaskSource.
	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Task 1"},
	})

	_, err := RunPipeline(ExecutionOptions{
		Engine:     newSeqMockEngine(nil, nil),
		TaskSource: ts,
		WorkDir:    workDir,
	})

	if err == nil {
		t.Fatal("expected error for non-pipeline task source")
	}
	if !findSubstring(err.Error(), "does not support pipeline mode") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRunPipeline_EmptyPipelines(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupPipelineTestWorkDir(t)

	// All tasks completed — no pipelines to run.
	ts := newPipelineMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Done", Pipeline: "backend", Completed: true},
	})

	result, err := RunPipeline(ExecutionOptions{
		Engine:     newPipelineMockEngine(),
		TaskSource: ts,
		WorkDir:    workDir,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksCompleted != 0 {
		t.Errorf("TasksCompleted = %d, want 0", result.TasksCompleted)
	}
}

func TestRunPipeline_DryRun(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupPipelineTestWorkDir(t)

	ts := newPipelineMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Task A", Pipeline: "backend"},
		{ID: "2", Title: "Task B", Pipeline: "frontend"},
	})
	eng := newPipelineMockEngine()

	result, err := RunPipeline(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		DryRun:     true,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Dry run should not execute any tasks.
	if eng.callCount() != 0 {
		t.Errorf("engine called %d times in dry run, want 0", eng.callCount())
	}
	if result.TasksCompleted != 0 {
		t.Errorf("TasksCompleted = %d, want 0", result.TasksCompleted)
	}
}

func TestRunPipeline_PipelineNamesOrder(t *testing.T) {
	ts := newPipelineMockTaskSource([]tasks.Task{
		{ID: "1", Title: "A", Pipeline: "backend"},
		{ID: "2", Title: "B", Pipeline: "frontend"},
		{ID: "3", Title: "C", Pipeline: "backend"},
		{ID: "4", Title: "D", Pipeline: "infra"},
	})

	names, err := ts.GetPipelineNames()
	if err != nil {
		t.Fatalf("GetPipelineNames: %v", err)
	}

	want := []string{"backend", "frontend", "infra"}
	if len(names) != len(want) {
		t.Fatalf("got %d names, want %d", len(names), len(want))
	}
	for i, w := range want {
		if names[i] != w {
			t.Errorf("names[%d] = %q, want %q", i, names[i], w)
		}
	}
}

func TestRunPipeline_TasksInPipelineFiltering(t *testing.T) {
	ts := newPipelineMockTaskSource([]tasks.Task{
		{ID: "1", Title: "A", Pipeline: "backend"},
		{ID: "2", Title: "B", Pipeline: "frontend"},
		{ID: "3", Title: "C", Pipeline: "backend"},
		{ID: "4", Title: "D", Pipeline: "backend", Completed: true},
	})

	backendTasks, err := ts.GetTasksInPipeline("backend")
	if err != nil {
		t.Fatalf("GetTasksInPipeline: %v", err)
	}
	if len(backendTasks) != 2 {
		t.Fatalf("got %d backend tasks, want 2", len(backendTasks))
	}
	if backendTasks[0].Title != "A" || backendTasks[1].Title != "C" {
		t.Errorf("unexpected tasks: %v", backendTasks)
	}

	// Non-existent pipeline.
	empty, err := ts.GetTasksInPipeline("nonexistent")
	if err != nil {
		t.Fatalf("GetTasksInPipeline: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("got %d tasks for nonexistent pipeline, want 0", len(empty))
	}
}

func TestMarkPipelineTasksComplete(t *testing.T) {
	ts := newPipelineMockTaskSource([]tasks.Task{
		{ID: "1", Title: "A", Pipeline: "backend"},
		{ID: "2", Title: "B", Pipeline: "backend"},
		{ID: "3", Title: "C", Pipeline: "backend"},
		{ID: "4", Title: "D", Pipeline: "frontend"},
	})

	// Mark first 2 backend tasks complete.
	MarkPipelineTasksComplete(ts, ts, "backend", 2)

	if len(ts.completed) != 2 {
		t.Fatalf("marked %d tasks, want 2", len(ts.completed))
	}
	if ts.completed[0] != "1" || ts.completed[1] != "2" {
		t.Errorf("completed = %v, want [1, 2]", ts.completed)
	}

	// Verify frontend task is untouched.
	frontendTasks, _ := ts.GetTasksInPipeline("frontend")
	if len(frontendTasks) != 1 {
		t.Errorf("frontend tasks = %d, want 1", len(frontendTasks))
	}
}

func TestMarkPipelineTasksComplete_Zero(t *testing.T) {
	ts := newPipelineMockTaskSource([]tasks.Task{
		{ID: "1", Title: "A", Pipeline: "backend"},
	})

	// Marking zero should be a no-op.
	MarkPipelineTasksComplete(ts, ts, "backend", 0)
	if len(ts.completed) != 0 {
		t.Errorf("marked %d tasks, want 0", len(ts.completed))
	}
}

func TestPipelineResult_Aggregation(t *testing.T) {
	// Verify that PipelineResult fields aggregate correctly.
	results := []PipelineResult{
		{PipelineName: "backend", TasksCompleted: 3, TasksFailed: 0, TotalInputTokens: 300, TotalOutputTokens: 600},
		{PipelineName: "frontend", TasksCompleted: 2, TasksFailed: 1, TotalInputTokens: 200, TotalOutputTokens: 400, Error: "task failed"},
		{PipelineName: "infra", TasksCompleted: 1, TasksFailed: 0, TotalInputTokens: 100, TotalOutputTokens: 200},
	}

	var total ExecutionResult
	for _, pr := range results {
		total.TasksCompleted += pr.TasksCompleted
		total.TasksFailed += pr.TasksFailed
		total.TotalInputTokens += pr.TotalInputTokens
		total.TotalOutputTokens += pr.TotalOutputTokens
	}

	if total.TasksCompleted != 6 {
		t.Errorf("TasksCompleted = %d, want 6", total.TasksCompleted)
	}
	if total.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", total.TasksFailed)
	}
	if total.TotalInputTokens != 600 {
		t.Errorf("TotalInputTokens = %d, want 600", total.TotalInputTokens)
	}
	if total.TotalOutputTokens != 1200 {
		t.Errorf("TotalOutputTokens = %d, want 1200", total.TotalOutputTokens)
	}
}
