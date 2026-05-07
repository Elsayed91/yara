package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/tasks"
)

// Scanner watches tracked projects for task files and detects changes.
type Scanner struct {
	registry *daemon.Registry
	hub      *Hub

	mu        sync.RWMutex
	// discovered maps "projectDir::taskFile" -> DiscoveredLoop
	discovered map[string]*daemon.DiscoveredLoop
	// prevFileState maps loopID -> whether file existed last scan
	prevFileState map[string]bool

	stopCh   chan struct{}
	stopOnce sync.Once
}

// NewScanner creates a new task file scanner.
func NewScanner(registry *daemon.Registry, hub *Hub) *Scanner {
	return &Scanner{
		registry:      registry,
		hub:           hub,
		discovered:    make(map[string]*daemon.DiscoveredLoop),
		prevFileState: make(map[string]bool),
		stopCh:        make(chan struct{}),
	}
}

// Start begins periodic scanning. Call Stop() to terminate.
func (s *Scanner) Start(interval time.Duration) {
	// Initial scan immediately.
	s.scan()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.scan()
			case <-s.stopCh:
				return
			}
		}
	}()
}

// Stop terminates the scanner. Safe to call multiple times.
func (s *Scanner) Stop() {
	s.stopOnce.Do(func() { close(s.stopCh) })
}

// GetDiscovered returns all discovered loops.
func (s *Scanner) GetDiscovered() []*daemon.DiscoveredLoop {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*daemon.DiscoveredLoop, 0, len(s.discovered))
	for _, d := range s.discovered {
		cp := *d
		result = append(result, &cp)
	}
	return result
}

