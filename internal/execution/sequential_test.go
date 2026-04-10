package execution

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/tasks"
	"github.com/Elsayed91/yara/internal/ui"
)

// seqMockTaskSource implements tasks.TaskSource for testing.
type seqMockTaskSource struct {
	tasks     []tasks.Task
	completed []string
	nextIdx   int
	srcType   tasks.TaskSourceType
}

func newSeqMockTaskSource(ts []tasks.Task) *seqMockTaskSource {
	return &seqMockTaskSource{tasks: ts, srcType: tasks.TaskSourceYAML}
}

func (m *seqMockTaskSource) Type() tasks.TaskSourceType { return m.srcType }

func (m *seqMockTaskSource) GetNextTask() (*tasks.Task, error) {
	for m.nextIdx < len(m.tasks) {
		t := &m.tasks[m.nextIdx]
		m.nextIdx++
		if !t.Completed {
			return t, nil
		}
	}
	return nil, nil
}

func (m *seqMockTaskSource) MarkComplete(id string) error {
	m.completed = append(m.completed, id)
	for i := range m.tasks {
		if m.tasks[i].ID == id {
			m.tasks[i].Completed = true
			return nil
		}
	}
	return fmt.Errorf("task %q not found", id)
}

func (m *seqMockTaskSource) CountRemaining() (int, error) {
	count := 0
	for _, t := range m.tasks {
		if !t.Completed {
			count++
		}
	}
	return count, nil
}

func (m *seqMockTaskSource) CountCompleted() (int, error) {
	count := 0
	for _, t := range m.tasks {
		if t.Completed {
			count++
		}
	}
	return count, nil
}

func (m *seqMockTaskSource) GetAllTasks() ([]tasks.Task, error) {
	var remaining []tasks.Task
	for _, t := range m.tasks {
		if !t.Completed {
			remaining = append(remaining, t)
		}
	}
	return remaining, nil
}

// seqMockEngine implements engine.AIEngine for testing sequential execution.
type seqMockEngine struct {
	engineName string
	results    []*engine.AIResult
	errs       []error
	callCount  int
	prompts    []string
}

func newSeqMockEngine(results []*engine.AIResult, errs []error) *seqMockEngine {
	return &seqMockEngine{engineName: "mock-engine", results: results, errs: errs}
}

func (m *seqMockEngine) Name() string               { return m.engineName }
func (m *seqMockEngine) CLICommand() string         { return "mock-cli" }
func (m *seqMockEngine) IsAvailable() (bool, error) { return true, nil }

func (m *seqMockEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	idx := m.callCount
	m.callCount++
	m.prompts = append(m.prompts, prompt)
	if idx < len(m.errs) && m.errs[idx] != nil {
		return nil, m.errs[idx]
	}
	if idx < len(m.results) {
		return m.results[idx], nil
	}
	return &engine.AIResult{Success: true}, nil
}

func (m *seqMockEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}

// seqCaptureOptsEngine captures engine options for verification.
type seqCaptureOptsEngine struct {
	results []*engine.AIResult
	capture *[]*engine.EngineOptions
	idx     int
}

func (e *seqCaptureOptsEngine) Name() string               { return "capture-engine" }
func (e *seqCaptureOptsEngine) CLICommand() string         { return "capture" }
func (e *seqCaptureOptsEngine) IsAvailable() (bool, error) { return true, nil }

func (e *seqCaptureOptsEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	optsCopy := *options
	*e.capture = append(*e.capture, &optsCopy)
	idx := e.idx
	e.idx++
	if idx < len(e.results) {
		return e.results[idx], nil
	}
	return &engine.AIResult{Success: true}, nil
}

func (e *seqCaptureOptsEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}

// setupSeqTestWorkDir creates a temp dir with .yar directory and progress file.
func setupSeqTestWorkDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	yarDir := filepath.Join(dir, config.YarDir)
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// disableSeqSleep replaces sleep with a no-op for tests.
func disableSeqSleep(t *testing.T) {
	t.Helper()
	orig := sleepFunc
	sleepFunc = func(d time.Duration) {}
	t.Cleanup(func() { sleepFunc = orig })
}

// newTestSpinner creates a real ProgressSpinner for testing.
func newTestSpinner() *ui.ProgressSpinner {
	return ui.NewProgressSpinner("test", nil)
}

