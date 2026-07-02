package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempJSON(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.json")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestJsonGetAllTasks(t *testing.T) {
	content := `{
  "tasks": [
    {"title": "First task", "description": "Do first thing", "model": "haiku"},
    {"title": "Done task", "completed": true},
    {"title": "Second task", "parallel_group": 1}
  ]
}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}

	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}

	// First incomplete task.
	if tasks[0].ID != "First task" {
		t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "First task")
	}
	if tasks[0].Title != "First task" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "First task")
	}
	if tasks[0].Body != "Do first thing" {
		t.Errorf("tasks[0].Body = %q, want %q", tasks[0].Body, "Do first thing")
	}
	if tasks[0].Model != "haiku" {
		t.Errorf("tasks[0].Model = %q, want %q", tasks[0].Model, "haiku")
	}
	if tasks[0].Completed {
		t.Error("tasks[0].Completed should be false")
	}

	// Second incomplete task.
	if tasks[1].ID != "Second task" {
		t.Errorf("tasks[1].ID = %q, want %q", tasks[1].ID, "Second task")
	}
	if tasks[1].ParallelGroup != 1 {
		t.Errorf("tasks[1].ParallelGroup = %d, want 1", tasks[1].ParallelGroup)
	}
}

func TestJsonGetNextTask(t *testing.T) {
	content := `{"tasks": [{"title": "First"}, {"title": "Second"}]}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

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
	if task.ID != "First" {
		t.Errorf("ID = %q, want %q", task.ID, "First")
	}
}

func TestJsonGetNextTaskEmpty(t *testing.T) {
	content := `{"tasks": [{"title": "Done", "completed": true}]}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task != nil {
		t.Errorf("GetNextTask = %v, want nil", task)
	}
}

func TestJsonMarkComplete(t *testing.T) {
	content := `{"tasks": [{"title": "First"}, {"title": "Second"}]}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	if err := src.MarkComplete("First"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Verify the task is now completed.
	remaining, err := src.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}

	completed, err := src.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if completed != 1 {
		t.Errorf("CountCompleted = %d, want 1", completed)
	}

	// Next task should be "Second".
	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task == nil {
		t.Fatal("GetNextTask returned nil")
	}
	if task.Title != "Second" {
		t.Errorf("Title = %q, want %q", task.Title, "Second")
	}
}

func TestJsonMarkCompleteNonExistent(t *testing.T) {
	content := `{"tasks": [{"title": "First"}]}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	// Marking a non-existent task should be a no-op (matches TS behavior).
	if err := src.MarkComplete("nonexistent"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	remaining, _ := src.CountRemaining()
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}
}

func TestJsonCounts(t *testing.T) {
	content := `{
  "tasks": [
    {"title": "Todo 1"},
    {"title": "Done 1", "completed": true},
    {"title": "Todo 2"},
    {"title": "Done 2", "completed": true}
  ]
}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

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
	if completed != 2 {
		t.Errorf("CountCompleted = %d, want 2", completed)
	}
}

func TestJsonType(t *testing.T) {
	src := NewJsonTaskSource("/nonexistent")
	if src.Type() != TaskSourceJSON {
		t.Errorf("Type() = %q, want %q", src.Type(), TaskSourceJSON)
	}
}

