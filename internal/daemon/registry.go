package daemon

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/events"
)

// timeNow is a clock function, replaceable in tests.
var timeNow = time.Now

var (
	ErrLoopNotFound     = errors.New("loop not found")
	ErrConflictNotFound = errors.New("conflict not found")
	ErrQuestionNotFound = errors.New("question not found")
)

// Registry holds all active loop sessions in memory, backed by SQLite.
type Registry struct {
	mu       sync.RWMutex
	sessions map[string]*LoopSession
	commands map[string]chan LoopCommand

	// conflictCh maps conflictID -> resolution channel.
	conflictCh   map[string]chan ConflictResolution
	conflictChMu sync.Mutex

	// humanCh maps questionID -> response channel (HITL blocking questions).
	humanCh   map[string]chan HumanResponse
	humanChMu sync.Mutex

	// pendingQuestions tracks unanswered questions for API listing.
	pendingQuestions   map[string]PendingQuestion
	pendingQuestionsMu sync.RWMutex

	// recentEvents stores a ring buffer of recent events per loop for backfill.
	recentEvents   map[string]*ringBuffer
	recentEventsMu sync.RWMutex

	// store is the SQLite persistence layer. Nil if persistence is disabled.
	store *Store
}

const maxRecentEvents = 2000

// Store returns the underlying persistence store (may be nil).
func (r *Registry) Store() *Store { return r.store }

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		sessions:         make(map[string]*LoopSession),
		commands:         make(map[string]chan LoopCommand),
		conflictCh:       make(map[string]chan ConflictResolution),
		humanCh:          make(map[string]chan HumanResponse),
		pendingQuestions: make(map[string]PendingQuestion),
		recentEvents:     make(map[string]*ringBuffer),
	}
}

// NewRegistryWithStore creates a registry backed by SQLite persistence.
// Loads existing sessions and events from the database on startup.
func NewRegistryWithStore(store *Store) (*Registry, error) {
	r := NewRegistry()
	r.store = store

	// Load persisted sessions.
	sessions, err := store.LoadAllLoops()
	if err != nil {
		return nil, err
	}
	for _, s := range sessions {
		// Repair any legacy rows that violate the TasksTotal ≥ TasksDone
		// invariant before they can propagate into the UI (e.g. the 50/43
		// "completed > total" display bug). Events are authoritative for
		// done; total is bumped to match.
		repaired := false
		if s.TasksTotal < s.TasksDone {
			slog.Warn("repair: clamping TasksTotal to TasksDone on load",
				"loopId", s.ID, "oldTotal", s.TasksTotal, "done", s.TasksDone)
			s.TasksTotal = s.TasksDone
			repaired = true
		}

		// On startup no CLI process is connected, so any loop that was
		// "running" or "paused" is effectively stopped.  Transition it so
		// the dashboard shows the correct controls (Continue instead of
		// the unusable Resume/Pause). "pending" with prior progress is
		// treated the same — the CLI ran but its state transition to
		// running was not persisted before it exited.
		stale := s.State == LoopStateRunning || s.State == LoopStatePaused ||
			(s.State == LoopStatePending && s.TasksDone > 0)
		if stale {
			if s.TasksTotal > 0 && s.TasksDone >= s.TasksTotal {
				s.State = LoopStateCompleted
			} else {
				s.State = LoopStateStopped
			}
			repaired = true
		}
		if repaired {
			_ = store.SaveLoop(s)
		}
		r.sessions[s.ID] = s
		rb := newRingBuffer(maxRecentEvents)
		// Load persisted events into ring buffer.
		evts, err := store.LoadEvents(s.ID, maxRecentEvents)
		if err == nil {
			for _, evt := range evts {
				rb.Push(evt)
			}
		}
		r.recentEvents[s.ID] = rb
	}

	return r, nil
}

// persistLoop saves the current session state to SQLite (best-effort).
func (r *Registry) persistLoop(id string) {
	if r.store == nil {
		return
	}
	if s, ok := r.sessions[id]; ok {
		_ = r.store.SaveLoop(s)
	}
}

