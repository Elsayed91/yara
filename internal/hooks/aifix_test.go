package hooks

import (
	"strings"
	"testing"
	"time"
)

func TestBuildAIFixPromptBasic(t *testing.T) {
	hookResult := RunResult{
		HookType: HookPostTask,
		Passed:   false,
		Results: []HookResult{
			{
				Command:  "go test ./...",
				ExitCode: 1,
				Output:   "FAIL: TestFoo expected 1 got 2",
				Duration: 5 * time.Second,
			},
		},
	}

	prompt := BuildAIFixPrompt("My Task", hookResult, []string{"main.go", "main_test.go"}, 1, 3)

	if !strings.Contains(prompt, "validation failures") {
		t.Error("expected prompt to mention validation failures")
	}
	if !strings.Contains(prompt, "fix attempt 1 of 3") {
		t.Error("expected prompt to mention attempt 1 of 3")
	}
	if !strings.Contains(prompt, "go test ./...") {
		t.Error("expected prompt to include failed command")
	}
	if !strings.Contains(prompt, "FAIL: TestFoo expected 1 got 2") {
		t.Error("expected prompt to include command output")
	}
	if !strings.Contains(prompt, "main.go") {
		t.Error("expected prompt to include changed files")
	}
	if !strings.Contains(prompt, "main_test.go") {
		t.Error("expected prompt to include changed files")
	}
	if !strings.Contains(prompt, "Fix the issues") {
		t.Error("expected prompt to include fix instructions")
	}
}

func TestBuildAIFixPromptTruncation(t *testing.T) {
	// Create output larger than MaxOutputForPrompt
	longOutput := strings.Repeat("x", MaxOutputForPrompt+1000)
	hookResult := RunResult{
		HookType: HookPostTask,
		Passed:   false,
		Results: []HookResult{
			{
				Command:  "lint",
				ExitCode: 1,
				Output:   longOutput,
			},
		},
	}

	prompt := BuildAIFixPrompt("Task", hookResult, nil, 1, 3)

	if !strings.Contains(prompt, "...(truncated)") {
		t.Error("expected truncation marker in prompt")
	}
	// The output in the prompt should be limited
	if len(prompt) > MaxOutputForPrompt+2000 {
		t.Errorf("prompt too large: %d chars", len(prompt))
	}
}

func TestBuildAIFixPromptMultipleFailures(t *testing.T) {
	hookResult := RunResult{
		HookType: HookPostTask,
		Passed:   false,
		Results: []HookResult{
			{
				Command:  "echo ok",
				ExitCode: 0,
				Output:   "ok",
			},
			{
				Command:  "go vet ./...",
				ExitCode: 1,
				Output:   "vet error in foo.go",
			},
		},
	}

	prompt := BuildAIFixPrompt("Task", hookResult, nil, 2, 3)

	// Should include the failed command but not the successful one
	if !strings.Contains(prompt, "go vet") {
		t.Error("expected prompt to include failed command")
	}
	if strings.Contains(prompt, "Hook command: echo ok") {
		t.Error("did not expect successful command in prompt")
	}
	if !strings.Contains(prompt, "fix attempt 2 of 3") {
		t.Error("expected attempt 2 of 3")
	}
}

func TestBuildAIFixPromptNoFilesChanged(t *testing.T) {
	hookResult := RunResult{
		HookType: HookPostTask,
		Passed:   false,
		Results: []HookResult{
			{Command: "test", ExitCode: 1, Output: "fail"},
		},
	}

	prompt := BuildAIFixPrompt("Task", hookResult, nil, 1, 1)

	if strings.Contains(prompt, "Files you changed") {
		t.Error("should not include files section when no files changed")
	}
}