func TestJsonGetTasksInGroup(t *testing.T) {
	content := `{
  "tasks": [
    {"title": "Sequential"},
    {"title": "Group 1 A", "parallel_group": 1},
    {"title": "Group 1 B", "parallel_group": 1},
    {"title": "Group 2", "parallel_group": 2},
    {"title": "Done in group 1", "parallel_group": 1, "completed": true}
  ]
}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	// Group 0 (sequential) — only tasks without parallel_group.
	group0, err := src.GetTasksInGroup(0)
	if err != nil {
		t.Fatalf("GetTasksInGroup(0): %v", err)
	}
	if len(group0) != 1 {
		t.Fatalf("group 0: got %d tasks, want 1", len(group0))
	}
	if group0[0].Title != "Sequential" {
		t.Errorf("group0[0].Title = %q, want %q", group0[0].Title, "Sequential")
	}

	// Group 1 — excludes completed tasks.
	group1, err := src.GetTasksInGroup(1)
	if err != nil {
		t.Fatalf("GetTasksInGroup(1): %v", err)
	}
	if len(group1) != 2 {
		t.Fatalf("group 1: got %d tasks, want 2", len(group1))
	}

	// Group 2.
	group2, err := src.GetTasksInGroup(2)
	if err != nil {
		t.Fatalf("GetTasksInGroup(2): %v", err)
	}
	if len(group2) != 1 {
		t.Fatalf("group 2: got %d tasks, want 1", len(group2))
	}

	// Non-existent group.
	group99, err := src.GetTasksInGroup(99)
	if err != nil {
		t.Fatalf("GetTasksInGroup(99): %v", err)
	}
	if len(group99) != 0 {
		t.Errorf("group 99: got %d tasks, want 0", len(group99))
	}
}

func TestJsonGetParallelGroup(t *testing.T) {
	content := `{"tasks": [{"title": "Sequential"}, {"title": "Parallel", "parallel_group": 3}]}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	group, err := src.GetParallelGroup("Sequential")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 0 {
		t.Errorf("group = %d, want 0", group)
	}

	group, err = src.GetParallelGroup("Parallel")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 3 {
		t.Errorf("group = %d, want 3", group)
	}

	// Non-existent task returns 0.
	group, err = src.GetParallelGroup("nonexistent")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 0 {
		t.Errorf("group = %d, want 0", group)
	}
}

func TestJsonEmptyTasksArray(t *testing.T) {
	content := `{"tasks": []}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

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

func TestJsonMissingTasksArray(t *testing.T) {
	content := `{"name": "test"}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	// getAllTasks should error when tasks array is missing.
	_, err := src.GetAllTasks()
	if err == nil {
		t.Fatal("expected error for missing tasks array")
	}
	if !strings.Contains(err.Error(), "'tasks' array is required") {
		t.Errorf("error = %q, want it to contain %q", err.Error(), "'tasks' array is required")
	}

	// countRemaining should also error.
	_, err = src.CountRemaining()
	if err == nil {
		t.Fatal("expected error for missing tasks array in CountRemaining")
	}

	// countCompleted should also error.
	_, err = src.CountCompleted()
	if err == nil {
		t.Fatal("expected error for missing tasks array in CountCompleted")
	}

	// getTasksInGroup should also error.
	_, err = src.GetTasksInGroup(0)
	if err == nil {
		t.Fatal("expected error for missing tasks array in GetTasksInGroup")
	}
}

func TestJsonDuplicateTitles(t *testing.T) {
	content := `{"tasks": [{"title": "Same"}, {"title": "Same"}]}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	_, err := src.GetAllTasks()
	if err == nil {
		t.Fatal("expected error for duplicate titles")
	}
	if !strings.Contains(err.Error(), "duplicate JSON task title: Same") {
		t.Errorf("error = %q, want it to contain %q", err.Error(), "duplicate JSON task title: Same")
	}
}

func TestJsonDuplicateIDs(t *testing.T) {
	content := `{"tasks": [{"id": "dup", "title": "First"}, {"id": "dup", "title": "Second"}]}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	_, err := src.GetAllTasks()
	if err == nil {
		t.Fatal("expected error for duplicate ids")
	}
	if !strings.Contains(err.Error(), "duplicate JSON task id: dup") {
		t.Errorf("error = %q, want it to contain %q", err.Error(), "duplicate JSON task id: dup")
	}

	// Validate() must reject it too, since it's the load-time check.
	if err := src.Validate(); err == nil {
		t.Fatal("expected Validate() error for duplicate ids")
	}
}