// persistEvent saves an event to SQLite (best-effort).
func (r *Registry) persistEvent(evt events.Event) {
	if r.store == nil {
		return
	}
	_ = r.store.SaveEvent(evt)
}

// Register adds a new loop session and creates its command channel. If a
// command channel already exists for this loop ID (e.g. a still-connected
// process being displaced by a new registration under the same ID), it is
// closed here so that connection's command-forwarding goroutine exits
// instead of ranging forever over a channel nobody sends to anymore.
func (r *Registry) Register(session *LoopSession) {
	r.mu.Lock()
	r.sessions[session.ID] = session
	if old, ok := r.commands[session.ID]; ok {
		close(old)
	}
	r.commands[session.ID] = make(chan LoopCommand, 8)
	r.mu.Unlock()

	r.recentEventsMu.Lock()
	r.recentEvents[session.ID] = newRingBuffer(maxRecentEvents)
	r.recentEventsMu.Unlock()

	// Persist so a crash between register and the first state-change event
	// doesn't leave a stale on-disk state (e.g. pending when CLI is running).
	if r.store != nil {
		_ = r.store.SaveLoop(session)
	}
}

// Deregister marks a loop session as disconnected but keeps it and its events
// for post-mortem viewing. The command channel is closed and removed.
func (r *Registry) Deregister(loopID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if session, ok := r.sessions[loopID]; ok {
		if session.State == LoopStateRunning || session.State == LoopStatePaused || session.State == LoopStateStopped {
			if session.TasksTotal > 0 && session.TasksDone >= session.TasksTotal {
				session.State = LoopStateCompleted
			} else if session.State != LoopStateStopped {
				session.State = LoopStateStopped
			}
		}
		session.DisconnectedAt = timeNow()
	}

	if ch, ok := r.commands[loopID]; ok {
		close(ch)
		delete(r.commands, loopID)
	}

	// Events are intentionally kept for post-mortem viewing.
	// Cleanup happens via PruneCompleted().
}

// DeleteLoop permanently removes a loop session and its events.
func (r *Registry) DeleteLoop(loopID string) {
	r.mu.Lock()
	if s, ok := r.sessions[loopID]; ok {
		s.DeletedAt = time.Now()
	}
	if ch, ok := r.commands[loopID]; ok {
		close(ch)
		delete(r.commands, loopID)
	}
	r.mu.Unlock()

	if r.store != nil {
		_ = r.store.DeleteLoop(loopID)
	}
}

// PruneCompleted removes completed/disconnected loops older than maxAge,
// keeping at most maxKeep completed sessions.
func (r *Registry) PruneCompleted(maxKeep int, maxAge time.Duration) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	type candidate struct {
		id string
		at time.Time
	}

	var completed []candidate
	for id, s := range r.sessions {
		if s.DisconnectedAt.IsZero() {
			continue
		}
		completed = append(completed, candidate{id: id, at: s.DisconnectedAt})
	}

	if len(completed) <= maxKeep {
		// Only prune by age.
		pruned := 0
		cutoff := timeNow().Add(-maxAge)
		for _, c := range completed {
			if c.at.Before(cutoff) {
				delete(r.sessions, c.id)
				r.recentEventsMu.Lock()
				delete(r.recentEvents, c.id)
				r.recentEventsMu.Unlock()
				pruned++
			}
		}
		return pruned
	}

	// Sort by disconnected time (oldest first) and prune excess.
	// Simple selection: remove oldest until we're at maxKeep.
	pruned := 0
	for len(completed)-pruned > maxKeep {
		oldestIdx := 0
		for i, c := range completed {
			if !c.at.IsZero() && c.at.Before(completed[oldestIdx].at) {
				oldestIdx = i
			}
		}
		delete(r.sessions, completed[oldestIdx].id)
		r.recentEventsMu.Lock()
		delete(r.recentEvents, completed[oldestIdx].id)
		r.recentEventsMu.Unlock()
		completed[oldestIdx].at = time.Time{} // mark as pruned
		pruned++
	}

	return pruned
}

