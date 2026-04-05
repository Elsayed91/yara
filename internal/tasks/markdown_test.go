package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTempMarkdown(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.md")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestMarkdownGetAllTasks(t *testing.T) {
	content := "# Tasks\n- [ ] First task\n- [x] Done task\n- [ ] Second task\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}

	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}

	// First incomplete task is on line 2.
	if tasks[0].ID != "2" {
		t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "2")
	}
	if tasks[0].Title != "First task" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "First task")
	}
	if tasks[0].Completed {
		t.Error("tasks[0].Completed should be false")
	}

	// Second incomplete task is on line 4.
	if tasks[1].ID != "4" {
		t.Errorf("tasks[1].ID = %q, want %q", tasks[1].ID, "4")
	}
	if tasks[1].Title != "Second task" {
		t.Errorf("tasks[1].Title = %q, want %q", tasks[1].Title, "Second task")
	}
}

func TestMarkdownGetNextTask(t *testing.T) {
	content := "- [ ] First\n- [ ] Second\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task == nil {
		t.Fatal("GetNextTask returned nil, want first task")
	}
	if task.Title != "First" {
		t.Errorf("Title = %q, want %q", task.Title, "First")
	}
	if task.ID != "1" {
		t.Errorf("ID = %q, want %q", task.ID, "1")
	}
}

func TestMarkdownGetNextTaskEmpty(t *testing.T) {
	content := "- [x] Done\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task != nil {
		t.Errorf("GetNextTask = %v, want nil", task)
	}
}

func TestMarkdownMarkComplete(t *testing.T) {
	content := "- [ ] First\n- [ ] Second\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	if err := src.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Verify file was rewritten.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(string(data), "\n")
	if lines[0] != "- [x] First" {
		t.Errorf("line 0 = %q, want %q", lines[0], "- [x] First")
	}
	if lines[1] != "- [ ] Second" {
		t.Errorf("line 1 = %q, want %q", lines[1], "- [ ] Second")
	}

	// Verify cache was invalidated — remaining count should update.
	remaining, err := src.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}
}

func TestMarkdownCounts(t *testing.T) {
	content := "# Project\n- [ ] Todo 1\n- [x] Done 1\n- [ ] Todo 2\n- [x] Done 2\n- [X] Done 3\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	remaining, err := src.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if remaining != 2 {
		t.Errorf("CountRemaining = %d, want 2", remaining)
	}

	completed, err := src.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	// [x] and [X] both count as completed (case-insensitive).
	if completed != 3 {
		t.Errorf("CountCompleted = %d, want 3", completed)
	}
}

func TestMarkdownType(t *testing.T) {
	src := NewMarkdownTaskSource("/nonexistent")
	if src.Type() != TaskSourceMarkdown {
		t.Errorf("Type() = %q, want %q", src.Type(), TaskSourceMarkdown)
	}
}

func TestMarkdownCacheInvalidationOnExternalModify(t *testing.T) {
	content := "- [ ] Original\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	// Load cache.
	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}

	// HFS+ has 1-second mtime resolution; sleep long enough to guarantee a different mtime.
	time.Sleep(1100 * time.Millisecond)

	// Modify file externally.
	newContent := "- [ ] Original\n- [ ] Added externally\n"
	if err := os.WriteFile(path, []byte(newContent), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Cache should auto-refresh.
	tasks, err = src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks after modify: %v", err)
	}
	if len(tasks) != 2 {
		t.Errorf("got %d tasks after external modify, want 2", len(tasks))
	}
}

func TestMarkdownLineEndingNormalization(t *testing.T) {
	// Windows-style line endings.
	content := "- [ ] Task A\r\n- [x] Done B\r\n- [ ] Task C\r\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
	if tasks[0].Title != "Task A" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "Task A")
	}
}

func TestMarkdownOldMacLineEndings(t *testing.T) {
	// Old Mac-style CR-only line endings.
	content := "- [ ] Task A\r- [x] Done B\r- [ ] Task C\r"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
}

func TestMarkdownEmptyFile(t *testing.T) {
	path := writeTempMarkdown(t, "")
	src := NewMarkdownTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("got %d tasks, want 0", len(tasks))
	}

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task != nil {
		t.Errorf("GetNextTask = %v, want nil", task)
	}

	remaining, _ := src.CountRemaining()
	completed, _ := src.CountCompleted()
	if remaining != 0 {
		t.Errorf("CountRemaining = %d, want 0", remaining)
	}
	if completed != 0 {
		t.Errorf("CountCompleted = %d, want 0", completed)
	}
}

func TestMarkdownGetAllTasksReturnsACopy(t *testing.T) {
	content := "- [ ] Task A\n- [ ] Task B\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	tasks1, _ := src.GetAllTasks()
	tasks2, _ := src.GetAllTasks()

	// Mutating the returned slice should not affect subsequent calls.
	tasks1[0].Title = "MUTATED"
	if tasks2[0].Title == "MUTATED" {
		t.Error("GetAllTasks should return a copy, not the cached slice")
	}
}

func TestMarkdownMarkCompleteInvalidID(t *testing.T) {
	content := "- [ ] Task\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	err := src.MarkComplete("not-a-number")
	if err == nil {
		t.Error("MarkComplete with non-numeric ID should return error")
	}
}

func TestMarkdownMarkCompleteOutOfRange(t *testing.T) {
	content := "- [ ] Task\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	// Line 999 doesn't exist — should be a no-op (matches TS behavior).
	if err := src.MarkComplete("999"); err != nil {
		t.Fatalf("MarkComplete out of range: %v", err)
	}

	// File should be unchanged.
	data, _ := os.ReadFile(path)
	if string(data) != content {
		t.Errorf("file was modified for out-of-range ID")
	}
}

func TestMarkdownNonCheckboxLinesIgnored(t *testing.T) {
	content := "# Header\n\nSome text\n- Regular list item\n- [ ] Actual task\n  - [ ] Indented (not matched)\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	// Only "- [ ] Actual task" should match (must start at beginning of line).
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}
	if tasks[0].Title != "Actual task" {
		t.Errorf("Title = %q, want %q", tasks[0].Title, "Actual task")
	}
}

func TestMarkdownFileNotFound(t *testing.T) {
	src := NewMarkdownTaskSource("/nonexistent/tasks.md")

	_, err := src.GetAllTasks()
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestMarkdownMarkCompletePreservesOtherContent(t *testing.T) {
	content := "# Project Tasks\n\n- [ ] First task\n- [ ] Second task\n\nSome notes here.\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	if err := src.MarkComplete("3"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	data, _ := os.ReadFile(path)
	got := string(data)
	want := "# Project Tasks\n\n- [x] First task\n- [ ] Second task\n\nSome notes here.\n"
	if got != want {
		t.Errorf("file content:\ngot:  %q\nwant: %q", got, want)
	}
}

// Compile-time interface check.
var _ TaskSource = (*MarkdownTaskSource)(nil)