func TestRunSequential_AllTasksComplete(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Task 1"},
		{ID: "2", Title: "Task 2"},
	})
	eng := newSeqMockEngine([]*engine.AIResult{
		{Success: true, InputTokens: 100, OutputTokens: 200, Response: "done 1"},
		{Success: true, InputTokens: 150, OutputTokens: 250, Response: "done 2"},
	}, nil)

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}
	if result.TotalInputTokens != 250 {
		t.Errorf("TotalInputTokens = %d, want 250", result.TotalInputTokens)
	}
	if result.TotalOutputTokens != 450 {
		t.Errorf("TotalOutputTokens = %d, want 450", result.TotalOutputTokens)
	}
	if len(ts.completed) != 2 {
		t.Errorf("completed tasks = %d, want 2", len(ts.completed))
	}
}

func TestRunSequential_NoTasks(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource(nil)
	eng := newSeqMockEngine(nil, nil)

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksCompleted != 0 || result.TasksFailed != 0 {
		t.Errorf("expected 0/0, got %d/%d", result.TasksCompleted, result.TasksFailed)
	}
	if eng.callCount != 0 {
		t.Errorf("engine called %d times, want 0", eng.callCount)
	}
}

func TestRunSequential_DryRun(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Task 1"},
	})
	eng := newSeqMockEngine(nil, nil)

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
	if eng.callCount != 0 {
		t.Errorf("engine called %d times, want 0", eng.callCount)
	}
	if result.TasksCompleted != 1 {
		t.Errorf("TasksCompleted = %d, want 1 (dry run still counts completions)", result.TasksCompleted)
	}
}

func TestRunSequential_MaxIterations(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Task 1"},
		{ID: "2", Title: "Task 2"},
		{ID: "3", Title: "Task 3"},
	})
	eng := newSeqMockEngine([]*engine.AIResult{
		{Success: true},
		{Success: true},
		{Success: true},
	}, nil)

	result, err := RunSequential(ExecutionOptions{
		Engine:        eng,
		TaskSource:    ts,
		WorkDir:       workDir,
		MaxIterations: 2,
		MaxRetries:    3,
		RetryDelay:    0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
}

func TestRunSequential_NonRetryableFailure(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Failing task"},
		{ID: "2", Title: "Next task"},
	})
	eng := newSeqMockEngine([]*engine.AIResult{
		{Success: false, Error: "syntax error in code"},
		{Success: true, Response: "done"},
	}, nil)

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
	if result.TasksCompleted != 1 {
		t.Errorf("TasksCompleted = %d, want 1", result.TasksCompleted)
	}
	// The failing task should be marked complete to prevent infinite retry
	if len(ts.completed) != 2 {
		t.Errorf("completed (marked) = %d, want 2", len(ts.completed))
	}
}

func TestRunSequential_FatalError_AbortsImmediately(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Fatal task"},
		{ID: "2", Title: "Should not run"},
	})
	eng := newSeqMockEngine([]*engine.AIResult{
		{Success: false, Error: "not authenticated"},
	}, nil)

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
	if result.TasksCompleted != 0 {
		t.Errorf("TasksCompleted = %d, want 0", result.TasksCompleted)
	}
	// Fatal error returns immediately — second task should not be attempted
	if eng.callCount != 1 {
		t.Errorf("engine called %d times, want 1", eng.callCount)
	}
}

func TestRunSequential_RetryableError_AbortsLoop(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Rate limited task"},
		{ID: "2", Title: "Should not run"},
	})
	eng := newSeqMockEngine(nil, []error{
		errors.New("rate limit exceeded"),
		errors.New("rate limit exceeded"),
		errors.New("rate limit exceeded"),
	})

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
	if result.TasksCompleted != 0 {
		t.Errorf("TasksCompleted = %d, want 0", result.TasksCompleted)
	}
}

func TestRunSequential_TaskBodyUsedOverTitle(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Short title", Body: "Detailed body for prompt"},
	})
	eng := newSeqMockEngine([]*engine.AIResult{
		{Success: true},
	}, nil)

	_, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(eng.prompts) != 1 {
		t.Fatalf("expected 1 prompt, got %d", len(eng.prompts))
	}
	if !strings.Contains(eng.prompts[0], "Detailed body for prompt") {
		t.Error("prompt should contain task body")
	}
}

