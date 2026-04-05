package ui

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestOperationTimerElapsedMs(t *testing.T) {
	ot := NewOperationTimer("test-op")
	time.Sleep(50 * time.Millisecond)
	elapsed := ot.ElapsedMs()
	if elapsed < 40 {
		t.Errorf("ElapsedMs() = %d, want >= 40", elapsed)
	}
}

func TestOperationTimerElapsed(t *testing.T) {
	ot := NewOperationTimer("test-op")
	s := ot.Elapsed()
	// Should return a formatted duration string like "0ms" or similar
	if s == "" {
		t.Error("Elapsed() returned empty string")
	}
}

func TestOperationTimerSummary(t *testing.T) {
	ot := NewOperationTimer("build")
	s := ot.Summary()
	if !strings.HasPrefix(s, "build: ") {
		t.Errorf("Summary() = %q, want prefix 'build: '", s)
	}
}

func TestProgressSpinnerTaskTruncation(t *testing.T) {
	tests := []struct {
		name     string
		task     string
		wantTask string
	}{
		{"short task", "hello", "hello"},
		{"exact 40 chars", strings.Repeat("a", 40), strings.Repeat("a", 40)},
		{"long task", strings.Repeat("a", 50), strings.Repeat("a", 37) + "..."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ps := newProgressSpinner(tt.task, nil, io.Discard)
			defer ps.Stop()
			if ps.task != tt.wantTask {
				t.Errorf("task = %q, want %q", ps.task, tt.wantTask)
			}
		})
	}
}

func TestProgressSpinnerSettings(t *testing.T) {
	tests := []struct {
		name         string
		settings     []string
		wantSettings string
	}{
		{"no settings", nil, ""},
		{"empty settings", []string{}, ""},
		{"single setting", []string{"model:gpt-4"}, "[model:gpt-4]"},
		{"multiple settings", []string{"model:gpt-4", "temp:0.5"}, "[model:gpt-4, temp:0.5]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ps := newProgressSpinner("test", tt.settings, io.Discard)
			defer ps.Stop()
			if ps.settings != tt.wantSettings {
				t.Errorf("settings = %q, want %q", ps.settings, tt.wantSettings)
			}
		})
	}
}

func TestProgressSpinnerInitialStep(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	defer ps.Stop()

	if ps.currentStep != "Thinking" {
		t.Errorf("currentStep = %q, want 'Thinking'", ps.currentStep)
	}
	if len(ps.stepHistory) != 1 {
		t.Fatalf("stepHistory length = %d, want 1", len(ps.stepHistory))
	}
	if ps.stepHistory[0].Name != "Thinking" {
		t.Errorf("stepHistory[0].Name = %q, want 'Thinking'", ps.stepHistory[0].Name)
	}
}

func TestProgressSpinnerUpdateStep(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	defer ps.Stop()

	ps.UpdateStep("Building")
	ps.UpdateStep("Testing")

	if ps.currentStep != "Testing" {
		t.Errorf("currentStep = %q, want 'Testing'", ps.currentStep)
	}
	if len(ps.stepHistory) != 3 {
		t.Fatalf("stepHistory length = %d, want 3", len(ps.stepHistory))
	}

	// First step should be closed (has EndTime)
	if ps.stepHistory[0].EndTime == nil {
		t.Error("stepHistory[0].EndTime should not be nil")
	}
	// Second step should be closed
	if ps.stepHistory[1].EndTime == nil {
		t.Error("stepHistory[1].EndTime should not be nil")
	}
	// Third step should still be open
	if ps.stepHistory[2].EndTime != nil {
		t.Error("stepHistory[2].EndTime should be nil")
	}
}

func TestProgressSpinnerStepTimings(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	defer ps.Stop()

	time.Sleep(50 * time.Millisecond)
	ps.UpdateStep("Building")
	time.Sleep(50 * time.Millisecond)

	timings := ps.StepTimings()
	if len(timings) != 2 {
		t.Fatalf("StepTimings() length = %d, want 2", len(timings))
	}
	if timings[0].Name != "Thinking" {
		t.Errorf("timings[0].Name = %q, want 'Thinking'", timings[0].Name)
	}
	if timings[1].Name != "Building" {
		t.Errorf("timings[1].Name = %q, want 'Building'", timings[1].Name)
	}
	// Both should have positive durations
	if timings[0].DurationMs < 0 {
		t.Errorf("timings[0].DurationMs = %d, want >= 0", timings[0].DurationMs)
	}
	if timings[1].DurationMs < 0 {
		t.Errorf("timings[1].DurationMs = %d, want >= 0", timings[1].DurationMs)
	}
}

func TestProgressSpinnerElapsedMs(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	defer ps.Stop()

	time.Sleep(50 * time.Millisecond)
	elapsed := ps.ElapsedMs()
	if elapsed < 40 {
		t.Errorf("ElapsedMs() = %d, want >= 40", elapsed)
	}
}

func TestProgressSpinnerSuccess(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	// Should not panic
	ps.Success("", false)
}

func TestProgressSpinnerSuccessWithMessage(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	// Should not panic
	ps.Success("Done!", false)
}

func TestProgressSpinnerSuccessWithTimingBreakdown(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	ps.UpdateStep("Building")
	// Should not panic even though steps are < 1s
	ps.Success("", true)
}

func TestProgressSpinnerError(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	// Should not panic
	ps.Error("")
}

func TestProgressSpinnerErrorWithMessage(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	// Should not panic
	ps.Error("Something failed")
}

func TestProgressSpinnerStop(t *testing.T) {
	ps := newProgressSpinner("test", nil, io.Discard)
	// Should not panic
	ps.Stop()
}

func TestProgressSpinnerFormatText(t *testing.T) {
	ps := newProgressSpinner("my-task", []string{"model:gpt-4"}, io.Discard)
	defer ps.Stop()

	text := ps.formatText()
	// Should contain the step name, settings, and task
	if !strings.Contains(text, "Thinking") {
		t.Errorf("formatText() = %q, missing 'Thinking'", text)
	}
	if !strings.Contains(text, "my-task") {
		t.Errorf("formatText() = %q, missing 'my-task'", text)
	}
	if !strings.Contains(text, "model:gpt-4") {
		t.Errorf("formatText() = %q, missing settings", text)
	}
}
