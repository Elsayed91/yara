package execution

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/tasks"
)

// --- Mock task sources for parallel tests ---

// parMockTaskSource implements tasks.TaskSource for parallel testing.
type parMockTaskSource struct {
	tasks     []tasks.Task
	completed []string
	nextIdx   int
	srcType   tasks.TaskSourceType
}

func newParMockTaskSource(ts []tasks.Task) *parMockTaskSource {
	return &parMockTaskSource{tasks: ts, srcType: tasks.TaskSourceYAML}
}

func (m *parMockTaskSource) Type() tasks.TaskSourceType { return m.srcType }

func (m *parMockTaskSource) GetNextTask() (*tasks.Task, error) {
	for m.nextIdx < len(m.tasks) {
		t := &m.tasks[m.nextIdx]
		m.nextIdx++
		if !t.Completed {
			return t, nil
		}
	}
	return nil, nil
}

func (m *parMockTaskSource) MarkComplete(id string) error {
	m.completed = append(m.completed, id)
	for i := range m.tasks {
		if m.tasks[i].ID == id {
			m.tasks[i].Completed = true
			return nil
		}
	}
	return fmt.Errorf("task %q not found", id)
}

func (m *parMockTaskSource) CountRemaining() (int, error) {
	count := 0
	for _, t := range m.tasks {
		if !t.Completed {
			count++
		}
	}
	return count, nil
}

func (m *parMockTaskSource) CountCompleted() (int, error) {
	count := 0
	for _, t := range m.tasks {
		if t.Completed {
			count++
		}
	}
	return count, nil
}

func (m *parMockTaskSource) GetAllTasks() ([]tasks.Task, error) {
	var remaining []tasks.Task
	for _, t := range m.tasks {
		if !t.Completed {
			remaining = append(remaining, t)
		}
	}
	return remaining, nil
}

// parGroupableTaskSource extends parMockTaskSource with parallel group support.
type parGroupableTaskSource struct {
	*parMockTaskSource
}

func newParGroupableTaskSource(ts []tasks.Task) *parGroupableTaskSource {
	return &parGroupableTaskSource{parMockTaskSource: newParMockTaskSource(ts)}
}

func (g *parGroupableTaskSource) GetTasksInGroup(group int) ([]tasks.Task, error) {
	var result []tasks.Task
	for _, t := range g.tasks {
		if !t.Completed && t.ParallelGroup == group {
			result = append(result, t)
		}
	}
	return result, nil
}

// --- Mock engine for parallel tests ---

// parMockEngine tracks concurrent calls for parallel testing.
type parMockEngine struct {
	name        string
	result      *engine.AIResult
	execErr     error
	callCount   atomic.Int32
	maxParallel atomic.Int32
	current     atomic.Int32
}

func newParMockEngine(result *engine.AIResult) *parMockEngine {
	return &parMockEngine{name: "par-mock", result: result}
}

func (m *parMockEngine) Name() string               { return m.name }
func (m *parMockEngine) CLICommand() string         { return "par-mock-cli" }
func (m *parMockEngine) IsAvailable() (bool, error) { return true, nil }

func (m *parMockEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	m.callCount.Add(1)
	cur := m.current.Add(1)
	// Track max concurrent calls
	for {
		old := m.maxParallel.Load()
		if cur <= old {
			break
		}
		if m.maxParallel.CompareAndSwap(old, cur) {
			break
		}
	}
	// Small delay to allow concurrency to be observable
	time.Sleep(5 * time.Millisecond)
	m.current.Add(-1)

	if m.execErr != nil {
		return nil, m.execErr
	}
	if m.result != nil {
		return m.result, nil
	}
	return &engine.AIResult{Success: true, Response: "done"}, nil
}

func (m *parMockEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}

// --- Helper to suppress monitor/sleep for parallel tests ---

func suppressParallelTestSideEffects(t *testing.T) {
	t.Helper()
	origWriteMeta := writeAgentMetaFn
	origUpdateStatus := updateAgentStatusFn
	origSleep := sleepFunc
	writeAgentMetaFn = func(string, string, string, int, string) {}
	updateAgentStatusFn = func(string, string) {}
	sleepFunc = func(time.Duration) {}
	t.Cleanup(func() {
		writeAgentMetaFn = origWriteMeta
		updateAgentStatusFn = origUpdateStatus
		sleepFunc = origSleep
	})
}

