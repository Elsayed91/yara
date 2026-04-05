package tasks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestLiveMarkdown creates a real markdown file, parses tasks, marks one complete,
// and verifies the file is correctly rewritten.
func TestLiveMarkdown(t *testing.T) {
	content := "- [ ] Task one\n- [ ] Task two\n- [x] Already done\n"
	path := writeTempMarkdown(t, content)
	src := NewMarkdownTaskSource(path)

	// Parse.
	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
	if tasks[0].Title != "Task one" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "Task one")
	}
	if tasks[1].Title != "Task two" {
		t.Errorf("tasks[1].Title = %q, want %q", tasks[1].Title, "Task two")
	}

	remaining, _ := src.CountRemaining()
	completed, _ := src.CountCompleted()
	if remaining != 2 {
		t.Errorf("CountRemaining = %d, want 2", remaining)
	}
	if completed != 1 {
		t.Errorf("CountCompleted = %d, want 1", completed)
	}

	// Mark first task complete.
	if err := src.MarkComplete(tasks[0].ID); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Verify file content matches expected format.
	data, _ := os.ReadFile(path)
	want := "- [x] Task one\n- [ ] Task two\n- [x] Already done\n"
	if string(data) != want {
		t.Errorf("file content:\ngot:  %q\nwant: %q", string(data), want)
	}

	// Verify counts updated.
	remaining, _ = src.CountRemaining()
	completed, _ = src.CountCompleted()
	if remaining != 1 {
		t.Errorf("after mark: CountRemaining = %d, want 1", remaining)
	}
	if completed != 2 {
		t.Errorf("after mark: CountCompleted = %d, want 2", completed)
	}
}