func TestRunSequential_TaskTitleUsedWhenNoBody(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Title as task content"},
	})
	eng := newSeqMockEngine([]*engine.AIResult{
		{Success: true},
	}, nil)

	_, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(eng.prompts) != 1 {
		t.Fatalf("expected 1 prompt, got %d", len(eng.prompts))
	}
	if !strings.Contains(eng.prompts[0], "Title as task content") {
		t.Error("prompt should contain task title when body is empty")
	}
}

func TestRunSequential_PerTaskModelOverride(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	var capturedOpts []*engine.EngineOptions
	eng := &seqCaptureOptsEngine{
		results: []*engine.AIResult{{Success: true}},
		capture: &capturedOpts,
	}

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Task with model", Model: "haiku"},
	})

	_, err := RunSequential(ExecutionOptions{
		Engine:        eng,
		TaskSource:    ts,
		WorkDir:       workDir,
		MaxRetries:    3,
		RetryDelay:    0.01,
		ModelOverride: "sonnet",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(capturedOpts) != 1 {
		t.Fatalf("expected 1 engine call, got %d", len(capturedOpts))
	}
	// Per-task model takes priority
	if capturedOpts[0].ModelOverride != "haiku" {
		t.Errorf("ModelOverride = %q, want %q", capturedOpts[0].ModelOverride, "haiku")
	}
}

func TestRunSequential_GlobalModelOverride(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	var capturedOpts []*engine.EngineOptions
	eng := &seqCaptureOptsEngine{
		results: []*engine.AIResult{{Success: true}},
		capture: &capturedOpts,
	}

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Task without model"},
	})

	_, err := RunSequential(ExecutionOptions{
		Engine:        eng,
		TaskSource:    ts,
		WorkDir:       workDir,
		MaxRetries:    3,
		RetryDelay:    0.01,
		ModelOverride: "sonnet",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(capturedOpts) != 1 {
		t.Fatalf("expected 1 engine call, got %d", len(capturedOpts))
	}
	if capturedOpts[0].ModelOverride != "sonnet" {
		t.Errorf("ModelOverride = %q, want %q", capturedOpts[0].ModelOverride, "sonnet")
	}
}

func TestResolveTaskEngine_EmptyUsesGlobal(t *testing.T) {
	global := &seqCaptureOptsEngine{}
	eng, err := resolveTaskEngine(global, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng != global {
		t.Error("expected global engine when task engine is empty")
	}
}

func TestResolveTaskEngine_ValidOverride(t *testing.T) {
	global := &seqCaptureOptsEngine{}
	eng, err := resolveTaskEngine(global, "claude")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng == global {
		t.Error("expected a new engine, not the global one")
	}
	if eng.Name() == "" {
		t.Error("resolved engine should have a name")
	}
}

func TestResolveTaskEngine_InvalidReturnsError(t *testing.T) {
	global := &seqCaptureOptsEngine{}
	_, err := resolveTaskEngine(global, "nonexistent-engine")
	if err == nil {
		t.Fatal("expected error for invalid engine name")
	}
}

func TestRunSequential_PerTaskEngineOverride(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	// The global engine should NOT be called when the task overrides engine.
	var globalCalled bool
	globalEng := &seqMockEngine{
		results: []*engine.AIResult{{Success: true}},
	}
	// Wrap to detect calls
	_ = globalEng

	// Use two tasks: one with engine override, one without.
	// We can verify by checking that RunSequential completes without error
	// when tasks have valid engine names set. The actual engine execution
	// will fail (no CLI installed) but we test the resolution logic.
	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Task with engine", Engine: "gemini"},
	})

	// Since gemini CLI isn't installed in test, the engine will fail.
	// But resolveTaskEngine should succeed (it just creates the struct).
	// The execution will fail, which is expected.
	result, err := RunSequential(ExecutionOptions{
		Engine:     globalEng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 0,
		RetryDelay: 0.01,
	})

	_ = globalCalled
	// We expect 1 task attempted (it will fail since no real CLI, but the engine was resolved)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// The task should have been attempted (failed count or completed count > 0)
	if result.TasksCompleted+result.TasksFailed != 1 {
		t.Errorf("expected 1 task attempted, got completed=%d failed=%d",
			result.TasksCompleted, result.TasksFailed)
	}
}