// --- Tests for shouldFallbackToSandbox ---

func TestShouldFallbackToSandbox(t *testing.T) {
	tests := []struct {
		name   string
		errMsg string
		want   bool
	}{
		{"empty error", "", false},
		{"normal error", "something went wrong", false},
		{"worktree path error", "failed to lock .git/worktrees/agent-1", true},
		{"invalid path error", "Invalid Path encountered", true},
		{"invalid path lowercase", "invalid path: /foo/bar", true},
		{"unrelated git error", "git merge failed", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldFallbackToSandbox(tt.errMsg)
			if got != tt.want {
				t.Errorf("shouldFallbackToSandbox(%q) = %v, want %v", tt.errMsg, got, tt.want)
			}
		})
	}
}

// --- Tests for RunParallel ---

func TestRunParallel_AllTasksComplete(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "task-1"},
		{ID: "2", Title: "task-2"},
		{ID: "3", Title: "task-3"},
	}

	mockEng := newParMockEngine(&engine.AIResult{
		Success: true, InputTokens: 10, OutputTokens: 20,
	})

	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    10,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
		SkipCleanup:    true, // Skip cleanup in tests - t.TempDir() handles it
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if result.TasksCompleted != 3 {
		t.Errorf("TasksCompleted = %d, want 3", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}
	if result.TotalInputTokens != 30 {
		t.Errorf("TotalInputTokens = %d, want 30", result.TotalInputTokens)
	}
	if result.TotalOutputTokens != 60 {
		t.Errorf("TotalOutputTokens = %d, want 60", result.TotalOutputTokens)
	}
}

func TestRunParallel_NoTasks(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	mockEng := newParMockEngine(&engine.AIResult{Success: true})
	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(nil),
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    3,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if result.TasksCompleted != 0 {
		t.Errorf("TasksCompleted = %d, want 0", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}
}

func TestRunParallel_DryRun(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "task-1"},
		{ID: "2", Title: "task-2"},
	}

	mockEng := newParMockEngine(&engine.AIResult{Success: true})

	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     true,
		DryRun:         true,
		MaxParallel:    10,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	// In dry run, no tasks should be completed or failed
	if result.TasksCompleted != 0 {
		t.Errorf("TasksCompleted = %d, want 0", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}
	// Engine should not have been called
	if mockEng.callCount.Load() != 0 {
		t.Errorf("engine called %d times, want 0", mockEng.callCount.Load())
	}
}

func TestRunParallel_MaxIterations(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "task-1"},
		{ID: "2", Title: "task-2"},
		{ID: "3", Title: "task-3"},
	}

	mockEng := newParMockEngine(&engine.AIResult{
		Success: true, InputTokens: 5, OutputTokens: 10,
	})

	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    1, // Process one at a time
		MaxIterations:  2, // Stop after 2 batches
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	// Only 2 tasks should be completed (limited by MaxIterations)
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
}

func TestRunParallel_MaxConcurrency(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "task-1"},
		{ID: "2", Title: "task-2"},
		{ID: "3", Title: "task-3"},
		{ID: "4", Title: "task-4"},
		{ID: "5", Title: "task-5"},
	}

	mockEng := newParMockEngine(&engine.AIResult{Success: true})

	_, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    2,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	// MaxParallel was 2, so max concurrent calls should not exceed 2
	if maxP := mockEng.maxParallel.Load(); maxP > 2 {
		t.Errorf("max concurrent calls = %d, want <= 2", maxP)
	}
}

