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

// fileCreatingEngine creates a file in workDir when Execute is called.
// It extracts the filename from the task title embedded in the prompt.
type fileCreatingEngine struct {
	callCount   atomic.Int32
	maxParallel atomic.Int32
	current     atomic.Int32
}

func (e *fileCreatingEngine) Name() string               { return "file-creator" }
func (e *fileCreatingEngine) CLICommand() string         { return "file-creator" }
func (e *fileCreatingEngine) IsAvailable() (bool, error) { return true, nil }

func (e *fileCreatingEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	e.callCount.Add(1)
	cur := e.current.Add(1)
	defer e.current.Add(-1) // Decrement at the end, not in the middle

	for {
		old := e.maxParallel.Load()
		if cur <= old {
			break
		}
		if e.maxParallel.CompareAndSwap(old, cur) {
			break
		}
	}
	// Small delay to allow concurrency to be observable
	time.Sleep(10 * time.Millisecond)

	// Extract filename from prompt: look for "Create file <name>"
	for _, line := range strings.Split(prompt, "\n") {
		if strings.Contains(line, "Create file ") {
			parts := strings.SplitAfter(line, "Create file ")
			if len(parts) >= 2 {
				filename := strings.TrimSpace(parts[1])
				// Strip any trailing quotes or punctuation
				filename = strings.Trim(filename, "\"'`")
				if filename != "" {
					if err := os.WriteFile(filepath.Join(workDir, filename), []byte("created by agent\n"), 0o644); err != nil {
						return nil, fmt.Errorf("create file: %w", err)
					}
					// Stage and commit the file in worktree
					cmd := exec.Command("git", "add", filename)
					cmd.Dir = workDir
					if out, err := cmd.CombinedOutput(); err != nil {
						return nil, fmt.Errorf("git add: %s (%w)", out, err)
					}
					cmd = exec.Command("git", "commit", "-m", fmt.Sprintf("Create %s", filename))
					cmd.Dir = workDir
					if out, err := cmd.CombinedOutput(); err != nil {
						return nil, fmt.Errorf("git commit: %s (%w)", out, err)
					}
				}
			}
			break
		}
	}

	return &engine.AIResult{
		Success:      true,
		Response:     "done",
		InputTokens:  10,
		OutputTokens: 20,
	}, nil
}

func (e *fileCreatingEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}

// TestRunParallel_Integration_WorktreesWithFileCreation is an integration test
// that verifies the full parallel pipeline: two tasks run concurrently in
// worktrees, create files, and after merge both files exist on the base branch.
func TestRunParallel_Integration_WorktreesWithFileCreation(t *testing.T) {
	dir := initParallelTestRepo(t)
	baseBranch := getParallelDefaultBranch(t, dir)
	suppressParallelTestSideEffects(t)

	// Configure git for test commits in worktrees
	for _, args := range [][]string{
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test"},
		{"git", "config", "commit.gpgsign", "false"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}

	// Create a YAML task file matching the task spec
	yamlContent := `tasks:
  - title: "Create file agent1.txt"
    completed: false
    parallel_group: 1
    model: haiku
  - title: "Create file agent2.txt"
    completed: false
    parallel_group: 1
    model: haiku
`
	yarDir := filepath.Join(dir, config.YarDir, "tasks")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yamlPath := filepath.Join(yarDir, "parallel-test.yaml")
	if err := os.WriteFile(yamlPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatal(err)
	}

	taskSource := tasks.NewYamlTaskSource(yamlPath)

	eng := &fileCreatingEngine{}

	result, err := RunParallel(ExecutionOptions{
		Engine:         eng,
		TaskSource:     taskSource,
		WorkDir:        dir,
		UseSandbox:     false, // Use worktrees
		BaseBranch:     baseBranch,
		MaxParallel:    2,
		TaskSourceType:      "yaml",
		TaskFile:        filepath.Join(config.YarDir, "tasks", "parallel-test.yaml"),
		SkipMerge:      false, // Enable merge so files end up on base branch
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
		SkipCleanup:    true, // Skip cleanup in tests - t.TempDir() handles it
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}

	// Verify both tasks completed
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}

	// Verify engine was called twice
	if calls := eng.callCount.Load(); calls != 2 {
		t.Errorf("engine call count = %d, want 2", calls)
	}

	// Verify both calls ran concurrently (maxParallel should be 2)
	if maxP := eng.maxParallel.Load(); maxP < 2 {
		t.Errorf("max concurrent calls = %d, want 2 (tasks should run in parallel)", maxP)
	}

	// Verify we're back on the base branch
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

	// Verify both files exist on the base branch after merge
	for _, filename := range []string{"agent1.txt", "agent2.txt"} {
		path := filepath.Join(dir, filename)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			// Also check via git show in case working tree doesn't reflect merge
			cmd := exec.Command("git", "show", baseBranch+":"+filename)
			cmd.Dir = dir
			if err := cmd.Run(); err != nil {
				t.Errorf("file %s not found on base branch after merge", filename)
			}
		}
	}

	// Verify token counting
	if result.TotalInputTokens != 20 {
		t.Errorf("TotalInputTokens = %d, want 20 (10 per task)", result.TotalInputTokens)
	}
	if result.TotalOutputTokens != 40 {
		t.Errorf("TotalOutputTokens = %d, want 40 (20 per task)", result.TotalOutputTokens)
	}
}

// TestRunParallel_Integration_SandboxMode verifies that sandbox mode creates
// isolated directories for each agent and both tasks complete.
// Sandboxes share a symlinked .git, so agents cannot do git operations —
// this matches the TS behavior (allowCommit: false for sandbox mode).
func TestRunParallel_Integration_SandboxMode(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "sandbox-task-1", ParallelGroup: 1, Model: "haiku"},
		{ID: "2", Title: "sandbox-task-2", ParallelGroup: 1, Model: "haiku"},
	}

	eng := newParMockEngine(&engine.AIResult{
		Success: true, InputTokens: 10, OutputTokens: 20,
	})
	src := newParGroupableTaskSource(taskList)

	result, err := RunParallel(ExecutionOptions{
		Engine:         eng,
		TaskSource:     src,
		WorkDir:        dir,
		UseSandbox:     true, // Force sandbox mode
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

	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}

	// Verify concurrent execution
	if maxP := eng.maxParallel.Load(); maxP < 2 {
		t.Errorf("max concurrent calls = %d, want 2", maxP)
	}
}

// TestRunParallel_Integration_ErrorIsolation verifies that one agent failing
// doesn't prevent other agents from completing.
func TestRunParallel_Integration_ErrorIsolation(t *testing.T) {
	dir := initParallelTestRepo(t)
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "good-task-1", ParallelGroup: 1},
		{ID: "2", Title: "bad-task", ParallelGroup: 1},
		{ID: "3", Title: "good-task-2", ParallelGroup: 1},
	}

	callCount := atomic.Int32{}
	failEng := &parFailingEngine{
		results: map[string]*engine.AIResult{
			"good-task-1": {Success: true, InputTokens: 10, OutputTokens: 20},
			"bad-task":    {Success: false, Error: "permanent failure"},
			"good-task-2": {Success: true, InputTokens: 10, OutputTokens: 20},
		},
		callCount: &callCount,
	}

	src := newParGroupableTaskSource(taskList)

	result, err := RunParallel(ExecutionOptions{
		Engine:         failEng,
		TaskSource:     src,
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

	// Two good tasks should succeed, one should fail
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}

	// All 3 agents should have been called (error doesn't block others)
	if calls := callCount.Load(); calls != 3 {
		t.Errorf("engine call count = %d, want 3 (all agents should run)", calls)
	}
}
