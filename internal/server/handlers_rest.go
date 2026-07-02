package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

// extractLastTaskContext builds a text summary of the last interrupted task's
// conversation from stored events.  Returns empty string if no useful context.
func extractLastTaskContext(evts []events.Event) string {
	// Find the last task.started that has no matching task.completed.
	var lastTaskID, lastTaskTitle string
	completed := map[string]bool{}
	for _, evt := range evts {
		p, _ := evt.Payload.(map[string]any)
		if p == nil {
			continue
		}
		switch evt.Type {
		case events.EventTaskStarted:
			tid, _ := p["taskId"].(string)
			title, _ := p["taskTitle"].(string)
			if tid != "" {
				lastTaskID = tid
				lastTaskTitle = title
			}
		case events.EventTaskCompleted:
			tid, _ := p["taskId"].(string)
			if tid != "" {
				completed[tid] = true
			}
		}
	}
	if lastTaskID == "" || completed[lastTaskID] {
		return "" // last task completed — no context needed
	}

	// Collect conversation fragments for that task (after its last task.started).
	var parts []string
	collecting := false
	for _, evt := range evts {
		p, _ := evt.Payload.(map[string]any)
		if p == nil {
			continue
		}
		if evt.Type == events.EventTaskStarted {
			tid, _ := p["taskId"].(string)
			if tid == lastTaskID {
				collecting = true
				parts = parts[:0] // reset — use the latest run
			} else {
				collecting = false
			}
			continue
		}
		if !collecting {
			continue
		}
		switch evt.Type {
		case events.EventStreamThinking:
			if text, ok := p["text"].(string); ok && text != "" {
				parts = append(parts, "thinking: "+text)
			}
		case events.EventStreamToolUse:
			name, _ := p["name"].(string)
			if name != "" {
				parts = append(parts, "tool: "+name)
			}
		case events.EventStreamText:
			if text, ok := p["text"].(string); ok && text != "" {
				parts = append(parts, "output: "+text)
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}

	// Cap at ~4000 chars to avoid bloating the prompt.
	context := strings.Join(parts, "\n")
	if len(context) > 4000 {
		context = context[:4000] + "\n... (truncated)"
	}

	return fmt.Sprintf(
		"[CONTINUATION CONTEXT] This task was previously started but interrupted before completion.\n"+
			"Task: %s\n"+
			"Here is what the previous session accomplished:\n"+
			"---\n%s\n---\n"+
			"Continue from where the previous session left off. Do not repeat work that was already done.\n\n",
		lastTaskTitle, context)
}

var serverStartTime = time.Now()

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleGetLoops(w http.ResponseWriter, r *http.Request) {
	all := s.registry.GetAll()
	if r.URL.Query().Get("include_deleted") == "true" {
		writeJSON(w, http.StatusOK, all)
		return
	}
	filtered := make([]*daemon.LoopSession, 0, len(all))
	for _, l := range all {
		if l.DeletedAt.IsZero() {
			filtered = append(filtered, l)
		}
	}
	writeJSON(w, http.StatusOK, filtered)
}

func (s *Server) handleGetProjects(w http.ResponseWriter, r *http.Request) {
	if s.registry.Store() == nil {
		writeJSON(w, http.StatusOK, []daemon.TrackedProject{})
		return
	}
	projects, err := s.registry.Store().ListProjects()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if projects == nil {
		projects = []daemon.TrackedProject{}
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) handleGetLoop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	loop, ok := s.registry.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "loop not found")
		return
	}
	writeJSON(w, http.StatusOK, loop)
}

// handleGetFileTasksForLoop reads the loop's task file and returns ALL tasks
// (including completed) so the frontend can show the full file-derived list.
func (s *Server) handleGetFileTasksForLoop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	loop, ok := s.registry.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "loop not found")
		return
	}
	if loop.TaskFile == "" {
		writeJSON(w, http.StatusOK, []struct{}{})
		return
	}

	absPath := loop.TaskFile
	if !filepath.IsAbs(absPath) {
		absPath = filepath.Join(loop.ProjectDir, absPath)
	}
	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		writeJSON(w, http.StatusOK, []struct{}{})
		return
	}

	ext := strings.ToLower(filepath.Ext(absPath))
	allTasks, err := parseAllTasksFromFile(absPath, ext)
	if err != nil {
		writeJSON(w, http.StatusOK, []struct{}{})
		return
	}
	writeJSON(w, http.StatusOK, allTasks)
}

