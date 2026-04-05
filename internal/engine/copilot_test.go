package engine

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewCopilotEngine(t *testing.T) {
	e := NewCopilotEngine()
	if e.Name() != "GitHub Copilot" {
		t.Errorf("Name() = %q, want %q", e.Name(), "GitHub Copilot")
	}
	if e.CLICommand() != "copilot" {
		t.Errorf("CLICommand() = %q, want %q", e.CLICommand(), "copilot")
	}
}

// Verify CopilotEngine satisfies the AIEngine interface at compile time.
var _ AIEngine = (*CopilotEngine)(nil)

func TestCopilotEngineCreateAndCleanupPromptFile(t *testing.T) {
	e := NewCopilotEngine()

	prompt := "# Test Prompt\n\nThis has **markdown** and `code blocks`.\n\n```go\nfmt.Println(\"hello\")\n```"
	path, err := e.createPromptFile(prompt)
	if err != nil {
		t.Fatalf("createPromptFile() error = %v", err)
	}

	// Verify file exists and has correct content
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read prompt file: %v", err)
	}
	if string(content) != prompt {
		t.Errorf("prompt file content = %q, want %q", string(content), prompt)
	}

	// Verify file is in the temp directory
	if !strings.HasPrefix(path, copilotTempDir) {
		t.Errorf("prompt file path %q not in temp dir %q", path, copilotTempDir)
	}

	// Verify .md extension
	if filepath.Ext(path) != ".md" {
		t.Errorf("prompt file extension = %q, want %q", filepath.Ext(path), ".md")
	}

	// Cleanup
	e.cleanupPromptFile(path)

	// Verify file is deleted
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("prompt file still exists after cleanup")
	}
}

func TestCopilotEngineCleanupNonexistent(t *testing.T) {
	e := NewCopilotEngine()
	// Should not panic on nonexistent file
	e.cleanupPromptFile("/nonexistent/path/prompt.md")
}

func TestCopilotEngineBuildArgs(t *testing.T) {
	e := NewCopilotEngine()

	t.Run("basic args", func(t *testing.T) {
		args := e.buildArgs("/tmp/prompt.md", nil)

		// Must start with --yolo
		if args[0] != "--yolo" {
			t.Errorf("args[0] = %q, want %q", args[0], "--yolo")
		}

		// Must have -p with the file path
		pIdx := slices.Index(args, "-p")
		if pIdx == -1 {
			t.Fatal("expected -p in args")
		}
		if pIdx+1 >= len(args) || args[pIdx+1] != "/tmp/prompt.md" {
			t.Errorf("expected prompt file path after -p, got %v", args[pIdx:])
		}
	})

	t.Run("model override", func(t *testing.T) {
		args := e.buildArgs("/tmp/prompt.md", &EngineOptions{ModelOverride: "gpt-4o"})
		mIdx := slices.Index(args, "--model")
		if mIdx == -1 {
			t.Fatal("expected --model in args")
		}
		if mIdx+1 >= len(args) || args[mIdx+1] != "gpt-4o" {
			t.Errorf("expected 'gpt-4o' after --model, got %v", args[mIdx:])
		}
	})

	t.Run("empty model override ignored", func(t *testing.T) {
		args := e.buildArgs("/tmp/prompt.md", &EngineOptions{ModelOverride: ""})
		if slices.Contains(args, "--model") {
			t.Error("--model should not be present when ModelOverride is empty")
		}
	})

	t.Run("engine args", func(t *testing.T) {
		args := e.buildArgs("/tmp/prompt.md", &EngineOptions{EngineArgs: []string{"--extra", "value"}})
		if !slices.Contains(args, "--extra") || !slices.Contains(args, "value") {
			t.Errorf("expected engine args in output, got %v", args)
		}
	})

	t.Run("empty engine args ignored", func(t *testing.T) {
		args1 := e.buildArgs("/tmp/prompt.md", &EngineOptions{EngineArgs: []string{}})
		args2 := e.buildArgs("/tmp/prompt.md", nil)
		if len(args1) != len(args2) {
			t.Errorf("empty EngineArgs should not change args: %v vs %v", args1, args2)
		}
	})

	t.Run("nil options", func(t *testing.T) {
		args := e.buildArgs("/tmp/prompt.md", nil)
		if !slices.Contains(args, "-p") {
			t.Error("expected -p flag even with nil options")
		}
		if !slices.Contains(args, "--yolo") {
			t.Error("expected --yolo flag even with nil options")
		}
	})

	t.Run("all options combined", func(t *testing.T) {
		args := e.buildArgs("/tmp/prompt.md", &EngineOptions{
			ModelOverride: "gpt-4o",
			EngineArgs:    []string{"--extra"},
		})
		if !slices.Contains(args, "--yolo") {
			t.Error("expected --yolo")
		}
		if !slices.Contains(args, "--model") {
			t.Error("expected --model")
		}
		if !slices.Contains(args, "--extra") {
			t.Error("expected --extra")
		}
		if !slices.Contains(args, "-p") {
			t.Error("expected -p")
		}

		// Verify order: --yolo, -p <file>, --model, engine args
		yoloIdx := slices.Index(args, "--yolo")
		pIdx := slices.Index(args, "-p")
		modelIdx := slices.Index(args, "--model")
		extraIdx := slices.Index(args, "--extra")
		if yoloIdx > pIdx {
			t.Error("--yolo should come before -p")
		}
		if pIdx > modelIdx {
			t.Error("-p should come before --model")
		}
		if modelIdx > extraIdx {
			t.Error("--model should come before engine args")
		}
	})
}