// cloneLoopSession returns a deep copy of s, so callers can read the result
// without racing UpdateFromEvent, which mutates ActiveAgents/Conflicts
// elements (and their nested slices) in place under the registry lock.
func cloneLoopSession(s *LoopSession) *LoopSession {
	cp := *s

	if s.ActiveAgents != nil {
		cp.ActiveAgents = make([]AgentInfo, len(s.ActiveAgents))
		copy(cp.ActiveAgents, s.ActiveAgents)
	}

	if s.Conflicts != nil {
		cp.Conflicts = make([]ConflictInfo, len(s.Conflicts))
		for i, c := range s.Conflicts {
			cp.Conflicts[i] = cloneConflictInfo(c)
		}
	}

	return &cp
}

// cloneConflictInfo deep-copies ConflictInfo's slice fields.
func cloneConflictInfo(c ConflictInfo) ConflictInfo {
	if c.ConflictedFiles != nil {
		files := make([]string, len(c.ConflictedFiles))
		copy(files, c.ConflictedFiles)
		c.ConflictedFiles = files
	}
	if c.BlockedTasks != nil {
		tasks := make([]BlockedTaskInfo, len(c.BlockedTasks))
		copy(tasks, c.BlockedTasks)
		c.BlockedTasks = tasks
	}
	if c.Files != nil {
		f := make([]ConflictFileInfo, len(c.Files))
		copy(f, c.Files)
		c.Files = f
	}
	return c
}

// Get returns a deep copy of the loop session.
func (r *Registry) Get(loopID string) (*LoopSession, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	s, ok := r.sessions[loopID]
	if !ok {
		return nil, false
	}
	return cloneLoopSession(s), true
}

// GetAll returns deep copies of all loop sessions.
func (r *Registry) GetAll() []*LoopSession {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*LoopSession, 0, len(r.sessions))
	for _, s := range r.sessions {
		result = append(result, cloneLoopSession(s))
	}
	return result
}

// SendCommand sends a control command to a loop. Returns error if loop not found.
func (r *Registry) SendCommand(loopID string, cmd LoopCommand) error {
	// Hold the read lock across the send. The channel is only ever closed under
	// the write lock (Deregister/DeleteLoop/CloseCommandChan), so holding RLock
	// guarantees it can't be closed mid-send — otherwise the send races the close
	// and panics ("send on closed channel"), crashing the server. The channel is
	// buffered (cap 8) and drained promptly by the WS forwarder, so a non-blocking
	// send is sufficient; a full buffer means the connection is wedged.
	r.mu.RLock()
	defer r.mu.RUnlock()

	ch, ok := r.commands[loopID]
	if !ok {
		return ErrLoopNotFound
	}

	select {
	case ch <- cmd:
		return nil
	default:
		return fmt.Errorf("command channel full for loop %s", loopID)
	}
}

// CommandChan returns the read-only command channel for a loop.
func (r *Registry) CommandChan(loopID string) <-chan LoopCommand {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.commands[loopID]
}

// CloseCommandChanIfCurrent closes and removes the command channel for a
// loop, but only if ch is still the channel currently registered for that
// loop ID. A connection must pass the exact channel it got from CommandChan
// at registration time: if Register has since replaced the channel (e.g. a
// newer connection re-registered under the same loop ID), that channel is
// already closed by Register, and this call is a safe no-op rather than
// double-closing it or severing the newer connection's channel.
func (r *Registry) CloseCommandChanIfCurrent(loopID string, ch <-chan LoopCommand) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cur, ok := r.commands[loopID]; ok && cur == ch {
		close(cur)
		delete(r.commands, loopID)
	}
}

// RecentEvents returns recent events for a loop.
func (r *Registry) RecentEvents(loopID string) []events.Event {
	r.recentEventsMu.RLock()
	defer r.recentEventsMu.RUnlock()

	rb, ok := r.recentEvents[loopID]
	if !ok {
		return nil
	}
	return rb.All()
}

// AllEvents returns all persisted events for a loop from the store, falling
// back to the in-memory ring buffer when no store is configured.
func (r *Registry) AllEvents(loopID string) []events.Event {
	if r.store != nil {
		evts, err := r.store.LoadEvents(loopID, 0)
		if err == nil {
			return evts
		}
	}
	return r.RecentEvents(loopID)
}