// handleGetFileTasks reads a task file directly by projectDir + taskFile path,
// without requiring a registered loop. Used by the dashboard for unstarted files.
func (s *Server) handleGetFileTasks(w http.ResponseWriter, r *http.Request) {
	projectDir := r.URL.Query().Get("projectDir")
	taskFile := r.URL.Query().Get("taskFile")
	if projectDir == "" || taskFile == "" {
		writeError(w, http.StatusBadRequest, "projectDir and taskFile are required")
		return
	}

	absPath := taskFile
	if !filepath.IsAbs(absPath) {
		absPath = filepath.Join(projectDir, absPath)
	}
	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		writeJSON(w, http.StatusOK, []struct{}{})
		return
	}

	ext := strings.ToLower(filepath.Ext(absPath))
	allTasks, err := parseAllTasksFromFile(absPath, ext)
	if err != nil {
		writeJSON(w, http.StatusOK, []struct{}{})
		return
	}
	writeJSON(w, http.StatusOK, allTasks)
}

func (s *Server) handleGetLoopEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	// Prefer SQLite (has ALL events) over the in-memory ring buffer (capped).
	if store := s.registry.Store(); store != nil {
		evts, err := store.LoadEvents(id, 0)
		if err == nil && len(evts) > 0 {
			writeJSON(w, http.StatusOK, evts)
			return
		}
	}

	// Fallback to ring buffer when no store is available.
	evts := s.registry.RecentEvents(id)
	if evts == nil {
		writeJSON(w, http.StatusOK, []struct{}{})
		return
	}
	writeJSON(w, http.StatusOK, evts)
}

func (s *Server) handlePauseLoop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.registry.SendCommand(id, daemon.CmdPause); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleResumeLoop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.registry.SendCommand(id, daemon.CmdResume); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleStopLoop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.registry.SendCommand(id, daemon.CmdStop); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleContinueLoop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	loop, ok := s.registry.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "loop not found")
		return
	}

	// Only terminal loops can be continued (spawns a fresh process). A paused
	// loop's original process is still alive and connected — continuing it
	// would mint a second process/connection for the same loop ID and orphan
	// the first. Use Resume instead, which just signals the existing process.
	if loop.State == daemon.LoopStatePaused {
		writeError(w, http.StatusConflict, "loop is paused; use resume instead of continue")
		return
	}
	// Failed loops count as terminal — continuing restarts them on the
	// remaining incomplete tasks.
	switch loop.State {
	case daemon.LoopStateStopped, daemon.LoopStateCompleted, daemon.LoopStateFailed:
		// ok
	default:
		writeError(w, http.StatusBadRequest, "loop is still "+string(loop.State))
		return
	}

	// Need a task file to know what to run.
	if loop.TaskFile == "" {
		writeError(w, http.StatusBadRequest, "loop has no task file (single-task loops cannot be continued)")
		return
	}

	// Verify project dir exists.
	if _, err := os.Stat(loop.ProjectDir); err != nil {
		writeError(w, http.StatusBadRequest, "project directory not found: "+loop.ProjectDir)
		return
	}

	// Verify task file exists.
	taskFilePath := loop.TaskFile
	if !filepath.IsAbs(taskFilePath) {
		taskFilePath = filepath.Join(loop.ProjectDir, taskFilePath)
	}
	if _, err := os.Stat(taskFilePath); err != nil {
		writeError(w, http.StatusBadRequest, "task file not found: "+taskFilePath)
		return
	}

	// Build the yara command.
	args := []string{"--tasks", taskFilePath}
	if loop.Mode == "parallel" {
		args = append(args, "--parallel")
		if loop.MaxParallel > 0 {
			args = append(args, "--max-parallel", fmt.Sprintf("%d", loop.MaxParallel))
		}
	}

	// Find the yara binary (same one that started the server).
	yaraBin, err := os.Executable()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot find yara binary: "+err.Error())
		return
	}

	// Spawn the process, passing the original loop ID so the new process
	// continues under the same loop rather than creating a new one.
	cmd := exec.Command(yaraBin, args...)
	cmd.Dir = loop.ProjectDir
	// Normalize addr for the env var (":9876" → "localhost:9876").
	serverAddr := s.addr
	if len(serverAddr) > 0 && serverAddr[0] == ':' {
		serverAddr = "localhost" + serverAddr
	}
	env := []string{
		"YARA_SERVER_ADDR=" + serverAddr,
		"YARA_CONTINUE_LOOP_ID=" + id,
		fmt.Sprintf("YARA_CONTINUE_TASKS_DONE=%d", loop.TasksDone),
	}

	// Extract conversation context from the last interrupted task and pass
	// it via a temp file so the CLI can prepend it to the prompt.
	if ctx := extractLastTaskContext(s.registry.AllEvents(id)); ctx != "" {
		f, err := os.CreateTemp("", "yara-continue-ctx-*.txt")
		if err == nil {
			_, _ = f.WriteString(ctx)
			_ = f.Close()
			env = append(env, "YARA_CONTINUE_CONTEXT_FILE="+f.Name())
		}
	}

	cmd.Env = append(os.Environ(), env...)

	if err := cmd.Start(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start loop: "+err.Error())
		return
	}

	// Don't wait — let it run detached.
	go func() { _ = cmd.Wait() }()

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pid": cmd.Process.Pid})
}

