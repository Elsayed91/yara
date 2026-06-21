package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewClaudeEngine(t *testing.T) {
	e := NewClaudeEngine()
	if e.Name() != "Claude Code" {
		t.Errorf("Name() = %q, want %q", e.Name(), "Claude Code")
	}
	if e.CLICommand() != "claude" {
		t.Errorf("CLICommand() = %q, want %q", e.CLICommand(), "claude")
	}
}

// Verify ClaudeEngine satisfies the AIEngine interface at compile time.
var _ AIEngine = (*ClaudeEngine)(nil)

func TestClaudeEngineBuildArgs(t *testing.T) {
	e := NewClaudeEngine()

	t.Run("basic args", func(t *testing.T) {
		args, stdin := e.buildArgs("do something", nil)

		// Should always start with these fixed flags
		wantPrefix := []string{"--dangerously-skip-permissions", "--verbose", "--output-format", "stream-json"}
		for i, w := range wantPrefix {
			if i >= len(args) || args[i] != w {
				t.Fatalf("args[%d] = %q, want %q\nfull args: %v", i, args[i], w, args)
			}
		}

		if !slices.Contains(args, "-p") {
			t.Error("expected -p flag")
		}

		// On non-Windows, short prompts are passed as CLI arg (not stdin).
		if runtime.GOOS != "windows" {
			if stdin != "" {
				t.Errorf("stdin = %q, want empty (prompt should be CLI arg)", stdin)
			}
			if !slices.Contains(args, "do something") {
				t.Error("expected prompt as CLI argument")
			}
		} else {
			if stdin != "do something" {
				t.Errorf("stdin = %q, want %q", stdin, "do something")
			}
		}
	})

	t.Run("large prompt uses stdin", func(t *testing.T) {
		largePrompt := strings.Repeat("x", stdinPromptThreshold+1)
		args, stdin := e.buildArgs(largePrompt, nil)
		if stdin != largePrompt {
			t.Error("large prompt should use stdin")
		}
		if slices.Contains(args, largePrompt) {
			t.Error("large prompt should not be in CLI args")
		}
	})

	t.Run("model override", func(t *testing.T) {
		args, _ := e.buildArgs("test", &EngineOptions{ModelOverride: "haiku"})
		mIdx := slices.Index(args, "--model")
		if mIdx == -1 {
			t.Fatal("expected --model in args")
		}
		if mIdx+1 >= len(args) || args[mIdx+1] != "haiku" {
			t.Errorf("expected 'haiku' after --model, got %v", args[mIdx:])
		}
	})

	t.Run("empty model override ignored", func(t *testing.T) {
		args, _ := e.buildArgs("test", &EngineOptions{ModelOverride: ""})
		if slices.Contains(args, "--model") {
			t.Error("--model should not be present when ModelOverride is empty")
		}
	})

	t.Run("engine args", func(t *testing.T) {
		args, _ := e.buildArgs("test", &EngineOptions{EngineArgs: []string{"--max-turns", "5"}})
		if !slices.Contains(args, "--max-turns") || !slices.Contains(args, "5") {
			t.Errorf("expected engine args in output, got %v", args)
		}
	})

	t.Run("empty engine args ignored", func(t *testing.T) {
		args1, _ := e.buildArgs("test", &EngineOptions{EngineArgs: []string{}})
		args2, _ := e.buildArgs("test", nil)
		if len(args1) != len(args2) {
			t.Errorf("empty EngineArgs should not change args: %v vs %v", args1, args2)
		}
	})

	t.Run("nil options", func(t *testing.T) {
		args, _ := e.buildArgs("test", nil)
		if !slices.Contains(args, "-p") {
			t.Error("expected -p flag even with nil options")
		}
	})

	t.Run("all options combined", func(t *testing.T) {
		args, _ := e.buildArgs("prompt", &EngineOptions{
			ModelOverride: "opus",
			EngineArgs:    []string{"--extra"},
		})
		if !slices.Contains(args, "--model") {
			t.Error("expected --model")
		}
		if !slices.Contains(args, "--extra") {
			t.Error("expected --extra")
		}
		if !slices.Contains(args, "-p") {
			t.Error("expected -p")
		}

		// Verify order: fixed flags, then --model, then engine args, then -p/prompt
		modelIdx := slices.Index(args, "--model")
		extraIdx := slices.Index(args, "--extra")
		pIdx := slices.Index(args, "-p")
		if modelIdx > extraIdx {
			t.Error("--model should come before engine args")
		}
		if extraIdx > pIdx {
			t.Error("engine args should come before -p")
		}
	})
}