func (s *Scanner) scan() {
	store := s.registry.Store()
	if store == nil {
		return
	}

	projects, err := store.ListProjects()
	if err != nil {
		slog.Warn("scanner: failed to list projects", "error", err)
		return
	}

	newDiscovered := make(map[string]*daemon.DiscoveredLoop)
	changed := false

	// Get all loops to match task files to existing loops.
	allLoops := s.registry.GetAll()

	for _, proj := range projects {
		tasksDir := filepath.Join(proj.RepoPath, ".yara", "tasks")
		entries, err := os.ReadDir(tasksDir)
		if err != nil {
			continue // .yara/tasks/ doesn't exist, skip
		}

		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			ext := strings.ToLower(filepath.Ext(name))
			if ext != ".yaml" && ext != ".yml" && ext != ".json" && ext != ".md" {
				continue
			}

			absPath := filepath.Join(tasksDir, name)
			relPath := filepath.Join(".yara", "tasks", name)

			info, err := entry.Info()
			if err != nil {
				continue
			}

			// Parse the task file to get counts. A parse error (missing file,
			// mid-save truncation, invalid YAML) must never propagate into
			// registry state — we leave counters untouched and fall back to
			// any previously-known discovered entry for this file.
			total, done, remaining, parseErr := parseTaskFileCounts(absPath, ext)

			key := proj.RepoPath + "::" + relPath

			// Find matching loops (active or most recent finished).
			activeLoopID := ""
			lastLoopID := ""
			lastLoopState := ""
			var lastRegistered time.Time
			for _, loop := range allLoops {
				if loop.ProjectDir != proj.RepoPath {
					continue
				}
				loopFile := normalizeTaskFile(loop.TaskFile, loop.ProjectDir)
				if loopFile != relPath {
					continue
				}
				if loop.State == daemon.LoopStateRunning || loop.State == daemon.LoopStatePaused || loop.State == daemon.LoopStateWaitingHuman {
					activeLoopID = loop.ID
				} else if loop.RegisteredAt.After(lastRegistered) {
					lastLoopID = loop.ID
					lastLoopState = string(loop.State)
					lastRegistered = loop.RegisteredAt
				}
			}

			// When we couldn't parse the file, preserve the prior discovered
			// snapshot (if any) so the dashboard doesn't flicker to zero
			// counts while the user is editing, and skip all registry
			// mutations tied to file state.
			if parseErr != nil {
				slog.Debug("scanner: skipping sync due to parse error", "file", absPath, "error", parseErr)
				s.mu.RLock()
				if prev, ok := s.discovered[key]; ok {
					cp := *prev
					cp.FileModTime = info.ModTime()
					cp.ActiveLoopID = activeLoopID
					cp.LastLoopID = lastLoopID
					cp.LastLoopState = lastLoopState
					newDiscovered[key] = &cp
				}
				s.mu.RUnlock()
				continue
			}

			hasNewTasks := false
			if (lastLoopState == "completed" || lastLoopState == "stopped" || lastLoopState == "failed") && remaining > 0 {
				hasNewTasks = true
			}

			// Sync file-derived task counts to matching loop sessions.
			// SyncFileTaskCounts internally enforces invariants (zero/zero
			// no-op, TasksTotal ≥ TasksDone, no regression for active loops)
			// so a legitimately-empty file here still cannot corrupt state.
			if activeLoopID != "" {
				if s.registry.SyncFileTaskCounts(activeLoopID, total, done) {
					changed = true
				}
			}
			if lastLoopID != "" {
				if s.registry.SyncFileTaskCounts(lastLoopID, total, done) {
					changed = true
				}
			}

			// If no loop exists for this file, register it as a pending loop
			// so the dashboard treats it identically to started loops. Only
			// auto-materialize when the file actually has tasks — an empty
			// or task-less file shouldn't manifest a phantom loop entry.
			if activeLoopID == "" && lastLoopID == "" && total > 0 {
				pendingID := s.findOrCreatePendingID(name, proj.RepoPath)
				if existing, exists := s.registry.Get(pendingID); !exists {
					s.registry.Register(&daemon.LoopSession{
						ID:           pendingID,
						ProjectDir:   proj.RepoPath,
						ProjectName:  proj.Name,
						TaskFile:     relPath,
						State:        daemon.LoopStatePending,
						TasksTotal:   total,
						TasksDone:    done,
						RegisteredAt: info.ModTime(),
					})
					changed = true
				} else if existing.ProjectDir == proj.RepoPath {
					// Update counts on existing pending session for this project.
					if s.registry.SyncFileTaskCounts(pendingID, total, done) {
						changed = true
					}
				}
			}

			dl := &daemon.DiscoveredLoop{
				ProjectName:    proj.Name,
				ProjectDir:     proj.RepoPath,
				TaskFile:       relPath,
				TasksTotal:     total,
				TasksDone:      done,
				TasksRemaining: remaining,
				FileModTime:    info.ModTime(),
				ActiveLoopID:   activeLoopID,
				LastLoopID:     lastLoopID,
				LastLoopState:  lastLoopState,
				HasNewTasks:    hasNewTasks,
			}

			newDiscovered[key] = dl

			// Check if this is new or changed.
			s.mu.RLock()
			prev, existed := s.discovered[key]
			s.mu.RUnlock()
			if !existed || prev.TasksTotal != total || prev.TasksDone != done ||
				prev.ActiveLoopID != activeLoopID || prev.HasNewTasks != hasNewTasks ||
				prev.LastLoopID != lastLoopID {
				changed = true
			}
		}
	}

	// Check for deleted files: task files that were in previous scan but not in current.
	s.mu.RLock()
	for key := range s.discovered {
		if _, exists := newDiscovered[key]; !exists {
			changed = true
		}
	}
	s.mu.RUnlock()

	// Update file state on existing loops.
	s.updateLoopFileState(allLoops, newDiscovered)

	s.mu.Lock()
	s.discovered = newDiscovered
	s.mu.Unlock()

	if changed {
		s.broadcastDiscovered()
	}
}

// updateLoopFileState checks each loop's task file and updates FileState.
func (s *Scanner) updateLoopFileState(loops []*daemon.LoopSession, discovered map[string]*daemon.DiscoveredLoop) {
	activeIDs := make(map[string]bool, len(loops))
	for _, loop := range loops {
		if loop.TaskFile == "" {
			continue
		}
		activeIDs[loop.ID] = true

		relFile := normalizeTaskFile(loop.TaskFile, loop.ProjectDir)
		key := loop.ProjectDir + "::" + relFile

		_, fileExists := discovered[key]

		prevExists, tracked := s.prevFileState[loop.ID]
		if tracked && prevExists == fileExists {
			continue // no change
		}
		s.prevFileState[loop.ID] = fileExists

		newState := daemon.FileStateExists
		if !fileExists {
			// Double-check by stat-ing the file directly (it might be outside .yara/tasks/).
			absPath := loop.TaskFile
			if !filepath.IsAbs(absPath) {
				absPath = filepath.Join(loop.ProjectDir, absPath)
			}
			if _, err := os.Stat(absPath); os.IsNotExist(err) {
				newState = daemon.FileStateDeleted
			}
		}

		s.registry.SetFileState(loop.ID, newState)

		// Auto-soft-delete pending/completed loops whose task file no longer
		// exists — they're zombie entries that clutter the dashboard.
		if newState == daemon.FileStateDeleted && loop.DeletedAt.IsZero() &&
			(loop.State == daemon.LoopStatePending || loop.State == daemon.LoopStateCompleted || loop.State == daemon.LoopStateStopped) {
			s.registry.DeleteLoop(loop.ID)
		}
	}

	// Prune prevFileState for loops that no longer exist.
	for id := range s.prevFileState {
		if !activeIDs[id] {
			delete(s.prevFileState, id)
		}
	}
}

