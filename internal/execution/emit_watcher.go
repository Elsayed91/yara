package execution

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/hitl"
	"github.com/Elsayed91/yara/internal/ui"
)

// emitQuestion matches the JSON written by `yara emit`.
type emitQuestion struct {
	ID        string `json:"id"`
	Question  string `json:"question"`
	Timeout   int    `json:"timeout"`
	Timestamp string `json:"timestamp"`
}

// emitResponse is the JSON written back for `yara emit` to read.
type emitResponse struct {
	ID        string `json:"id"`
	Response  string `json:"response"`
	Decision  string `json:"decision"`
	Timestamp string `json:"timestamp"`
}

// EmitWatcher watches for agent-initiated questions via `yara emit`
// and writes proactive human guidance to a file the agent can discover.
type EmitWatcher struct {
	workDir     string
	hitlService hitl.InteractionService
	loopID      string

	mu        sync.Mutex
	taskID    string
	taskTitle string

	stopCh chan struct{}
	done   chan struct{}
}

// StartEmitWatcherIfEnabled creates and starts an EmitWatcher if agent questions are configured.
// Returns nil if not enabled. Caller should defer watcher.Stop() if non-nil.
func StartEmitWatcherIfEnabled(opts ExecutionOptions) *EmitWatcher {
	if !opts.HITLConfig.Enabled || !opts.HITLConfig.AgentQuestions {
		return nil
	}
	svc := opts.HITLService
	if svc == nil {
		svc = globalHITLService
	}
	if svc == nil {
		return nil
	}
	w := NewEmitWatcher(opts.WorkDir, svc, eventLoopID)
	w.Start()
	return w
}

// NewEmitWatcher creates a watcher for agent questions.
func NewEmitWatcher(workDir string, hitlService hitl.InteractionService, loopID string) *EmitWatcher {
	return &EmitWatcher{
		workDir:     workDir,
		hitlService: hitlService,
		loopID:      loopID,
		stopCh:      make(chan struct{}),
		done:        make(chan struct{}),
	}
}

// SetCurrentTask updates the task context for questions.
func (w *EmitWatcher) SetCurrentTask(taskID, taskTitle string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.taskID = taskID
	w.taskTitle = taskTitle
}

// Start begins watching for pending questions.
func (w *EmitWatcher) Start() {
	go w.run()
}

// Stop signals the watcher to stop and waits for it to finish.
func (w *EmitWatcher) Stop() {
	close(w.stopCh)
	<-w.done
	// Write a timeout response for any pending question so yara emit doesn't hang.
	w.cleanupPending()
}

func (w *EmitWatcher) questionFile() string {
	return filepath.Join(w.workDir, ".yara", "pending-question.json")
}

func (w *EmitWatcher) responseFile() string {
	return filepath.Join(w.workDir, ".yara", "question-response.json")
}

func (w *EmitWatcher) guidanceFile() string {
	return filepath.Join(w.workDir, ".yara", "human-guidance.txt")
}

func (w *EmitWatcher) run() {
	defer close(w.done)

	// Clean up stale files on startup.
	_ = os.Remove(w.questionFile())
	_ = os.Remove(w.responseFile())
	_ = os.Remove(w.guidanceFile())

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopCh:
			_ = os.Remove(w.guidanceFile())
			return
		case <-ticker.C:
			w.check()
			w.writeGuidanceFile()
		}
	}
}

func (w *EmitWatcher) check() {
	data, err := os.ReadFile(w.questionFile())
	if err != nil {
		return // File doesn't exist.
	}

	var q emitQuestion
	if err := json.Unmarshal(data, &q); err != nil {
		slog.Debug("emit_watcher: invalid question file", "error", err)
		return
	}

	// Ignore stale questions (older than 2x timeout).
	if ts, err := time.Parse(time.RFC3339, q.Timestamp); err == nil {
		staleAfter := time.Duration(q.Timeout*2) * time.Second
		if time.Since(ts) > staleAfter {
			slog.Debug("emit_watcher: ignoring stale question", "id", q.ID)
			_ = os.Remove(w.questionFile())
			return
		}
	}

	w.mu.Lock()
	taskID := w.taskID
	taskTitle := w.taskTitle
	w.mu.Unlock()

	timeout := time.Duration(q.Timeout) * time.Second
	if timeout == 0 {
		timeout = 5 * time.Minute
	}

	ui.LogInfo(fmt.Sprintf("Agent question: %s", q.Question))
	emitEvent("loop.state_changed", map[string]any{"state": "waiting_human"})

	resp, err := w.hitlService.AskQuestion(context.Background(), hitl.Question{
		ID:        q.ID,
		LoopID:    w.loopID,
		TaskID:    taskID,
		TaskTitle: taskTitle,
		Text:      q.Question,
		Urgency:   hitl.UrgencyNormal,
		Timeout:   timeout,
		Context: map[string]string{
			"source": "agent_emit",
		},
	})

	emitEvent("loop.state_changed", map[string]any{"state": "running"})

	// Write response file for yara emit to read.
	var respData emitResponse
	if err != nil {
		ui.LogWarn(fmt.Sprintf("Agent question timed out: %s", q.Question))
		respData = emitResponse{
			ID:        q.ID,
			Response:  "TIMEOUT: No response received. Proceed with your best judgment.",
			Decision:  "timeout",
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		}
	} else {
		ui.LogSuccess(fmt.Sprintf("Agent question answered: %s", resp.Text))
		respData = emitResponse{
			ID:        q.ID,
			Response:  resp.Text,
			Decision:  string(resp.Decision),
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		}
	}

	w.writeResponse(respData)
	_ = os.Remove(w.questionFile())
}

func (w *EmitWatcher) writeResponse(resp emitResponse) {
	data, _ := json.Marshal(resp)
	tmpFile := w.responseFile() + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		slog.Warn("emit_watcher: failed to write response", "error", err)
		return
	}
	_ = os.Rename(tmpFile, w.responseFile())
}

// writeGuidanceFile drains any pending guidance messages and appends them to .yara/human-guidance.txt.
// The agent is told (via prompt) to check this file for mid-task guidance.
func (w *EmitWatcher) writeGuidanceFile() {
	msgs := drainGuidance()
	if len(msgs) == 0 {
		return
	}

	f, err := os.OpenFile(w.guidanceFile(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		slog.Debug("emit_watcher: failed to write guidance file", "error", err)
		return
	}
	defer func() { _ = f.Close() }()

	for _, g := range msgs {
		line := fmt.Sprintf("[%s] %s: %s\n",
			time.Now().Format("15:04:05"), g.Source, g.Text)
		_, _ = f.WriteString(line)
		ui.LogInfo(fmt.Sprintf("Human guidance received: %s", g.Text))
		emitEvent("human.guidance", map[string]any{
			"loopId": w.loopID,
			"text":   g.Text,
			"source": g.Source,
		})
	}
}

func (w *EmitWatcher) cleanupPending() {
	data, err := os.ReadFile(w.questionFile())
	if err != nil {
		return
	}
	var q emitQuestion
	if json.Unmarshal(data, &q) != nil {
		return
	}
	// Write a timeout response so yara emit can exit.
	w.writeResponse(emitResponse{
		ID:        q.ID,
		Response:  "TIMEOUT: Loop ended before response was received.",
		Decision:  "timeout",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
	_ = os.Remove(w.questionFile())
}
