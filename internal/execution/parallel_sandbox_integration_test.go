package execution

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/tasks"
)

// sandboxCheckEngine wraps a mock engine and checks sandbox existence during execution
type sandboxCheckEngine struct {
	baseEngine     *parMockEngine
	baseWorkDir    string
	sandboxChecked *atomic.Bool
	t              *testing.T
}

func (e *sandboxCheckEngine) Name() string               { return e.baseEngine.Name() }
func (e *sandboxCheckEngine) CLICommand() string         { return e.baseEngine.CLICommand() }
func (e *sandboxCheckEngine) IsAvailable() (bool, error) { return e.baseEngine.IsAvailable() }
func (e *sandboxCheckEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return e.baseEngine.ExecuteStreaming(prompt, workDir, onProgress, options)
}

func (e *sandboxCheckEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	// Check if sandboxes exist during execution (only check once)
	if e.sandboxChecked != nil && !e.sandboxChecked.Load() {
		sandboxBase := filepath.Join(e.baseWorkDir, ".yara/sandboxes")
		if stat, err := os.Stat(sandboxBase); err == nil && stat.IsDir() {
			entries, err := os.ReadDir(sandboxBase)
			if err == nil && len(entries) > 0 {
				e.sandboxChecked.Store(true)
				e.t.Logf("✓ Sandboxes exist during execution: %d sandbox(es) found", len(entries))

				// Verify sandbox structure
				for _, entry := range entries {
					if entry.IsDir() {
						sandboxPath := filepath.Join(sandboxBase, entry.Name())

						// Verify copied files exist in sandbox
						if _, err := os.Stat(filepath.Join(sandboxPath, "README.md")); err != nil {
							e.t.Errorf("README.md should exist in sandbox %s", entry.Name())
						}
						if _, err := os.Stat(filepath.Join(sandboxPath, "src", "main.go")); err != nil {
							e.t.Errorf("src/main.go should exist in sandbox %s", entry.Name())
						}
					}
				}
			}
		}
	}

	// Call base engine execute
	return e.baseEngine.Execute(prompt, workDir, options)
}

// isolationCheckEngine modifies files to test sandbox isolation
type isolationCheckEngine struct {
	baseEngine  *parMockEngine
	modifyCount *atomic.Int32
}

func (e *isolationCheckEngine) Name() string               { return e.baseEngine.Name() }
func (e *isolationCheckEngine) CLICommand() string         { return e.baseEngine.CLICommand() }
func (e *isolationCheckEngine) IsAvailable() (bool, error) { return e.baseEngine.IsAvailable() }
func (e *isolationCheckEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return e.baseEngine.ExecuteStreaming(prompt, workDir, onProgress, options)
}

func (e *isolationCheckEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	// Try to modify counter.txt in the sandbox
	counterPath := filepath.Join(workDir, "counter.txt")
	if _, err := os.Stat(counterPath); err == nil {
		// File exists in sandbox, increment it
		newVal := e.modifyCount.Add(1)
		if err := os.WriteFile(counterPath, []byte(string(rune('0'+newVal))), 0o644); err != nil {
			return nil, err
		}
	}

	return e.baseEngine.Execute(prompt, workDir, options)
}