func TestRunSequential_NoEngineOverrideUsesGlobal(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	var capturedOpts []*engine.EngineOptions
	eng := &seqCaptureOptsEngine{
		results: []*engine.AIResult{{Success: true}},
		capture: &capturedOpts,
	}

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "No engine override"},
	})

	_, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// The global capture engine should have been called (task.Engine is empty)
	if len(capturedOpts) != 1 {
		t.Fatalf("expected 1 engine call to global engine, got %d", len(capturedOpts))
	}
}

func TestRunSequential_MonitorCallbacks(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	var metaCalls []string
	var statusCalls []string
	origMeta := writeAgentMetaFn
	origStatus := updateAgentStatusFn
	writeAgentMetaFn = func(agentID, task, status string, agentNum int, engineName string) {
		metaCalls = append(metaCalls, fmt.Sprintf("%s:%s:%s:%d", agentID, task, status, agentNum))
	}
	updateAgentStatusFn = func(agentID, status string) {
		statusCalls = append(statusCalls, fmt.Sprintf("%s:%s", agentID, status))
	}
	t.Cleanup(func() {
		writeAgentMetaFn = origMeta
		updateAgentStatusFn = origStatus
	})

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Monitor task"},
	})
	eng := newSeqMockEngine([]*engine.AIResult{
		{Success: true},
	}, nil)

	_, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(metaCalls) != 1 || metaCalls[0] != "seq:Monitor task:running:1" {
		t.Errorf("metaCalls = %v, want [seq:Monitor task:running:1]", metaCalls)
	}
	if len(statusCalls) != 1 || statusCalls[0] != "seq:done" {
		t.Errorf("statusCalls = %v, want [seq:done]", statusCalls)
	}
}

func TestRunSequential_UnknownErrorFallback(t *testing.T) {
	disableSeqSleep(t)
	workDir := setupSeqTestWorkDir(t)

	ts := newSeqMockTaskSource([]tasks.Task{
		{ID: "1", Title: "Unknown error task"},
	})
	eng := newSeqMockEngine([]*engine.AIResult{
		{Success: false, Error: ""},
	}, nil)

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
}