func TestParseTokenCount(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"73", 73},
		{"100", 100},
		{"17.5k", 17500},
		{"1k", 1000},
		{"2.5K", 2500},
		{"1.5m", 1500000},
		{"2M", 2000000},
		{"0", 0},
		{"0.5k", 500},
		{"", 0},
		{"abc", 0},
		{"  73  ", 73},
		{"  17.5k  ", 17500},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseTokenCount(tt.input)
			if got != tt.want {
				t.Errorf("parseTokenCount(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseTokenCountRounding(t *testing.T) {
	// 11.8k should round to 11800
	got := parseTokenCount("11.8k")
	if got != 11800 {
		t.Errorf("parseTokenCount(\"11.8k\") = %d, want 11800", got)
	}

	// 1.234k should round to 1234
	got = parseTokenCount("1.234k")
	want := int(math.Round(1.234 * 1000))
	if got != want {
		t.Errorf("parseTokenCount(\"1.234k\") = %d, want %d", got, want)
	}
}

func TestParseTokenCounts(t *testing.T) {
	tests := []struct {
		name       string
		output     string
		wantInput  int
		wantOutput int
	}{
		{
			name:       "standard format",
			output:     "gpt-4o       17.5k in, 73 out, 11.8k cached (Est. 1 Premium request)",
			wantInput:  17500,
			wantOutput: 73,
		},
		{
			name:       "large numbers",
			output:     "model-name 1.5m in, 500k out, 200k cached",
			wantInput:  1500000,
			wantOutput: 500000,
		},
		{
			name:       "plain numbers",
			output:     "model 100 in, 50 out, 10 cached",
			wantInput:  100,
			wantOutput: 50,
		},
		{
			name:       "no token line",
			output:     "Some random output without tokens",
			wantInput:  0,
			wantOutput: 0,
		},
		{
			name:       "multiline with token line",
			output:     "Starting...\nProcessing...\ngpt-4o       17.5k in, 73 out, 11.8k cached\nDone.",
			wantInput:  17500,
			wantOutput: 73,
		},
		{
			name:       "empty output",
			output:     "",
			wantInput:  0,
			wantOutput: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotIn, gotOut := parseTokenCounts(tt.output)
			if gotIn != tt.wantInput {
				t.Errorf("inputTokens = %d, want %d", gotIn, tt.wantInput)
			}
			if gotOut != tt.wantOutput {
				t.Errorf("outputTokens = %d, want %d", gotOut, tt.wantOutput)
			}
		})
	}
}