// TestRunParallel_Integration_SandboxCreationAndCleanup verifies the full
// sandbox lifecycle for parallel execution:
// 1. Creates sandboxes in .yara/sandboxes/ for each agent
// 2. Both tasks execute in isolated sandboxes
// 3. Sandboxes are cleaned up after completion
//
// This test simulates .yara run --parallel 2` with sandbox mode enabled.
func TestRunParallel_Integration_SandboxCreationAndCleanup(t *testing.T) {
	// Initialize a git repo (RunParallel needs git to get current branch)
	workDir := initParallelTestRepo(t)

	// Create some additional files to be copied into sandboxes
	srcDir := filepath.Join(workDir, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Suppress test side effects (monitor updates, sleep)
	suppressParallelTestSideEffects(t)

	// Create task list with two parallel tasks
	taskList := []tasks.Task{
		{ID: "1", Title: "task-1", ParallelGroup: 1, Model: "haiku"},
		{ID: "2", Title: "task-2", ParallelGroup: 1, Model: "haiku"},
	}

	// Mock engine that returns success
	baseEng := newParMockEngine(&engine.AIResult{
		Success:      true,
		InputTokens:  10,
		OutputTokens: 20,
	})

	// Wrap with sandbox check engine
	var sandboxChecked atomic.Bool
	eng := &sandboxCheckEngine{
		baseEngine:     baseEng,
		baseWorkDir:    workDir,
		sandboxChecked: &sandboxChecked,
		t:              t,
	}

	src := newParGroupableTaskSource(taskList)

	// Track sandbox base directory
	sandboxBase := filepath.Join(workDir, ".yara/sandboxes")

	// Verify sandboxes don't exist initially
	if _, err := os.Stat(sandboxBase); !os.IsNotExist(err) {
		t.Fatal("sandbox directory should not exist before execution")
	}

	// Run parallel execution with sandbox mode enabled
	result, err := RunParallel(ExecutionOptions{
		Engine:         eng,
		TaskSource:     src,
		WorkDir:        workDir,
		UseSandbox:     true, // Enable sandbox mode
		MaxParallel:    2,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true, // No git, so skip merge
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
		SkipCleanup:    false, // Enable cleanup to verify it works
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}

	// Verify both tasks completed successfully
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}

	// Verify engine was called twice
	if calls := baseEng.callCount.Load(); calls != 2 {
		t.Errorf("engine call count = %d, want 2", calls)
	}

	// Verify tasks ran in parallel
	if maxP := baseEng.maxParallel.Load(); maxP < 2 {
		t.Errorf("max concurrent calls = %d, want 2 (tasks should run in parallel)", maxP)
	}

	// Verify sandboxes were observed during execution
	if !sandboxChecked.Load() {
		t.Error("sandboxes should have existed during execution but were not detected")
	}

	// Verify sandboxes were cleaned up after completion
	if stat, err := os.Stat(sandboxBase); err == nil && stat.IsDir() {
		sandboxes, err := os.ReadDir(sandboxBase)
		if err != nil {
			t.Fatalf("failed to read sandbox directory: %v", err)
		}
		if len(sandboxes) > 0 {
			t.Errorf("Expected all sandboxes to be cleaned up, found %d sandbox(es) still present:", len(sandboxes))
			for _, sb := range sandboxes {
				t.Logf("  - %s", sb.Name())
			}
		} else {
			t.Log("✓ Sandboxes were cleaned up successfully (directory empty)")
		}
	} else if os.IsNotExist(err) {
		t.Log("✓ Sandbox directory was removed completely after cleanup")
	}

	// Verify token counting
	if result.TotalInputTokens != 20 {
		t.Errorf("TotalInputTokens = %d, want 20 (10 per task)", result.TotalInputTokens)
	}
	if result.TotalOutputTokens != 40 {
		t.Errorf("TotalOutputTokens = %d, want 40 (20 per task)", result.TotalOutputTokens)
	}

	t.Log("✓ Sandbox lifecycle test passed:")
	t.Log("  - Sandboxes created in .yara/sandboxes/")
	t.Log("  - Both tasks executed in parallel")
	t.Log("  - Files copied correctly into sandboxes")
	t.Log("  - Sandboxes cleaned up after completion")
}

// TestRunParallel_Integration_SandboxIsolation verifies that agents
// running in sandboxes are properly isolated from each other and cannot
// interfere with the original working directory.
func TestRunParallel_Integration_SandboxIsolation(t *testing.T) {
	// Initialize a git repo
	workDir := initParallelTestRepo(t)

	// Create a file to test isolation and commit it to git
	testFile := filepath.Join(workDir, "counter.txt")
	if err := os.WriteFile(testFile, []byte("0"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Commit the file so it's available in sandboxes
	for _, args := range [][]string{
		{"git", "add", "counter.txt"},
		{"git", "commit", "-m", "Add counter.txt"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = workDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}

	// Suppress test side effects
	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "task-1", ParallelGroup: 1, Model: "haiku"},
		{ID: "2", Title: "task-2", ParallelGroup: 1, Model: "haiku"},
	}

	// Engine that modifies a file in its working directory
	baseEng := newParMockEngine(&engine.AIResult{
		Success:      true,
		InputTokens:  10,
		OutputTokens: 20,
	})

	var modifyCount atomic.Int32
	eng := &isolationCheckEngine{
		baseEngine:  baseEng,
		modifyCount: &modifyCount,
	}

	src := newParGroupableTaskSource(taskList)

	_, err := RunParallel(ExecutionOptions{
		Engine:         eng,
		TaskSource:     src,
		WorkDir:        workDir,
		UseSandbox:     true,
		MaxParallel:    2,
		TaskSourceType:      "yaml",
		TaskFile:        "tasks.yaml",
		SkipMerge:      true,
		MaxRetries:     1,
		BrowserEnabled: config.BrowserModeFalse,
		SkipCleanup:    false,
	})

	if err != nil {
		t.Fatalf("RunParallel error: %v", err)
	}

	// Verify original file was NOT modified (sandboxes are isolated)
	data, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatalf("failed to read counter.txt: %v", err)
	}
	if string(data) != "0" {
		t.Errorf("Original file was modified (got %q), but sandboxes should be isolated", string(data))
	} else {
		t.Log("✓ Original working directory was not modified (sandboxes isolated)")
	}

	// Verify both agents did modify their sandboxed copies
	if count := modifyCount.Load(); count != 2 {
		t.Errorf("modifyCount = %d, want 2 (both agents should have modified their sandbox copies)", count)
	} else {
		t.Log("✓ Both agents modified their sandbox copies")
	}
}

// TestRunParallel_Integration_SandboxWithWorktreesDisabled verifies that
// sandbox mode works even when git operations would normally be expected.
// Note: Even sandbox mode currently requires git to get the current branch.
func TestRunParallel_Integration_SandboxWithWorktreesDisabled(t *testing.T) {
	// Initialize a git repo (currently required even for sandbox mode)
	workDir := initParallelTestRepo(t)

	suppressParallelTestSideEffects(t)

	taskList := []tasks.Task{
		{ID: "1", Title: "task-1", ParallelGroup: 1, Model: "haiku"},
		{ID: "2", Title: "task-2", ParallelGroup: 1, Model: "haiku"},
	}

	eng := newParMockEngine(&engine.AIResult{
		Success:      true,
		InputTokens:  10,
		OutputTokens: 20,
	})
	src := newParGroupableTaskSource(taskList)

	// Run parallel with UseSandbox explicitly enabled
	result, err := RunParallel(ExecutionOptions{
		Engine:         eng,
		TaskSource:     src,
		WorkDir:        workDir,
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

	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}

	// Verify worktrees directory was NOT used (sandboxes were used instead)
	worktreeBase := filepath.Join(workDir, ".yara/worktrees")
	if stat, err := os.Stat(worktreeBase); err == nil && stat.IsDir() {
		entries, _ := os.ReadDir(worktreeBase)
		if len(entries) > 0 {
			t.Error("worktrees should not be created when UseSandbox=true")
		}
	}

	t.Log("✓ Sandbox mode executed successfully (no worktrees used)")
}