// TestLiveYAML creates a real YAML task file, parses tasks with parallel groups,
// marks one complete, and verifies the output.
func TestLiveYAML(t *testing.T) {
	content := `tasks:
  - title: "Echo hello"
    completed: false
    model: haiku
  - title: "Echo world"
    completed: false
    model: haiku
    parallel_group: 1
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	// Parse.
	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
	if tasks[0].Title != "Echo hello" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "Echo hello")
	}
	if tasks[0].Model != "haiku" {
		t.Errorf("tasks[0].Model = %q, want %q", tasks[0].Model, "haiku")
	}
	if tasks[1].Title != "Echo world" {
		t.Errorf("tasks[1].Title = %q, want %q", tasks[1].Title, "Echo world")
	}
	if tasks[1].ParallelGroup != 1 {
		t.Errorf("tasks[1].ParallelGroup = %d, want 1", tasks[1].ParallelGroup)
	}

	// Verify parallel group querying.
	group1, err := src.GetTasksInGroup(1)
	if err != nil {
		t.Fatalf("GetTasksInGroup(1): %v", err)
	}
	if len(group1) != 1 {
		t.Fatalf("group 1: got %d tasks, want 1", len(group1))
	}
	if group1[0].Title != "Echo world" {
		t.Errorf("group1[0].Title = %q, want %q", group1[0].Title, "Echo world")
	}

	// Mark first task complete.
	if err := src.MarkComplete("Echo hello"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Read back and verify.
	raw, _ := os.ReadFile(path)
	output := string(raw)

	// Verify completed: true for "Echo hello".
	if !strings.Contains(output, "completed: true") {
		t.Error("completed: true not found in output")
	}
	// Verify completed: false preserved for "Echo world".
	if !strings.Contains(output, "completed: false") {
		t.Error("completed: false not preserved in output — omitempty bug?")
	}

	// Parse the written YAML to verify structure.
	var written yamlTaskFile
	if err := yaml.Unmarshal(raw, &written); err != nil {
		t.Fatalf("unmarshal written YAML: %v", err)
	}
	if len(written.Tasks) != 2 {
		t.Fatalf("written tasks: got %d, want 2", len(written.Tasks))
	}
	if !written.Tasks[0].Completed {
		t.Error("written.Tasks[0].Completed should be true")
	}
	if written.Tasks[1].Completed {
		t.Error("written.Tasks[1].Completed should be false")
	}

	// Verify remaining/completed counts.
	remaining, _ := src.CountRemaining()
	completed, _ := src.CountCompleted()
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}
	if completed != 1 {
		t.Errorf("CountCompleted = %d, want 1", completed)
	}
}

// TestLiveJSON creates a real JSON task file, parses tasks with parallel groups,
// marks one complete, and verifies the output.
func TestLiveJSON(t *testing.T) {
	content := `{
  "tasks": [
    {"title": "Echo hello", "completed": false, "model": "haiku"},
    {"title": "Echo world", "completed": false, "model": "haiku", "parallel_group": 1}
  ]
}`
	path := writeTempJSON(t, content)
	src := NewJsonTaskSource(path)

	// Parse.
	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
	if tasks[0].Title != "Echo hello" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "Echo hello")
	}
	if tasks[0].Model != "haiku" {
		t.Errorf("tasks[0].Model = %q, want %q", tasks[0].Model, "haiku")
	}
	if tasks[1].Title != "Echo world" {
		t.Errorf("tasks[1].Title = %q, want %q", tasks[1].Title, "Echo world")
	}
	if tasks[1].ParallelGroup != 1 {
		t.Errorf("tasks[1].ParallelGroup = %d, want 1", tasks[1].ParallelGroup)
	}

	// Verify parallel group querying.
	group1, err := src.GetTasksInGroup(1)
	if err != nil {
		t.Fatalf("GetTasksInGroup(1): %v", err)
	}
	if len(group1) != 1 {
		t.Fatalf("group 1: got %d tasks, want 1", len(group1))
	}

	// Mark first task complete.
	if err := src.MarkComplete("Echo hello"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Read back and verify file format.
	raw, _ := os.ReadFile(path)
	output := string(raw)

	// Verify "completed": true for "Echo hello".
	if !strings.Contains(output, `"completed": true`) {
		t.Error(`"completed": true not found in output`)
	}
	// Verify "completed": false preserved for "Echo world".
	if !strings.Contains(output, `"completed": false`) {
		t.Error(`"completed": false not preserved — omitempty bug?`)
	}

	// Parse the written JSON to verify structure.
	var written jsonTaskFile
	if err := json.Unmarshal(raw, &written); err != nil {
		t.Fatalf("unmarshal written JSON: %v", err)
	}
	if len(written.Tasks) != 2 {
		t.Fatalf("written tasks: got %d, want 2", len(written.Tasks))
	}
	if !written.Tasks[0].Completed {
		t.Error("written.Tasks[0].Completed should be true")
	}
	if written.Tasks[1].Completed {
		t.Error("written.Tasks[1].Completed should be false")
	}

	// Verify remaining/completed counts.
	remaining, _ := src.CountRemaining()
	completed, _ := src.CountCompleted()
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}
	if completed != 1 {
		t.Errorf("CountCompleted = %d, want 1", completed)
	}
}

// TestLiveMarkdownFolder creates a folder with multiple markdown files,
// verifies cross-file task tracking and marking.
func TestLiveMarkdownFolder(t *testing.T) {
	dir := t.TempDir()

	// Create two markdown files.
	file1 := filepath.Join(dir, "01-setup.md")
	file2 := filepath.Join(dir, "02-build.md")

	os.WriteFile(file1, []byte("- [ ] Install deps\n- [x] Init repo\n"), 0644)
	os.WriteFile(file2, []byte("- [ ] Build binary\n- [ ] Run tests\n"), 0644)

	src := NewMarkdownFolderTaskSource(dir)

	// Parse.
	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("got %d tasks, want 3", len(tasks))
	}
	// Tasks should be ordered by file then line.
	if tasks[0].Title != "Install deps" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "Install deps")
	}
	if tasks[1].Title != "Build binary" {
		t.Errorf("tasks[1].Title = %q, want %q", tasks[1].Title, "Build binary")
	}
	if tasks[2].Title != "Run tests" {
		t.Errorf("tasks[2].Title = %q, want %q", tasks[2].Title, "Run tests")
	}

	// IDs should include filename.
	if !strings.HasPrefix(tasks[0].ID, "01-setup.md:") {
		t.Errorf("tasks[0].ID = %q, want prefix %q", tasks[0].ID, "01-setup.md:")
	}
	if !strings.HasPrefix(tasks[1].ID, "02-build.md:") {
		t.Errorf("tasks[1].ID = %q, want prefix %q", tasks[1].ID, "02-build.md:")
	}

	remaining, _ := src.CountRemaining()
	completed, _ := src.CountCompleted()
	if remaining != 3 {
		t.Errorf("CountRemaining = %d, want 3", remaining)
	}
	if completed != 1 {
		t.Errorf("CountCompleted = %d, want 1", completed)
	}

	// Mark task in second file complete.
	if err := src.MarkComplete(tasks[1].ID); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Verify second file was updated.
	data, _ := os.ReadFile(file2)
	if !strings.Contains(string(data), "- [x] Build binary") {
		t.Error("Build binary not marked complete in 02-build.md")
	}
	if !strings.Contains(string(data), "- [ ] Run tests") {
		t.Error("Run tests should still be incomplete")
	}
}

// TestLiveCachedTaskSource wraps a YAML source with caching, marks complete,
// flushes, and verifies the file was updated.
func TestLiveCachedTaskSource(t *testing.T) {
	content := `tasks:
  - title: "Cached task 1"
    completed: false
  - title: "Cached task 2"
    completed: false
`
	path := writeTempYAML(t, content)
	inner := NewYamlTaskSource(path)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	// Parse through cache.
	tasks, err := cached.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}

	// Mark complete (buffered).
	if err := cached.MarkComplete("Cached task 1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Before flush: file unchanged, but cache filters pending.
	tasks, _ = cached.GetAllTasks()
	if len(tasks) != 1 {
		t.Errorf("after mark, before flush: got %d tasks, want 1", len(tasks))
	}
	if !cached.HasPendingWrites() {
		t.Error("expected pending writes before flush")
	}

	// Flush.
	if err := cached.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	// Verify file was updated.
	raw, _ := os.ReadFile(path)
	output := string(raw)
	if !strings.Contains(output, "completed: true") {
		t.Error("completed: true not found after flush")
	}

	if cached.HasPendingWrites() {
		t.Error("should have no pending writes after flush")
	}

	cached.Dispose()
}

// TestLiveFactory verifies the factory creates correct sources.
func TestLiveFactory(t *testing.T) {
	mdPath := writeTempMarkdown(t, "- [ ] Factory test\n")
	yamlPath := writeTempYAML(t, "tasks:\n  - title: Factory test\n")

	tests := []struct {
		opts    TaskSourceOptions
		wantErr bool
	}{
		{TaskSourceOptions{Type: TaskSourceMarkdown, FilePath: mdPath}, false},
		{TaskSourceOptions{Type: TaskSourceYAML, FilePath: yamlPath}, false},
		{TaskSourceOptions{Type: TaskSourceMarkdown, FilePath: ""}, true},
		{TaskSourceOptions{Type: "invalid"}, true},
	}

	for _, tt := range tests {
		src, err := CreateTaskSource(tt.opts)
		if tt.wantErr {
			if err == nil {
				t.Errorf("CreateTaskSource(%v): expected error", tt.opts)
			}
			continue
		}
		if err != nil {
			t.Errorf("CreateTaskSource(%v): %v", tt.opts, err)
			continue
		}
		tasks, err := src.GetAllTasks()
		if err != nil {
			t.Errorf("GetAllTasks for %v: %v", tt.opts.Type, err)
			continue
		}
		if len(tasks) != 1 {
			t.Errorf("type %v: got %d tasks, want 1", tt.opts.Type, len(tasks))
		}
	}
}
