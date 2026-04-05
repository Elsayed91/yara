package ui

import (
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
)

var verboseMode bool

// SetVerbose sets verbose mode for debug logging.
func SetVerbose(verbose bool) {
	verboseMode = verbose
}

// LogInfo prints an info message to stdout with a blue [INFO] prefix.
func LogInfo(args ...any) {
	prefix := color.BlueString("[INFO]")
	fmt.Println(append([]any{prefix}, args...)...)
}

// LogSuccess prints a success message to stdout with a green [OK] prefix.
func LogSuccess(args ...any) {
	prefix := color.GreenString("[OK]")
	fmt.Println(append([]any{prefix}, args...)...)
}

// LogWarn prints a warning message to stdout with a yellow [WARN] prefix.
func LogWarn(args ...any) {
	prefix := color.YellowString("[WARN]")
	fmt.Println(append([]any{prefix}, args...)...)
}

// LogError prints an error message to stderr with a red [ERROR] prefix.
func LogError(args ...any) {
	prefix := color.RedString("[ERROR]")
	fmt.Fprintln(os.Stderr, append([]any{prefix}, args...)...)
}

// LogDebug prints a debug message to stdout with a dim [DEBUG] prefix.
// Only prints when verbose mode is enabled.
func LogDebug(args ...any) {
	if verboseMode {
		dim := color.New(color.Faint)
		prefix := dim.Sprint("[DEBUG]")
		fmt.Println(append([]any{prefix}, args...)...)
	}
}

// FormatTask truncates a task name for display if it exceeds maxLen.
func FormatTask(task string, maxLen int) string {
	if maxLen <= 0 {
		maxLen = 40
	}
	if len(task) <= maxLen {
		return task
	}
	return task[:maxLen-3] + "..."
}

// FormatDuration formats a duration in milliseconds to a human-readable string.
func FormatDuration(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	secs := ms / 1000
	mins := secs / 60
	remainingSecs := secs % 60
	if mins == 0 {
		return fmt.Sprintf("%ds", secs)
	}
	return fmt.Sprintf("%dm %ds", mins, remainingSecs)
}

// FormatTokens formats input/output token counts as a dim string.
// Returns an empty string if total tokens is zero.
func FormatTokens(input, output int) string {
	total := input + output
	if total == 0 {
		return ""
	}
	dim := color.New(color.Faint)
	return dim.Sprintf("(%s in / %s out)", formatNumber(input), formatNumber(output))
}

// formatNumber formats an integer with comma separators (e.g. 1000 → "1,000").
func formatNumber(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}

	var result strings.Builder
	remainder := len(s) % 3
	if remainder > 0 {
		result.WriteString(s[:remainder])
	}
	for i := remainder; i < len(s); i += 3 {
		if result.Len() > 0 {
			result.WriteByte(',')
		}
		result.WriteString(s[i : i+3])
	}
	return result.String()
}
