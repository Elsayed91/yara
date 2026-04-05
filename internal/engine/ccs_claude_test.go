package engine

import (
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewCcsClaudeEngine(t *testing.T) {
	e := NewCcsClaudeEngine()
	if e.Name() != "Claude Code (CCS)" {
		t.Errorf("Name() = %q, want %q", e.Name(), "Claude Code (CCS)")
	}
	if e.CLICommand() != "ccs" {
		t.Errorf("CLICommand() = %q, want %q", e.CLICommand(), "ccs")
	}
}

// Verify CcsClaudeEngine satisfies the AIEngine interface at compile time.
var _ AIEngine = (*CcsClaudeEngine)(nil)

func TestCcsClaudeEngineBuildArgs(t *testing.T) {
	e := NewCcsClaudeEngine()

	t.Run("basic args start with claude subcommand", func(t *testing.T) {
		args, stdin := e.buildArgs("do something", nil)

		// CCS wraps claude: first arg must be "claude" subcommand
		wantPrefix := []string{"claude", "--dangerously-skip-permissions", "--verbose", "--output-format", "stream-json"}
		for i, w := range wantPrefix {
			if i >= len(args) || args[i] != w {
				t.Fatalf("args[%d] = %q, want %q\nfull args: %v", i, args[i], w, args)
			}
		}

		if runtime.GOOS == "windows" {
			if !slices.Contains(args, "-p") {
				t.Error("expected -p flag on Windows")
			}
			if stdin != "do something" {
				t.Errorf("stdin = %q, want %q", stdin, "do something")
			}
		} else {
			pIdx := slices.Index(args, "-p")
			if pIdx == -1 {
				t.Fatal("expected -p in args")
			}
			if pIdx+1 >= len(args) || args[pIdx+1] != "do something" {
				t.Errorf("expected prompt after -p, got %v", args[pIdx:])
			}
			if stdin != "" {
				t.Errorf("stdin = %q, want empty on non-Windows", stdin)
			}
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
		// Must still start with "claude" subcommand
		if args[0] != "claude" {
			t.Errorf("args[0] = %q, want %q", args[0], "claude")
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

		// Verify order: claude subcommand, fixed flags, then --model, then engine args, then -p/prompt
		claudeIdx := slices.Index(args, "claude")
		modelIdx := slices.Index(args, "--model")
		extraIdx := slices.Index(args, "--extra")
		pIdx := slices.Index(args, "-p")
		if claudeIdx != 0 {
			t.Error("'claude' subcommand must be first arg")
		}
		if modelIdx > extraIdx {
			t.Error("--model should come before engine args")
		}
		if extraIdx > pIdx {
			t.Error("engine args should come before -p")
		}
	})

	t.Run("differs from ClaudeEngine by prepending claude subcommand", func(t *testing.T) {
		ccsArgs, _ := e.buildArgs("test", nil)
		claudeArgs, _ := NewClaudeEngine().buildArgs("test", nil)

		// CCS args should have "claude" as first element that Claude args don't
		if ccsArgs[0] != "claude" {
			t.Errorf("CCS args[0] = %q, want %q", ccsArgs[0], "claude")
		}
		// After removing the "claude" prefix, the rest should match
		ccsRest := ccsArgs[1:]
		if len(ccsRest) != len(claudeArgs) {
			t.Fatalf("after removing 'claude' prefix, CCS has %d args, Claude has %d", len(ccsRest), len(claudeArgs))
		}
		for i := range claudeArgs {
			if ccsRest[i] != claudeArgs[i] {
				t.Errorf("ccsArgs[%d] = %q, claudeArgs[%d] = %q", i+1, ccsRest[i], i, claudeArgs[i])
			}
		}
	})
}

func TestCcsClaudeEngineExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with stream json", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"result","result":"Done implementing","usage":{"input_tokens":100,"output_tokens":50}}'`)
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: cmd}}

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

	t.Run("handles CCS startup output before JSON", func(t *testing.T) {
		// CCS emits non-JSON startup lines like "[OK] WebSearch: Ready" before stream-json
		cmd := mockClaude(t, strings.Join([]string{
			`echo '[OK] WebSearch: Ready'`,
			`echo '[OK] CodeSearch: Ready'`,
			`echo '{"type":"result","result":"Task done","usage":{"input_tokens":50,"output_tokens":25}}'`,
		}, "\n"))
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: cmd}}

		result, err := e.Execute("test prompt", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "Task done" {
			t.Errorf("Response = %q, want %q", result.Response, "Task done")
		}
	})

	t.Run("error detected in output", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"error","error":{"message":"Rate limit exceeded"}}'`)
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: cmd}}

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
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: cmd}}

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
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: "nonexistent_command_xyz_12345"}}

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

func TestCcsClaudeEngineExecuteStreaming(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with progress", func(t *testing.T) {
		cmd := mockClaude(t, strings.Join([]string{
			`echo '{"tool":"Read","file_path":"/src/main.go"}'`,
			`echo '{"tool":"Write","file_path":"/src/main.go"}'`,
			`echo '{"type":"result","result":"All done","usage":{"input_tokens":200,"output_tokens":100}}'`,
		}, "\n"))
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: cmd}}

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

	t.Run("CCS startup lines skipped during streaming", func(t *testing.T) {
		cmd := mockClaude(t, strings.Join([]string{
			`echo '[OK] WebSearch: Ready'`,
			`echo '{"tool":"Read","file_path":"/src/main.go"}'`,
			`echo '{"type":"result","result":"Done","usage":{"input_tokens":10,"output_tokens":5}}'`,
		}, "\n"))
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: cmd}}

		var steps []string
		result, err := e.ExecuteStreaming("test", ".",
			func(step string) { steps = append(steps, step) },
			nil,
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "Done" {
			t.Errorf("Response = %q, want %q", result.Response, "Done")
		}
		// CCS startup line should not produce a step
		wantSteps := []string{"Reading code"}
		if len(steps) != len(wantSteps) {
			t.Fatalf("got %d steps %v, want %d %v", len(steps), steps, len(wantSteps), wantSteps)
		}
	})

	t.Run("error detected in streaming output", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"error","error":{"message":"Overloaded"}}'`)
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: cmd}}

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
		e := &CcsClaudeEngine{BaseEngine: BaseEngine{EngineName: "Claude Code (CCS)", Command: cmd}}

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