// mockClaude creates a temp script that ignores all flags and outputs the given lines.
// Returns the path to the script. The script is cleaned up when the test finishes.
func mockClaude(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "mock-claude")
	err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0755)
	if err != nil {
		t.Fatalf("failed to write mock script: %v", err)
	}
	return path
}

func TestClaudeEngineExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with stream json", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"result","result":"Done implementing","usage":{"input_tokens":100,"output_tokens":50}}'`)
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: cmd}}

		result, err := e.Execute("test prompt", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "Done implementing" {
			t.Errorf("Response = %q, want %q", result.Response, "Done implementing")
		}
		if result.InputTokens != 100 {
			t.Errorf("InputTokens = %d, want 100", result.InputTokens)
		}
		if result.OutputTokens != 50 {
			t.Errorf("OutputTokens = %d, want 50", result.OutputTokens)
		}
	})

	t.Run("error detected in output", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"error","error":{"message":"Rate limit exceeded"}}'`)
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: cmd}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false")
		}
		if result.Error != "Rate limit exceeded" {
			t.Errorf("Error = %q, want %q", result.Error, "Rate limit exceeded")
		}
		if result.Response != "" {
			t.Errorf("Response = %q, want empty on error", result.Response)
		}
	})

	t.Run("non-zero exit code", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"result","result":"partial"}'; exit 1`)
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: cmd}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false on non-zero exit")
		}
		if result.Response != "partial" {
			t.Errorf("Response = %q, want %q", result.Response, "partial")
		}
		if result.Error == "" {
			t.Error("Error should be set on non-zero exit")
		}
	})

	t.Run("nonexistent command", func(t *testing.T) {
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: "nonexistent_command_xyz_12345"}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false for missing command")
		}
		if result.Error == "" {
			t.Error("Error should be set for missing command")
		}
	})
}

func TestClaudeEngineExecuteStreaming(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with progress", func(t *testing.T) {
		cmd := mockClaude(t, strings.Join([]string{
			`echo '{"tool":"Read","file_path":"/src/main.go"}'`,
			`echo '{"tool":"Write","file_path":"/src/main.go"}'`,
			`echo '{"type":"result","result":"All done","usage":{"input_tokens":200,"output_tokens":100}}'`,
		}, "\n"))
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: cmd}}

		var steps []string
		result, err := e.ExecuteStreaming("test prompt", ".",
			func(step string) { steps = append(steps, step) },
			nil,
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "All done" {
			t.Errorf("Response = %q, want %q", result.Response, "All done")
		}
		if result.InputTokens != 200 {
			t.Errorf("InputTokens = %d, want 200", result.InputTokens)
		}
		if result.OutputTokens != 100 {
			t.Errorf("OutputTokens = %d, want 100", result.OutputTokens)
		}

		wantSteps := []string{"Reading code", "Implementing"}
		if len(steps) != len(wantSteps) {
			t.Fatalf("got %d steps %v, want %d %v", len(steps), steps, len(wantSteps), wantSteps)
		}
		for i, want := range wantSteps {
			if steps[i] != want {
				t.Errorf("steps[%d] = %q, want %q", i, steps[i], want)
			}
		}
	})

	t.Run("error detected in streaming output", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"error","error":{"message":"Overloaded"}}'`)
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: cmd}}

		result, err := e.ExecuteStreaming("test", ".",
			func(string) {},
			nil,
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false")
		}
		if result.Error != "Overloaded" {
			t.Errorf("Error = %q, want %q", result.Error, "Overloaded")
		}
	})

	t.Run("non-zero exit code streaming", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"result","result":"partial work"}'; exit 2`)
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: cmd}}

		result, err := e.ExecuteStreaming("test", ".",
			func(string) {},
			nil,
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false on non-zero exit")
		}
		if result.Response != "partial work" {
			t.Errorf("Response = %q, want %q", result.Response, "partial work")
		}
		if !strings.Contains(result.Error, "exit code 2") {
			t.Errorf("Error = %q, want to contain 'exit code 2'", result.Error)
		}
	})

	// A provider usage-limit result must surface as a quota-classifiable error
	// so the retry/quota-wait machinery engages instead of aborting the loop.
	// Claude Code emits the limit as a {"type":"result","is_error":true} line.
	t.Run("usage limit non-zero exit is quota error", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"result","subtype":"error_during_execution","is_error":true,"result":"Claude AI usage limit reached|1718000000"}'; exit 1`)
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: cmd}}

		result, err := e.ExecuteStreaming("test", ".", func(string) {}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false on usage limit")
		}
		if !IsQuotaError(result.Error) {
			t.Errorf("Error = %q, want IsQuotaError to be true", result.Error)
		}
	})

	// Some CLI versions exit 0 on the usage limit; it must still be a failure,
	// not a bogus success carrying the limit text as the task response.
	t.Run("usage limit zero exit is quota error", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"result","subtype":"error_during_execution","is_error":true,"result":"Claude AI usage limit reached|1718000000"}'`)
		e := &ClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code", Command: cmd}}

		result, err := e.ExecuteStreaming("test", ".", func(string) {}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false on usage limit even with exit 0")
		}
		if !IsQuotaError(result.Error) {
			t.Errorf("Error = %q, want IsQuotaError to be true", result.Error)
		}
	})
}

