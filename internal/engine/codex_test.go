package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewCodexEngine(t *testing.T) {
	e := NewCodexEngine()
	if e.Name() != "Codex" {
		t.Errorf("Name() = %q, want %q", e.Name(), "Codex")
	}
	if e.CLICommand() != "codex" {
		t.Errorf("CLICommand() = %q, want %q", e.CLICommand(), "codex")
	}
}

// Verify CodexEngine satisfies the AIEngine interface at compile time.
var _ AIEngine = (*CodexEngine)(nil)

func TestCodexEngineBuildArgs(t *testing.T) {
	e := NewCodexEngine()

	t.Run("basic args", func(t *testing.T) {
		args, stdin := e.buildArgs("do something", "/tmp/lastmsg.txt", nil)

		wantPrefix := []string{"exec", "--full-auto", "--json", "--output-last-message", "/tmp/lastmsg.txt"}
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
		args, _ := e.buildArgs("test", "/tmp/lm.txt", &EngineOptions{ModelOverride: "o3"})
		mIdx := slices.Index(args, "--model")
		if mIdx == -1 {
			t.Fatal("expected --model in args")
		}
		if mIdx+1 >= len(args) || args[mIdx+1] != "o3" {
			t.Errorf("expected 'o3' after --model, got %v", args[mIdx:])
		}
	})

	t.Run("empty model override ignored", func(t *testing.T) {
		args, _ := e.buildArgs("test", "/tmp/lm.txt", &EngineOptions{ModelOverride: ""})
		if slices.Contains(args, "--model") {
			t.Error("--model should not be present when ModelOverride is empty")
		}
	})

	t.Run("engine args", func(t *testing.T) {
		args, _ := e.buildArgs("test", "/tmp/lm.txt", &EngineOptions{EngineArgs: []string{"--extra", "value"}})
		if !slices.Contains(args, "--extra") || !slices.Contains(args, "value") {
			t.Errorf("expected engine args in output, got %v", args)
		}
	})

	t.Run("empty engine args ignored", func(t *testing.T) {
		args1, _ := e.buildArgs("test", "/tmp/lm.txt", &EngineOptions{EngineArgs: []string{}})
		args2, _ := e.buildArgs("test", "/tmp/lm.txt", nil)
		if len(args1) != len(args2) {
			t.Errorf("empty EngineArgs should not change args: %v vs %v", args1, args2)
		}
	})

	t.Run("nil options", func(t *testing.T) {
		args, _ := e.buildArgs("test", "/tmp/lm.txt", nil)
		if args[0] != "exec" {
			t.Error("expected 'exec' as first arg")
		}
		if !slices.Contains(args, "--full-auto") {
			t.Error("expected --full-auto flag even with nil options")
		}
	})

	t.Run("all options combined", func(t *testing.T) {
		args, _ := e.buildArgs("prompt", "/tmp/lm.txt", &EngineOptions{
			ModelOverride: "o3",
			EngineArgs:    []string{"--extra"},
		})
		if !slices.Contains(args, "exec") {
			t.Error("expected exec")
		}
		if !slices.Contains(args, "--full-auto") {
			t.Error("expected --full-auto")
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

func TestReadLastMessage(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "plain response",
			content: "Here is the result of the task.",
			want:    "Here is the result of the task.",
		},
		{
			name:    "strips Task completed successfully prefix",
			content: "Task completed successfully. Here is the result.",
			want:    "Here is the result.",
		},
		{
			name:    "strips prefix case insensitive",
			content: "task completed successfully.  Some output",
			want:    "Some output",
		},
		{
			name:    "empty file",
			content: "",
			want:    "",
		},
		{
			name:    "only prefix",
			content: "Task completed successfully.",
			want:    "",
		},
		{
			name:    "whitespace around content",
			content: "  Hello world  ",
			want:    "Hello world",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "lastmsg.txt")
			if err := os.WriteFile(path, []byte(tt.content), 0644); err != nil {
				t.Fatal(err)
			}

			got := readLastMessage(path)
			if got != tt.want {
				t.Errorf("readLastMessage() = %q, want %q", got, tt.want)
			}

			// File should be removed after reading
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Error("expected file to be removed after readLastMessage")
			}
		})
	}

	t.Run("nonexistent file returns empty", func(t *testing.T) {
		got := readLastMessage("/tmp/nonexistent-file-xyz-12345.txt")
		if got != "" {
			t.Errorf("readLastMessage(nonexistent) = %q, want empty", got)
		}
	})
}

func TestCodexEngineExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with last message file", func(t *testing.T) {
		// The mock script writes to the last message file (passed as arg 5: --output-last-message <file>)
		// Args: exec --full-auto --json --output-last-message <file> <prompt>
		// So $5 is the file path
		cmd := mockClaude(t, `echo "Done implementing" > "$5"`)
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: cmd}}

		result, err := e.Execute("test prompt", t.TempDir(), nil)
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
	})

	t.Run("success with Task completed prefix stripped", func(t *testing.T) {
		cmd := mockClaude(t, `echo "Task completed successfully. All files updated." > "$5"`)
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: cmd}}

		result, err := e.Execute("test prompt", t.TempDir(), nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "All files updated." {
			t.Errorf("Response = %q, want %q", result.Response, "All files updated.")
		}
	})

	t.Run("success without last message file", func(t *testing.T) {
		cmd := mockClaude(t, `echo "some stdout output"`)
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: cmd}}

		result, err := e.Execute("test prompt", t.TempDir(), nil)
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

	t.Run("error detected in JSON output", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"error","message":"Rate limit exceeded"}'`)
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: cmd}}

		result, err := e.Execute("test", t.TempDir(), nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false")
		}
		if result.Error != "Rate limit exceeded" {
			t.Errorf("Error = %q, want %q", result.Error, "Rate limit exceeded")
		}
	})

	t.Run("error with unknown message", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"error"}'`)
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: cmd}}

		result, err := e.Execute("test", t.TempDir(), nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false")
		}
		if result.Error != "Unknown error" {
			t.Errorf("Error = %q, want %q", result.Error, "Unknown error")
		}
	})

	t.Run("non-zero exit code with response", func(t *testing.T) {
		cmd := mockClaude(t, `echo "partial result" > "$5"; exit 1`)
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: cmd}}

		result, err := e.Execute("test", t.TempDir(), nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false on non-zero exit")
		}
		if result.Response != "partial result" {
			t.Errorf("Response = %q, want %q", result.Response, "partial result")
		}
		if result.Error == "" {
			t.Error("Error should be set on non-zero exit")
		}
	})

	t.Run("non-zero exit code without response", func(t *testing.T) {
		cmd := mockClaude(t, `exit 1`)
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: cmd}}

		result, err := e.Execute("test", t.TempDir(), nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false on non-zero exit")
		}
		if result.Response != "Task completed" {
			t.Errorf("Response = %q, want %q", result.Response, "Task completed")
		}
		if !strings.Contains(result.Error, "exit code 1") {
			t.Errorf("Error = %q, want to contain 'exit code 1'", result.Error)
		}
	})

	t.Run("nonexistent command", func(t *testing.T) {
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: "nonexistent_command_xyz_12345"}}

		result, err := e.Execute("test", t.TempDir(), nil)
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

	t.Run("temp file cleaned up on success", func(t *testing.T) {
		workDir := t.TempDir()
		cmd := mockClaude(t, `echo "result" > "$5"`)
		e := &CodexEngine{BaseEngine: BaseEngine{EngineName: "Codex", Command: cmd}}

		_, err := e.Execute("test", workDir, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Verify no .codex-last-message files remain
		entries, _ := os.ReadDir(workDir)
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".codex-last-message") {
				t.Errorf("temp file not cleaned up: %s", entry.Name())
			}
		}
	})
}

func TestCodexEngineExecuteStreaming(t *testing.T) {
	e := NewCodexEngine()
	_, err := e.ExecuteStreaming("test", ".", func(string) {}, nil)
	if err != ErrStreamingNotSupported {
		t.Errorf("ExecuteStreaming() error = %v, want ErrStreamingNotSupported", err)
	}
}
