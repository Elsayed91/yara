package execution

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/config"
)

// ConflictEntry is the enriched conflict record persisted to .yara/conflicts.json
// and exposed to the web UI. It extends the minimal daemon.ConflictInfo with task
// context, pipeline info, AI attempt details, and blocked task tracking.
type ConflictEntry struct {
	// Core identity
	ID              string   `json:"id"`
	Branch          string   `json:"branch"`
	TargetBranch    string   `json:"targetBranch"`
	ConflictedFiles []string `json:"conflictedFiles"`
	Status          string   `json:"status"` // "pending", "resolving", "resolved", "aborted"

	// Task context — what produced this conflict
	TaskTitle string `json:"taskTitle,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
	Pipeline  string `json:"pipeline,omitempty"`

	// AI resolution attempt
	AIAttempted bool   `json:"aiAttempted"`
	AIError     string `json:"aiError,omitempty"`

	// Blocked tasks — tasks that cannot run until this conflict is resolved
	BlockedTasks []BlockedTask `json:"blockedTasks,omitempty"`

	// Worktree preservation
	WorktreeDir string `json:"worktreeDir,omitempty"`

	// Timestamps
	CreatedAt  time.Time  `json:"createdAt"`
	ResolvedAt *time.Time `json:"resolvedAt,omitempty"`
}

// BlockedTask identifies a task that is blocked by an unresolved conflict.
type BlockedTask struct {
	TaskID   string `json:"taskId"`
	Title    string `json:"title"`
	Pipeline string `json:"pipeline,omitempty"`
	Reason   string `json:"reason"` // e.g. "depends on unmerged branch yara/agent-3-..."
}

// ConflictState manages the set of active conflicts persisted to disk.
// It is safe for concurrent use.
type ConflictState struct {
	mu       sync.Mutex
	filePath string
	entries  map[string]*ConflictEntry
}

// conflictStateFile is the on-disk JSON representation.
type conflictStateFile struct {
	Conflicts []*ConflictEntry `json:"conflicts"`
}

// NewConflictState creates a ConflictState backed by .yara/conflicts.json
// in the given work directory. It loads existing state from disk if present.
func NewConflictState(workDir string) (*ConflictState, error) {
	fp := filepath.Join(workDir, config.YarDir, "conflicts.json")
	cs := &ConflictState{
		filePath: fp,
		entries:  make(map[string]*ConflictEntry),
	}
	if err := cs.load(); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("load conflict state: %w", err)
	}
	return cs, nil
}

// load reads the state file from disk.
func (cs *ConflictState) load() error {
	data, err := os.ReadFile(cs.filePath)
	if err != nil {
		return err
	}
	var file conflictStateFile
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("parse conflict state: %w", err)
	}
	cs.entries = make(map[string]*ConflictEntry, len(file.Conflicts))
	for _, c := range file.Conflicts {
		cs.entries[c.ID] = c
	}
	return nil
}

// save writes the current state to disk.
func (cs *ConflictState) save() error {
	file := conflictStateFile{
		Conflicts: cs.allEntriesLocked(),
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal conflict state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(cs.filePath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(cs.filePath, data, 0o644)
}

// allEntriesLocked returns all entries as a slice. Caller must hold cs.mu.
func (cs *ConflictState) allEntriesLocked() []*ConflictEntry {
	entries := make([]*ConflictEntry, 0, len(cs.entries))
	for _, e := range cs.entries {
		entries = append(entries, e)
	}
	return entries
}

// AddConflict records a new unresolved conflict and persists it.
func (cs *ConflictState) AddConflict(entry ConflictEntry) (*ConflictEntry, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if entry.ID == "" {
		entry.ID = generateConflictID()
	}
	if entry.Status == "" {
		entry.Status = "pending"
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}

	cs.entries[entry.ID] = &entry
	if err := cs.save(); err != nil {
		return nil, fmt.Errorf("save conflict: %w", err)
	}
	return &entry, nil
}

// ResolveConflict marks a conflict as resolved and persists the change.
func (cs *ConflictState) ResolveConflict(id string) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	entry, ok := cs.entries[id]
	if !ok {
		return fmt.Errorf("conflict %q not found", id)
	}
	entry.Status = "resolved"
	now := time.Now()
	entry.ResolvedAt = &now
	return cs.save()
}

// AbortConflict marks a conflict as aborted (user chose to discard the branch).
func (cs *ConflictState) AbortConflict(id string) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	entry, ok := cs.entries[id]
	if !ok {
		return fmt.Errorf("conflict %q not found", id)
	}
	entry.Status = "aborted"
	now := time.Now()
	entry.ResolvedAt = &now
	return cs.save()
}

// RemoveConflict deletes a conflict entry entirely.
func (cs *ConflictState) RemoveConflict(id string) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	delete(cs.entries, id)
	return cs.save()
}

// GetConflict returns a single conflict by ID, or nil if not found.
func (cs *ConflictState) GetConflict(id string) *ConflictEntry {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.entries[id]
}

// GetPending returns all conflicts with status "pending".
func (cs *ConflictState) GetPending() []*ConflictEntry {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	var pending []*ConflictEntry
	for _, e := range cs.entries {
		if e.Status == "pending" {
			pending = append(pending, e)
		}
	}
	return pending
}

// GetAll returns all conflict entries regardless of status.
func (cs *ConflictState) GetAll() []*ConflictEntry {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.allEntriesLocked()
}

// HasPending returns true if there are any unresolved conflicts.
func (cs *ConflictState) HasPending() bool {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	for _, e := range cs.entries {
		if e.Status == "pending" {
			return true
		}
	}
	return false
}

// IsTaskBlocked checks if a task (by title) is blocked by any pending conflict.
func (cs *ConflictState) IsTaskBlocked(taskTitle string) bool {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	for _, e := range cs.entries {
		if e.Status != "pending" {
			continue
		}
		for _, bt := range e.BlockedTasks {
			if bt.Title == taskTitle {
				return true
			}
		}
	}
	return false
}

// ComputeBlockedTasks determines which tasks are blocked by a conflict,
// based on the execution mode and task structure.
//
// For sequential mode: all tasks after the conflicted task are blocked.
// For parallel mode: all tasks in groups after the conflicted task's group.
// For pipeline mode: remaining tasks in the same pipeline.
func ComputeBlockedTasks(
	conflictTaskTitle string,
	conflictPipeline string,
	allTasks []BlockedTaskCandidate,
	mode string,
) []BlockedTask {
	var blocked []BlockedTask

	switch mode {
	case "pipeline":
		// Block remaining tasks in the same pipeline after the conflicted task.
		found := false
		for _, t := range allTasks {
			if t.Title == conflictTaskTitle {
				found = true
				continue
			}
			if found && t.Pipeline == conflictPipeline {
				blocked = append(blocked, BlockedTask{
					TaskID:   t.ID,
					Title:    t.Title,
					Pipeline: t.Pipeline,
					Reason:   fmt.Sprintf("blocked by unresolved conflict in pipeline %q", conflictPipeline),
				})
			}
		}

	case "parallel":
		// Block all tasks in groups after the conflicted task's group.
		conflictGroup := -1
		for _, t := range allTasks {
			if t.Title == conflictTaskTitle {
				conflictGroup = t.ParallelGroup
				break
			}
		}
		if conflictGroup >= 0 {
			for _, t := range allTasks {
				if t.ParallelGroup > conflictGroup {
					blocked = append(blocked, BlockedTask{
						TaskID: t.ID,
						Title:  t.Title,
						Reason: fmt.Sprintf("blocked by unresolved conflict in group %d", conflictGroup),
					})
				}
			}
		}

	default: // sequential
		// Block all tasks after the conflicted task.
		found := false
		for _, t := range allTasks {
			if t.Title == conflictTaskTitle {
				found = true
				continue
			}
			if found {
				blocked = append(blocked, BlockedTask{
					TaskID: t.ID,
					Title:  t.Title,
					Reason: "blocked by prior unresolved merge conflict",
				})
			}
		}
	}

	return blocked
}

// BlockedTaskCandidate is the minimal task info needed to compute blocked tasks.
type BlockedTaskCandidate struct {
	ID            string
	Title         string
	Pipeline      string
	ParallelGroup int
}

// generateConflictID creates a unique conflict identifier.
func generateConflictID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "conflict-" + hex.EncodeToString(b)
}