func (s *Server) handleGetDiscovered(w http.ResponseWriter, r *http.Request) {
	discovered := s.scanner.GetDiscovered()
	if discovered == nil {
		discovered = []*daemon.DiscoveredLoop{}
	}
	writeJSON(w, http.StatusOK, discovered)
}

func (s *Server) handleStartLoop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectDir string `json:"projectDir"`
		TaskFile   string `json:"taskFile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ProjectDir == "" || req.TaskFile == "" {
		writeError(w, http.StatusBadRequest, "projectDir and taskFile are required")
		return
	}

	// Verify project dir exists.
	if _, err := os.Stat(req.ProjectDir); err != nil {
		writeError(w, http.StatusBadRequest, "project directory not found: "+req.ProjectDir)
		return
	}

	// Resolve and verify task file.
	taskFilePath := req.TaskFile
	if !filepath.IsAbs(taskFilePath) {
		taskFilePath = filepath.Join(req.ProjectDir, taskFilePath)
	}
	if _, err := os.Stat(taskFilePath); err != nil {
		writeError(w, http.StatusBadRequest, "task file not found: "+taskFilePath)
		return
	}

	// Find the yara binary.
	yaraBin, err := os.Executable()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot find yara binary: "+err.Error())
		return
	}

	args := []string{"--tasks", taskFilePath}

	cmd := exec.Command(yaraBin, args...)
	cmd.Dir = req.ProjectDir
	serverAddr := s.addr
	if len(serverAddr) > 0 && serverAddr[0] == ':' {
		serverAddr = "localhost" + serverAddr
	}
	cmd.Env = append(os.Environ(), "YARA_SERVER_ADDR="+serverAddr)

	if err := cmd.Start(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start loop: "+err.Error())
		return
	}

	pid := cmd.Process.Pid
	go func() { _ = cmd.Wait() }()

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pid": pid})
}

func (s *Server) handleTerminateLoop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	loop, ok := s.registry.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "loop not found")
		return
	}

	if loop.State != daemon.LoopStateRunning && loop.State != daemon.LoopStatePaused && loop.State != daemon.LoopStateWaitingHuman {
		writeError(w, http.StatusBadRequest, "loop is not active (state: "+string(loop.State)+")")
		return
	}

	// Send stop command first so the bridge receives it and marks itself
	// dead (preventing auto-reconnect) before we tear down the connection.
	cmdSent := s.registry.SendCommand(id, daemon.CmdStop) == nil

	s.connMu.RLock()
	conn, hasConn := s.connMap[id]
	s.connMu.RUnlock()

	if !cmdSent && (!hasConn || conn == nil) {
		writeError(w, http.StatusConflict, "loop has no active connection to terminate")
		return
	}

	// Brief delay so the stop command is delivered over the WS before we
	// force-close the connection.
	if cmdSent {
		time.Sleep(200 * time.Millisecond)
	}

	if hasConn && conn != nil {
		_ = conn.Close()
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteLoop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.registry.DeleteLoop(id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetConflicts(w http.ResponseWriter, r *http.Request) {
	var conflicts []daemon.ConflictInfo
	for _, loop := range s.registry.GetAll() {
		conflicts = append(conflicts, loop.Conflicts...)
	}
	if conflicts == nil {
		conflicts = []daemon.ConflictInfo{}
	}
	writeJSON(w, http.StatusOK, conflicts)
}

func (s *Server) handleGetConflict(w http.ResponseWriter, r *http.Request) {
	conflictID := r.PathValue("id")
	for _, loop := range s.registry.GetAll() {
		for _, c := range loop.Conflicts {
			if c.ConflictID == conflictID {
				writeJSON(w, http.StatusOK, c)
				return
			}
		}
	}
	writeError(w, http.StatusNotFound, "conflict not found")
}

func (s *Server) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	conflictID := r.PathValue("id")

	var req struct {
		Method string `json:"method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := s.registry.ResolveConflict(conflictID, daemon.ConflictResolution{
		ConflictID: conflictID,
		Method:     req.Method,
		Success:    true,
	}); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAbortConflict(w http.ResponseWriter, r *http.Request) {
	conflictID := r.PathValue("id")

	if err := s.registry.ResolveConflict(conflictID, daemon.ConflictResolution{
		ConflictID: conflictID,
		Method:     "abort",
		Success:    false,
	}); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAnswerQuestion(w http.ResponseWriter, r *http.Request) {
	questionID := r.PathValue("id")

	var req struct {
		Response    string `json:"response"`
		Decision    string `json:"decision"`
		RespondedBy string `json:"respondedBy"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Look up the loopID for this question before answering (answer deletes it).
	loopID := ""
	for _, pq := range s.registry.PendingQuestions() {
		if pq.QuestionID == questionID {
			loopID = pq.LoopID
			break
		}
	}

	if err := s.registry.AnswerQuestion(questionID, daemon.HumanResponse{
		QuestionID:  questionID,
		Response:    req.Response,
		Decision:    req.Decision,
		RespondedBy: req.RespondedBy,
	}); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	// Forward the response to the CLI process via WebSocket.
	if loopID != "" {
		s.connMu.RLock()
		conn := s.connMap[loopID]
		s.connMu.RUnlock()
		if conn != nil {
			msg := map[string]any{
				"type": "human_response",
				"event": map[string]any{
					"payload": map[string]any{
						"questionId":  questionID,
						"response":    req.Response,
						"decision":    req.Decision,
						"respondedBy": req.RespondedBy,
					},
				},
			}
			_ = conn.WriteJSON(msg)
		}

		// Broadcast to dashboard clients so the question panel clears. The
		// connMap write above only reaches the loop process, not the UI — the
		// frontend keys off a human.response event to mark the question answered.
		s.bus.Publish(events.Event{
			ID:        fmt.Sprintf("hr-%d", time.Now().UnixNano()),
			Type:      events.EventHumanResponse,
			LoopID:    loopID,
			Timestamp: time.Now(),
			Payload: events.HumanResponsePayload{
				QuestionID:  questionID,
				Response:    req.Response,
				Decision:    req.Decision,
				RespondedBy: req.RespondedBy,
			},
		})
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetPendingQuestions(w http.ResponseWriter, r *http.Request) {
	questions := s.registry.PendingQuestions()
	if questions == nil {
		questions = []daemon.PendingQuestion{}
	}
	writeJSON(w, http.StatusOK, questions)
}

func (s *Server) handleGetLoopQuestions(w http.ResponseWriter, r *http.Request) {
	loopID := r.PathValue("id")
	questions := s.registry.PendingQuestionsForLoop(loopID)
	if questions == nil {
		questions = []daemon.PendingQuestion{}
	}
	writeJSON(w, http.StatusOK, questions)
}

func (s *Server) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	loopID := r.PathValue("id")

	var req struct {
		Text   string `json:"text"`
		Source string `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Text == "" {
		writeError(w, http.StatusBadRequest, "text is required")
		return
	}

	// Verify loop exists.
	if _, ok := s.registry.Get(loopID); !ok {
		writeError(w, http.StatusNotFound, "loop not found")
		return
	}

	source := req.Source
	if source == "" {
		source = "dashboard"
	}

	// Publish guidance event on the bus so all subscribers see it.
	s.bus.Publish(events.Event{
		ID:        fmt.Sprintf("human.guidance-%d", time.Now().UnixNano()),
		Type:      events.EventHumanGuidance,
		LoopID:    loopID,
		Timestamp: time.Now(),
		Payload: events.HumanGuidancePayload{
			LoopID: loopID,
			Text:   req.Text,
			Source: source,
		},
	})

	// Forward guidance to the CLI process via WebSocket.
	s.connMu.RLock()
	conn := s.connMap[loopID]
	s.connMu.RUnlock()
	if conn != nil {
		msg := map[string]any{
			"type": "human_guidance",
			"event": map[string]any{
				"payload": map[string]any{
					"text":   req.Text,
					"source": source,
				},
			},
		}
		_ = conn.WriteJSON(msg)
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleServerStatus(w http.ResponseWriter, r *http.Request) {
	loops := s.registry.GetAll()

	running := 0
	for _, l := range loops {
		if l.State == daemon.LoopStateRunning {
			running++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "running",
		"uptime":       int64(time.Since(serverStartTime).Seconds()),
		"totalLoops":   len(loops),
		"runningLoops": running,
	})
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	projectDir := r.URL.Query().Get("projectDir")
	if projectDir == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "projectDir query parameter is required"})
		return
	}
	profile := config.LoadProfile(projectDir)
	if profile == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no profile found for project"})
		return
	}
	writeJSON(w, http.StatusOK, profile)
}
