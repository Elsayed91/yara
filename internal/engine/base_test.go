package engine

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCommandExists(t *testing.T) {
	// "go" should always be available in a Go test environment
	if !CommandExists("go") {
		t.Error("CommandExists(\"go\") = false, want true")
	}

	if CommandExists("nonexistent_command_xyz_12345") {
		t.Error("CommandExists(\"nonexistent_command_xyz_12345\") = true, want false")
	}
}

func TestBaseEngine(t *testing.T) {
	b := &BaseEngine{EngineName: "test-engine", Command: "go"}

	if b.Name() != "test-engine" {
		t.Errorf("Name() = %q, want %q", b.Name(), "test-engine")
	}
	if b.CLICommand() != "go" {
		t.Errorf("CLICommand() = %q, want %q", b.CLICommand(), "go")
	}

	avail, err := b.IsAvailable()
	if err != nil {
		t.Fatalf("IsAvailable() error: %v", err)
	}
	if !avail {
		t.Error("IsAvailable() = false for 'go', want true")
	}

	b2 := &BaseEngine{EngineName: "missing", Command: "nonexistent_xyz"}
	avail2, err := b2.IsAvailable()
	if err != nil {
		t.Fatalf("IsAvailable() error: %v", err)
	}
	if avail2 {
		t.Error("IsAvailable() = true for nonexistent command, want false")
	}
}

func TestExecCommand(t *testing.T) {
	t.Run("echo", func(t *testing.T) {
		result := ExecCommand("echo", []string{"hello world"}, ".", nil, "", "")
		if result.ExitCode != 0 {
			t.Errorf("ExitCode = %d, want 0", result.ExitCode)
		}
		if got := strings.TrimSpace(result.Stdout); got != "hello world" {
			t.Errorf("Stdout = %q, want %q", got, "hello world")
		}
	})

	t.Run("stdin piping", func(t *testing.T) {
		result := ExecCommand("cat", nil, ".", nil, "piped input", "")
		if result.ExitCode != 0 {
			t.Errorf("ExitCode = %d, want 0", result.ExitCode)
		}
		if got := strings.TrimSpace(result.Stdout); got != "piped input" {
			t.Errorf("Stdout = %q, want %q", got, "piped input")
		}
	})

	t.Run("non-zero exit", func(t *testing.T) {
		result := ExecCommand("sh", []string{"-c", "exit 42"}, ".", nil, "", "")
		if result.ExitCode != 42 {
			t.Errorf("ExitCode = %d, want 42", result.ExitCode)
		}
	})

	t.Run("stderr capture", func(t *testing.T) {
		result := ExecCommand("sh", []string{"-c", "echo error >&2"}, ".", nil, "", "")
		if !strings.Contains(result.Stderr, "error") {
			t.Errorf("Stderr = %q, want to contain %q", result.Stderr, "error")
		}
	})

	t.Run("nonexistent command", func(t *testing.T) {
		result := ExecCommand("nonexistent_command_xyz_12345", nil, ".", nil, "", "")
		if result.ExitCode != 1 {
			t.Errorf("ExitCode = %d, want 1", result.ExitCode)
		}
		if !strings.Contains(result.Stderr, "Spawn error:") {
			t.Errorf("Stderr = %q, want to contain 'Spawn error:'", result.Stderr)
		}
	})

	t.Run("custom env", func(t *testing.T) {
		result := ExecCommand("sh", []string{"-c", "echo $TEST_VAR"}, ".", map[string]string{"TEST_VAR": "hello"}, "", "")
		if got := strings.TrimSpace(result.Stdout); got != "hello" {
			t.Errorf("Stdout = %q, want %q", got, "hello")
		}
	})
}

