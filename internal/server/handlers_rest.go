package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

var serverStartTime = time.Now()

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleGetLoops(w http.ResponseWriter, r *http.Request) {
	loops := s.registry.GetAll()
	writeJSON(w, http.StatusOK, loops)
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

	// Only stopped/completed/paused loops can be continued.
	if loop.State != daemon.LoopStateStopped && loop.State != daemon.LoopStateCompleted && loop.State != daemon.LoopStatePaused {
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
	cmd.Env = append(os.Environ(),
		"YARA_SERVER_ADDR="+serverAddr,
		"YARA_CONTINUE_LOOP_ID="+id,
	)

	if err := cmd.Start(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start loop: "+err.Error())
		return
	}

	// Don't wait — let it run detached.
	go cmd.Wait()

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
	go cmd.Wait()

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

	// Force-close the internal WebSocket connection, which causes the CLI process to exit.
	s.connMu.RLock()
	conn, hasConn := s.connMap[id]
	s.connMu.RUnlock()

	terminated := false
	if hasConn && conn != nil {
		conn.Close()
		terminated = true
	}

	// Also send stop command as fallback.
	if err := s.registry.SendCommand(id, daemon.CmdStop); err != nil && !terminated {
		writeError(w, http.StatusConflict, "loop has no active connection to terminate")
		return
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
		for _, c := range loop.Conflicts {
			conflicts = append(conflicts, c)
		}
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