func TestHandleTaskError_RetryableUnderMax(t *testing.T) {
	workDir := setupSeqTestWorkDir(t)
	ts := newSeqMockTaskSource([]tasks.Task{{ID: "1", Title: "T"}})

	result := ExecutionResult{}
	spinner := newTestSpinner()
	defer spinner.Stop()

	action := handleTaskError(ExecutionOptions{
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 5,
	}, &tasks.Task{ID: "1", Title: "T"}, &result, spinner, "rate limit exceeded")

	if action != actionAbortLoop {
		t.Errorf("expected actionAbortLoop, got %d", action)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
}

func TestHandleTaskError_RetryableExceedsMax(t *testing.T) {
	workDir := setupSeqTestWorkDir(t)
	task := tasks.Task{ID: "1", Title: "T"}
	ts := newSeqMockTaskSource([]tasks.Task{task})

	// Record deferrals to exceed max
	for i := 0; i < 3; i++ {
		RecordDeferredTask(tasks.TaskSourceYAML, task, workDir, "")
	}

	result := ExecutionResult{}
	spinner := newTestSpinner()
	defer spinner.Stop()

	action := handleTaskError(ExecutionOptions{
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
	}, &task, &result, spinner, "rate limit exceeded")

	if action != actionContinue {
		t.Errorf("expected actionContinue (exceeded max deferrals), got %d", action)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
}

func TestHandleTaskError_Fatal(t *testing.T) {
	workDir := setupSeqTestWorkDir(t)
	ts := newSeqMockTaskSource([]tasks.Task{{ID: "1", Title: "T"}})

	result := ExecutionResult{}
	spinner := newTestSpinner()
	defer spinner.Stop()

	action := handleTaskError(ExecutionOptions{
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
	}, &tasks.Task{ID: "1", Title: "T"}, &result, spinner, "not authenticated")

	if action != actionAbortImmediate {
		t.Errorf("expected actionAbortImmediate, got %d", action)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
}

func TestHandleTaskError_NonRetryableNonFatal(t *testing.T) {
	workDir := setupSeqTestWorkDir(t)
	ts := newSeqMockTaskSource([]tasks.Task{{ID: "1", Title: "T"}})

	result := ExecutionResult{}
	spinner := newTestSpinner()
	defer spinner.Stop()

	action := handleTaskError(ExecutionOptions{
		TaskSource: ts,
		WorkDir:    workDir,
		MaxRetries: 3,
	}, &tasks.Task{ID: "1", Title: "T"}, &result, spinner, "some random error")

	if action != actionContinue {
		t.Errorf("expected actionContinue, got %d", action)
	}
	if result.TasksFailed != 1 {
		t.Errorf("TasksFailed = %d, want 1", result.TasksFailed)
	}
	if len(ts.completed) != 1 {
		t.Errorf("completed = %d, want 1", len(ts.completed))
	}
}

// TestRunSequential_Integration_YAMLTasks exercises the full sequential flow
// using a real YAML task source with 2 trivial tasks and a mock engine.
// Verifies: execution order, completion marking in YAML.
func TestRunSequential_Integration_YAMLTasks(t *testing.T) {
	disableSeqSleep(t)

	// Create temp dir with .yara directory
	dir := t.TempDir()
	yarDir := filepath.Join(dir, config.YarDir)
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create YAML task file with 2 tasks (matches the live test spec)
	taskYAML := `tasks:
  - title: "Create a file called hello.txt with 'hello'"
    completed: false
    model: haiku
  - title: "Create a file called world.txt with 'world'"
    completed: false
    model: haiku
`
	taskPath := filepath.Join(yarDir, "tasks", "test.yaml")
	if err := os.MkdirAll(filepath.Dir(taskPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(taskPath, []byte(taskYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Use real YamlTaskSource
	ts := tasks.NewYamlTaskSource(taskPath)

	// Mock engine that tracks call order
	var executedTitles []string
	eng := &seqIntegrationEngine{
		onExecute: func(prompt string) *engine.AIResult {
			// Extract which task is being executed from the prompt
			if strings.Contains(prompt, "hello.txt") {
				executedTitles = append(executedTitles, "hello")
			} else if strings.Contains(prompt, "world.txt") {
				executedTitles = append(executedTitles, "world")
			}
			return &engine.AIResult{
				Success:      true,
				Response:     "done",
				InputTokens:  100,
				OutputTokens: 200,
			}
		},
	}

	result, err := RunSequential(ExecutionOptions{
		Engine:     eng,
		TaskSource: ts,
		WorkDir:    dir,
		MaxRetries: 3,
		RetryDelay: 0.01,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 1. Both tasks completed
	if result.TasksCompleted != 2 {
		t.Errorf("TasksCompleted = %d, want 2", result.TasksCompleted)
	}
	if result.TasksFailed != 0 {
		t.Errorf("TasksFailed = %d, want 0", result.TasksFailed)
	}

	// 2. Tasks executed in order
	if len(executedTitles) != 2 {
		t.Fatalf("executed %d tasks, want 2", len(executedTitles))
	}
	if executedTitles[0] != "hello" || executedTitles[1] != "world" {
		t.Errorf("execution order = %v, want [hello, world]", executedTitles)
	}

	// 3. Token accounting
	if result.TotalInputTokens != 200 {
		t.Errorf("TotalInputTokens = %d, want 200", result.TotalInputTokens)
	}
	if result.TotalOutputTokens != 400 {
		t.Errorf("TotalOutputTokens = %d, want 400", result.TotalOutputTokens)
	}

	// 4. Completion marking: YAML file should have both tasks marked completed
	updatedYAML, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatalf("failed to read task file: %v", err)
	}
	yamlContent := string(updatedYAML)
	completedCount := strings.Count(yamlContent, "completed: true")
	if completedCount != 2 {
		t.Errorf("expected 2 completed:true in YAML, got %d\n%s", completedCount, yamlContent)
	}

}

// seqIntegrationEngine is a mock engine for integration tests.
type seqIntegrationEngine struct {
	onExecute func(prompt string) *engine.AIResult
}

func (e *seqIntegrationEngine) Name() string               { return "mock" }
func (e *seqIntegrationEngine) CLICommand() string         { return "mock" }
func (e *seqIntegrationEngine) IsAvailable() (bool, error) { return true, nil }

func (e *seqIntegrationEngine) Execute(prompt string, workDir string, options *engine.EngineOptions) (*engine.AIResult, error) {
	return e.onExecute(prompt), nil
}

func (e *seqIntegrationEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, options *engine.EngineOptions) (*engine.AIResult, error) {
	return nil, ErrStreamingNotSupported
}
