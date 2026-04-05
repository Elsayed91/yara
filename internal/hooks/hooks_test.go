package hooks

import (
	"context"
	"testing"
	"time"
)

func TestRunEmptyCommands(t *testing.T) {
	result := Run(context.Background(), HookPreTask, nil, t.TempDir(), HookEnv{}, 30)
	if !result.Passed {
		t.Fatal("expected empty commands to pass")
	}
	if len(result.Results) != 0 {
		t.Fatalf("expected 0 results, got %d", len(result.Results))
	}
}

func TestRunSuccessfulCommand(t *testing.T) {
	result := Run(context.Background(), HookPostTask, []string{"echo hello"}, t.TempDir(), HookEnv{}, 30)
	if !result.Passed {
		t.Fatal("expected command to pass")
	}
	if len(result.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result.Results))
	}
	if result.Results[0].ExitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", result.Results[0].ExitCode)
	}
	if result.Results[0].Output != "hello\n" {
		t.Fatalf("expected output 'hello\\n', got %q", result.Results[0].Output)
	}
}

func TestRunMultipleCommandsSuccess(t *testing.T) {
	cmds := []string{"echo one", "echo two", "echo three"}
	result := Run(context.Background(), HookPostTask, cmds, t.TempDir(), HookEnv{}, 30)
	if !result.Passed {
		t.Fatal("expected all commands to pass")
	}
	if len(result.Results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(result.Results))
	}
}

func TestRunCommandFailure(t *testing.T) {
	result := Run(context.Background(), HookPostTask, []string{"exit 1"}, t.TempDir(), HookEnv{}, 30)
	if result.Passed {
		t.Fatal("expected command to fail")
	}
	if result.Results[0].ExitCode != 1 {
		t.Fatalf("expected exit code 1, got %d", result.Results[0].ExitCode)
	}
}

func TestRunStopsOnFirstFailure(t *testing.T) {
	cmds := []string{"echo first", "exit 42", "echo should-not-run"}
	result := Run(context.Background(), HookPostTask, cmds, t.TempDir(), HookEnv{}, 30)
	if result.Passed {
		t.Fatal("expected failure")
	}
	// Should have run only 2 commands (first success + first failure)
	if len(result.Results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(result.Results))
	}
	if result.Results[0].ExitCode != 0 {
		t.Fatalf("expected first command to succeed, got exit code %d", result.Results[0].ExitCode)
	}
	if result.Results[1].ExitCode != 42 {
		t.Fatalf("expected exit code 42, got %d", result.Results[1].ExitCode)
	}
}

func TestRunTimeout(t *testing.T) {
	start := time.Now()
	result := Run(context.Background(), HookPostTask, []string{"sleep 30"}, t.TempDir(), HookEnv{}, 1)
	elapsed := time.Since(start)

	if result.Passed {
		t.Fatal("expected timeout failure")
	}
	if elapsed > 5*time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
	if result.Results[0].ExitCode == 0 {
		t.Fatal("expected non-zero exit code from timeout")
	}
}

func TestRunDefaultTimeout(t *testing.T) {
	// Passing 0 should use default (300s), not panic or timeout immediately
	result := Run(context.Background(), HookPostTask, []string{"echo ok"}, t.TempDir(), HookEnv{}, 0)
	if !result.Passed {
		t.Fatal("expected command to pass with default timeout")
	}
}

func TestRunEnvironmentVariables(t *testing.T) {
	env := HookEnv{
		TaskID:    "task-123",
		TaskTitle: "My Task",
		WorkDir:   "/tmp/work",
		Engine:    "claude",
		Model:     "opus",
		LoopID:    "loop-456",
		Attempt:   2,
	}

	result := Run(context.Background(), HookPreTask, []string{
		"echo $YARA_TASK_ID $YARA_TASK_TITLE $YARA_ENGINE $YARA_MODEL $YARA_ATTEMPT",
	}, t.TempDir(), env, 30)

	if !result.Passed {
		t.Fatal("expected command to pass")
	}
	expected := "task-123 My Task claude opus 2\n"
	if result.Results[0].Output != expected {
		t.Fatalf("expected output %q, got %q", expected, result.Results[0].Output)
	}
}

func TestRunFilesChangedEnv(t *testing.T) {
	env := HookEnv{
		FilesChanged: []string{"a.go", "b.go", "c.go"},
	}
	result := Run(context.Background(), HookPostTask, []string{
		"echo $YARA_FILES_CHANGED",
	}, t.TempDir(), env, 30)
	if !result.Passed {
		t.Fatal("expected command to pass")
	}
	expected := "a.go,b.go,c.go\n"
	if result.Results[0].Output != expected {
		t.Fatalf("expected output %q, got %q", expected, result.Results[0].Output)
	}
}

func TestRunDiffFileEnv(t *testing.T) {
	env := HookEnv{
		DiffFile: "/tmp/diff.patch",
	}
	result := Run(context.Background(), HookPostTask, []string{
		"echo $YARA_DIFF_FILE",
	}, t.TempDir(), env, 30)
	if !result.Passed {
		t.Fatal("expected command to pass")
	}
	expected := "/tmp/diff.patch\n"
	if result.Results[0].Output != expected {
		t.Fatalf("expected output %q, got %q", expected, result.Results[0].Output)
	}
}

func TestRunResultFailedCommand(t *testing.T) {
	result := Run(context.Background(), HookPostTask, []string{"echo ok", "exit 1"}, t.TempDir(), HookEnv{}, 30)
	failed := result.FailedCommand()
	if failed == nil {
		t.Fatal("expected failed command")
	}
	if failed.Command != "exit 1" {
		t.Fatalf("expected failed command 'exit 1', got %q", failed.Command)
	}
}

func TestRunResultFailedCommandNilWhenPassed(t *testing.T) {
	result := Run(context.Background(), HookPostTask, []string{"echo ok"}, t.TempDir(), HookEnv{}, 30)
	if result.FailedCommand() != nil {
		t.Fatal("expected nil for passed result")
	}
}

func TestValidOnFailure(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"", true},
		{"retry", true},
		{"skip", true},
		{"abort", true},
		{"ai-fix", true},
		{"invalid", false},
		{"AI-FIX", false},
	}
	for _, tt := range tests {
		got := ValidOnFailure(tt.input)
		if got != tt.want {
			t.Errorf("ValidOnFailure(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	result := Run(ctx, HookPostTask, []string{"sleep 30"}, t.TempDir(), HookEnv{}, 300)
	if result.Passed {
		t.Fatal("expected failure due to cancelled context")
	}
}
