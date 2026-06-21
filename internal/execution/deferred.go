package execution

import (
	"encoding/json"
	"log/slog"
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
//
// Falling back to empty state on a read/parse error is intentional (a missing
// file is the normal first-run case), but for a file that exists yet can't be
// read or parsed this silently discards every task's accumulated defer count —
// tasks that should have been abandoned get retried from scratch. Those two
// cases are logged so the reset isn't invisible; a missing file is not.
func LoadDeferredState(workDir string) DeferredState {
	empty := DeferredState{Tasks: map[string]DeferredEntry{}}

	p, err := GetDeferredPath(workDir)
	if err != nil {
		return empty
	}

	data, err := os.ReadFile(p)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("deferred: cannot read state file, treating defer counts as empty",
				"path", p, "error", err)
		}
		return empty
	}

	var state DeferredState
	if err := json.Unmarshal(data, &state); err != nil {
		slog.Warn("deferred: corrupt state file, treating defer counts as empty",
			"path", p, "error", err)
		return empty
	}
	if state.Tasks == nil {
		return empty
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

	// Write atomically: write to a uniquely-named temp file in the same
	// directory, then rename over the target. Rename is atomic on POSIX, so a
	// concurrent reader always sees either the complete old file or the
	// complete new file — never a half-truncated one. A unique temp name (vs a
	// fixed ".tmp" suffix) prevents two processes from clobbering each other's
	// temp file. This does NOT make the read-modify-write cycle atomic across
	// processes (a lost-update window remains without a file lock), but it does
	// eliminate torn reads, which would otherwise be silently swallowed by
	// LoadDeferredState and reset every task's deferral count to zero.
	tmp, err := os.CreateTemp(yarDir, "deferred-*.json.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, p); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// RecordDeferredTask increments the defer count for a task and persists state.
// Returns the new count.
//
// The load→modify→write cycle is wrapped in an exclusive cross-process lock so
// two yara processes sharing a .yara directory cannot lose each other's updates
// (e.g. both reading count=1 and both writing count=2). The lock is a no-op on
// platforms without flock — see acquireDeferredLock.
func RecordDeferredTask(sourceType tasks.TaskSourceType, task tasks.Task, workDir string, prdFile string) (int, error) {
	unlock, err := acquireDeferredLock(workDir)
	if err != nil {
		return 0, err
	}
	defer unlock()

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
//
// Like RecordDeferredTask, the load→modify→write cycle is held under an
// exclusive cross-process lock so a concurrent record cannot resurrect the
// entry this call is clearing (or vice versa).
func ClearDeferredTask(sourceType tasks.TaskSourceType, task tasks.Task, workDir string, prdFile string) error {
	unlock, err := acquireDeferredLock(workDir)
	if err != nil {
		return err
	}
	defer unlock()

	state := LoadDeferredState(workDir)
	key := buildDeferredKey(sourceType, task, prdFile)
	if _, ok := state.Tasks[key]; !ok {
		return nil
	}
	delete(state.Tasks, key)
	return writeDeferredState(workDir, state)
}
