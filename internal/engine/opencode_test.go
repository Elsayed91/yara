package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewOpenCodeEngine(t *testing.T) {
	e := NewOpenCodeEngine()
	if e.Name() != "OpenCode" {
		t.Errorf("Name() = %q, want %q", e.Name(), "OpenCode")
	}
	if e.CLICommand() != "opencode" {
		t.Errorf("CLICommand() = %q, want %q", e.CLICommand(), "opencode")
	}
}

// Verify OpenCodeEngine satisfies the AIEngine interface at compile time.
var _ AIEngine = (*OpenCodeEngine)(nil)

func TestOpenCodeEngineBuildArgs(t *testing.T) {
	e := NewOpenCodeEngine()

	t.Run("basic args", func(t *testing.T) {
		args, stdin := e.buildArgs("do something", nil)

		// Should always start with these fixed flags
		wantPrefix := []string{"run", "--format", "json"}
		for i, w := range wantPrefix {
			if i >= len(args) || args[i] != w {
				t.Fatalf("args[%d] = %q, want %q\nfull args: %v", i, args[i], w, args)
			}
		}

		if runtime.GOOS == "windows" {
			if stdin != "do something" {
				t.Errorf("stdin = %q, want %q", stdin, "do something")
			}
			// Prompt should not appear in args on Windows
			if slices.Contains(args, "do something") {
				t.Error("prompt should not be in args on Windows")
			}
		} else {
			// Prompt should be the last arg on non-Windows
			if args[len(args)-1] != "do something" {
				t.Errorf("last arg = %q, want %q", args[len(args)-1], "do something")
			}
			if stdin != "" {
				t.Errorf("stdin = %q, want empty on non-Windows", stdin)
			}
		}
	})

	t.Run("model override", func(t *testing.T) {
		args, _ := e.buildArgs("test", &EngineOptions{ModelOverride: "gpt-4o"})
		mIdx := slices.Index(args, "--model")
		if mIdx == -1 {
			t.Fatal("expected --model in args")
		}
		if mIdx+1 >= len(args) || args[mIdx+1] != "gpt-4o" {
			t.Errorf("expected 'gpt-4o' after --model, got %v", args[mIdx:])
		}
	})

	t.Run("empty model override ignored", func(t *testing.T) {
		args, _ := e.buildArgs("test", &EngineOptions{ModelOverride: ""})
		if slices.Contains(args, "--model") {
			t.Error("--model should not be present when ModelOverride is empty")
		}
	})

	t.Run("engine args", func(t *testing.T) {
		args, _ := e.buildArgs("test", &EngineOptions{EngineArgs: []string{"--verbose", "true"}})
		if !slices.Contains(args, "--verbose") || !slices.Contains(args, "true") {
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
		// Should still have the base flags
		if args[0] != "run" {
			t.Errorf("args[0] = %q, want %q", args[0], "run")
		}
	})

	t.Run("all options combined", func(t *testing.T) {
		args, _ := e.buildArgs("prompt", &EngineOptions{
			ModelOverride: "gpt-4o",
			EngineArgs:    []string{"--extra"},
		})
		if !slices.Contains(args, "--model") {
			t.Error("expected --model")
		}
		if !slices.Contains(args, "--extra") {
			t.Error("expected --extra")
		}

		// Verify order: fixed flags, then --model, then engine args, then prompt
		modelIdx := slices.Index(args, "--model")
		extraIdx := slices.Index(args, "--extra")
		if modelIdx > extraIdx {
			t.Error("--model should come before engine args")
		}
	})
}

func TestParseOpenCodeOutput(t *testing.T) {
	t.Run("text and step_finish events", func(t *testing.T) {
		output := strings.Join([]string{
			`{"type":"text","part":{"text":"Hello "}}`,
			`{"type":"text","part":{"text":"world"}}`,
			`{"type":"step_finish","part":{"tokens":{"input":150,"output":75},"cost":0.0025}}`,
		}, "\n")

		result := parseOpenCodeOutput(output)
		if result.Response != "Hello world" {
			t.Errorf("Response = %q, want %q", result.Response, "Hello world")
		}
		if result.InputTokens != 150 {
			t.Errorf("InputTokens = %d, want 150", result.InputTokens)
		}
		if result.OutputTokens != 75 {
			t.Errorf("OutputTokens = %d, want 75", result.OutputTokens)
		}
		if result.Cost != "0.0025" {
			t.Errorf("Cost = %q, want %q", result.Cost, "0.0025")
		}
	})

	t.Run("no text events defaults to Task completed", func(t *testing.T) {
		output := `{"type":"step_finish","part":{"tokens":{"input":10,"output":5}}}`

		result := parseOpenCodeOutput(output)
		if result.Response != "Task completed" {
			t.Errorf("Response = %q, want %q", result.Response, "Task completed")
		}
	})

	t.Run("no cost", func(t *testing.T) {
		output := `{"type":"step_finish","part":{"tokens":{"input":10,"output":5}}}`

		result := parseOpenCodeOutput(output)
		if result.Cost != "" {
			t.Errorf("Cost = %q, want empty", result.Cost)
		}
	})

	t.Run("non-JSON lines ignored", func(t *testing.T) {
		output := strings.Join([]string{
			"some random output",
			`{"type":"text","part":{"text":"result"}}`,
			"more garbage",
		}, "\n")

		result := parseOpenCodeOutput(output)
		if result.Response != "result" {
			t.Errorf("Response = %q, want %q", result.Response, "result")
		}
	})

	t.Run("empty output", func(t *testing.T) {
		result := parseOpenCodeOutput("")
		if result.Response != "Task completed" {
			t.Errorf("Response = %q, want %q", result.Response, "Task completed")
		}
		if result.InputTokens != 0 {
			t.Errorf("InputTokens = %d, want 0", result.InputTokens)
		}
	})

	t.Run("last step_finish wins", func(t *testing.T) {
		output := strings.Join([]string{
			`{"type":"step_finish","part":{"tokens":{"input":10,"output":5},"cost":0.001}}`,
			`{"type":"step_finish","part":{"tokens":{"input":200,"output":100},"cost":0.005}}`,
		}, "\n")

		result := parseOpenCodeOutput(output)
		if result.InputTokens != 200 {
			t.Errorf("InputTokens = %d, want 200", result.InputTokens)
		}
		if result.OutputTokens != 100 {
			t.Errorf("OutputTokens = %d, want 100", result.OutputTokens)
		}
		if result.Cost != "0.005" {
			t.Errorf("Cost = %q, want %q", result.Cost, "0.005")
		}
	})
}

// mockOpenCode creates a temp script that ignores all flags and outputs the given lines.
func mockOpenCode(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "mock-opencode")
	err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0755)
	if err != nil {
		t.Fatalf("failed to write mock script: %v", err)
	}
	return path
}

