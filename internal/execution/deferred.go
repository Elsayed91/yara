package execution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/tasks"
)

// isoFormat matches JavaScript's Date.toISOString() output (ISO 8601 with milliseconds).
const isoFormat = "2006-01-02T15:04:05.000Z"

// DeferredEntry tracks how many times a task has been deferred.
type DeferredEntry struct {
	Count int    `json:"count"`
	Last  string `json:"last"`
	Title string `json:"title"`
}

// DeferredState holds all deferred task entries, keyed by a composite string.
type DeferredState struct {
	Tasks map[string]DeferredEntry `json:"tasks"`
}

// GetDeferredPath returns the path to the deferred.json file.
func GetDeferredPath(workDir string) (string, error) {
	yarDir, err := config.GetYarDir(workDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(yarDir, "deferred.json"), nil
}

func buildDeferredKey(sourceType tasks.TaskSourceType, task tasks.Task, prdFile string) string {
	if prdFile != "" {
		return string(sourceType) + ":" + prdFile + ":" + task.ID
	}
	return string(sourceType) + ":" + task.ID
}

// LoadDeferredState reads the deferred state from disk.
// Returns an empty state if the file doesn't exist or can't be parsed.
func LoadDeferredState(workDir string) DeferredState {
	p, err := GetDeferredPath(workDir)
	if err != nil {
		return DeferredState{Tasks: map[string]DeferredEntry{}}
	}

	data, err := os.ReadFile(p)
	if err != nil {
		return DeferredState{Tasks: map[string]DeferredEntry{}}
	}

	var state DeferredState
	if err := json.Unmarshal(data, &state); err != nil {
		return DeferredState{Tasks: map[string]DeferredEntry{}}
	}
	if state.Tasks == nil {
		return DeferredState{Tasks: map[string]DeferredEntry{}}
	}
	return state
}

func writeDeferredState(workDir string, state DeferredState) error {
	yarDir, err := config.GetYarDir(workDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		return err
	}
	p, err := GetDeferredPath(workDir)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// RecordDeferredTask increments the defer count for a task and persists state.
// Returns the new count.
func RecordDeferredTask(sourceType tasks.TaskSourceType, task tasks.Task, workDir string, prdFile string) (int, error) {
	state := LoadDeferredState(workDir)
	key := buildDeferredKey(sourceType, task, prdFile)
	existing := state.Tasks[key]
	nextCount := existing.Count + 1
	state.Tasks[key] = DeferredEntry{
		Count: nextCount,
		Last:  time.Now().UTC().Format(isoFormat),
		Title: task.Title,
	}
	if err := writeDeferredState(workDir, state); err != nil {
		return 0, err
	}
	return nextCount, nil
}

// ClearDeferredTask removes a task's deferred entry and persists state.
func ClearDeferredTask(sourceType tasks.TaskSourceType, task tasks.Task, workDir string, prdFile string) error {
	state := LoadDeferredState(workDir)
	key := buildDeferredKey(sourceType, task, prdFile)
	if _, ok := state.Tasks[key]; !ok {
		return nil
	}
	delete(state.Tasks, key)
	return writeDeferredState(workDir, state)
}
