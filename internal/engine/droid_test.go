package engine

import (
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewDroidEngine(t *testing.T) {
	e := NewDroidEngine()
	if e.Name() != "Factory Droid" {
		t.Errorf("Name() = %q, want %q", e.Name(), "Factory Droid")
	}
	if e.CLICommand() != "droid" {
		t.Errorf("CLICommand() = %q, want %q", e.CLICommand(), "droid")
	}
}

// Verify DroidEngine satisfies the AIEngine interface at compile time.
var _ AIEngine = (*DroidEngine)(nil)

func TestDroidEngineBuildArgs(t *testing.T) {
	e := NewDroidEngine()

	t.Run("basic args", func(t *testing.T) {
		args, stdin := e.buildArgs("do something", nil)

		wantPrefix := []string{"exec", "--output-format", "stream-json", "--auto", "medium"}
		for i, w := range wantPrefix {
			if i >= len(args) || args[i] != w {
				t.Fatalf("args[%d] = %q, want %q\nfull args: %v", i, args[i], w, args)
			}
		}

		if runtime.GOOS == "windows" {
			if stdin != "do something" {
				t.Errorf("stdin = %q, want %q", stdin, "do something")
			}
			if slices.Contains(args, "do something") {
				t.Error("prompt should not be in args on Windows")
			}
		} else {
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
		if args[0] != "exec" {
			t.Error("expected 'exec' as first arg")
		}
		if !slices.Contains(args, "--auto") {
			t.Error("expected --auto flag even with nil options")
		}
	})

	t.Run("all options combined", func(t *testing.T) {
		args, _ := e.buildArgs("prompt", &EngineOptions{
			ModelOverride: "gpt-4o",
			EngineArgs:    []string{"--extra"},
		})
		if !slices.Contains(args, "exec") {
			t.Error("expected exec")
		}
		if !slices.Contains(args, "--auto") {
			t.Error("expected --auto")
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

func TestParseDroidOutput(t *testing.T) {
	tests := []struct {
		name           string
		output         string
		wantResponse   string
		wantDurationMs int
	}{
		{
			name:           "completion with finalText and durationMs",
			output:         `{"type":"completion","finalText":"Done implementing","durationMs":1500}`,
			wantResponse:   "Done implementing",
			wantDurationMs: 1500,
		},
		{
			name:           "completion without durationMs",
			output:         `{"type":"completion","finalText":"All done"}`,
			wantResponse:   "All done",
			wantDurationMs: 0,
		},
		{
			name:           "completion with empty finalText",
			output:         `{"type":"completion","finalText":"","durationMs":500}`,
			wantResponse:   "Task completed",
			wantDurationMs: 500,
		},
		{
			name:           "completion with null finalText",
			output:         `{"type":"completion","durationMs":300}`,
			wantResponse:   "Task completed",
			wantDurationMs: 300,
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
				`{"type":"completion","finalText":"Mixed output","durationMs":100}`,
				"Shutting down...",
			}, "\n"),
			wantResponse:   "Mixed output",
			wantDurationMs: 100,
		},
		{
			name: "non-completion type lines ignored",
			output: strings.Join([]string{
				`{"type":"progress","step":"reading"}`,
				`{"type":"completion","finalText":"Final answer","durationMs":2000}`,
			}, "\n"),
			wantResponse:   "Final answer",
			wantDurationMs: 2000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response, durationMs := parseDroidOutput(tt.output)
			if response != tt.wantResponse {
				t.Errorf("response = %q, want %q", response, tt.wantResponse)
			}
			if durationMs != tt.wantDurationMs {
				t.Errorf("durationMs = %d, want %d", durationMs, tt.wantDurationMs)
			}
		})
	}
}

func TestDroidEngineExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with completion and duration", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"completion","finalText":"Done implementing","durationMs":1500}'`)
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: cmd}}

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
		cmd := mockClaude(t, `echo '{"type":"completion","finalText":"Task completed successfully."}'`)
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: cmd}}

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
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: cmd}}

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
		cmd := mockClaude(t, `echo '{"type":"completion","finalText":"partial"}'; exit 1`)
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: cmd}}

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
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: "nonexistent_command_xyz_12345"}}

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
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: cmd}}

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

func TestDroidEngineExecuteStreaming(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with progress", func(t *testing.T) {
		cmd := mockClaude(t, strings.Join([]string{
			`echo '{"tool":"Read","file_path":"/src/main.go"}'`,
			`echo '{"tool":"Write","file_path":"/src/main.go"}'`,
			`echo '{"type":"completion","finalText":"All done","durationMs":3000}'`,
		}, "\n"))
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: cmd}}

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
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: cmd}}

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
		cmd := mockClaude(t, `echo '{"type":"completion","finalText":"partial work"}'; exit 2`)
		e := &DroidEngine{BaseEngine: BaseEngine{EngineName: "Factory Droid", Command: cmd}}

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