func TestExecCommandStreaming(t *testing.T) {
	t.Run("line by line", func(t *testing.T) {
		var mu sync.Mutex
		var lines []string
		exitCode := ExecCommandStreaming(
			"sh", []string{"-c", "echo line1; echo line2; echo line3"},
			".",
			func(line string) {
				mu.Lock()
				lines = append(lines, line)
				mu.Unlock()
			},
			nil, "", "",
		)
		if exitCode != 0 {
			t.Errorf("exitCode = %d, want 0", exitCode)
		}
		if len(lines) != 3 {
			t.Fatalf("got %d lines, want 3: %v", len(lines), lines)
		}
		for i, want := range []string{"line1", "line2", "line3"} {
			if lines[i] != want {
				t.Errorf("lines[%d] = %q, want %q", i, lines[i], want)
			}
		}
	})

	t.Run("stdin piping", func(t *testing.T) {
		var mu sync.Mutex
		var lines []string
		exitCode := ExecCommandStreaming(
			"cat", nil, ".",
			func(line string) {
				mu.Lock()
				lines = append(lines, line)
				mu.Unlock()
			},
			nil, "streamed input", "",
		)
		if exitCode != 0 {
			t.Errorf("exitCode = %d, want 0", exitCode)
		}
		if len(lines) != 1 || lines[0] != "streamed input" {
			t.Errorf("lines = %v, want [\"streamed input\"]", lines)
		}
	})

	t.Run("nonexistent command", func(t *testing.T) {
		var mu sync.Mutex
		var lines []string
		exitCode := ExecCommandStreaming(
			"nonexistent_command_xyz_12345", nil, ".",
			func(line string) {
				mu.Lock()
				lines = append(lines, line)
				mu.Unlock()
			},
			nil, "", "",
		)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, want 1", exitCode)
		}
		if len(lines) == 0 || !strings.Contains(lines[0], "Spawn error:") {
			t.Errorf("expected spawn error line, got %v", lines)
		}
	})

	t.Run("skips empty lines", func(t *testing.T) {
		var mu sync.Mutex
		var lines []string
		ExecCommandStreaming(
			"sh", []string{"-c", "echo a; echo ''; echo b"},
			".",
			func(line string) {
				mu.Lock()
				lines = append(lines, line)
				mu.Unlock()
			},
			nil, "", "",
		)
		if len(lines) != 2 {
			t.Errorf("got %d lines, want 2 (empty lines skipped): %v", len(lines), lines)
		}
	})
}

// TestExecCommandStreamingLargeLine guards against the scanner deadlock: a
// stream line larger than the buffer cap used to make Scan() return false
// without draining the pipe, so the child blocked on write() and Wait()
// hung until the idle timeout. It also checks that raising the cap actually
// lets legitimately large NDJSON lines through.
func TestExecCommandStreamingLargeLine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh/head/tr, not available on windows")
	}

	genLine := func(n int) []string {
		return []string{"-c", fmt.Sprintf("head -c %d /dev/zero | tr '\\000' A; echo; echo END", n)}
	}

	t.Run("line under new buffer cap is delivered", func(t *testing.T) {
		const n = 8 * 1024 * 1024 // over the old 1MB cap, under the new 16MB cap
		var mu sync.Mutex
		var lines []string
		exitCode := ExecCommandStreaming(
			"sh", genLine(n), ".",
			func(line string) {
				mu.Lock()
				lines = append(lines, line)
				mu.Unlock()
			},
			nil, "", "",
		)
		if exitCode != 0 {
			t.Fatalf("exitCode = %d, want 0", exitCode)
		}
		if len(lines) != 2 {
			t.Fatalf("got %d lines, want 2: lens=%v", len(lines), func() []int {
				var l []int
				for _, s := range lines {
					l = append(l, len(s))
				}
				return l
			}())
		}
		if len(lines[0]) != n {
			t.Errorf("large line length = %d, want %d", len(lines[0]), n)
		}
		if lines[1] != "END" {
			t.Errorf("second line = %q, want END", lines[1])
		}
	})

	t.Run("line over buffer cap drains instead of deadlocking", func(t *testing.T) {
		const n = 20 * 1024 * 1024 // over the new 16MB cap
		done := make(chan int, 1)
		go func() {
			exitCode := ExecCommandStreaming(
				"sh", genLine(n), ".",
				func(string) {},
				nil, "", "",
			)
			done <- exitCode
		}()
		select {
		case exitCode := <-done:
			if exitCode != 0 {
				t.Errorf("exitCode = %d, want 0", exitCode)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("ExecCommandStreaming deadlocked on an oversized line")
		}
	})
}

