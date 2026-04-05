package engine

import (
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewCursorEngine(t *testing.T) {
	e := NewCursorEngine()
	if e.Name() != "Cursor Agent" {
		t.Errorf("Name() = %q, want %q", e.Name(), "Cursor Agent")
	}
	if e.CLICommand() != "agent" {
		t.Errorf("CLICommand() = %q, want %q", e.CLICommand(), "agent")
	}
}

// Verify CursorEngine satisfies the AIEngine interface at compile time.
var _ AIEngine = (*CursorEngine)(nil)

func TestCursorEngineBuildArgs(t *testing.T) {
	e := NewCursorEngine()

	t.Run("basic args", func(t *testing.T) {
		args, stdin := e.buildArgs("do something", nil)

		wantPrefix := []string{"--print", "--force", "--output-format", "stream-json"}
		for i, w := range wantPrefix {
			if i >= len(args) || args[i] != w {
				t.Fatalf("args[%d] = %q, want %q\nfull args: %v", i, args[i], w, args)
			}
		}

		if runtime.GOOS == "windows" {
			if stdin != "do something" {
				t.Errorf("stdin = %q, want %q", stdin, "do something")
			}
			// On Windows, prompt should NOT be in args
			if slices.Contains(args, "do something") {
				t.Error("prompt should not be in args on Windows")
			}
		} else {
			// On non-Windows, prompt is last arg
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
		args, _ := e.buildArgs("test", &EngineOptions{EngineArgs: []string{"--extra", "value"}})
		if !slices.Contains(args, "--extra") || !slices.Contains(args, "value") {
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
		if args[0] != "--print" {
			t.Error("expected --print as first arg")
		}
		if !slices.Contains(args, "--force") {
			t.Error("expected --force flag even with nil options")
		}
	})

	t.Run("all options combined", func(t *testing.T) {
		args, _ := e.buildArgs("prompt", &EngineOptions{
			ModelOverride: "gpt-4o",
			EngineArgs:    []string{"--extra"},
		})
		if !slices.Contains(args, "--print") {
			t.Error("expected --print")
		}
		if !slices.Contains(args, "--force") {
			t.Error("expected --force")
		}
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

func TestParseCursorOutput(t *testing.T) {
	tests := []struct {
		name           string
		output         string
		wantResponse   string
		wantDurationMs int
	}{
		{
			name:           "result line with duration",
			output:         `{"type":"result","result":"Done implementing","duration_ms":1500}`,
			wantResponse:   "Done implementing",
			wantDurationMs: 1500,
		},
		{
			name:           "result line without duration",
			output:         `{"type":"result","result":"All done"}`,
			wantResponse:   "All done",
			wantDurationMs: 0,
		},
		{
			name:           "result line with empty result",
			output:         `{"type":"result","result":"","duration_ms":500}`,
			wantResponse:   "Task completed",
			wantDurationMs: 500,
		},
		{
			name:           "result line with null result",
			output:         `{"type":"result","duration_ms":300}`,
			wantResponse:   "Task completed",
			wantDurationMs: 300,
		},
		{
			name:           "assistant message with content array",
			output:         `{"type":"assistant","message":{"content":[{"text":"Hello from assistant"}]}}`,
			wantResponse:   "Hello from assistant",
			wantDurationMs: 0,
		},
		{
			name:           "assistant message with string content",
			output:         `{"type":"assistant","message":{"content":"Simple string response"}}`,
			wantResponse:   "Simple string response",
			wantDurationMs: 0,
		},
		{
			name: "result overrides assistant",
			output: strings.Join([]string{
				`{"type":"assistant","message":{"content":"Fallback"}}`,
				`{"type":"result","result":"Final answer","duration_ms":2000}`,
			}, "\n"),
			wantResponse:   "Final answer",
			wantDurationMs: 2000,
		},
		{
			name: "assistant used when no result",
			output: strings.Join([]string{
				`{"type":"assistant","message":{"content":[{"text":"Only assistant"}]}}`,
				`{"type":"other","data":"irrelevant"}`,
			}, "\n"),
			wantResponse:   "Only assistant",
			wantDurationMs: 0,
		},
		{
			name:           "non-JSON lines ignored",
			output:         "some plain text\nnot json at all",
			wantResponse:   "Task completed",
			wantDurationMs: 0,
		},
		{
			name:           "empty output defaults to Task completed",
			output:         "",
			wantResponse:   "Task completed",
			wantDurationMs: 0,
		},
		{
			name: "mixed JSON and non-JSON",
			output: strings.Join([]string{
				"Starting up...",
				`{"type":"result","result":"Mixed output","duration_ms":100}`,
				"Shutting down...",
			}, "\n"),
			wantResponse:   "Mixed output",
			wantDurationMs: 100,
		},
		{
			name: "assistant not used if response already set by result",
			output: strings.Join([]string{
				`{"type":"result","result":"From result"}`,
				`{"type":"assistant","message":{"content":"Should be ignored"}}`,
			}, "\n"),
			wantResponse:   "From result",
			wantDurationMs: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response, durationMs := parseCursorOutput(tt.output)
			if response != tt.wantResponse {
				t.Errorf("response = %q, want %q", response, tt.wantResponse)
			}
			if durationMs != tt.wantDurationMs {
				t.Errorf("durationMs = %d, want %d", durationMs, tt.wantDurationMs)
			}
		})
	}
}

func TestCursorEngineExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with result and duration", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"result","result":"Done implementing","duration_ms":1500}'`)
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: cmd}}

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
		if result.InputTokens != 0 {
			t.Errorf("InputTokens = %d, want 0", result.InputTokens)
		}
		if result.OutputTokens != 0 {
			t.Errorf("OutputTokens = %d, want 0", result.OutputTokens)
		}
		if result.Cost != "duration:1500" {
			t.Errorf("Cost = %q, want %q", result.Cost, "duration:1500")
		}
	})

	t.Run("success without duration", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"result","result":"Task completed successfully."}'`)
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: cmd}}

		result, err := e.Execute("test prompt", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "Task completed successfully." {
			t.Errorf("Response = %q, want %q", result.Response, "Task completed successfully.")
		}
		if result.Cost != "" {
			t.Errorf("Cost = %q, want empty when no duration", result.Cost)
		}
	})

	t.Run("error detected in output", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"error","error":{"message":"Rate limit exceeded"}}'`)
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: cmd}}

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
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: cmd}}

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
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: "nonexistent_command_xyz_12345"}}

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

	t.Run("empty output returns Task completed", func(t *testing.T) {
		cmd := mockClaude(t, `true`)
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: cmd}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "Task completed" {
			t.Errorf("Response = %q, want %q", result.Response, "Task completed")
		}
	})
}

func TestCursorEngineExecuteStreaming(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with progress", func(t *testing.T) {
		cmd := mockClaude(t, strings.Join([]string{
			`echo '{"tool":"Read","file_path":"/src/main.go"}'`,
			`echo '{"tool":"Write","file_path":"/src/main.go"}'`,
			`echo '{"type":"result","result":"All done","duration_ms":3000}'`,
		}, "\n"))
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: cmd}}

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
		if result.Cost != "duration:3000" {
			t.Errorf("Cost = %q, want %q", result.Cost, "duration:3000")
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
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: cmd}}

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
		e := &CursorEngine{BaseEngine: BaseEngine{EngineName: "Cursor Agent", Command: cmd}}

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
}