// RegisterConflict creates a channel for a merge goroutine to block on.
func (r *Registry) RegisterConflict(conflictID string) <-chan ConflictResolution {
	r.conflictChMu.Lock()
	defer r.conflictChMu.Unlock()

	ch := make(chan ConflictResolution, 1)
	r.conflictCh[conflictID] = ch
	return ch
}

// ResolveConflict sends a resolution to the blocked merge goroutine and
// updates the conflict status in the session.
func (r *Registry) ResolveConflict(conflictID string, resolution ConflictResolution) error {
	r.conflictChMu.Lock()
	ch, ok := r.conflictCh[conflictID]
	if !ok {
		r.conflictChMu.Unlock()
		return ErrConflictNotFound
	}
	delete(r.conflictCh, conflictID)
	r.conflictChMu.Unlock()

	ch <- resolution
	close(ch)

	// Update conflict status in the session so the UI reflects the change.
	status := "resolved"
	if resolution.Method == "abort" || !resolution.Success {
		status = "aborted"
	}
	r.mu.Lock()
	for _, session := range r.sessions {
		for i := range session.Conflicts {
			if session.Conflicts[i].ConflictID == conflictID {
				session.Conflicts[i].Status = status
			}
		}
	}
	r.mu.Unlock()

	return nil
}

// RegisterQuestion creates (or reuses) a channel for a HITL question to block on.
// If UpdateFromEvent already created the channel, the existing one is returned
// so that AnswerQuestion always sends to the same channel the caller is reading.
func (r *Registry) RegisterQuestion(questionID string, pq PendingQuestion) <-chan HumanResponse {
	r.humanChMu.Lock()
	ch, exists := r.humanCh[questionID]
	if !exists {
		ch = make(chan HumanResponse, 1)
		r.humanCh[questionID] = ch
	}
	r.humanChMu.Unlock()

	r.pendingQuestionsMu.Lock()
	if _, pqExists := r.pendingQuestions[questionID]; !pqExists {
		r.pendingQuestions[questionID] = pq
	}
	r.pendingQuestionsMu.Unlock()

	return ch
}

// CleanupQuestion removes a question's channel and pending entry without
// sending a response. Called when a question times out or is cancelled.
func (r *Registry) CleanupQuestion(questionID string) {
	r.humanChMu.Lock()
	delete(r.humanCh, questionID)
	r.humanChMu.Unlock()

	r.pendingQuestionsMu.Lock()
	delete(r.pendingQuestions, questionID)
	r.pendingQuestionsMu.Unlock()
}

// AnswerQuestion sends a response to a blocked question goroutine.
func (r *Registry) AnswerQuestion(questionID string, resp HumanResponse) error {
	r.humanChMu.Lock()
	ch, ok := r.humanCh[questionID]
	if !ok {
		r.humanChMu.Unlock()
		return ErrQuestionNotFound
	}
	delete(r.humanCh, questionID)
	r.humanChMu.Unlock()

	ch <- resp
	close(ch)

	r.pendingQuestionsMu.Lock()
	delete(r.pendingQuestions, questionID)
	r.pendingQuestionsMu.Unlock()

	return nil
}

// PendingQuestions returns all unanswered questions.
func (r *Registry) PendingQuestions() []PendingQuestion {
	r.pendingQuestionsMu.RLock()
	defer r.pendingQuestionsMu.RUnlock()

	result := make([]PendingQuestion, 0, len(r.pendingQuestions))
	for _, pq := range r.pendingQuestions {
		result = append(result, pq)
	}
	return result
}

// PendingQuestionsForLoop returns unanswered questions for a specific loop.
func (r *Registry) PendingQuestionsForLoop(loopID string) []PendingQuestion {
	r.pendingQuestionsMu.RLock()
	defer r.pendingQuestionsMu.RUnlock()

	var result []PendingQuestion
	for _, pq := range r.pendingQuestions {
		if pq.LoopID == loopID {
			result = append(result, pq)
		}
	}
	return result
}

