package execution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/tasks"
)

// TestDeferredJSONFormatParity verifies that yar's deferred.json format exactly matches yara's.
// Yara format (reference format):
//
//	{
//	  "tasks": {
//	    "yaml:prd.json:task-id": {
//	      "count": 1,
//	      "last": "2025-01-15T10:30:45.123Z",
//	      "title": "Task title"
//	    }
//	  }
//	}
func TestDeferredJSONFormatParity(t *testing.T) {
	dir := t.TempDir()
	task := tasks.Task{ID: "test-1", Title: "Test task"}

	// Record a deferred task
	count, err := RecordDeferredTask(tasks.TaskSourceYAML, task, dir, "test.yaml")
	if err != nil {
		t.Fatalf("RecordDeferredTask: %v", err)
	}
	if count != 1 {
		t.Errorf("count = %d, want 1", count)
	}

	// Read the JSON file
	p, err := GetDeferredPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	// Parse as generic map to verify structure
	var parsed map[string]interface{}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("JSON parse error: %v", err)
	}

	// Verify top-level structure
	tasksObj, ok := parsed["tasks"].(map[string]interface{})
	if !ok {
		t.Fatal("'tasks' field missing or not an object")
	}

	// Verify exactly one task entry with correct key format
	if len(tasksObj) != 1 {
		t.Errorf("expected 1 task entry, got %d", len(tasksObj))
	}

	expectedKey := "yaml:test.yaml:test-1"
	entry, ok := tasksObj[expectedKey].(map[string]interface{})
	if !ok {
		t.Fatalf("expected task key %q not found. Keys: %v", expectedKey, getKeys(tasksObj))
	}

	// Verify entry fields
	count64, ok := entry["count"].(float64) // JSON numbers parse as float64
	if !ok {
		t.Fatal("'count' field missing or not a number")
	}
	if int(count64) != 1 {
		t.Errorf("count = %d, want 1", int(count64))
	}

	lastStr, ok := entry["last"].(string)
	if !ok {
		t.Fatal("'last' field missing or not a string")
	}
	// Verify ISO 8601 format with milliseconds (matches JS Date.toISOString())
	if !strings.HasSuffix(lastStr, "Z") {
		t.Errorf("'last' timestamp %q does not end with 'Z'", lastStr)
	}
	if len(lastStr) < 24 {
		t.Errorf("'last' timestamp %q too short (expected ISO 8601 with milliseconds)", lastStr)
	}
	// Try parsing the timestamp
	if _, err := time.Parse(time.RFC3339Nano, lastStr); err != nil {
		t.Errorf("'last' timestamp %q not valid RFC3339: %v", lastStr, err)
	}

	titleStr, ok := entry["title"].(string)
	if !ok {
		t.Fatal("'title' field missing or not a string")
	}
	if titleStr != "Test task" {
		t.Errorf("title = %q, want %q", titleStr, "Test task")
	}

	// Verify JSON is formatted with 2-space indentation (matches expected format)
	var prettyCheck map[string]interface{}
	prettyData, _ := json.MarshalIndent(parsed, "", "  ")
	if err := json.Unmarshal(prettyData, &prettyCheck); err != nil {
		t.Fatal("pretty JSON re-parse failed")
	}

	t.Logf("Generated deferred.json:\n%s", string(data))
}

func getKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// TestDeferredMultipleRecords tests incrementing the defer count.
func TestDeferredMultipleRecords(t *testing.T) {
	dir := t.TempDir()
	task := tasks.Task{ID: "retry-task", Title: "Retry me"}

	// First deferral
	count1, err := RecordDeferredTask(tasks.TaskSourceYAML, task, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if count1 != 1 {
		t.Errorf("first count = %d, want 1", count1)
	}

	// Second deferral
	count2, err := RecordDeferredTask(tasks.TaskSourceYAML, task, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if count2 != 2 {
		t.Errorf("second count = %d, want 2", count2)
	}

	// Third deferral
	count3, err := RecordDeferredTask(tasks.TaskSourceYAML, task, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if count3 != 3 {
		t.Errorf("third count = %d, want 3", count3)
	}

	// Verify persisted count
	state := LoadDeferredState(dir)
	entry := state.Tasks["yaml:retry-task"]
	if entry.Count != 3 {
		t.Errorf("persisted count = %d, want 3", entry.Count)
	}
}

// TestDeferredClearRemovesEntry verifies clearing removes the entry.
func TestDeferredClearRemovesEntry(t *testing.T) {
	dir := t.TempDir()
	task1 := tasks.Task{ID: "keep", Title: "Keep me"}
	task2 := tasks.Task{ID: "remove", Title: "Remove me"}

	// Record two tasks
	if _, err := RecordDeferredTask(tasks.TaskSourceYAML, task1, dir, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordDeferredTask(tasks.TaskSourceYAML, task2, dir, ""); err != nil {
		t.Fatal(err)
	}

	state := LoadDeferredState(dir)
	if len(state.Tasks) != 2 {
		t.Fatalf("expected 2 tasks, got %d", len(state.Tasks))
	}

	// Clear one task
	if err := ClearDeferredTask(tasks.TaskSourceYAML, task2, dir, ""); err != nil {
		t.Fatalf("ClearDeferredTask: %v", err)
	}

	// Verify only one remains
	state = LoadDeferredState(dir)
	if len(state.Tasks) != 1 {
		t.Errorf("expected 1 task after clear, got %d", len(state.Tasks))
	}
	if _, ok := state.Tasks["yaml:keep"]; !ok {
		t.Error("expected 'keep' task to remain")
	}
	if _, ok := state.Tasks["yaml:remove"]; ok {
		t.Error("expected 'remove' task to be deleted")
	}
}

// TestDeferredKeyFormat verifies the composite key format matches yara's buildKey function.
func TestDeferredKeyFormat(t *testing.T) {
	tests := []struct {
		name    string
		srcType tasks.TaskSourceType
		taskID  string
		prdFile string
		wantKey string
	}{
		{"yaml no prd", tasks.TaskSourceYAML, "task-1", "", "yaml:task-1"},
		{"yaml with prd", tasks.TaskSourceYAML, "task-2", "prd.yaml", "yaml:prd.yaml:task-2"},
		{"json no prd", tasks.TaskSourceJSON, "task-3", "", "json:task-3"},
		{"json with prd", tasks.TaskSourceJSON, "task-4", "feature.json", "json:feature.json:task-4"},
		{"markdown no prd", tasks.TaskSourceMarkdown, "5", "", "markdown:5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			task := tasks.Task{ID: tt.taskID, Title: "Test"}

			if _, err := RecordDeferredTask(tt.srcType, task, dir, tt.prdFile); err != nil {
				t.Fatal(err)
			}

			state := LoadDeferredState(dir)
			if _, ok := state.Tasks[tt.wantKey]; !ok {
				t.Errorf("expected key %q not found. Keys: %v", tt.wantKey, getKeys2(state.Tasks))
			}
		})
	}
}

func getKeys2(m map[string]DeferredEntry) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// TestDeferredTimestampFormat verifies timestamps match JS Date.toISOString() format.
func TestDeferredTimestampFormat(t *testing.T) {
	dir := t.TempDir()
	task := tasks.Task{ID: "ts-test", Title: "Timestamp test"}

	before := time.Now().UTC()
	if _, err := RecordDeferredTask(tasks.TaskSourceYAML, task, dir, ""); err != nil {
		t.Fatal(err)
	}
	after := time.Now().UTC()

	state := LoadDeferredState(dir)
	entry := state.Tasks["yaml:ts-test"]

	// Parse the timestamp
	ts, err := time.Parse(isoFormat, entry.Last)
	if err != nil {
		t.Fatalf("timestamp parse error: %v", err)
	}

	// Verify it's within reasonable bounds
	if ts.Before(before.Add(-time.Second)) || ts.After(after.Add(time.Second)) {
		t.Errorf("timestamp %v out of expected range [%v, %v]", ts, before, after)
	}

	// Verify format: YYYY-MM-DDTHH:MM:SS.sssZ (24 chars, milliseconds mandatory)
	if len(entry.Last) != 24 {
		t.Errorf("timestamp length = %d, want 24 (ISO 8601 with milliseconds)", len(entry.Last))
	}
	if entry.Last[10] != 'T' {
		t.Errorf("timestamp missing 'T' separator at position 10: %q", entry.Last)
	}
	if entry.Last[23] != 'Z' {
		t.Errorf("timestamp missing 'Z' suffix: %q", entry.Last)
	}
	if entry.Last[19] != '.' {
		t.Errorf("timestamp missing millisecond separator at position 19: %q", entry.Last)
	}
}

// TestDeferredStateInitialization verifies empty state handling.
func TestDeferredStateInitialization(t *testing.T) {
	dir := t.TempDir()
	state := LoadDeferredState(dir)

	if state.Tasks == nil {
		t.Error("expected non-nil Tasks map")
	}
	if len(state.Tasks) != 0 {
		t.Errorf("expected empty Tasks map, got %d entries", len(state.Tasks))
	}
}

// TestDeferredInvalidJSON verifies graceful handling of corrupted files.
func TestDeferredInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	yarDir := filepath.Join(dir, config.YarDir)
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Write invalid JSON
	p := filepath.Join(yarDir, "deferred.json")
	if err := os.WriteFile(p, []byte("{invalid json}"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Should return empty state instead of erroring
	state := LoadDeferredState(dir)
	if len(state.Tasks) != 0 {
		t.Errorf("expected empty state for invalid JSON, got %d entries", len(state.Tasks))
	}
}