func TestRunParallel_TaskFailure_NonRetryable(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "good-task"},
		{ID: "2", Title: "bad-task"},
	}

	callCount := atomic.Int32{}

	// Engine that returns failure for "bad-task"
	failEng := &parFailingEngine{
		results: map[string]*engine.AIResult{
			"good-task": {Success: true, InputTokens: 10, OutputTokens: 20},
			"bad-task":  {Success: false, Error: "permanent failure"},
		},
		callCount: &callCount,
	}

	result, err := RunParallel(ExecutionOptions{
		Engine:         failEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    10,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     3,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if result.TasksCompleted != 1 {
		t.Errorf("TasksCompleted = %d, want 1", result.TasksCompleted)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
}

func TestRunParallel_GroupBasedBatching(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	// Group 1: tasks 1-3, Group 2: tasks 4-5
	taskList := []tasks.Task{
		{ID: "1", Title: "g1-task-1", ParallelGroup: 1},
		{ID: "2", Title: "g1-task-2", ParallelGroup: 1},
		{ID: "3", Title: "g1-task-3", ParallelGroup: 1},
		{ID: "4", Title: "g2-task-1", ParallelGroup: 2},
		{ID: "5", Title: "g2-task-2", ParallelGroup: 2},
	}

	mockEng := newParMockEngine(&engine.AIResult{
		Success: true, InputTokens: 5, OutputTokens: 10,
	})

	src := newParGroupableTaskSource(taskList)

	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     src,
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    10,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if result.TasksCompleted != 5 {
		t.Errorf("TasksCompleted = %d, want 5", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}
}

func TestRunParallel_GroupBatchingRespectsMaxParallel(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	// All in same group, but maxParallel=2 so they should be batched
	taskList := []tasks.Task{
		{ID: "1", Title: "task-1", ParallelGroup: 1},
		{ID: "2", Title: "task-2", ParallelGroup: 1},
		{ID: "3", Title: "task-3", ParallelGroup: 1},
		{ID: "4", Title: "task-4", ParallelGroup: 1},
	}

	mockEng := newParMockEngine(&engine.AIResult{Success: true})
	src := newParGroupableTaskSource(taskList)

	_, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     src,
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    2,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if maxP := mockEng.maxParallel.Load(); maxP > 2 {
		t.Errorf("max concurrent calls = %d, want <= 2", maxP)
	}
}

func TestRunParallel_SingleTaskNoGroup(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	// ParallelGroup=0 means sequential-like behavior
	taskList := []tasks.Task{
		{ID: "1", Title: "solo-task", ParallelGroup: 0},
	}

	mockEng := newParMockEngine(&engine.AIResult{
		Success: true, InputTokens: 100, OutputTokens: 200,
	})
	src := newParGroupableTaskSource(taskList)

	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     src,
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    5,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if result.TasksCompleted != 1 {
		t.Errorf("TasksCompleted = %d, want 1", result.TasksCompleted)
	}
	if result.TotalInputTokens != 100 {
		t.Errorf("TotalInputTokens = %d, want 100", result.TotalInputTokens)
	}
}

func TestRunParallel_SandboxFallback(t *testing.T) {
	realRepo := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	// Create a directory where .git is a file (simulating a linked worktree).
	// This makes CanUseWorktrees return false, triggering sandbox fallback.
	tmpDir := t.TempDir()
	gitDirPath := filepath.Join(realRepo, ".git")
	if err := os.WriteFile(filepath.Join(tmpDir, ".git"),
		[]byte("gitdir: "+gitDirPath+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	taskList := []tasks.Task{
		{ID: "1", Title: "fallback-task"},
	}

	mockEng := newParMockEngine(&engine.AIResult{Success: true})

	// Even though UseSandbox=false, the function should fall back to sandbox
	// because .git is a file (not a directory) so CanUseWorktrees returns false
	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        tmpDir,
		UseSandbox:     false,
		MaxParallel:    3,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if result.TasksCompleted != 1 {
		t.Errorf("TasksCompleted = %d, want 1", result.TasksCompleted)
	}
}

func TestRunParallel_WorktreeMode(t *testing.T) {
	dir := initParallelTestRepo(t)
	baseBranch := getParallelDefaultBranch(t, dir)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "wt-task-1"},
		{ID: "2", Title: "wt-task-2"},
	}

	mockEng := newParMockEngine(&engine.AIResult{
		Success: true, InputTokens: 10, OutputTokens: 20,
	})

	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     false,
		BaseBranch:     baseBranch,
		MaxParallel:    5,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
	if result.TotalInputTokens != 20 {
		t.Errorf("TotalInputTokens = %d, want 20", result.TotalInputTokens)
	}
}

func TestRunParallel_MergePhase(t *testing.T) {
	dir := initParallelTestRepo(t)
	baseBranch := getParallelDefaultBranch(t, dir)
	suppressParallelTestSideEffects(t)

	// Create a file that agents will "modify" (the mock engine doesn't really modify,
	// but the worktree branches will exist for the merge phase)
	taskList := []tasks.Task{
		{ID: "1", Title: "merge-task"},
	}

	mockEng := newParMockEngine(&engine.AIResult{Success: true})

	result, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     false,
		BaseBranch:     baseBranch,
		MaxParallel:    3,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      false, // Enable merge phase
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if result.TasksCompleted != 1 {
		t.Errorf("TasksCompleted = %d, want 1", result.TasksCompleted)
	}

	// Verify we're back on the starting branch
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("get current branch: %v", err)
	}
	currentBranch := strings.TrimSpace(string(out))
	if currentBranch != baseBranch {
		t.Errorf("current branch = %q, want %q", currentBranch, baseBranch)
	}
}

func TestRunParallel_PerTaskModelOverride(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "model-task", Model: "gpt-4"},
	}

	var capturedModel string
	capEng := &parCaptureEngine{
		result: &engine.AIResult{Success: true},
		onExecute: func(opts *engine.EngineOptions) {
			capturedModel = opts.ModelOverride
		},
	}

	_, err := RunParallel(ExecutionOptions{
		Engine:         capEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    3,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		ModelOverride:  "haiku",
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	// Per-task model should take priority over global --model
	if capturedModel != "gpt-4" {
		t.Errorf("model = %q, want %q", capturedModel, "gpt-4")
	}
}

func TestRunParallel_GlobalModelOverrideFallback(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "no-model-task"}, // No per-task model
	}

	var capturedModel string
	capEng := &parCaptureEngine{
		result: &engine.AIResult{Success: true},
		onExecute: func(opts *engine.EngineOptions) {
			capturedModel = opts.ModelOverride
		},
	}

	_, err := RunParallel(ExecutionOptions{
		Engine:         capEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    3,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		ModelOverride:  "sonnet",
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if capturedModel != "sonnet" {
		t.Errorf("model = %q, want %q", capturedModel, "sonnet")
	}
}

func TestRunParallel_DefaultMaxParallel(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	// 5 tasks with MaxParallel=0 (should default to 3)
	taskList := []tasks.Task{
		{ID: "1", Title: "task-1"},
		{ID: "2", Title: "task-2"},
		{ID: "3", Title: "task-3"},
		{ID: "4", Title: "task-4"},
		{ID: "5", Title: "task-5"},
	}

	mockEng := newParMockEngine(&engine.AIResult{Success: true})

	_, err := RunParallel(ExecutionOptions{
		Engine:         mockEng,
		TaskSource:     newParMockTaskSource(taskList),
		WorkDir:        dir,
		UseSandbox:     true,
		MaxParallel:    0, // Should default to 3
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}
	if maxP := mockEng.maxParallel.Load(); maxP > 3 {
		t.Errorf("max concurrent calls = %d, want <= 3 (default)", maxP)
	}
}

// --- Helper mock types ---

// parFailingEngine returns different results based on task title (extracted from prompt).
type parFailingEngine struct {
	results   map[string]*engine.AIResult
	callCount *atomic.Int32
}

func (e *parFailingEngine) Name() string               { return "fail-engine" }
func (e *parFailingEngine) CLICommand() string         { return "fail-cli" }
func (e *parFailingEngine) IsAvailable() (bool, error) { return true, nil }

func (e *parFailingEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	e.callCount.Add(1)
	for title, result := range e.results {
		if strings.Contains(prompt, title) {
			return result, nil
		}
	}
	return &engine.AIResult{Success: true}, nil
}

func (e *parFailingEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}

// parCaptureEngine captures engine options for verification.
type parCaptureEngine struct {
	result    *engine.AIResult
	onExecute func(opts *engine.EngineOptions)
}

func (e *parCaptureEngine) Name() string               { return "par-capture" }
func (e *parCaptureEngine) CLICommand() string         { return "capture" }
func (e *parCaptureEngine) IsAvailable() (bool, error) { return true, nil }

func (e *parCaptureEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	if e.onExecute != nil {
		e.onExecute(options)
	}
	return e.result, nil
}

func (e *parCaptureEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}
