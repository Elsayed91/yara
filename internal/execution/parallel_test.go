package execution

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/tasks"
)

// parallelMockEngine implements engine.AIEngine for testing parallel execution.
type parallelMockEngine struct {
	name    string
	result  *engine.AIResult
	execErr error
}

func (m *parallelMockEngine) Name() string               { return m.name }
func (m *parallelMockEngine) CLICommand() string         { return "mock-parallel" }
func (m *parallelMockEngine) IsAvailable() (bool, error) { return true, nil }

func (m *parallelMockEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	if m.execErr != nil {
		return nil, m.execErr
	}
	if m.result != nil {
		return m.result, nil
	}
	return &engine.AIResult{Success: true, Response: "done"}, nil
}

func (m *parallelMockEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}

// initParallelTestRepo creates a git repo with an initial commit for worktree tests.
func initParallelTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"git", "init"},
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
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"git", "add", "README.md"},
		{"git", "commit", "-m", "initial"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	return dir
}

// getParallelDefaultBranch returns the current branch name of a test repo.
func getParallelDefaultBranch(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("get default branch: %v", err)
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || branch == "HEAD" {
		return "main"
	}
	return branch
}

func TestCopyPrdToWorktreeMarkdown(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// Create a PRD file in src
	prdContent := "# My PRD\nSome content"
	if err := os.WriteFile(filepath.Join(src, "PRD.md"), []byte(prdContent), 0o644); err != nil {
		t.Fatal(err)
	}

	err := copyTaskFileToWorktree("markdown", "PRD.md", false, src, dst)
	if err != nil {
		t.Fatalf("copyTaskFileToWorktree: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dst, "PRD.md"))
	if err != nil {
		t.Fatalf("read copied PRD: %v", err)
	}
	if string(got) != prdContent {
		t.Errorf("PRD content = %q, want %q", string(got), prdContent)
	}
}

func TestCopyPrdToWorktreeYAML(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	content := "tasks:\n  - title: test\n"
	if err := os.WriteFile(filepath.Join(src, "tasks.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	err := copyTaskFileToWorktree("yaml", "tasks.yaml", false, src, dst)
	if err != nil {
		t.Fatalf("copyTaskFileToWorktree: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dst, "tasks.yaml"))
	if err != nil {
		t.Fatalf("read copied file: %v", err)
	}
	if string(got) != content {
		t.Errorf("content = %q, want %q", string(got), content)
	}
}

func TestCopyPrdToWorktreeJSON(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	content := `{"tasks": [{"title": "test"}]}`
	if err := os.WriteFile(filepath.Join(src, "tasks.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	err := copyTaskFileToWorktree("json", "tasks.json", false, src, dst)
	if err != nil {
		t.Fatalf("copyTaskFileToWorktree: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dst, "tasks.json"))
	if err != nil {
		t.Fatalf("read copied file: %v", err)
	}
	if string(got) != content {
		t.Errorf("content = %q, want %q", string(got), content)
	}
}

func TestCopyPrdToWorktreeFolder(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// Create a folder with files
	prdDir := filepath.Join(src, "docs")
	if err := os.MkdirAll(prdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prdDir, "intro.md"), []byte("# Intro"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prdDir, "spec.md"), []byte("# Spec"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := copyTaskFileToWorktree("markdown-folder", "docs", true, src, dst)
	if err != nil {
		t.Fatalf("copyTaskFileToWorktree: %v", err)
	}

	for _, name := range []string{"intro.md", "spec.md"} {
		if _, err := os.Stat(filepath.Join(dst, "docs", name)); err != nil {
			t.Errorf("expected %s to exist in destination: %v", name, err)
		}
	}
}

func TestCopyPrdToWorktreeNoSource(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// No PRD file exists — should be a no-op
	err := copyTaskFileToWorktree("markdown", "PRD.md", false, src, dst)
	if err != nil {
		t.Fatalf("expected no error for missing source, got: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dst, "PRD.md")); !os.IsNotExist(err) {
		t.Error("expected PRD.md to not exist in destination")
	}
}

func TestCopyPrdToWorktreeUnknownSource(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// Unknown source type — should be a no-op
	err := copyTaskFileToWorktree("github", "PRD.md", false, src, dst)
	if err != nil {
		t.Fatalf("expected no error for unknown source, got: %v", err)
	}
}

func TestRunAgentInWorktreeSuccess(t *testing.T) {
	dir := initParallelTestRepo(t)
	baseBranch := getParallelDefaultBranch(t, dir)
	worktreeBase := filepath.Join(dir, ".yara/worktrees")
	if err := os.MkdirAll(worktreeBase, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a PRD file
	prdContent := "# Task PRD\nDo stuff"
	if err := os.WriteFile(filepath.Join(dir, "PRD.md"), []byte(prdContent), 0o644); err != nil {
		t.Fatal(err)
	}

	mockEng := &parallelMockEngine{
		name:   "test-engine",
		result: &engine.AIResult{Success: true, Response: "completed", InputTokens: 10, OutputTokens: 20},
	}

	// Track monitor calls
	var metaCalls []string
	var statusCalls []string
	origWriteMeta := writeAgentMetaFn
	origUpdateStatus := updateAgentStatusFn
	writeAgentMetaFn = func(agentID, task, status string, agentNum int, engineName string) {
		metaCalls = append(metaCalls, fmt.Sprintf("%s:%s:%s", agentID, task, status))
	}
	updateAgentStatusFn = func(agentID, status string) {
		statusCalls = append(statusCalls, fmt.Sprintf("%s:%s", agentID, status))
	}
	defer func() {
		writeAgentMetaFn = origWriteMeta
		updateAgentStatusFn = origUpdateStatus
	}()

	result := runAgentInWorktree(agentWorktreeOptions{
		Engine:         mockEng,
		Task:           tasks.Task{ID: "1", Title: "test-task"},
		AgentNum:       1,
		BaseBranch:     baseBranch,
		WorktreeBase:   worktreeBase,
		OriginalDir:    dir,
		TaskSourceType:      "markdown",
		TaskFile:        "PRD.md",
		MaxRetries:     1,
		RetryDelay:     0,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if result.Error != "" {
		t.Fatalf("expected no error, got: %s", result.Error)
	}
	if result.Result == nil {
		t.Fatal("expected non-nil result")
	}
	if !result.Result.Success {
		t.Error("expected result.Success=true")
	}
	if result.AgentNum != 1 {
		t.Errorf("AgentNum = %d, want 1", result.AgentNum)
	}
	if result.Task.Title != "test-task" {
		t.Errorf("Task.Title = %q, want %q", result.Task.Title, "test-task")
	}
	if result.WorktreeDir == "" {
		t.Error("expected non-empty WorktreeDir")
	}
	if result.BranchName == "" {
		t.Error("expected non-empty BranchName")
	}
	if !strings.HasPrefix(result.BranchName, "yara/agent-1-") {
		t.Errorf("BranchName %q doesn't have expected prefix", result.BranchName)
	}

	// Verify .yar dir was created in worktree
	yarDir := filepath.Join(result.WorktreeDir, config.YarDir)
	if _, err := os.Stat(yarDir); err != nil {
		t.Errorf("expected .yar dir in worktree: %v", err)
	}

	// Verify PRD was copied to worktree
	prdCopy, err := os.ReadFile(filepath.Join(result.WorktreeDir, "PRD.md"))
	if err != nil {
		t.Errorf("expected PRD.md in worktree: %v", err)
	} else if string(prdCopy) != prdContent {
		t.Errorf("PRD content = %q, want %q", string(prdCopy), prdContent)
	}

	// Verify monitor calls
	if len(metaCalls) != 1 || !strings.Contains(metaCalls[0], "running") {
		t.Errorf("expected writeAgentMeta called with running, got %v", metaCalls)
	}
	if len(statusCalls) != 1 || statusCalls[0] != "1:done" {
		t.Errorf("expected updateAgentStatus 1:done, got %v", statusCalls)
	}
}

func TestRunAgentInWorktreeEngineError(t *testing.T) {
	dir := initParallelTestRepo(t)
	baseBranch := getParallelDefaultBranch(t, dir)
	worktreeBase := filepath.Join(dir, ".yara/worktrees")
	if err := os.MkdirAll(worktreeBase, 0o755); err != nil {
		t.Fatal(err)
	}

	mockEng := &parallelMockEngine{
		name:    "test-engine",
		execErr: fmt.Errorf("engine crashed"),
	}

	var statusCalls []string
	origUpdateStatus := updateAgentStatusFn
	updateAgentStatusFn = func(agentID, status string) {
		statusCalls = append(statusCalls, fmt.Sprintf("%s:%s", agentID, status))
	}
	defer func() { updateAgentStatusFn = origUpdateStatus }()

	// Suppress retry sleep
	origSleep := sleepFunc
	sleepFunc = func(time.Duration) {}
	defer func() { sleepFunc = origSleep }()

	result := runAgentInWorktree(agentWorktreeOptions{
		Engine:         mockEng,
		Task:           tasks.Task{ID: "1", Title: "fail-task"},
		AgentNum:       2,
		BaseBranch:     baseBranch,
		WorktreeBase:   worktreeBase,
		OriginalDir:    dir,
		TaskSourceType:      "markdown",
		TaskFile:        "PRD.md",
		MaxRetries:     1,
		RetryDelay:     0,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if result.Error == "" {
		t.Fatal("expected an error")
	}
	if !strings.Contains(result.Error, "engine crashed") {
		t.Errorf("error = %q, want to contain 'engine crashed'", result.Error)
	}
	if result.Result != nil {
		t.Error("expected nil result on error")
	}
	// Worktree should still have been created before the engine error
	if result.WorktreeDir == "" {
		t.Error("expected non-empty WorktreeDir even on engine error")
	}
	if result.BranchName == "" {
		t.Error("expected non-empty BranchName even on engine error")
	}

	// Verify agent status was set to failed
	if len(statusCalls) != 1 || statusCalls[0] != "2:failed" {
		t.Errorf("expected updateAgentStatus 2:failed, got %v", statusCalls)
	}
}

func TestRunAgentInWorktreeWorktreeCreationFails(t *testing.T) {
	// Use a non-git directory so worktree creation fails
	dir := t.TempDir()
	worktreeBase := filepath.Join(dir, ".yara/worktrees")
	if err := os.MkdirAll(worktreeBase, 0o755); err != nil {
		t.Fatal(err)
	}

	mockEng := &parallelMockEngine{name: "test-engine"}

	var statusCalls []string
	origUpdateStatus := updateAgentStatusFn
	updateAgentStatusFn = func(agentID, status string) {
		statusCalls = append(statusCalls, fmt.Sprintf("%s:%s", agentID, status))
	}
	defer func() { updateAgentStatusFn = origUpdateStatus }()

	result := runAgentInWorktree(agentWorktreeOptions{
		Engine:         mockEng,
		Task:           tasks.Task{ID: "1", Title: "wt-fail"},
		AgentNum:       3,
		BaseBranch:     "main",
		WorktreeBase:   worktreeBase,
		OriginalDir:    dir,
		TaskSourceType:      "markdown",
		TaskFile:        "PRD.md",
		MaxRetries:     1,
		RetryDelay:     0,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if result.Error == "" {
		t.Fatal("expected error when worktree creation fails")
	}
	if result.Result != nil {
		t.Error("expected nil result")
	}
	// WorktreeDir and BranchName should be empty since creation failed
	if result.WorktreeDir != "" {
		t.Errorf("expected empty WorktreeDir, got %q", result.WorktreeDir)
	}

	// Verify agent status was set to failed
	if len(statusCalls) != 1 || statusCalls[0] != "3:failed" {
		t.Errorf("expected updateAgentStatus 3:failed, got %v", statusCalls)
	}
}

func TestRunAgentInWorktreeEngineOptions(t *testing.T) {
	dir := initParallelTestRepo(t)
	baseBranch := getParallelDefaultBranch(t, dir)
	worktreeBase := filepath.Join(dir, ".yara/worktrees")
	if err := os.MkdirAll(worktreeBase, 0o755); err != nil {
		t.Fatal(err)
	}

	// Engine that captures options
	var capturedOpts *engine.EngineOptions
	mockEng := &parallelCaptureEngine{
		result: &engine.AIResult{Success: true},
		onExecute: func(opts *engine.EngineOptions) {
			optsCopy := *opts
			capturedOpts = &optsCopy
		},
	}

	origUpdateStatus := updateAgentStatusFn
	updateAgentStatusFn = func(string, string) {}
	defer func() { updateAgentStatusFn = origUpdateStatus }()

	runAgentInWorktree(agentWorktreeOptions{
		Engine:         mockEng,
		Task:           tasks.Task{ID: "1", Title: "opts-test"},
		AgentNum:       5,
		BaseBranch:     baseBranch,
		WorktreeBase:   worktreeBase,
		OriginalDir:    dir,
		TaskSourceType:      "markdown",
		TaskFile:        "PRD.md",
		MaxRetries:     1,
		RetryDelay:     0,
		BrowserEnabled: config.BrowserModeFalse,
		ModelOverride:  "haiku",
		EngineArgs:     []string{"--verbose"},
	})

	if capturedOpts == nil {
		t.Fatal("engine options not captured")
	}
	if capturedOpts.ModelOverride != "haiku" {
		t.Errorf("ModelOverride = %q, want %q", capturedOpts.ModelOverride, "haiku")
	}
	if len(capturedOpts.EngineArgs) != 1 || capturedOpts.EngineArgs[0] != "--verbose" {
		t.Errorf("EngineArgs = %v, want [--verbose]", capturedOpts.EngineArgs)
	}
	if capturedOpts.MonitorAgentID != "5" {
		t.Errorf("MonitorAgentID = %q, want %q", capturedOpts.MonitorAgentID, "5")
	}
}

// parallelCaptureEngine captures engine options for verification.
type parallelCaptureEngine struct {
	result    *engine.AIResult
	onExecute func(opts *engine.EngineOptions)
}

func (e *parallelCaptureEngine) Name() string               { return "capture-engine" }
func (e *parallelCaptureEngine) CLICommand() string         { return "capture" }
func (e *parallelCaptureEngine) IsAvailable() (bool, error) { return true, nil }

func (e *parallelCaptureEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	if e.onExecute != nil {
		e.onExecute(options)
	}
	return e.result, nil
}

func (e *parallelCaptureEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}

func TestRunAgentInSandboxSuccess(t *testing.T) {
	dir := t.TempDir()
	sandboxBase := filepath.Join(dir, "sandboxes")
	if err := os.MkdirAll(sandboxBase, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create source files so sandbox has something to copy
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a PRD file
	prdContent := "# Task PRD\nDo stuff"
	if err := os.WriteFile(filepath.Join(dir, "PRD.md"), []byte(prdContent), 0o644); err != nil {
		t.Fatal(err)
	}

	mockEng := &parallelMockEngine{
		name:   "test-engine",
		result: &engine.AIResult{Success: true, Response: "completed", InputTokens: 10, OutputTokens: 20},
	}

	// Track monitor calls
	var metaCalls []string
	var statusCalls []string
	origWriteMeta := writeAgentMetaFn
	origUpdateStatus := updateAgentStatusFn
	writeAgentMetaFn = func(agentID, task, status string, agentNum int, engineName string) {
		metaCalls = append(metaCalls, fmt.Sprintf("%s:%s:%s", agentID, task, status))
	}
	updateAgentStatusFn = func(agentID, status string) {
		statusCalls = append(statusCalls, fmt.Sprintf("%s:%s", agentID, status))
	}
	defer func() {
		writeAgentMetaFn = origWriteMeta
		updateAgentStatusFn = origUpdateStatus
	}()

	result := runAgentInSandbox(agentSandboxOptions{
		Engine:         mockEng,
		Task:           tasks.Task{ID: "1", Title: "sandbox-task"},
		AgentNum:       1,
		SandboxBase:    sandboxBase,
		OriginalDir:    dir,
		TaskSourceType:      "markdown",
		TaskFile:        "PRD.md",
		MaxRetries:     1,
		RetryDelay:     0,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if result.Error != "" {
		t.Fatalf("expected no error, got: %s", result.Error)
	}
	if result.Result == nil {
		t.Fatal("expected non-nil result")
	}
	if !result.Result.Success {
		t.Error("expected result.Success=true")
	}
	if result.AgentNum != 1 {
		t.Errorf("AgentNum = %d, want 1", result.AgentNum)
	}
	if result.Task.Title != "sandbox-task" {
		t.Errorf("Task.Title = %q, want %q", result.Task.Title, "sandbox-task")
	}
	if result.WorktreeDir == "" {
		t.Error("expected non-empty WorktreeDir (sandbox path)")
	}
	if result.BranchName != "" {
		t.Errorf("expected empty BranchName for sandbox, got %q", result.BranchName)
	}
	if !result.UsedSandbox {
		t.Error("expected UsedSandbox=true")
	}

	// Verify sandbox dir was created with agent prefix
	base := filepath.Base(result.WorktreeDir)
	if !strings.HasPrefix(base, "agent-1-") {
		t.Errorf("sandbox dir %q doesn't have expected prefix agent-1-", base)
	}

	// Verify .yar dir was created in sandbox
	yarDir := filepath.Join(result.WorktreeDir, config.YarDir)
	if _, err := os.Stat(yarDir); err != nil {
		t.Errorf("expected .yar dir in sandbox: %v", err)
	}

	// Verify PRD was copied to sandbox
	prdCopy, err := os.ReadFile(filepath.Join(result.WorktreeDir, "PRD.md"))
	if err != nil {
		t.Errorf("expected PRD.md in sandbox: %v", err)
	} else if string(prdCopy) != prdContent {
		t.Errorf("PRD content = %q, want %q", string(prdCopy), prdContent)
	}

	// Verify monitor calls
	if len(metaCalls) != 1 || !strings.Contains(metaCalls[0], "running") {
		t.Errorf("expected writeAgentMeta called with running, got %v", metaCalls)
	}
	if len(statusCalls) != 1 || statusCalls[0] != "1:done" {
		t.Errorf("expected updateAgentStatus 1:done, got %v", statusCalls)
	}
}

func TestRunAgentInSandboxEngineError(t *testing.T) {
	dir := t.TempDir()
	sandboxBase := filepath.Join(dir, "sandboxes")
	if err := os.MkdirAll(sandboxBase, 0o755); err != nil {
		t.Fatal(err)
	}

	mockEng := &parallelMockEngine{
		name:    "test-engine",
		execErr: fmt.Errorf("engine crashed"),
	}

	var statusCalls []string
	origUpdateStatus := updateAgentStatusFn
	updateAgentStatusFn = func(agentID, status string) {
		statusCalls = append(statusCalls, fmt.Sprintf("%s:%s", agentID, status))
	}
	defer func() { updateAgentStatusFn = origUpdateStatus }()

	// Suppress retry sleep
	origSleep := sleepFunc
	sleepFunc = func(time.Duration) {}
	defer func() { sleepFunc = origSleep }()

	result := runAgentInSandbox(agentSandboxOptions{
		Engine:         mockEng,
		Task:           tasks.Task{ID: "1", Title: "fail-task"},
		AgentNum:       2,
		SandboxBase:    sandboxBase,
		OriginalDir:    dir,
		TaskSourceType:      "markdown",
		TaskFile:        "PRD.md",
		MaxRetries:     1,
		RetryDelay:     0,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if result.Error == "" {
		t.Fatal("expected an error")
	}
	if !strings.Contains(result.Error, "engine crashed") {
		t.Errorf("error = %q, want to contain 'engine crashed'", result.Error)
	}
	if result.Result != nil {
		t.Error("expected nil result on error")
	}
	if !result.UsedSandbox {
		t.Error("expected UsedSandbox=true even on error")
	}
	// Sandbox dir should still have been created before the engine error
	if result.WorktreeDir == "" {
		t.Error("expected non-empty WorktreeDir even on engine error")
	}

	// Verify agent status was set to failed
	if len(statusCalls) != 1 || statusCalls[0] != "2:failed" {
		t.Errorf("expected updateAgentStatus 2:failed, got %v", statusCalls)
	}
}

func TestRunAgentInSandboxCreationFails(t *testing.T) {
	// Use a non-existent original dir so sandbox creation fails
	sandboxBase := filepath.Join(t.TempDir(), "sandboxes")
	if err := os.MkdirAll(sandboxBase, 0o755); err != nil {
		t.Fatal(err)
	}

	mockEng := &parallelMockEngine{name: "test-engine"}

	var statusCalls []string
	origUpdateStatus := updateAgentStatusFn
	updateAgentStatusFn = func(agentID, status string) {
		statusCalls = append(statusCalls, fmt.Sprintf("%s:%s", agentID, status))
	}
	defer func() { updateAgentStatusFn = origUpdateStatus }()

	result := runAgentInSandbox(agentSandboxOptions{
		Engine:         mockEng,
		Task:           tasks.Task{ID: "1", Title: "fail-create"},
		AgentNum:       3,
		SandboxBase:    sandboxBase,
		OriginalDir:    "/nonexistent/dir/does/not/exist",
		TaskSourceType:      "markdown",
		TaskFile:        "PRD.md",
		MaxRetries:     1,
		RetryDelay:     0,
		BrowserEnabled: config.BrowserModeFalse,
	})

	if result.Error == "" {
		t.Fatal("expected an error when sandbox creation fails")
	}
	if !result.UsedSandbox {
		t.Error("expected UsedSandbox=true even on creation failure")
	}
	if result.Result != nil {
		t.Error("expected nil result on creation failure")
	}

	// Verify agent status was set to failed
	if len(statusCalls) != 1 || statusCalls[0] != "3:failed" {
		t.Errorf("expected updateAgentStatus 3:failed, got %v", statusCalls)
	}
}

func TestRunAgentInSandboxEngineOptions(t *testing.T) {
	dir := t.TempDir()
	sandboxBase := filepath.Join(dir, "sandboxes")
	if err := os.MkdirAll(sandboxBase, 0o755); err != nil {
		t.Fatal(err)
	}

	var capturedOpts *engine.EngineOptions
	capEng := &parallelCaptureEngine{
		result: &engine.AIResult{Success: true, Response: "ok"},
		onExecute: func(opts *engine.EngineOptions) {
			capturedOpts = opts
		},
	}

	origWriteMeta := writeAgentMetaFn
	origUpdateStatus := updateAgentStatusFn
	writeAgentMetaFn = func(string, string, string, int, string) {}
	updateAgentStatusFn = func(string, string) {}
	defer func() {
		writeAgentMetaFn = origWriteMeta
		updateAgentStatusFn = origUpdateStatus
	}()

	result := runAgentInSandbox(agentSandboxOptions{
		Engine:         capEng,
		Task:           tasks.Task{ID: "1", Title: "opts-task"},
		AgentNum:       5,
		SandboxBase:    sandboxBase,
		OriginalDir:    dir,
		TaskSourceType:      "markdown",
		TaskFile:        "PRD.md",
		MaxRetries:     1,
		RetryDelay:     0,
		BrowserEnabled: config.BrowserModeFalse,
		ModelOverride:  "gpt-4",
		EngineArgs:     []string{"--verbose"},
	})

	if result.Error != "" {
		t.Fatalf("unexpected error: %s", result.Error)
	}
	if capturedOpts == nil {
		t.Fatal("engine options not captured")
	}
	if capturedOpts.ModelOverride != "gpt-4" {
		t.Errorf("ModelOverride = %q, want %q", capturedOpts.ModelOverride, "gpt-4")
	}
	if len(capturedOpts.EngineArgs) != 1 || capturedOpts.EngineArgs[0] != "--verbose" {
		t.Errorf("EngineArgs = %v, want [--verbose]", capturedOpts.EngineArgs)
	}
	if capturedOpts.MonitorAgentID != "5" {
		t.Errorf("MonitorAgentID = %q, want %q", capturedOpts.MonitorAgentID, "5")
	}
}

func TestRandomSuffix(t *testing.T) {
	s := randomSuffix(6)
	if len(s) != 6 {
		t.Errorf("randomSuffix(6) length = %d, want 6", len(s))
	}

	// Verify uniqueness (probabilistic, but very unlikely to collide)
	s2 := randomSuffix(6)
	if s == s2 {
		t.Error("two randomSuffix calls returned the same value")
	}
}