// SyncFileTaskCounts updates a loop's task counts from the authoritative file.
// Only syncs to active or pending loops. Terminal loops (completed, stopped,
// failed) have immutable counts — their execution history must not be
// overwritten by file state that may have changed after the loop ended.
//
// Safety invariants (all enforced here — callers may pass transient or partial
// reads, and we must never let that corrupt in-memory session state):
//   - A zero/zero read is treated as "no information" (likely parse error,
//     mid-write truncation, or legitimately empty file). We do not overwrite.
//   - TasksTotal is clamped to be ≥ TasksDone. Events are authoritative for
//     progress; a file that has fewer tasks than we've already completed
//     reflects user edits, not a regression in work done.
//   - TasksDone for active loops never regresses below the current in-memory
//     value (max(current, fileDone)).
//
// Returns true if any field changed.
func (r *Registry) SyncFileTaskCounts(loopID string, fileTotal, fileDone int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.sessions[loopID]
	if !ok {
		return false
	}

	// Terminal loops: counts are historical facts, don't overwrite.
	if s.State == LoopStateStopped || s.State == LoopStateCompleted || s.State == LoopStateFailed {
		return false
	}

	// A zero/zero read carries no information. Treat it as a no-op rather
	// than overwrite real counters (guards against transient parse errors,
	// mid-write truncation by the user's editor, or the moment after file
	// creation before tasks are added).
	if fileTotal == 0 && fileDone == 0 {
		return false
	}

	// Compute the new TasksDone first; it's authoritative for the invariant.
	newDone := fileDone
	// For active loops, use max(current, fileDone) to avoid regressing
	// during the window between an event and the next file flush.
	if s.State == LoopStateRunning || s.State == LoopStatePaused || s.State == LoopStateWaitingHuman {
		if s.TasksDone > fileDone {
			newDone = s.TasksDone
		}
	}

	// Clamp TasksTotal to be ≥ newDone. The file may have been edited to
	// remove pending tasks, but we never report "completed > total".
	newTotal := max(fileTotal, newDone)

	changed := false
	if s.TasksTotal != newTotal {
		s.TasksTotal = newTotal
		changed = true
	}
	if s.TasksDone != newDone {
		s.TasksDone = newDone
		changed = true
	}
	if changed {
		r.persistLoop(loopID)
	}
	return changed
}

// SetFileState updates the file existence state for a loop session.
func (r *Registry) SetFileState(loopID string, state LoopFileState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.sessions[loopID]; ok {
		s.FileState = state
		r.persistLoop(loopID)
	}
}