func TestJsonGetAllTasksIncludingCompletedPreservesHooks(t *testing.T) {
	content := `{
  "tasks": [
    {"title": "First", "hooks": {"pre_task": ["echo pre"], "post_task": ["echo post"]}, "skip_hooks": true},
    {"title": "Second", "completed": true}
  ]
}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	all, err := src.GetAllTasksIncludingCompleted()
	if err != nil {
		t.Fatalf("GetAllTasksIncludingCompleted: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("got %d tasks, want 2", len(all))
	}
	if all[0].Hooks == nil {
		t.Fatal("Hooks = nil, want non-nil")
	}
	if len(all[0].Hooks.PreTask) != 1 || all[0].Hooks.PreTask[0] != "echo pre" {
		t.Errorf("Hooks.PreTask = %v, want [echo pre]", all[0].Hooks.PreTask)
	}
	if len(all[0].Hooks.PostTask) != 1 || all[0].Hooks.PostTask[0] != "echo post" {
		t.Errorf("Hooks.PostTask = %v, want [echo post]", all[0].Hooks.PostTask)
	}
	if !all[0].SkipHooks {
		t.Error("SkipHooks = false, want true")
	}
}

func TestJsonFileNotFound(t *testing.T) {
	src := NewJsonTaskSource("/nonexistent/tasks.json")

	_, err := src.GetAllTasks()
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
	if !strings.Contains(err.Error(), "failed to read JSON task file") {
		t.Errorf("error = %q, want it to contain %q", err.Error(), "failed to read JSON task file")
	}
}

func TestJsonInvalidJSON(t *testing.T) {
	path := writeTempJSON(t, "not valid json")
	src := NewJsonTaskSource(path)

	_, err := src.GetAllTasks()
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
	if !strings.Contains(err.Error(), "failed to read JSON task file") {
		t.Errorf("error = %q, want it to contain %q", err.Error(), "failed to read JSON task file")
	}
}

func TestJsonMarkCompleteWritesBack(t *testing.T) {
	content := `{"tasks": [{"title": "First"}, {"title": "Second"}]}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	if err := src.MarkComplete("First"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Read back and parse to verify the file was updated.
	src2 := NewJsonTaskSource(path)
	tasks, err := src2.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}
	if tasks[0].Title != "Second" {
		t.Errorf("Title = %q, want %q", tasks[0].Title, "Second")
	}
}

func TestJsonCompletedFalsePreserved(t *testing.T) {
	// Parity: TS JSON.stringify preserves "completed": false. Go must too.
	content := `{
  "tasks": [
    {"title": "First", "completed": false},
    {"title": "Second", "completed": false}
  ]
}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	if err := src.MarkComplete("First"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	output := string(raw)

	// "First" should be completed: true.
	if !strings.Contains(output, `"completed": true`) {
		t.Error("completed: true not found for marked task")
	}
	// "Second" must still have "completed": false (not stripped).
	// Count occurrences: one true, one false.
	trueCount := strings.Count(output, `"completed": true`)
	falseCount := strings.Count(output, `"completed": false`)
	if trueCount != 1 {
		t.Errorf("expected 1 'completed: true', got %d", trueCount)
	}
	if falseCount != 1 {
		t.Errorf("expected 1 'completed: false', got %d — omitempty bug?", falseCount)
	}
}

func TestJsonTopLevelFieldsPreserved(t *testing.T) {
	content := `{
  "name": "My Project",
  "description": "Project tasks",
  "tasks": [{"title": "First"}, {"title": "Second"}]
}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	// Mark a task complete to trigger a write.
	if err := src.MarkComplete("First"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Read the raw file and check that top-level fields are preserved.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content = string(raw)
	if !strings.Contains(content, `"name": "My Project"`) {
		t.Error("name field not preserved after write")
	}
	if !strings.Contains(content, `"description": "Project tasks"`) {
		t.Error("description field not preserved after write")
	}
}