// TestClaudeEngineLive runs the real claude CLI with model: haiku.
// Skipped unless LIVE_TEST=1 is set (to avoid CI costs and flakiness).
func TestClaudeEngineLive(t *testing.T) {
	if os.Getenv("LIVE_TEST") != "1" {
		t.Skip("Skipping live test (set LIVE_TEST=1 to enable)")
	}
	if !CommandExists("claude") {
		t.Skip("claude CLI not found in PATH")
	}

	// Unset CLAUDECODE to avoid "nested session" error when running inside Claude Code
	_ = os.Unsetenv("CLAUDECODE")
	defer func() { _ = os.Setenv("CLAUDECODE", "1") }() // restore for safety

	e := NewClaudeEngine()
	tmpDir := t.TempDir()

	t.Run("execute with haiku", func(t *testing.T) {
		result, err := e.Execute(
			"Respond with exactly: HELLO_YAR_TEST",
			tmpDir,
			&EngineOptions{ModelOverride: "haiku"},
		)
		if err != nil {
			t.Fatalf("Execute error: %v", err)
		}

		t.Logf("Success: %v", result.Success)
		t.Logf("Response: %s", result.Response)
		t.Logf("InputTokens: %d", result.InputTokens)
		t.Logf("OutputTokens: %d", result.OutputTokens)
		t.Logf("Error: %s", result.Error)

		if !result.Success {
			t.Fatalf("Execute failed: %s", result.Error)
		}
		if result.Response == "" || result.Response == "Task completed" {
			t.Error("Expected a real response, got default")
		}
		if result.InputTokens <= 0 {
			t.Error("Expected InputTokens > 0")
		}
		if result.OutputTokens <= 0 {
			t.Error("Expected OutputTokens > 0")
		}
	})

	t.Run("execute streaming with haiku", func(t *testing.T) {
		var steps []string
		result, err := e.ExecuteStreaming(
			"Respond with exactly: HELLO_YAR_STREAM_TEST",
			tmpDir,
			func(step string) {
				steps = append(steps, step)
				t.Logf("Step: %s", step)
			},
			&EngineOptions{ModelOverride: "haiku"},
		)
		if err != nil {
			t.Fatalf("ExecuteStreaming error: %v", err)
		}

		t.Logf("Success: %v", result.Success)
		t.Logf("Response: %s", result.Response)
		t.Logf("InputTokens: %d", result.InputTokens)
		t.Logf("OutputTokens: %d", result.OutputTokens)
		t.Logf("Steps: %v", steps)
		t.Logf("Error: %s", result.Error)

		if !result.Success {
			t.Fatalf("ExecuteStreaming failed: %s", result.Error)
		}
		if result.Response == "" || result.Response == "Task completed" {
			t.Error("Expected a real response, got default")
		}
		if result.InputTokens <= 0 {
			t.Error("Expected InputTokens > 0")
		}
		if result.OutputTokens <= 0 {
			t.Error("Expected OutputTokens > 0")
		}
	})
}
