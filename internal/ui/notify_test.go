package ui

import (
	"fmt"
	"testing"
)

type notifyCall struct {
	title   string
	message string
}

// mockNotify replaces notifyFn for testing and records all calls.
// Returns a pointer to the call log and a cleanup function.
func mockNotify(t *testing.T) *[]notifyCall {
	t.Helper()
	original := notifyFn
	var calls []notifyCall
	notifyFn = func(title, message string) error {
		calls = append(calls, notifyCall{title, message})
		return nil
	}
	t.Cleanup(func() { notifyFn = original })
	return &calls
}

func TestNotify(t *testing.T) {
	calls := mockNotify(t)

	Notify("Test Title", "Test Message")

	if len(*calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(*calls))
	}
	if (*calls)[0].title != "Test Title" {
		t.Errorf("title = %q, want %q", (*calls)[0].title, "Test Title")
	}
	if (*calls)[0].message != "Test Message" {
		t.Errorf("message = %q, want %q", (*calls)[0].message, "Test Message")
	}
}

func TestNotifyTaskComplete(t *testing.T) {
	calls := mockNotify(t)

	NotifyTaskComplete("build")

	if len(*calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(*calls))
	}
	if (*calls)[0].title != "Yara" {
		t.Errorf("title = %q, want %q", (*calls)[0].title, "Yara")
	}
	if (*calls)[0].message != "Task completed: build" {
		t.Errorf("message = %q, want %q", (*calls)[0].message, "Task completed: build")
	}
}

func TestNotifyAllComplete(t *testing.T) {
	tests := []struct {
		count int
		want  string
	}{
		{1, "All 1 tasks completed!"},
		{5, "All 5 tasks completed!"},
		{0, "All 0 tasks completed!"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("count=%d", tt.count), func(t *testing.T) {
			calls := mockNotify(t)

			NotifyAllComplete(tt.count)

			if len(*calls) != 1 {
				t.Fatalf("expected 1 call, got %d", len(*calls))
			}
			if (*calls)[0].title != "Yara" {
				t.Errorf("title = %q, want %q", (*calls)[0].title, "Yara")
			}
			if (*calls)[0].message != tt.want {
				t.Errorf("message = %q, want %q", (*calls)[0].message, tt.want)
			}
		})
	}
}

func TestNotifyTaskFailed(t *testing.T) {
	calls := mockNotify(t)

	NotifyTaskFailed("deploy", "connection timeout")

	if len(*calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(*calls))
	}
	if (*calls)[0].title != "Yara - Error" {
		t.Errorf("title = %q, want %q", (*calls)[0].title, "Yara - Error")
	}
	want := "Task failed: deploy\nconnection timeout"
	if (*calls)[0].message != want {
		t.Errorf("message = %q, want %q", (*calls)[0].message, want)
	}
}