func TestParseStreamJsonResult(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantResponse string
		wantInput    int
		wantOutput   int
	}{
		{
			name:         "empty input",
			input:        "",
			wantResponse: "Task completed",
		},
		{
			name:         "no result line",
			input:        `{"type":"content","text":"hello"}`,
			wantResponse: "Task completed",
		},
		{
			name:         "result with response and tokens",
			input:        `{"type":"result","result":"Done implementing","usage":{"input_tokens":1000,"output_tokens":500}}`,
			wantResponse: "Done implementing",
			wantInput:    1000,
			wantOutput:   500,
		},
		{
			name:         "result with empty response defaults",
			input:        `{"type":"result","result":"","usage":{"input_tokens":100,"output_tokens":50}}`,
			wantResponse: "Task completed",
			wantInput:    100,
			wantOutput:   50,
		},
		{
			name:         "multiple lines last wins",
			input:        "{\"type\":\"content\",\"text\":\"working\"}\n{\"type\":\"result\",\"result\":\"First\"}\n{\"type\":\"result\",\"result\":\"Second\",\"usage\":{\"input_tokens\":200,\"output_tokens\":100}}",
			wantResponse: "Second",
			wantInput:    200,
			wantOutput:   100,
		},
		{
			name:         "non-JSON lines ignored",
			input:        "not json\n{\"type\":\"result\",\"result\":\"OK\"}\nalso not json",
			wantResponse: "OK",
		},
		{
			name:         "result without usage",
			input:        `{"type":"result","result":"Done"}`,
			wantResponse: "Done",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseStreamJsonResult(tt.input)
			if got.Response != tt.wantResponse {
				t.Errorf("Response = %q, want %q", got.Response, tt.wantResponse)
			}
			if got.InputTokens != tt.wantInput {
				t.Errorf("InputTokens = %d, want %d", got.InputTokens, tt.wantInput)
			}
			if got.OutputTokens != tt.wantOutput {
				t.Errorf("OutputTokens = %d, want %d", got.OutputTokens, tt.wantOutput)
			}
		})
	}
}

func TestCheckForErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no errors",
			input: `{"type":"result","result":"OK"}`,
			want:  "",
		},
		{
			name:  "error with error.message",
			input: `{"type":"error","error":{"message":"Rate limit exceeded"}}`,
			want:  "Rate limit exceeded",
		},
		{
			name:  "error with top-level message",
			input: `{"type":"error","message":"Something went wrong"}`,
			want:  "Something went wrong",
		},
		{
			name:  "error with no message",
			input: `{"type":"error"}`,
			want:  "Unknown error",
		},
		{
			name:  "empty input",
			input: "",
			want:  "",
		},
		{
			name:  "first error wins",
			input: "{\"type\":\"error\",\"message\":\"first\"}\n{\"type\":\"error\",\"message\":\"second\"}",
			want:  "first",
		},
		{
			name:  "result line with is_error surfaces usage limit text",
			input: `{"type":"result","subtype":"error_during_execution","is_error":true,"result":"Claude AI usage limit reached|1718000000"}`,
			want:  "Claude AI usage limit reached|1718000000",
		},
		{
			name:  "result line with is_error and no text falls back to subtype",
			input: `{"type":"result","subtype":"error_during_execution","is_error":true}`,
			want:  "error_during_execution",
		},
		{
			name:  "successful result line is not an error",
			input: `{"type":"result","subtype":"success","is_error":false,"result":"All done"}`,
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckForErrors(tt.input)
			if got != tt.want {
				t.Errorf("CheckForErrors() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractAuthenticationError(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no auth error",
			input: `{"type":"error","error":{"message":"Rate limit exceeded"}}`,
			want:  "",
		},
		{
			name:  "auth error via type=error",
			input: `{"type":"error","error":{"message":"Invalid API key provided"}}`,
			want:  "Invalid API key provided",
		},
		{
			name:  "auth error via is_error",
			input: `{"is_error":true,"message":"Not authenticated"}`,
			want:  "Not authenticated",
		},
		{
			name:  "auth error via error=authentication_failed",
			input: `{"error":"authentication_failed","result":"Unauthorized access"}`,
			want:  "Unauthorized access",
		},
		{
			name:  "auth error from content array",
			input: `{"type":"error","message":{"content":[{"type":"text","text":"Authentication failed: unauthorized"}]}}`,
			want:  "Authentication failed: unauthorized",
		},
		{
			name:  "non-auth error type=error",
			input: `{"type":"error","error":{"message":"File not found"}}`,
			want:  "",
		},
		{
			name:  "empty input",
			input: "",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractAuthenticationError(tt.input)
			if got != tt.want {
				t.Errorf("ExtractAuthenticationError() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFormatCommandError(t *testing.T) {
	tests := []struct {
		name     string
		exitCode int
		output   string
		want     string
	}{
		{
			name:     "empty output",
			exitCode: 1,
			output:   "",
			want:     "Command failed with exit code 1",
		},
		{
			name:     "whitespace only",
			exitCode: 1,
			output:   "   \n  ",
			want:     "Command failed with exit code 1",
		},
		{
			name:     "auth error shortcut",
			exitCode: 1,
			output:   `{"type":"error","error":{"message":"Invalid API key"}}`,
			want:     "Invalid API key",
		},
		{
			name:     "stream json error",
			exitCode: 1,
			output:   `{"type":"error","error":{"message":"Model overloaded"}}`,
			want:     "Command failed with exit code 1: Model overloaded",
		},
		{
			name:     "stream json result with exit code preserves result text",
			exitCode: 1,
			output:   `{"type":"result","result":"Done"}`,
			want:     "Command failed with exit code 1: Done",
		},
		{
			name:     "stream json result preserves usage limit text",
			exitCode: 1,
			output:   `{"type":"result","subtype":"error_during_execution","is_error":true,"result":"Claude AI usage limit reached|1718000000"}`,
			want:     "Command failed with exit code 1: Claude AI usage limit reached|1718000000",
		},
		{
			name:     "plain text short",
			exitCode: 2,
			output:   "error: file not found",
			want:     "Command failed with exit code 2. Output:\nerror: file not found",
		},
		{
			name:     "plain text long truncated to 5 lines",
			exitCode: 1,
			output:   "line1\nline2\nline3\nline4\nline5\nline6\nline7",
			want:     "Command failed with exit code 1. Output:\nline3\nline4\nline5\nline6\nline7",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatCommandError(tt.exitCode, tt.output)
			if got != tt.want {
				t.Errorf("FormatCommandError() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDetectStepFromOutput(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{name: "non-JSON", line: "plain text", want: ""},
		{name: "invalid JSON", line: "{not valid}", want: ""},
		{name: "read tool", line: `{"tool":"Read","file_path":"/src/main.go"}`, want: "Reading code"},
		{name: "glob tool", line: `{"tool":"Glob","path":"src"}`, want: "Reading code"},
		{name: "grep tool", line: `{"tool":"Grep","pattern":"TODO"}`, want: "Reading code"},
		{name: "write tool", line: `{"tool":"Write","file_path":"/src/main.go"}`, want: "Implementing"},
		{name: "edit tool", line: `{"tool":"Edit","file_path":"/src/main.go"}`, want: "Implementing"},
		{name: "write test file", line: `{"tool":"Write","file_path":"/src/main_test.go"}`, want: "Writing tests"},
		{name: "write spec file", line: `{"tool":"Write","file_path":"/src/app.spec.ts"}`, want: "Writing tests"},
		{name: "git commit command", line: `{"command":"git commit -m 'fix'"}`, want: "Committing"},
		{name: "git add command", line: `{"command":"git add ."}`, want: "Staging"},
		{name: "eslint", line: `{"command":"eslint src/"}`, want: "Linting"},
		{name: "biome", line: `{"command":"biome check"}`, want: "Linting"},
		{name: "vitest", line: `{"command":"vitest run"}`, want: "Testing"},
		{name: "go test", line: `{"command":"go test ./..."}`, want: "Testing"},
		{name: "pytest", line: `{"command":"pytest tests/"}`, want: "Testing"},
		{name: "git commit description", line: `{"description":"git commit changes"}`, want: "Committing"},
		{name: "git add description", line: `{"description":"git add files"}`, want: "Staging"},
		{name: "tool via name field", line: `{"name":"Read","path":"/file"}`, want: "Reading code"},
		{name: "tool via tool_name field", line: `{"tool_name":"Write","file_path":"/file.go"}`, want: "Implementing"},
		{name: "no matching pattern", line: `{"type":"content","text":"thinking"}`, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectStepFromOutput(tt.line)
			if got != tt.want {
				t.Errorf("DetectStepFromOutput() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsRetryableError(t *testing.T) {
	retryable := []string{
		"Rate limit exceeded",
		"rate_limit_error: too many requests",
		"You've hit your limit",
		"Quota exceeded",
		"Too many requests",
		"HTTP 429 error",
		"Request timeout",
		"Network error occurred",
		"Connection refused",
		"ECONNRESET",
		"ETIMEDOUT",
		"ENOTFOUND",
		"Server overloaded",
	}
	for _, msg := range retryable {
		if !IsRetryableError(msg) {
			t.Errorf("IsRetryableError(%q) = false, want true", msg)
		}
	}

	nonRetryable := []string{
		"Invalid API key",
		"Command not found",
		"File not found",
		"Syntax error",
	}
	for _, msg := range nonRetryable {
		if IsRetryableError(msg) {
			t.Errorf("IsRetryableError(%q) = true, want false", msg)
		}
	}
}

func TestIsQuotaError(t *testing.T) {
	quota := []string{
		"Rate limit exceeded",
		"rate_limit_error: too many requests",
		"You've hit your limit",
		"5-hour usage limit reached",
		"Quota exceeded",
		"Too many requests",
		"HTTP 429 error",
	}
	for _, msg := range quota {
		if !IsQuotaError(msg) {
			t.Errorf("IsQuotaError(%q) = false, want true", msg)
		}
	}

	// Transient errors are retryable but NOT quota errors — they must keep
	// bounded retry semantics even when quota-wait is enabled.
	nonQuota := []string{
		"Request timeout",
		"Network error occurred",
		"Connection refused",
		"ECONNRESET",
		"ETIMEDOUT",
		"ENOTFOUND",
		"Server overloaded",
		"Invalid API key",
		"Command not found",
	}
	for _, msg := range nonQuota {
		if IsQuotaError(msg) {
			t.Errorf("IsQuotaError(%q) = true, want false", msg)
		}
	}
}

func TestIsFatalError(t *testing.T) {
	fatal := []string{
		"Not authenticated",
		"No authentication token provided",
		"Authentication failed",
		"Invalid token provided",
		"Invalid API key",
		"Invalid api-key",
		"Unauthorized",
		"HTTP 401 error",
		"HTTP 403 error",
		"Command not found: claude",
		"CLI not installed",
		"'claude' is not recognized",
	}
	for _, msg := range fatal {
		if !IsFatalError(msg) {
			t.Errorf("IsFatalError(%q) = false, want true", msg)
		}
	}

	nonFatal := []string{
		"Rate limit exceeded",
		"File not found",
		"Syntax error",
		"Timeout",
	}
	for _, msg := range nonFatal {
		if IsFatalError(msg) {
			t.Errorf("IsFatalError(%q) = true, want false", msg)
		}
	}
}

func TestIsTestFile(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"src/main_test.go", true},
		{"src/app.test.ts", true},
		{"src/app.spec.js", true},
		{"src/__tests__/util.ts", true},
		{"src/main.go", false},
		{"src/app.ts", false},
		{"src/test_utils.go", false},
	}
	for _, tt := range tests {
		if got := isTestFile(tt.path); got != tt.want {
			t.Errorf("isTestFile(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestSplitNonEmpty(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"", 0},
		{"a\nb\nc", 3},
		{"a\n\nb\n\n", 2},
		{"\n\n\n", 0},
	}
	for _, tt := range tests {
		got := splitNonEmpty(tt.input)
		if len(got) != tt.want {
			t.Errorf("splitNonEmpty(%q) = %d items, want %d", tt.input, len(got), tt.want)
		}
	}
}

func TestMapToEnvSlice(t *testing.T) {
	env := map[string]string{"A": "1", "B": "2"}
	got := mapToEnvSlice(env)
	if len(got) != 2 {
		t.Fatalf("mapToEnvSlice returned %d items, want 2", len(got))
	}
	found := map[string]bool{}
	for _, s := range got {
		found[s] = true
	}
	if !found["A=1"] || !found["B=2"] {
		t.Errorf("mapToEnvSlice = %v, want [A=1, B=2]", got)
	}
}

func TestExecCommandOnPlatform(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific tests on Windows")
	}

	// Test working directory
	result := ExecCommand("pwd", nil, "/tmp", nil, "", "")
	if result.ExitCode != 0 {
		t.Errorf("ExitCode = %d, want 0", result.ExitCode)
	}
	if got := strings.TrimSpace(result.Stdout); got != "/tmp" && !strings.HasPrefix(got, "/private/tmp") {
		t.Errorf("pwd in /tmp = %q", got)
	}
}

func TestFormatCommandErrorEdgeCases(t *testing.T) {
	// Stream JSON with no error or result — just generic failure
	got := FormatCommandError(1, `{"type":"content","text":"working"}`)
	want := "Command failed with exit code 1"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// Stream JSON error with message field (no error.message)
	got = FormatCommandError(1, `{"type":"error","message":"Overloaded"}`)
	want = "Command failed with exit code 1: Overloaded"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestIsAuthenticationMessage(t *testing.T) {
	tests := []struct {
		msg  string
		want bool
	}{
		{"invalid api key", true},
		{"authentication required", true},
		{"not authenticated", true},
		{"unauthorized access", true},
		{"please visit /login", true},
		{"file not found", false},
		{"rate limit exceeded", false},
	}
	for _, tt := range tests {
		if got := isAuthenticationMessage(tt.msg); got != tt.want {
			t.Errorf("isAuthenticationMessage(%q) = %v, want %v", tt.msg, got, tt.want)
		}
	}
}

func TestParseStreamJsonResultNoUsage(t *testing.T) {
	input := `{"type":"result","result":"All done"}`
	got := ParseStreamJsonResult(input)
	if got.Response != "All done" {
		t.Errorf("Response = %q, want %q", got.Response, "All done")
	}
	if got.InputTokens != 0 || got.OutputTokens != 0 {
		t.Errorf("Tokens = (%d, %d), want (0, 0)", got.InputTokens, got.OutputTokens)
	}
}

func TestExtractAuthenticationErrorContentArray(t *testing.T) {
	// Test the content array path with multiple items
	input := `{"type":"error","message":{"content":[{"type":"image","url":"x"},{"type":"text","text":"Not authenticated: please login"}]}}`
	got := ExtractAuthenticationError(input)
	if got != "Not authenticated: please login" {
		t.Errorf("got %q, want %q", got, "Not authenticated: please login")
	}
}

func TestDetectStepPriority(t *testing.T) {
	// Read operation takes priority even if path contains test
	line := `{"tool":"Read","file_path":"/src/__tests__/main.test.ts"}`
	got := DetectStepFromOutput(line)
	if got != "Reading code" {
		t.Errorf("got %q, want %q (read should take priority over test file)", got, "Reading code")
	}
}

func TestExecCommandStreamingWithEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific test on Windows")
	}

	var mu sync.Mutex
	var lines []string
	exitCode := ExecCommandStreaming(
		"sh", []string{"-c", "echo $MY_VAR"},
		".",
		func(line string) {
			mu.Lock()
			lines = append(lines, line)
			mu.Unlock()
		},
		map[string]string{"MY_VAR": "test_value"}, "", "",
	)
	if exitCode != 0 {
		t.Errorf("exitCode = %d, want 0", exitCode)
	}
	if len(lines) != 1 || lines[0] != "test_value" {
		t.Errorf("lines = %v, want [\"test_value\"]", lines)
	}
}

func TestCheckForErrorsIgnoresNonJSON(t *testing.T) {
	input := "Starting process...\nLoading config...\n{\"type\":\"result\",\"result\":\"OK\"}"
	got := CheckForErrors(input)
	if got != "" {
		t.Errorf("CheckForErrors() = %q, want empty (no error lines)", got)
	}
}

func TestIsRetryableErrorCaseSensitivity(t *testing.T) {
	// Case-insensitive patterns
	if !IsRetryableError("RATE LIMIT exceeded") {
		t.Error("should match 'rate limit' case-insensitively")
	}
	if !IsRetryableError("Connection Reset") {
		t.Error("should match 'connection' case-insensitively")
	}

	// Case-sensitive patterns
	if IsRetryableError("econnreset") {
		t.Error("ECONNRESET should be case-sensitive")
	}
	if IsRetryableError("etimedout") {
		t.Error("ETIMEDOUT should be case-sensitive")
	}
}

func TestIsFatalErrorPatterns(t *testing.T) {
	// Word boundary for status codes
	if IsFatalError("port 4013 is in use") {
		t.Error("4013 should NOT match \\b401\\b")
	}
	if !IsFatalError("HTTP error 401") {
		t.Error("401 should match as fatal")
	}

	// invalid.*api.?key pattern
	if !IsFatalError("invalid apikey provided") {
		t.Error("should match invalid.*api.?key")
	}
	if !IsFatalError("invalid api key") {
		t.Error("should match invalid.*api.?key")
	}

	// invalid.*token pattern
	if !IsFatalError("invalid access token") {
		t.Error("should match invalid.*token")
	}
}

func TestExecCommandStreamingExitCode(t *testing.T) {
	exitCode := ExecCommandStreaming(
		"sh", []string{"-c", "exit 42"},
		".",
		func(string) {},
		nil, "", "",
	)
	if exitCode != 42 {
		t.Errorf("exitCode = %d, want 42", exitCode)
	}
}

func TestParseStreamJsonResultTokenReset(t *testing.T) {
	// When a second result line has no usage, tokens should reset to 0 (matching TS behavior)
	input := "{\"type\":\"result\",\"result\":\"First\",\"usage\":{\"input_tokens\":100,\"output_tokens\":50}}\n{\"type\":\"result\",\"result\":\"Second\"}"
	got := ParseStreamJsonResult(input)
	if got.Response != "Second" {
		t.Errorf("Response = %q, want %q", got.Response, "Second")
	}
	if got.InputTokens != 0 || got.OutputTokens != 0 {
		t.Errorf("Tokens = (%d, %d), want (0, 0) — second result line should reset tokens", got.InputTokens, got.OutputTokens)
	}
}

func TestFormatCommandErrorMultipleStreamLines(t *testing.T) {
	// Multiple stream-json lines, error is not the last
	input := fmt.Sprintf("%s\n%s\n%s",
		`{"type":"content","text":"working"}`,
		`{"type":"error","error":{"message":"Rate limited"}}`,
		`{"type":"content","text":"more work"}`,
	)
	got := FormatCommandError(1, input)
	// Scans from end, so it should find the error
	want := "Command failed with exit code 1: Rate limited"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Regression: when stream-json init line is present but the provider prints
// the quota message as plain text (no type=error/type=result envelope), the
// plain-text output must survive so IsQuotaError can match "hit your limit".
func TestFormatCommandErrorStreamJsonWithPlainTextQuota(t *testing.T) {
	input := fmt.Sprintf("%s\n%s",
		`{"type":"system","subtype":"init","session_id":"abc"}`,
		`You've hit your limit · resets 2am (Africa/Cairo)`,
	)
	got := FormatCommandError(1, input)
	if !strings.Contains(got, "hit your limit") {
		t.Errorf("expected error to preserve quota text, got %q", got)
	}
	if !IsQuotaError(got) {
		t.Errorf("IsQuotaError(%q) = false, want true", got)
	}
}

func TestMonitorHelperID(t *testing.T) {
	tests := []struct {
		name    string
		options *EngineOptions
		want    string
	}{
		{"nil options", nil, ""},
		{"empty ID", &EngineOptions{}, ""},
		{"with ID", &EngineOptions{MonitorAgentID: "agent-1"}, "agent-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := monitorID(tt.options)
			if got != tt.want {
				t.Errorf("monitorID() = %q, want %q", got, tt.want)
			}
		})
	}
}