func TestCheckCopilotErrors(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		wantErr string
	}{
		{
			name:    "no authentication",
			output:  "No authentication token found",
			wantErr: "GitHub Copilot CLI is not authenticated. Run 'copilot' and use '/login' to authenticate, or set COPILOT_GITHUB_TOKEN environment variable.",
		},
		{
			name:    "not authenticated",
			output:  "Not authenticated. Please run /login first.",
			wantErr: "GitHub Copilot CLI is not authenticated. Run 'copilot' and use '/login' to authenticate, or set COPILOT_GITHUB_TOKEN environment variable.",
		},
		{
			name:    "authentication required",
			output:  "Authentication required to use this feature",
			wantErr: "GitHub Copilot CLI is not authenticated. Run 'copilot' and use '/login' to authenticate, or set COPILOT_GITHUB_TOKEN environment variable.",
		},
		{
			name:    "please authenticate",
			output:  "Please authenticate before continuing",
			wantErr: "GitHub Copilot CLI is not authenticated. Run 'copilot' and use '/login' to authenticate, or set COPILOT_GITHUB_TOKEN environment variable.",
		},
		{
			name:    "case insensitive",
			output:  "NO AUTHENTICATION found",
			wantErr: "GitHub Copilot CLI is not authenticated. Run 'copilot' and use '/login' to authenticate, or set COPILOT_GITHUB_TOKEN environment variable.",
		},
		{
			name:    "normal output",
			output:  "Here is the implementation of the function...",
			wantErr: "",
		},
		{
			name:    "output containing error in middle",
			output:  "The code handles authentication errors properly.",
			wantErr: "",
		},
		{
			name:    "empty output",
			output:  "",
			wantErr: "",
		},
		{
			name:    "whitespace only",
			output:  "   \n  \t  ",
			wantErr: "",
		},
		{
			name:    "auth error with leading whitespace",
			output:  "  No authentication token found",
			wantErr: "GitHub Copilot CLI is not authenticated. Run 'copilot' and use '/login' to authenticate, or set COPILOT_GITHUB_TOKEN environment variable.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkCopilotErrors(tt.output)
			if got != tt.wantErr {
				t.Errorf("checkCopilotErrors() = %q, want %q", got, tt.wantErr)
			}
		})
	}
}

func TestParseOutput(t *testing.T) {
	tests := []struct {
		name         string
		output       string
		wantResponse string
		wantInput    int
		wantOutput   int
	}{
		{
			name:         "simple text response",
			output:       "Here is the implementation.",
			wantResponse: "Here is the implementation.",
			wantInput:    0,
			wantOutput:   0,
		},
		{
			name: "response with stats section",
			output: strings.Join([]string{
				"Here is the code.",
				"Total usage: 100 tokens",
				"API time: 5s",
				"Total session time: 10s",
				"Total code changes: 5 files",
				"Breakdown by model:",
				"gpt-4o       17.5k in, 73 out, 11.8k cached (Est. 1 Premium request)",
			}, "\n"),
			wantResponse: "Here is the code.",
			wantInput:    17500,
			wantOutput:   73,
		},
		{
			name: "response with interactive prompts filtered",
			output: strings.Join([]string{
				"? Select an option",
				"❯ Option 1",
				"Thinking...",
				"Working on it...",
				"The actual response is here.",
			}, "\n"),
			wantResponse: "The actual response is here.",
			wantInput:    0,
			wantOutput:   0,
		},
		{
			name:         "empty output defaults to Task completed",
			output:       "",
			wantResponse: "Task completed",
			wantInput:    0,
			wantOutput:   0,
		},
		{
			name: "only stats output defaults to Task completed",
			output: strings.Join([]string{
				"Total usage: 100 tokens",
				"Breakdown by model:",
				"gpt-4o       17.5k in, 73 out, 11.8k cached",
			}, "\n"),
			wantResponse: "Task completed",
			wantInput:    17500,
			wantOutput:   73,
		},
		{
			name: "multiline response preserved",
			output: strings.Join([]string{
				"Line 1 of response.",
				"Line 2 of response.",
				"Line 3 of response.",
			}, "\n"),
			wantResponse: "Line 1 of response.\nLine 2 of response.\nLine 3 of response.",
			wantInput:    0,
			wantOutput:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response, inputTokens, outputTokens := parseOutput(tt.output)
			if response != tt.wantResponse {
				t.Errorf("response = %q, want %q", response, tt.wantResponse)
			}
			if inputTokens != tt.wantInput {
				t.Errorf("inputTokens = %d, want %d", inputTokens, tt.wantInput)
			}
			if outputTokens != tt.wantOutput {
				t.Errorf("outputTokens = %d, want %d", outputTokens, tt.wantOutput)
			}
		})
	}
}

func TestCopilotEngineExecuteStreaming(t *testing.T) {
	e := NewCopilotEngine()
	_, err := e.ExecuteStreaming("test", ".", func(string) {}, nil)
	if err != ErrStreamingNotSupported {
		t.Errorf("ExecuteStreaming() error = %v, want ErrStreamingNotSupported", err)
	}
}

func TestCopilotEngineExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	t.Run("success with token counts", func(t *testing.T) {
		cmd := mockClaude(t, strings.Join([]string{
			`echo "Here is the implementation."`,
			`echo "Breakdown by model:"`,
			`echo "gpt-4o       17.5k in, 73 out, 11.8k cached (Est. 1 Premium request)"`,
		}, "\n"))
		e := &CopilotEngine{BaseEngine: BaseEngine{EngineName: "GitHub Copilot", Command: cmd}}

		result, err := e.Execute("test prompt", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "Here is the implementation." {
			t.Errorf("Response = %q, want %q", result.Response, "Here is the implementation.")
		}
		if result.InputTokens != 17500 {
			t.Errorf("InputTokens = %d, want 17500", result.InputTokens)
		}
		if result.OutputTokens != 73 {
			t.Errorf("OutputTokens = %d, want 73", result.OutputTokens)
		}
		if !strings.HasPrefix(result.Cost, "duration:") {
			t.Errorf("Cost = %q, want prefix 'duration:'", result.Cost)
		}
	})

	t.Run("success simple response", func(t *testing.T) {
		cmd := mockClaude(t, `echo "Task completed successfully."`)
		e := &CopilotEngine{BaseEngine: BaseEngine{EngineName: "GitHub Copilot", Command: cmd}}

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
	})

	t.Run("authentication error", func(t *testing.T) {
		cmd := mockClaude(t, `echo "Not authenticated. Please run /login first."`)
		e := &CopilotEngine{BaseEngine: BaseEngine{EngineName: "GitHub Copilot", Command: cmd}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false")
		}
		if !strings.Contains(result.Error, "not authenticated") {
			t.Errorf("Error = %q, want to contain 'not authenticated'", result.Error)
		}
	})

	t.Run("json error in output", func(t *testing.T) {
		cmd := mockClaude(t, `echo '{"type":"error","error":{"message":"Service unavailable"}}'`)
		e := &CopilotEngine{BaseEngine: BaseEngine{EngineName: "GitHub Copilot", Command: cmd}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false")
		}
		if result.Error != "Service unavailable" {
			t.Errorf("Error = %q, want %q", result.Error, "Service unavailable")
		}
	})

	t.Run("non-zero exit code", func(t *testing.T) {
		cmd := mockClaude(t, `echo "Partial output"; exit 1`)
		e := &CopilotEngine{BaseEngine: BaseEngine{EngineName: "GitHub Copilot", Command: cmd}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Success {
			t.Error("Success = true, want false on non-zero exit")
		}
		if result.Response != "Partial output" {
			t.Errorf("Response = %q, want %q", result.Response, "Partial output")
		}
		if result.Error == "" {
			t.Error("Error should be set on non-zero exit")
		}
	})

	t.Run("nonexistent command", func(t *testing.T) {
		e := &CopilotEngine{BaseEngine: BaseEngine{EngineName: "GitHub Copilot", Command: "nonexistent_command_xyz_12345"}}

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

	t.Run("filters interactive prompts and stats", func(t *testing.T) {
		cmd := mockClaude(t, strings.Join([]string{
			`echo "? Choose option"`,
			`echo "❯ Option A"`,
			`echo "Thinking..."`,
			`echo "Working on it..."`,
			`echo "The real response."`,
			`echo "Total usage: 100"`,
			`echo "API time: 5s"`,
			`echo "Total session time: 10s"`,
			`echo "Total code changes: 3"`,
			`echo "Breakdown by model:"`,
			`echo "gpt-4o       1k in, 50 out, 500 cached"`,
		}, "\n"))
		e := &CopilotEngine{BaseEngine: BaseEngine{EngineName: "GitHub Copilot", Command: cmd}}

		result, err := e.Execute("test", ".", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Success {
			t.Errorf("Success = false, want true. Error: %s", result.Error)
		}
		if result.Response != "The real response." {
			t.Errorf("Response = %q, want %q", result.Response, "The real response.")
		}
		if result.InputTokens != 1000 {
			t.Errorf("InputTokens = %d, want 1000", result.InputTokens)
		}
		if result.OutputTokens != 50 {
			t.Errorf("OutputTokens = %d, want 50", result.OutputTokens)
		}
	})

	t.Run("empty output returns Task completed", func(t *testing.T) {
		cmd := mockClaude(t, `true`)
		e := &CopilotEngine{BaseEngine: BaseEngine{EngineName: "GitHub Copilot", Command: cmd}}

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