// broadcastDiscovered sends the current discovered loops to all dashboard clients.
func (s *Scanner) broadcastDiscovered() {
	s.mu.RLock()
	discovered := make([]*daemon.DiscoveredLoop, 0, len(s.discovered))
	for _, d := range s.discovered {
		cp := *d
		discovered = append(discovered, &cp)
	}
	s.mu.RUnlock()

	msg := map[string]any{
		"type":       "discovered",
		"discovered": discovered,
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	s.hub.BroadcastRaw(data)
}

// findOrCreatePendingID returns an available loop ID for a pending loop.
// If the base slug is taken by a loop from a different project, it appends
// a numeric suffix to avoid cross-project collisions.
func (s *Scanner) findOrCreatePendingID(fileName, projectDir string) string {
	base := deriveLoopIDFromFile(fileName)
	existing, exists := s.registry.Get(base)
	if !exists || existing.ProjectDir == projectDir {
		return base
	}
	// Collision with a different project — find a unique suffix.
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		ex, exists := s.registry.Get(candidate)
		if !exists || ex.ProjectDir == projectDir {
			return candidate
		}
	}
}

// deriveLoopIDFromFile produces a slug from a task filename, matching the
// logic in deriveLoopID so that when a real loop starts it reuses the same ID.
func deriveLoopIDFromFile(fileName string) string {
	ext := filepath.Ext(fileName)
	base := strings.TrimSuffix(fileName, ext)
	base = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(base), "-"), "-")
	if base == "" {
		base = "loop"
	}
	return base
}

// normalizeTaskFile converts an absolute or relative task file path to a
// consistent relative form for matching.
func normalizeTaskFile(taskFile, projectDir string) string {
	if filepath.IsAbs(taskFile) {
		if rel, err := filepath.Rel(projectDir, taskFile); err == nil {
			return filepath.Clean(rel)
		}
	}
	return filepath.Clean(taskFile)
}

// parseTaskFileCounts parses a task file and returns (total, done, remaining, err).
// On parse error — including a missing file, mid-save truncation, or invalid
// YAML/JSON — an error is returned so callers can skip syncing counts to the
// registry. Overwriting in-memory state from a transient bad read can corrupt
// session counters and trip downstream safety checks; callers MUST check err.
func parseTaskFileCounts(absPath, ext string) (total, done, remaining int, err error) {
	switch ext {
	case ".yaml", ".yml":
		src := tasks.NewYamlTaskSource(absPath)
		allTasks, e := src.GetAllTasks()
		if e != nil {
			return 0, 0, 0, e
		}
		completed, e := src.CountCompleted()
		if e != nil {
			return 0, 0, 0, e
		}
		remaining = len(allTasks)
		done = completed
		total = done + remaining
		return
	case ".json":
		src := tasks.NewJsonTaskSource(absPath)
		allTasks, e := src.GetAllTasks()
		if e != nil {
			return 0, 0, 0, e
		}
		completed, e := src.CountCompleted()
		if e != nil {
			return 0, 0, 0, e
		}
		remaining = len(allTasks)
		done = completed
		total = done + remaining
		return
	case ".md":
		src := tasks.NewMarkdownTaskSource(absPath)
		allTasks, e := src.GetAllTasks()
		if e != nil {
			return 0, 0, 0, e
		}
		completed, e := src.CountCompleted()
		if e != nil {
			return 0, 0, 0, e
		}
		remaining = len(allTasks)
		done = completed
		total = done + remaining
		return
	}
	return 0, 0, 0, fmt.Errorf("unsupported task file extension: %q", ext)
}

// parseAllTasksFromFile reads a task file and returns ALL tasks including completed ones.
func parseAllTasksFromFile(absPath, ext string) ([]tasks.Task, error) {
	switch ext {
	case ".yaml", ".yml":
		src := tasks.NewYamlTaskSource(absPath)
		return src.GetAllTasksIncludingCompleted()
	case ".json":
		src := tasks.NewJsonTaskSource(absPath)
		return src.GetAllTasksIncludingCompleted()
	case ".md":
		src := tasks.NewMarkdownTaskSource(absPath)
		return src.GetAllTasksIncludingCompleted()
	}
	return nil, fmt.Errorf("unsupported extension: %s", ext)
}