func TestCheckForErrorsFalsePositiveOnOpenCode(t *testing.T) {
	// OpenCode NDJSON output with a recoverable tool error mid-stream
	// followed by successful completion. The overall process exits 0.
	output := strings.Join([]string{
		`{"type":"event","event":"tool_start","tool":"bash"}`,
		`{"type":"error","error":{"message":"Command exited with code 1"}}`,
		`{"type":"event","event":"tool_end","tool":"bash"}`,
		`{"type":"event","event":"message","content":"I'll try a different approach."}`,
		`{"type":"result","result":"Task completed successfully","input_tokens":100,"output_tokens":50}`,
	}, "\n")

	// After our fix, CheckForErrors should NOT be called for OpenCode,
	// but this test documents the false positive behavior:
	errMsg := CheckForErrors(output)
	// Before fix: errMsg would be "Command exited with code 1" (false positive)
	// The test verifies the function DOES match - proving the bug existed
	if errMsg == "" {
		t.Error("CheckForErrors should detect error lines in output (documenting pre-fix behavior)")
	}
}

func TestOpenCodeSuccessWithMidStreamErrors(t *testing.T) {
	// Test that OpenCode's Execute logic should rely on exit code, not CheckForErrors.
	// Simulate: output has "type":"error" lines but exit code is 0.
	output := strings.Join([]string{
		`{"type":"error","error":{"message":"Command exited with code 1"}}`,
		`{"type":"text","part":{"text":"I'll try a different approach."}}`,
		`{"type":"step_finish","part":{"tokens":{"input":50,"output":25},"cost":0.001}}`,
	}, "\n")

	// parseOpenCodeOutput should still extract the response despite mid-stream errors
	parsed := parseOpenCodeOutput(output)
	if parsed.Response != "I'll try a different approach." {
		t.Errorf("Response = %q, want %q", parsed.Response, "I'll try a different approach.")
	}
	if parsed.InputTokens != 50 {
		t.Errorf("expected InputTokens=50, got %d", parsed.InputTokens)
	}
}

func TestOpenCodeEngineExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with text and step_finish", func(t *testing.T) {
		cmd := mockOpenCode(t, strings.Join([]string{
			`echo '{"type":"text","part":{"text":"Done implementing"}}'`,
			`echo '{"type":"step_finish","part":{"tokens":{"input":100,"output":50},"cost":0.003}}'`,
		}, "\n"))
		e := &OpenCodeEngine{BaseEngine: BaseEngine{EngineName: "OpenCode", Command: cmd}}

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
		if result.Cost != "0.003" {
			t.Errorf("Cost = %q, want %q", result.Cost, "0.003")
		}
	})

	t.Run("mid-stream error in output with exit 0 is success", func(t *testing.T) {
		// OpenCode emits "type":"error" for recoverable tool errors (e.g. bash non-zero).
		// With exit code 0, this should be treated as success.
		cmd := mockOpenCode(t, `echo '{"type":"error","error":{"message":"Command exited with code 1"}}'`)
		e := &OpenCodeEngine{BaseEngine: BaseEngine{EngineName: "OpenCode", Command: cmd}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true (exit code 0 means success). Error: %s", result.Error)
		}
	})

	t.Run("non-zero exit code", func(t *testing.T) {
		cmd := mockOpenCode(t, strings.Join([]string{
			`echo '{"type":"text","part":{"text":"partial"}}'`,
			`exit 1`,
		}, "\n"))
		e := &OpenCodeEngine{BaseEngine: BaseEngine{EngineName: "OpenCode", Command: cmd}}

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
		e := &OpenCodeEngine{BaseEngine: BaseEngine{EngineName: "OpenCode", Command: "nonexistent_command_xyz_12345"}}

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

func TestOpenCodeEngineExecuteStreaming(t *testing.T) {
	e := NewOpenCodeEngine()

	result, err := e.ExecuteStreaming("test", ".", func(string) {}, nil)
	if err != ErrStreamingNotSupported {
		t.Errorf("err = %v, want ErrStreamingNotSupported", err)
	}
	if result != nil {
		t.Errorf("result = %v, want nil", result)
	}
}
