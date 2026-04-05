package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/briandowns/spinner"
	"github.com/fatih/color"
)

// OperationTiming tracks the start and optional end time of a named step.
type OperationTiming struct {
	Name      string
	StartTime time.Time
	EndTime   *time.Time
}

// StepTiming holds a step name and its duration in milliseconds.
type StepTiming struct {
	Name       string
	DurationMs int64
}

// ProgressSpinner displays a terminal spinner with step tracking and timing.
type ProgressSpinner struct {
	spin          *spinner.Spinner
	startTime     time.Time
	currentStep   string
	task          string
	settings      string
	ticker        *time.Ticker
	done          chan struct{}
	stepHistory   []OperationTiming
	stepStartTime time.Time
	mu            sync.Mutex
}

// spinnerCharset matches nanospinner's default braille dots.
var spinnerCharset = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// NewProgressSpinner creates and starts a new progress spinner.
func NewProgressSpinner(task string, settings []string) *ProgressSpinner {
	return newProgressSpinner(task, settings, os.Stderr)
}

// newProgressSpinner is the internal constructor that accepts a writer for testing.
func newProgressSpinner(task string, settings []string, w io.Writer) *ProgressSpinner {
	if len(task) > 40 {
		task = task[:37] + "..."
	}

	settingsStr := ""
	if len(settings) > 0 {
		settingsStr = "[" + strings.Join(settings, ", ") + "]"
	}

	now := time.Now()
	ps := &ProgressSpinner{
		startTime:     now,
		stepStartTime: now,
		currentStep:   "Thinking",
		task:          task,
		settings:      settingsStr,
		done:          make(chan struct{}),
		stepHistory: []OperationTiming{{
			Name:      "Thinking",
			StartTime: now,
		}},
	}

	s := spinner.New(spinnerCharset, 80*time.Millisecond, spinner.WithWriter(w))
	s.Suffix = " " + ps.formatText()
	s.Start()
	ps.spin = s

	ps.ticker = time.NewTicker(time.Second)
	go ps.tickLoop()

	return ps
}

// formatText generates the display text. Caller must hold mu if called from goroutine.
func (ps *ProgressSpinner) formatText() string {
	elapsed := time.Since(ps.startTime)
	timeStr := FormatDuration(elapsed.Milliseconds())

	dim := color.New(color.Faint)
	settingsStr := ""
	if ps.settings != "" {
		settingsStr = " " + color.YellowString(ps.settings)
	}
	return fmt.Sprintf("%s%s %s %s",
		color.CyanString(ps.currentStep),
		settingsStr,
		dim.Sprintf("[%s]", timeStr),
		ps.task,
	)
}

func (ps *ProgressSpinner) tickLoop() {
	for {
		select {
		case <-ps.done:
			return
		case <-ps.ticker.C:
			ps.mu.Lock()
			ps.spin.Suffix = " " + ps.formatText()
			ps.mu.Unlock()
		}
	}
}

func (ps *ProgressSpinner) stopTicker() {
	ps.ticker.Stop()
	select {
	case <-ps.done:
	default:
		close(ps.done)
	}
}

// UpdateStep changes the current step and records timing.
func (ps *ProgressSpinner) UpdateStep(step string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	now := time.Now()

	// Close out previous step
	if n := len(ps.stepHistory); n > 0 {
		last := &ps.stepHistory[n-1]
		if last.EndTime == nil {
			last.EndTime = &now
		}
	}

	ps.currentStep = step
	ps.stepStartTime = now
	ps.stepHistory = append(ps.stepHistory, OperationTiming{
		Name:      step,
		StartTime: now,
	})

	ps.spin.Suffix = " " + ps.formatText()
}

// ElapsedMs returns the total elapsed time in milliseconds.
func (ps *ProgressSpinner) ElapsedMs() int64 {
	return time.Since(ps.startTime).Milliseconds()
}

// StepTimings returns a timing breakdown for each step.
func (ps *ProgressSpinner) StepTimings() []StepTiming {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	now := time.Now()
	timings := make([]StepTiming, len(ps.stepHistory))
	for i, step := range ps.stepHistory {
		end := now
		if step.EndTime != nil {
			end = *step.EndTime
		}
		timings[i] = StepTiming{
			Name:       step.Name,
			DurationMs: end.Sub(step.StartTime).Milliseconds(),
		}
	}
	return timings
}

// Success stops the spinner and displays a success message.
func (ps *ProgressSpinner) Success(message string, showTimingBreakdown bool) {
	ps.stopTicker()
	ps.mu.Lock()
	defer ps.mu.Unlock()

	elapsed := FormatDuration(time.Since(ps.startTime).Milliseconds())

	text := message
	if text == "" {
		text = ps.formatText()
	}

	if showTimingBreakdown && len(ps.stepHistory) > 1 {
		now := time.Now()
		dim := color.New(color.Faint)
		var parts []string
		for _, step := range ps.stepHistory {
			end := now
			if step.EndTime != nil {
				end = *step.EndTime
			}
			ms := end.Sub(step.StartTime).Milliseconds()
			if ms >= 1000 {
				parts = append(parts, fmt.Sprintf("%s: %s", step.Name, FormatDuration(ms)))
			}
		}
		if len(parts) > 0 {
			text = fmt.Sprintf("%s %s", text, dim.Sprintf("(%s)", strings.Join(parts, ", ")))
		}
	}

	ps.spin.FinalMSG = fmt.Sprintf("%s %s %s\n", color.GreenString("✔"), text, color.GreenString("[%s]", elapsed))
	ps.spin.Stop()
}

// Error stops the spinner and displays an error message.
func (ps *ProgressSpinner) Error(message string) {
	ps.stopTicker()
	ps.mu.Lock()
	defer ps.mu.Unlock()

	elapsed := FormatDuration(time.Since(ps.startTime).Milliseconds())

	text := message
	if text == "" {
		text = ps.formatText()
	}

	ps.spin.FinalMSG = fmt.Sprintf("%s %s %s\n", color.RedString("✖"), text, color.RedString("[%s]", elapsed))
	ps.spin.Stop()
}

// Stop stops the spinner without any final message.
func (ps *ProgressSpinner) Stop() {
	ps.stopTicker()
	ps.spin.Stop()
}

// CreateSimpleSpinner creates and starts a simple spinner with the given text.
func CreateSimpleSpinner(text string) *spinner.Spinner {
	s := spinner.New(spinnerCharset, 80*time.Millisecond, spinner.WithWriter(os.Stderr))
	s.Suffix = " " + text
	s.Start()
	return s
}

// OperationTimer tracks the duration of a named operation.
type OperationTimer struct {
	startTime     time.Time
	operationName string
}

// NewOperationTimer creates a new operation timer.
func NewOperationTimer(operationName string) *OperationTimer {
	return &OperationTimer{
		operationName: operationName,
		startTime:     time.Now(),
	}
}

// ElapsedMs returns the elapsed time in milliseconds.
func (ot *OperationTimer) ElapsedMs() int64 {
	return time.Since(ot.startTime).Milliseconds()
}

// Elapsed returns the formatted elapsed time.
func (ot *OperationTimer) Elapsed() string {
	return FormatDuration(ot.ElapsedMs())
}

// Summary returns the operation name and elapsed time.
func (ot *OperationTimer) Summary() string {
	return fmt.Sprintf("%s: %s", ot.operationName, ot.Elapsed())
}
