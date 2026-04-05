package execution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/tasks"
)

func TestGetDeferredPath(t *testing.T) {
	p, err := GetDeferredPath("/tmp/project")
	if err != nil {
		t.Fatalf("GetDeferredPath: %v", err)
	}
	want := filepath.Join("/tmp/project", config.YarDir, "deferred.json")
	if p != want {
		t.Errorf("GetDeferredPath = %q, want %q", p, want)
	}
}

func TestLoadDeferredState_NoFile(t *testing.T) {
	dir := t.TempDir()
	state := LoadDeferredState(dir)
	if len(state.Tasks) != 0 {
		t.Errorf("expected empty tasks, got %d", len(state.Tasks))
	}
}

func TestLoadDeferredState_ValidFile(t *testing.T) {
	dir := t.TempDir()
	yarDir := filepath.Join(dir, config.YarDir)
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	state := DeferredState{
		Tasks: map[string]DeferredEntry{
			"yaml:task-1": {Count: 2, Last: "2025-01-01T00:00:00Z", Title: "Test task"},
		},
	}
	data, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(yarDir, "deferred.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	loaded := LoadDeferredState(dir)
	if len(loaded.Tasks) != 1 {
		t.Fatalf("expected 1 task, got %d", len(loaded.Tasks))
	}
	entry := loaded.Tasks["yaml:task-1"]
	if entry.Count != 2 {
		t.Errorf("count = %d, want 2", entry.Count)
	}
	if entry.Title != "Test task" {
		t.Errorf("title = %q, want %q", entry.Title, "Test task")
	}
}

func TestLoadDeferredState_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	yarDir := filepath.Join(dir, config.YarDir)
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yarDir, "deferred.json"), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	state := LoadDeferredState(dir)
	if len(state.Tasks) != 0 {
		t.Errorf("expected empty tasks for invalid JSON, got %d", len(state.Tasks))
	}
}

func TestLoadDeferredState_NullTasks(t *testing.T) {
	dir := t.TempDir()
	yarDir := filepath.Join(dir, config.YarDir)
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yarDir, "deferred.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	state := LoadDeferredState(dir)
	if state.Tasks == nil {
		t.Error("expected non-nil tasks map")
	}
	if len(state.Tasks) != 0 {
		t.Errorf("expected empty tasks, got %d", len(state.Tasks))
	}
}

func TestRecordDeferredTask(t *testing.T) {
	dir := t.TempDir()
	task := tasks.Task{ID: "1", Title: "My task"}

	count, err := RecordDeferredTask(tasks.TaskSourceYAML, task, dir, "")
	if err != nil {
		t.Fatalf("RecordDeferredTask: %v", err)
	}
	if count != 1 {
		t.Errorf("first record count = %d, want 1", count)
	}

	count, err = RecordDeferredTask(tasks.TaskSourceYAML, task, dir, "")
	if err != nil {
		t.Fatalf("RecordDeferredTask: %v", err)
	}
	if count != 2 {
		t.Errorf("second record count = %d, want 2", count)
	}

	// Verify persisted state
	state := LoadDeferredState(dir)
	entry, ok := state.Tasks["yaml:1"]
	if !ok {
		t.Fatal("expected entry for key yaml:1")
	}
	if entry.Count != 2 {
		t.Errorf("persisted count = %d, want 2", entry.Count)
	}
	if entry.Title != "My task" {
		t.Errorf("persisted title = %q, want %q", entry.Title, "My task")
	}
	if entry.Last == "" {
		t.Error("expected non-empty last timestamp")
	}
}

func TestRecordDeferredTask_WithPrdFile(t *testing.T) {
	dir := t.TempDir()
	task := tasks.Task{ID: "42", Title: "PRD task"}

	count, err := RecordDeferredTask(tasks.TaskSourceJSON, task, dir, "prd.json")
	if err != nil {
		t.Fatalf("RecordDeferredTask: %v", err)
	}
	if count != 1 {
		t.Errorf("count = %d, want 1", count)
	}

	state := LoadDeferredState(dir)
	if _, ok := state.Tasks["json:prd.json:42"]; !ok {
		t.Error("expected entry with prdFile in key")
	}
}

func TestRecordDeferredTask_TimestampFormat(t *testing.T) {
	dir := t.TempDir()
	task := tasks.Task{ID: "ts-fmt", Title: "Timestamp test"}

	_, err := RecordDeferredTask(tasks.TaskSourceYAML, task, dir, "")
	if err != nil {
		t.Fatalf("RecordDeferredTask: %v", err)
	}

	state := LoadDeferredState(dir)
	entry := state.Tasks["yaml:ts-fmt"]
	// JS toISOString() always produces milliseconds: "2025-01-01T00:00:00.000Z"
	// Verify the timestamp has the .NNNZ format (3 decimal places)
	if len(entry.Last) < 24 || entry.Last[19] != '.' || entry.Last[23] != 'Z' {
		t.Errorf("timestamp %q does not match JS toISOString() format (expected .NNNZ suffix)", entry.Last)
	}
}

func TestClearDeferredTask(t *testing.T) {
	dir := t.TempDir()
	task := tasks.Task{ID: "1", Title: "My task"}

	// Record then clear
	if _, err := RecordDeferredTask(tasks.TaskSourceYAML, task, dir, ""); err != nil {
		t.Fatal(err)
	}
	if err := ClearDeferredTask(tasks.TaskSourceYAML, task, dir, ""); err != nil {
		t.Fatalf("ClearDeferredTask: %v", err)
	}

	state := LoadDeferredState(dir)
	if len(state.Tasks) != 0 {
		t.Errorf("expected 0 tasks after clear, got %d", len(state.Tasks))
	}
}

func TestClearDeferredTask_NonExistent(t *testing.T) {
	dir := t.TempDir()
	task := tasks.Task{ID: "999", Title: "Ghost"}

	// Clearing a non-existent entry should be a no-op
	if err := ClearDeferredTask(tasks.TaskSourceYAML, task, dir, ""); err != nil {
		t.Fatalf("ClearDeferredTask on non-existent: %v", err)
	}
}

func TestBuildDeferredKey(t *testing.T) {
	tests := []struct {
		name    string
		srcType tasks.TaskSourceType
		task    tasks.Task
		prd     string
		want    string
	}{
		{"no prd", tasks.TaskSourceYAML, tasks.Task{ID: "1"}, "", "yaml:1"},
		{"with prd", tasks.TaskSourceJSON, tasks.Task{ID: "42"}, "prd.json", "json:prd.json:42"},
		{"markdown", tasks.TaskSourceMarkdown, tasks.Task{ID: "5"}, "", "markdown:5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildDeferredKey(tt.srcType, tt.task, tt.prd)
			if got != tt.want {
				t.Errorf("buildDeferredKey = %q, want %q", got, tt.want)
			}
		})
	}
}
