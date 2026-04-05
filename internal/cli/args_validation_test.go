package cli

import (
	"strings"
	"testing"
)

// TestParseArgs_RejectsNegativeNumericFlags verifies that negative values for
// numeric flags produce an error instead of being silently accepted.
//
// Bugs:
// - --max-iterations -1 caused infinite loops (negative bypasses the > 0 check)
// - --max-parallel -1 resulted in "Parallel (max -1 agents)"
// - --max-retries -1 meant infinite retries
// - --retry-delay -1 would produce negative sleep

func TestParseArgs_RejectsNegativeMaxIterations(t *testing.T) {
	result, err := ParseArgs([]string{"--tasks", "tasks.yaml", "--max-iterations", "-1"})
	if err == nil && result != nil && result.Options.MaxIterations < 0 {
		t.Error("negative --max-iterations should be rejected or clamped to 0")
	}
}

func TestParseArgs_RejectsNegativeMaxParallel(t *testing.T) {
	result, err := ParseArgs([]string{"--tasks", "tasks.yaml", "--max-parallel", "-1"})
	if err == nil && result != nil && result.Options.MaxParallel < 0 {
		t.Errorf("--max-parallel -1 should be clamped to 0, got %d", result.Options.MaxParallel)
	}
}

func TestParseArgs_RejectsNegativeMaxRetries(t *testing.T) {
	result, err := ParseArgs([]string{"--tasks", "tasks.yaml", "--max-retries", "-1"})
	if err == nil && result != nil && result.Options.MaxRetries < 0 {
		t.Error("negative --max-retries should be rejected or clamped to 0")
	}
}

func TestParseArgs_RejectsNegativeRetryDelay(t *testing.T) {
	result, err := ParseArgs([]string{"--tasks", "tasks.yaml", "--retry-delay", "-1"})
	if err == nil && result != nil && result.Options.RetryDelay < 0 {
		t.Error("negative --retry-delay should be rejected or clamped to 0")
	}
}

// TestParseArgs_MaxParallelZeroPassedThrough verifies that --max-parallel 0
// is passed through (run.go will fall back to sequential mode).
func TestParseArgs_MaxParallelZeroPassedThrough(t *testing.T) {
	result, err := ParseArgs([]string{"--tasks", "tasks.yaml", "--max-parallel", "0"})
	if err != nil {
		return // error is acceptable
	}
	if result.Options.MaxParallel != 0 {
		t.Errorf("--max-parallel 0 should be passed through as 0, got %d", result.Options.MaxParallel)
	}
}

// TestParseArgs_InvalidNumericFlagReturnsError verifies that non-numeric input
// for numeric flags returns an error or a valid default.
func TestParseArgs_InvalidNumericMaxParallel(t *testing.T) {
	result, err := ParseArgs([]string{"--tasks", "tasks.yaml", "--max-parallel", "abc"})
	if err != nil {
		return // error is acceptable
	}
	// Non-numeric parses as 0 via strconv.Atoi; run.go handles 0 → sequential fallback
	if result.Options.MaxParallel < 0 {
		t.Errorf("non-numeric --max-parallel should be >= 0, got %d", result.Options.MaxParallel)
	}
}

// TestParseArgs_RejectsBlankTask verifies that a whitespace-only task is rejected.
func TestParseArgs_RejectsBlankTask(t *testing.T) {
	result, err := ParseArgs([]string{"   "})
	if err != nil {
		// Error is the right behavior
		if !strings.Contains(err.Error(), "empty") && !strings.Contains(err.Error(), "blank") {
			// Any error is fine, but ideally mentions empty/blank
		}
		return
	}
	// If parsed successfully, the task should have been trimmed/rejected
	if result != nil && result.Task != "" && strings.TrimSpace(result.Task) == "" {
		t.Error("whitespace-only task should be rejected or trimmed to empty")
	}
}
