package execution

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Elsayed91/yara/internal/engine"
)

// --- BuildConflictResolutionPrompt tests ---

func TestBuildConflictResolutionPrompt_SingleFile(t *testing.T) {
	prompt := BuildConflictResolutionPrompt([]string{"main.go"}, "feature-branch")

	if !strings.Contains(prompt, `merging branch "feature-branch"`) {
		t.Error("expected prompt to contain branch name")
	}
	if !strings.Contains(prompt, "  - main.go") {
		t.Error("expected prompt to contain file with indent")
	}
}

func TestBuildConflictResolutionPrompt_MultipleFiles(t *testing.T) {
	files := []string{"main.go", "util.go", "config.yaml"}
	prompt := BuildConflictResolutionPrompt(files, "fix/merge-issue")

	for _, f := range files {
		if !strings.Contains(prompt, "  - "+f) {
			t.Errorf("expected prompt to contain %q", f)
		}
	}
	if !strings.Contains(prompt, `merging branch "fix/merge-issue"`) {
		t.Error("expected prompt to contain branch name")
	}
}

func TestBuildConflictResolutionPrompt_ConflictMarkers(t *testing.T) {
	prompt := BuildConflictResolutionPrompt([]string{"a.go"}, "b")

	for _, marker := range []string{"<<<<<<", "=======", ">>>>>>>"} {
		if !strings.Contains(prompt, marker) {
			t.Errorf("expected prompt to contain conflict marker %q", marker)
		}
	}
}

func TestBuildConflictResolutionPrompt_GitInstructions(t *testing.T) {
	prompt := BuildConflictResolutionPrompt([]string{"a.go"}, "b")

	if !strings.Contains(prompt, "git add") {
		t.Error("expected prompt to contain 'git add' instruction")
	}
	if !strings.Contains(prompt, "git commit --no-edit") {
		t.Error("expected prompt to contain 'git commit --no-edit' instruction")
	}
}

// --- mockEngine for ResolveConflictsWithAI tests ---

type mockEngine struct {
	executeFn func(prompt, workDir string, opts *engine.EngineOptions) (*engine.AIResult, error)
}

func (m *mockEngine) Name() string               { return "mock" }
func (m *mockEngine) CLICommand() string         { return "mock" }
func (m *mockEngine) IsAvailable() (bool, error) { return true, nil }
func (m *mockEngine) Execute(prompt string, workDir string, opts *engine.EngineOptions) (*engine.AIResult, error) {
	return m.executeFn(prompt, workDir, opts)
}
func (m *mockEngine) ExecuteStreaming(prompt string, workDir string, onProgress engine.ProgressCallback, opts *engine.EngineOptions) (*engine.AIResult, error) {
	return m.executeFn(prompt, workDir, opts)
}

// --- ResolveConflictsWithAI tests ---

func TestResolveConflictsWithAI_EmptyFiles(t *testing.T) {
	eng := &mockEngine{}
	ok, err := ResolveConflictsWithAI(eng, nil, "branch", "/tmp", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected true for empty conflicted files")
	}
}

func TestResolveConflictsWithAI_EngineError(t *testing.T) {
	eng := &mockEngine{
		executeFn: func(_, _ string, _ *engine.EngineOptions) (*engine.AIResult, error) {
			return nil, fmt.Errorf("engine crashed")
		},
	}

	ok, err := ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected false when engine returns error")
	}
}

func TestResolveConflictsWithAI_EngineFailure(t *testing.T) {
	eng := &mockEngine{
		executeFn: func(_, _ string, _ *engine.EngineOptions) (*engine.AIResult, error) {
			return &engine.AIResult{Success: false, Error: "model refused"}, nil
		},
	}

	ok, err := ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected false when engine result is not successful")
	}
}

func TestResolveConflictsWithAI_EngineFailure_UnknownError(t *testing.T) {
	eng := &mockEngine{
		executeFn: func(_, _ string, _ *engine.EngineOptions) (*engine.AIResult, error) {
			return &engine.AIResult{Success: false}, nil
		},
	}

	ok, err := ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected false when engine result is not successful")
	}
}

func TestResolveConflictsWithAI_Success_NoRemainingConflicts_MergeCompleted(t *testing.T) {
	origGetConflicted := getConflictedFilesFunc
	origCompleteMerge := completeMergeFunc
	t.Cleanup(func() {
		getConflictedFilesFunc = origGetConflicted
		completeMergeFunc = origCompleteMerge
	})

	getConflictedFilesFunc = func(workDir string) ([]string, error) {
		return nil, nil
	}
	completeMergeFunc = func(workDir string, files []string) bool {
		return true
	}

	eng := &mockEngine{
		executeFn: func(_, _ string, _ *engine.EngineOptions) (*engine.AIResult, error) {
			return &engine.AIResult{Success: true}, nil
		},
	}

	ok, err := ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected true when conflicts resolved and merge completed")
	}
}

