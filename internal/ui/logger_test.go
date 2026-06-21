package ui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/fatih/color"
)

func init() {
	// Disable color output in tests for predictable assertions.
	color.NoColor = true
}

// captureStdout captures stdout output during fn execution.
func captureStdout(fn func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	fn()

	_ = w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String()
}

// captureStderr captures stderr output during fn execution.
func captureStderr(fn func()) string {
	old := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w

	fn()

	_ = w.Close()
	os.Stderr = old

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String()
}

func TestSetVerbose(t *testing.T) {
	// Default should be false
	verboseMode = false

	out := captureStdout(func() {
		LogDebug("should not print")
	})
	if out != "" {
		t.Errorf("expected no output when verbose is false, got %q", out)
	}

	SetVerbose(true)
	out = captureStdout(func() {
		LogDebug("visible")
	})
	if !strings.Contains(out, "[DEBUG]") {
		t.Errorf("expected [DEBUG] prefix when verbose is true, got %q", out)
	}
	if !strings.Contains(out, "visible") {
		t.Errorf("expected message 'visible', got %q", out)
	}

	// Reset
	SetVerbose(false)
}

func TestLogInfo(t *testing.T) {
	out := captureStdout(func() {
		LogInfo("hello", "world")
	})
	if !strings.Contains(out, "[INFO]") {
		t.Errorf("expected [INFO] prefix, got %q", out)
	}
	if !strings.Contains(out, "hello") || !strings.Contains(out, "world") {
		t.Errorf("expected message args, got %q", out)
	}
}

func TestLogSuccess(t *testing.T) {
	out := captureStdout(func() {
		LogSuccess("done")
	})
	if !strings.Contains(out, "[OK]") {
		t.Errorf("expected [OK] prefix, got %q", out)
	}
	if !strings.Contains(out, "done") {
		t.Errorf("expected message 'done', got %q", out)
	}
}

func TestLogWarn(t *testing.T) {
	out := captureStdout(func() {
		LogWarn("careful")
	})
	if !strings.Contains(out, "[WARN]") {
		t.Errorf("expected [WARN] prefix, got %q", out)
	}
	if !strings.Contains(out, "careful") {
		t.Errorf("expected message 'careful', got %q", out)
	}
}

func TestLogError(t *testing.T) {
	out := captureStderr(func() {
		LogError("fail")
	})
	if !strings.Contains(out, "[ERROR]") {
		t.Errorf("expected [ERROR] prefix, got %q", out)
	}
	if !strings.Contains(out, "fail") {
		t.Errorf("expected message 'fail', got %q", out)
	}
}

func TestLogDebug(t *testing.T) {
	verboseMode = false
	out := captureStdout(func() {
		LogDebug("hidden")
	})
	if out != "" {
		t.Errorf("expected no output when verbose=false, got %q", out)
	}

	verboseMode = true
	out = captureStdout(func() {
		LogDebug("shown")
	})
	if !strings.Contains(out, "[DEBUG]") {
		t.Errorf("expected [DEBUG] prefix, got %q", out)
	}
	if !strings.Contains(out, "shown") {
		t.Errorf("expected message 'shown', got %q", out)
	}
	verboseMode = false
}

func TestFormatTask(t *testing.T) {
	tests := []struct {
		task   string
		maxLen int
		want   string
	}{
		{"short", 40, "short"},
		{"exactly forty characters long!!!!!!!!!!", 40, "exactly forty characters long!!!!!!!!!!"},
		{"this is a very long task name that should be truncated", 40, "this is a very long task name that sh..."},
		{"abc", 3, "abc"},
		{"abcd", 3, "..."},
		{"hello", 0, "hello"}, // 0 defaults to 40
		{"a]very long string exceeding default", 0, "a]very long string exceeding default"}, // under 40 with default
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s/%d", tt.task, tt.maxLen), func(t *testing.T) {
			got := FormatTask(tt.task, tt.maxLen)
			if got != tt.want {
				t.Errorf("FormatTask(%q, %d) = %q, want %q", tt.task, tt.maxLen, got, tt.want)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		ms   int64
		want string
	}{
		{0, "0ms"},
		{500, "500ms"},
		{999, "999ms"},
		{1000, "1s"},
		{5000, "5s"},
		{59000, "59s"},
		{60000, "1m 0s"},
		{90000, "1m 30s"},
		{150000, "2m 30s"},
		{3600000, "60m 0s"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dms", tt.ms), func(t *testing.T) {
			got := FormatDuration(tt.ms)
			if got != tt.want {
				t.Errorf("FormatDuration(%d) = %q, want %q", tt.ms, got, tt.want)
			}
		})
	}
}

func TestFormatTokens(t *testing.T) {
	tests := []struct {
		input  int
		output int
		want   string
	}{
		{0, 0, ""},
		{1000, 500, "(1,000 in / 500 out)"},
		{100, 50, "(100 in / 50 out)"},
		{1234567, 89, "(1,234,567 in / 89 out)"},
		{0, 1, "(0 in / 1 out)"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d/%d", tt.input, tt.output), func(t *testing.T) {
			got := FormatTokens(tt.input, tt.output)
			if got != tt.want {
				t.Errorf("FormatTokens(%d, %d) = %q, want %q", tt.input, tt.output, got, tt.want)
			}
		})
	}
}

func TestFormatNumber(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, "0"},
		{1, "1"},
		{999, "999"},
		{1000, "1,000"},
		{1234567, "1,234,567"},
		{10000000, "10,000,000"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d", tt.n), func(t *testing.T) {
			got := formatNumber(tt.n)
			if got != tt.want {
				t.Errorf("formatNumber(%d) = %q, want %q", tt.n, got, tt.want)
			}
		})
	}
}