// payloadStr extracts a string field from a payload that may be a typed struct or map[string]any.
func payloadStr(payload any, key string) string {
	if m, ok := payload.(map[string]any); ok {
		if v, ok := m[key]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

// payloadInt extracts an int field from a payload (handles float64 from JSON).
func payloadFloat(payload any, key string) float64 {
	if m, ok := payload.(map[string]any); ok {
		if v, ok := m[key]; ok {
			switch n := v.(type) {
			case float64:
				return n
			case int:
				return float64(n)
			}
		}
	}
	return 0
}

func payloadInt(payload any, key string) int {
	if m, ok := payload.(map[string]any); ok {
		if v, ok := m[key]; ok {
			switch n := v.(type) {
			case float64:
				return int(n)
			case int:
				return n
			}
		}
	}
	return 0
}

// payloadStrings extracts a []string field from a payload.
// payloadBool extracts a bool field from a payload.
func payloadBool(payload any, key string) bool {
	if m, ok := payload.(map[string]any); ok {
		if v, ok := m[key]; ok {
			if b, ok := v.(bool); ok {
				return b
			}
		}
	}
	return false
}

func payloadStrings(payload any, key string) []string {
	if m, ok := payload.(map[string]any); ok {
		if v, ok := m[key]; ok {
			if arr, ok := v.([]any); ok {
				result := make([]string, 0, len(arr))
				for _, item := range arr {
					if s, ok := item.(string); ok {
						result = append(result, s)
					}
				}
				return result
			}
		}
	}
	return nil
}

// UpdateFromEvent applies an event to the materialized session state.
// Payloads may be typed structs (from in-process) or map[string]any (from JSON/WebSocket).
func (r *Registry) UpdateFromEvent(evt events.Event) {
	// Log all lifecycle events for diagnostics.
	if evt.Type.IsSummaryEvent() {
		slog.Debug("registry processing", "event", string(evt.Type), "loop", evt.LoopID, "id", evt.ID)
	}

	// Store in recent events ring buffer.
	r.recentEventsMu.RLock()
	if rb, ok := r.recentEvents[evt.LoopID]; ok {
		rb.Push(evt)
	}
	r.recentEventsMu.RUnlock()

	// Persist event to SQLite.
	r.persistEvent(evt)

	r.mu.Lock()
	defer r.mu.Unlock()

	session, ok := r.sessions[evt.LoopID]
	if !ok {
		if evt.Type == events.EventLoopRegistered {
			session = &LoopSession{
				ID:           evt.LoopID,
				State:        LoopStateRunning,
				RegisteredAt: evt.Timestamp,
			}
			// Try typed payload first, then map.
			if p, ok := evt.Payload.(events.LoopRegisteredPayload); ok {
				session.ProjectDir = p.ProjectDir
				session.ProjectName = p.ProjectName
				session.Engine = p.Engine
				session.Mode = p.Mode
				session.MaxParallel = p.MaxParallel
				session.TasksTotal = p.TaskCount
			} else {
				session.ProjectDir = payloadStr(evt.Payload, "projectDir")
				session.ProjectName = payloadStr(evt.Payload, "projectName")
				session.Engine = payloadStr(evt.Payload, "engine")
				session.Mode = payloadStr(evt.Payload, "mode")
				session.MaxParallel = payloadInt(evt.Payload, "maxParallel")
				session.TasksTotal = payloadInt(evt.Payload, "taskCount")
			}

			r.sessions[session.ID] = session
			if _, hasCmd := r.commands[session.ID]; !hasCmd {
				r.commands[session.ID] = make(chan LoopCommand, 8)
			}

			r.recentEventsMu.Lock()
			rb := newRingBuffer(maxRecentEvents)
			rb.Push(evt)
			r.recentEvents[session.ID] = rb
			r.recentEventsMu.Unlock()

			r.persistLoop(session.ID)
		}
		return
	}

	p := evt.Payload

	switch evt.Type {
	case events.EventLoopStateChanged:
		oldState := string(session.State)
		if tp, ok := p.(events.LoopStateChangedPayload); ok {
			session.State = LoopState(tp.NewState)
		} else {
			session.State = LoopState(payloadStr(p, "newState"))
		}
		// Promote stopped → completed when all tasks already finished.
		if session.State == LoopStateStopped && session.TasksTotal > 0 && session.TasksDone >= session.TasksTotal {
			session.State = LoopStateCompleted
		}
		slog.Info("loop state changed", "loopId", evt.LoopID, "from", oldState, "to", string(session.State))

	case events.EventLoopDeregistered:
		slog.Info("loop deregistered", "loopId", evt.LoopID, "prevState", string(session.State), "tasksDone", session.TasksDone, "tasksTotal", session.TasksTotal)
		// Event history is sacred: never auto-delete a loop's events on
		// deregistration. Counters here reflect a moment in time and can be
		// transiently 0/0 due to re-registration races, mid-save file parse
		// errors, or brownfield single-task runs — none of which justify
		// wiping persisted history. Removal is only valid via explicit user
		// action (DELETE /api/v1/loops/{id}) or project untrack.
		if session.State == LoopStateRunning || session.State == LoopStatePaused || session.State == LoopStateStopped {
			if session.TasksTotal > 0 && session.TasksDone >= session.TasksTotal {
				session.State = LoopStateCompleted
			} else if session.State != LoopStateStopped {
				session.State = LoopStateStopped
			}
		}
		session.DisconnectedAt = evt.Timestamp

	case events.EventTaskCompleted:
		session.TasksDone++
		slog.Info("task completed", "loopId", evt.LoopID, "tasksDone", session.TasksDone, "tasksTotal", session.TasksTotal)
		if tp, ok := p.(events.TaskCompletedPayload); ok {
			session.InputTokens += tp.InputTokens
			session.OutputTokens += tp.OutputTokens
			if tp.SessionCostUSD > 0 {
				session.CostUSD = tp.SessionCostUSD
			}
		} else {
			session.InputTokens += payloadInt(p, "inputTokens")
			session.OutputTokens += payloadInt(p, "outputTokens")
			if sc := payloadFloat(p, "sessionCostUSD"); sc > 0 {
				session.CostUSD = sc
			}
		}

	case events.EventTaskFailed:
		session.TasksFailed++

	case events.EventAgentSpawned:
		var agentID, taskTitle string
		var agentNum int
		if tp, ok := p.(events.AgentSpawnedPayload); ok {
			agentID, agentNum, taskTitle = tp.AgentID, tp.AgentNum, tp.TaskTitle
		} else {
			agentID = payloadStr(p, "agentId")
			agentNum = payloadInt(p, "agentNum")
			taskTitle = payloadStr(p, "taskTitle")
		}
		session.ActiveAgents = append(session.ActiveAgents, AgentInfo{
			ID: agentID, Num: agentNum, TaskTitle: taskTitle, Status: "running",
		})

	case events.EventAgentProgress:
		var agentID, step string
		if tp, ok := p.(events.AgentProgressPayload); ok {
			agentID, step = tp.AgentID, tp.Step
		} else {
			agentID = payloadStr(p, "agentId")
			step = payloadStr(p, "step")
		}
		for i := range session.ActiveAgents {
			if session.ActiveAgents[i].ID == agentID {
				session.ActiveAgents[i].Step = step
				break
			}
		}

	case events.EventAgentDone:
		var agentID string
		if tp, ok := p.(events.AgentDonePayload); ok {
			agentID = tp.AgentID
		} else {
			agentID = payloadStr(p, "agentId")
		}
		for i := range session.ActiveAgents {
			if session.ActiveAgents[i].ID == agentID {
				session.ActiveAgents[i].Status = "done"
				break
			}
		}

	case events.EventAgentFailed:
		var agentID string
		if tp, ok := p.(events.AgentFailedPayload); ok {
			agentID = tp.AgentID
		} else {
			agentID = payloadStr(p, "agentId")
		}
		for i := range session.ActiveAgents {
			if session.ActiveAgents[i].ID == agentID {
				session.ActiveAgents[i].Status = "failed"
				break
			}
		}

	case events.EventConflictDetected:
		ci := ConflictInfo{
			ConflictID:      payloadStr(p, "conflictId"),
			Branch:          payloadStr(p, "branch"),
			TargetBranch:    payloadStr(p, "targetBranch"),
			ConflictedFiles: payloadStrings(p, "conflictedFiles"),
			Status:          "pending",
			TaskTitle:       payloadStr(p, "taskTitle"),
			TaskID:          payloadStr(p, "taskId"),
			Pipeline:        payloadStr(p, "pipeline"),
			AIAttempted:     payloadBool(p, "aiAttempted"),
			AIError:         payloadStr(p, "aiError"),
			WorktreeDir:     payloadStr(p, "worktreeDir"),
		}
		// Extract file-level conflict data for the diff viewer.
		if m, ok := p.(map[string]any); ok {
			if filesRaw, ok := m["files"]; ok {
				if filesSlice, ok := filesRaw.([]any); ok {
					for _, fRaw := range filesSlice {
						if fm, ok := fRaw.(map[string]any); ok {
							ci.Files = append(ci.Files, ConflictFileInfo{
								Path:            payloadStr(fm, "path"),
								OursContent:     payloadStr(fm, "oursContent"),
								TheirsContent:   payloadStr(fm, "theirsContent"),
								ConflictMarkers: payloadStr(fm, "conflictMarkers"),
							})
						}
					}
				}
			}
			// Extract blocked tasks.
			if btRaw, ok := m["blockedTasks"]; ok {
				if btSlice, ok := btRaw.([]any); ok {
					for _, bRaw := range btSlice {
						if bm, ok := bRaw.(map[string]any); ok {
							ci.BlockedTasks = append(ci.BlockedTasks, BlockedTaskInfo{
								TaskID:   payloadStr(bm, "taskId"),
								Title:    payloadStr(bm, "title"),
								Pipeline: payloadStr(bm, "pipeline"),
								Reason:   payloadStr(bm, "reason"),
							})
						}
					}
				}
			}
		}
		session.Conflicts = append(session.Conflicts, ci)

		// Auto-register resolution channel so the REST resolve endpoint can
		// send a resolution even when no merge goroutine is blocking on it
		// (e.g. the conflict was escalated and the loop moved on).
		r.conflictChMu.Lock()
		if _, exists := r.conflictCh[ci.ConflictID]; !exists {
			r.conflictCh[ci.ConflictID] = make(chan ConflictResolution, 1)
		}
		r.conflictChMu.Unlock()

	case events.EventConflictResolved:
		cid := payloadStr(p, "conflictId")
		for i := range session.Conflicts {
			if session.Conflicts[i].ConflictID == cid {
				session.Conflicts[i].Status = "resolved"
				break
			}
		}

	case events.EventHumanQuestion:
		session.State = LoopStateWaitingHuman
		// Auto-register question channel so REST answer endpoint works.
		qid := payloadStr(p, "questionId")
		if qid != "" {
			r.humanChMu.Lock()
			if _, exists := r.humanCh[qid]; !exists {
				r.humanCh[qid] = make(chan HumanResponse, 1)
			}
			r.humanChMu.Unlock()

			r.pendingQuestionsMu.Lock()
			if _, exists := r.pendingQuestions[qid]; !exists {
				r.pendingQuestions[qid] = PendingQuestion{
					QuestionID: qid,
					LoopID:     evt.LoopID,
					TaskID:     payloadStr(p, "taskId"),
					TaskTitle:  payloadStr(p, "taskTitle"),
					Question:   payloadStr(p, "question"),
					Urgency:    payloadStr(p, "urgency"),
					AskedAt:    evt.Timestamp,
				}
			}
			r.pendingQuestionsMu.Unlock()
		}

	case events.EventHumanResponse:
		session.State = LoopStateRunning

	case events.EventTokenUpdate:
		var inTok, outTok, done, failed int
		if tp, ok := p.(events.TokenUpdatePayload); ok {
			inTok, outTok, done, failed = tp.TotalInputTokens, tp.TotalOutputTokens, tp.TasksCompleted, tp.TasksFailed
		} else {
			inTok = payloadInt(p, "totalInputTokens")
			outTok = payloadInt(p, "totalOutputTokens")
			done = payloadInt(p, "tasksCompleted")
			failed = payloadInt(p, "tasksFailed")
		}
		// Token updates are cumulative totals from the CLI's view. Never let
		// a stale or zeroed update regress counters below values we already
		// know from task.completed events — counters are monotonically
		// non-decreasing within a run.
		if inTok > session.InputTokens {
			session.InputTokens = inTok
		}
		if outTok > session.OutputTokens {
			session.OutputTokens = outTok
		}
		if done > session.TasksDone {
			session.TasksDone = done
		}
		if failed > session.TasksFailed {
			session.TasksFailed = failed
		}
	}

	// Persist session state changes to SQLite.
	r.persistLoop(evt.LoopID)
}

// ringBuffer is a fixed-size circular buffer of events.
type ringBuffer struct {
	mu    sync.Mutex
	items []events.Event
	cap   int
	head  int
	count int
}

func newRingBuffer(capacity int) *ringBuffer {
	return &ringBuffer{
		items: make([]events.Event, capacity),
		cap:   capacity,
	}
}

func (rb *ringBuffer) Push(evt events.Event) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.items[rb.head] = evt
	rb.head = (rb.head + 1) % rb.cap
	if rb.count < rb.cap {
		rb.count++
	}
}

func (rb *ringBuffer) All() []events.Event {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	if rb.count == 0 {
		return nil
	}

	result := make([]events.Event, rb.count)
	start := (rb.head - rb.count + rb.cap) % rb.cap
	for i := range rb.count {
		result[i] = rb.items[(start+i)%rb.cap]
	}
	return result
}