func TestResolveConflictsWithAI_Success_NoRemainingConflicts_AIAlreadyCommitted(t *testing.T) {
	origGetConflicted := getConflictedFilesFunc
	origCompleteMerge := completeMergeFunc
	t.Cleanup(func() {
		getConflictedFilesFunc = origGetConflicted
		completeMergeFunc = origCompleteMerge
	})

	getConflictedFilesFunc = func(workDir string) ([]string, error) {
		return nil, nil
	}
	completeMergeFunc = func(workDir string, files []string) bool {
		return false // AI already committed
	}

	eng := &mockEngine{
		executeFn: func(_, _ string, _ *engine.EngineOptions) (*engine.AIResult, error) {
			return &engine.AIResult{Success: true}, nil
		},
	}

	ok, err := ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected true when no conflicts remain (AI already committed)")
	}
}

func TestResolveConflictsWithAI_Success_RemainingConflicts(t *testing.T) {
	origGetConflicted := getConflictedFilesFunc
	t.Cleanup(func() {
		getConflictedFilesFunc = origGetConflicted
	})

	getConflictedFilesFunc = func(workDir string) ([]string, error) {
		return []string{"still-broken.go"}, nil
	}

	eng := &mockEngine{
		executeFn: func(_, _ string, _ *engine.EngineOptions) (*engine.AIResult, error) {
			return &engine.AIResult{Success: true}, nil
		},
	}

	ok, err := ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected false when conflicts remain")
	}
}

func TestResolveConflictsWithAI_Success_GetConflictedFilesError(t *testing.T) {
	origGetConflicted := getConflictedFilesFunc
	t.Cleanup(func() {
		getConflictedFilesFunc = origGetConflicted
	})

	getConflictedFilesFunc = func(workDir string) ([]string, error) {
		return nil, fmt.Errorf("git status failed")
	}

	eng := &mockEngine{
		executeFn: func(_, _ string, _ *engine.EngineOptions) (*engine.AIResult, error) {
			return &engine.AIResult{Success: true}, nil
		},
	}

	ok, err := ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected false when GetConflictedFiles errors")
	}
}

func TestResolveConflictsWithAI_PassesOptions(t *testing.T) {
	origGetConflicted := getConflictedFilesFunc
	origCompleteMerge := completeMergeFunc
	t.Cleanup(func() {
		getConflictedFilesFunc = origGetConflicted
		completeMergeFunc = origCompleteMerge
	})

	getConflictedFilesFunc = func(workDir string) ([]string, error) {
		return nil, nil
	}
	completeMergeFunc = func(workDir string, files []string) bool {
		return true
	}

	var capturedOpts *engine.EngineOptions
	eng := &mockEngine{
		executeFn: func(_, _ string, opts *engine.EngineOptions) (*engine.AIResult, error) {
			capturedOpts = opts
			return &engine.AIResult{Success: true}, nil
		},
	}

	_, _ = ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "gpt-4", []string{"--verbose"})

	if capturedOpts == nil {
		t.Fatal("expected engine options to be passed")
	}
	if capturedOpts.ModelOverride != "gpt-4" {
		t.Errorf("ModelOverride = %q, want %q", capturedOpts.ModelOverride, "gpt-4")
	}
	if len(capturedOpts.EngineArgs) != 1 || capturedOpts.EngineArgs[0] != "--verbose" {
		t.Errorf("EngineArgs = %v, want [--verbose]", capturedOpts.EngineArgs)
	}
}

func TestResolveConflictsWithAI_EmptyOptions(t *testing.T) {
	origGetConflicted := getConflictedFilesFunc
	origCompleteMerge := completeMergeFunc
	t.Cleanup(func() {
		getConflictedFilesFunc = origGetConflicted
		completeMergeFunc = origCompleteMerge
	})

	getConflictedFilesFunc = func(workDir string) ([]string, error) {
		return nil, nil
	}
	completeMergeFunc = func(workDir string, files []string) bool {
		return true
	}

	var capturedOpts *engine.EngineOptions
	eng := &mockEngine{
		executeFn: func(_, _ string, opts *engine.EngineOptions) (*engine.AIResult, error) {
			capturedOpts = opts
			return &engine.AIResult{Success: true}, nil
		},
	}

	_, _ = ResolveConflictsWithAI(eng, []string{"a.go"}, "branch", "/tmp", "", nil)

	if capturedOpts.ModelOverride != "" {
		t.Errorf("ModelOverride = %q, want empty", capturedOpts.ModelOverride)
	}
	if len(capturedOpts.EngineArgs) != 0 {
		t.Errorf("EngineArgs = %v, want empty", capturedOpts.EngineArgs)
	}
}
