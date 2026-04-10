package execution

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/cost"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/hitl"
	"github.com/Elsayed91/yara/internal/hooks"
	"github.com/Elsayed91/yara/internal/tasks"
	"github.com/Elsayed91/yara/internal/ui"
)

// ErrStreamingNotSupported signals that an engine does not support streaming.
var ErrStreamingNotSupported = errors.New("streaming not supported")

// isStreamingNotSupported checks whether an error signals that streaming is not
// supported. Matches both the execution and engine package sentinel errors.
func isStreamingNotSupported(err error) bool {
	return errors.Is(err, ErrStreamingNotSupported) ||
		errors.Is(err, engine.ErrStreamingNotSupported)
}

// ExecutionOptions configures a sequential (or parallel) execution run.
type ExecutionOptions struct {
	Engine         engine.AIEngine
	TaskSource     tasks.TaskSource
	WorkDir        string
	DryRun         bool
	MaxIterations  int
	MaxRetries     int
	RetryDelay     float64
	BranchPerTask  bool
	BaseBranch     string
	CreatePR       bool
	DraftPR        bool
	AutoCommit     bool
	BrowserEnabled config.BrowserMode
	TaskFile       string
	// Active settings to display in spinner.
	ActiveSettings []string
	// Override default model for the engine.
	ModelOverride string
	// Skip automatic branch merging after parallel execution.
	SkipMerge bool
	// Additional arguments to pass to the engine CLI.
	EngineArgs []string
	// GitHub issue number to sync task file with on each iteration.
	SyncIssue int
	// Maximum number of parallel agents per batch.
	MaxParallel int
	// Task source type ("markdown", "yaml", "json", "markdown-folder", "github").
	TaskSourceType string
	// Whether the task path is a folder (for markdown-folder source).
	TaskIsFolder bool
	// Skip cleanup of worktrees (for tests using t.TempDir()).
	SkipCleanup bool
	// AIResolve controls whether AI conflict resolution is attempted during merge.
	// When false, conflicts are immediately escalated. Defaults to true.
	AIResolve *bool
	// ConflictState for persisting unresolved conflicts to disk (may be nil).
	ConflictState *ConflictState
	// Hooks holds the resolved hook configuration from profile and loop config.
	Hooks config.HooksConfig
	// LoopHooks holds the loop-level hooks from the task file config.
	LoopHooks tasks.HooksConfig
	// CostTracker tracks cost accumulation and enforces budget limits (may be nil).
	CostTracker *cost.Tracker
	// HITLService is the human-in-the-loop interaction service (may be nil).
	HITLService hitl.InteractionService
	// HITLConfig holds the HITL configuration from the profile.
	HITLConfig config.HITL
	// ContinueLoop indicates this is a continuation of a previously stopped loop.
	// The first task may have been interrupted and should be resumed.
	ContinueLoop bool
	// ContinueTasksDone is the server's known completed count at the time of
	// continuation.  Compared with the task file's completed count to decide
	// whether the first task was interrupted (resume conversation) or is new.
	ContinueTasksDone int
}

// ExecutionResult holds aggregate results from a sequential run.
type ExecutionResult struct {
	TasksCompleted    int
	TasksFailed       int
	TotalInputTokens  int
	TotalOutputTokens int
	TotalCostUSD      float64
}

// writeAgentMetaFn writes agent metadata for the web monitor.
// No-op by default; replaced when the monitor module is wired up.
var writeAgentMetaFn = func(agentID, task, status string, agentNum int, engineName string) {}

// updateAgentStatusFn updates agent status in the web monitor.
// No-op by default; replaced when the monitor module is wired up.
var updateAgentStatusFn = func(agentID, status string) {}

// SetWriteAgentMetaFn replaces the default no-op with a real implementation.
func SetWriteAgentMetaFn(fn func(agentID, task, status string, agentNum int, engineName string)) {
	writeAgentMetaFn = fn
}

// SetUpdateAgentStatusFn replaces the default no-op with a real implementation.
func SetUpdateAgentStatusFn(fn func(agentID, status string)) {
	updateAgentStatusFn = fn
}

// EventSink allows the execution layer to push events to the dashboard server.
type EventSink interface {
	Emit(eventType string, loopID string, payload any)
}

// noopSink is the default when no server is connected.
type noopSink struct{}

func (noopSink) Emit(string, string, any) {}

var eventSink EventSink = noopSink{}
var eventLoopID string
var commandCh <-chan string // receives "pause", "resume", "stop" from bridge

// globalHITLService is the HITL service set from main.go when a bridge is connected.
var globalHITLService hitl.InteractionService

// SetHITLService sets the global HITL interaction service.
func SetHITLService(svc hitl.InteractionService) {
	globalHITLService = svc
}

// GuidanceMessage represents a human guidance message for the execution loop.
type GuidanceMessage struct {
	Text   string
	Source string
}

// guidanceCh receives proactive human guidance messages to inject into prompt context.
var guidanceCh <-chan GuidanceMessage

// SetGuidanceChan sets the channel for receiving human guidance messages.
func SetGuidanceChan(ch <-chan GuidanceMessage) {
	guidanceCh = ch
}

// drainGuidance collects any pending guidance messages without blocking.
func drainGuidance() []GuidanceMessage {
	if guidanceCh == nil {
		return nil
	}
	var msgs []GuidanceMessage
	for {
		select {
		case msg, ok := <-guidanceCh:
			if !ok {
				return msgs
			}
			msgs = append(msgs, msg)
		default:
			return msgs
		}
	}
}

// SetEventSink configures the event sink for dashboard integration.
func SetEventSink(sink EventSink, loopID string) {
	eventSink = sink
	eventLoopID = loopID
}

// SetCommandChan sets the channel for receiving pause/resume/stop commands from the dashboard.
func SetCommandChan(ch <-chan string) {
	commandCh = ch
}

// GetEventLoopID returns the current loop ID for external callers (e.g. run.go hooks).
func GetEventLoopID() string {
	return eventLoopID
}

// emitEvent sends an event to the dashboard if a sink is configured.
func emitEvent(eventType string, payload any) {
	eventSink.Emit(eventType, eventLoopID, payload)
}

// EmitLoopFailed emits a loop.state_changed event with "failed" state.
// Called when execution fails before any tasks complete.
func EmitLoopFailed(reason string) {
	emitEvent("loop.state_changed", map[string]any{
		"previousState": "running",
		"newState":      "failed",
		"reason":        reason,
	})
}

// checkPauseOrStop checks the command channel for pause/stop commands.
// If paused, blocks until resume or stop. Returns true if loop should stop.
func checkPauseOrStop() bool {
	if commandCh == nil {
		return false
	}
	for {
		select {
		case cmd, ok := <-commandCh:
			if !ok {
				return false // channel closed
			}
			switch cmd {
			case "pause":
				ui.LogInfo("Loop paused by dashboard. Waiting for resume...")
				emitEvent("loop.state_changed", map[string]any{
					"previousState": "running",
					"newState":      "paused",
				})
				// Block until resume or stop.
				for cmd := range commandCh {
					if cmd == "resume" {
						ui.LogInfo("Loop resumed.")
						emitEvent("loop.state_changed", map[string]any{
							"previousState": "paused",
							"newState":      "running",
						})
						return false
					}
					if cmd == "stop" {
						ui.LogInfo("Loop stopped by dashboard.")
						emitEvent("loop.state_changed", map[string]any{
							"previousState": "paused",
							"newState":      "stopped",
						})
						return true
					}
				}
				return false // channel closed while paused
			case "stop":
				ui.LogInfo("Loop stopped by dashboard.")
				emitEvent("loop.state_changed", map[string]any{
					"previousState": "running",
					"newState":      "stopped",
				})
				return true
			case "resume":
				// Already running, ignore.
			}
		default:
			return false // no pending command
		}
	}
}

// taskAction indicates how the main loop should proceed after handling a task error.
type taskAction int

const (
	actionContinue       taskAction = iota // keep looping
	actionAbortLoop                        // return to base branch, then break
	actionAbortImmediate                   // return result immediately (fatal error)
)

// RunSequential runs tasks sequentially. Matches the TS runSequential() exactly.
func RunSequential(opts ExecutionOptions) (ExecutionResult, error) {
	result := ExecutionResult{}
	// When continuing a stopped loop, tasks already completed are skipped by
	// GetNextTask, but the iteration counter must account for them so the
	// dashboard shows the correct task number.
	iteration, _ := opts.TaskSource.CountCompleted()
	abortDueToRetryableFailure := false
	// Resume the engine's last conversation for the first task only when the
	// task file's completed count matches the server's — meaning the task was
	// genuinely interrupted (not completed).  If the file has more completions
	// than the server knows about, the event was lost and the next task is new.
	resumeFirstTask := opts.ContinueLoop && iteration > 0 && iteration == opts.ContinueTasksDone
	ctx := context.Background()

	// Start emit watcher if agent questions are enabled.
	emitWatcher := StartEmitWatcherIfEnabled(opts)
	if emitWatcher != nil {
		defer emitWatcher.Stop()
	}

	// If the task source supports flush error notification, grab the channel.
	var flushErrCh <-chan error
	if cached, ok := opts.TaskSource.(*tasks.CachedTaskSource); ok {
		flushErrCh = cached.FlushErrCh()
	}

	for {
		// Check for flush errors — if task persistence is broken, stop the loop.
		if flushErrCh != nil {
			select {
			case flushErr := <-flushErrCh:
				ui.LogError(fmt.Sprintf("Task file write failed: %s", flushErr))
				ui.LogError("Stopping loop — task completions cannot be persisted.")
				emitEvent("loop.flush_failed", map[string]any{
					"error": flushErr.Error(),
				})
				return result, fmt.Errorf("flush failed: %w", flushErr)
			default:
			}
		}

		// Check for pause/stop from dashboard (between tasks, so current task finishes first).
		if checkPauseOrStop() {
			ui.LogInfo("Loop terminated by dashboard.")
			break
		}

		// Check iteration limit
		if opts.MaxIterations > 0 && iteration >= opts.MaxIterations {
			ui.LogInfo(fmt.Sprintf("Reached max iterations (%d)", opts.MaxIterations))
			break
		}

		// Get next task
		task, err := opts.TaskSource.GetNextTask()
		if err != nil {
			return result, fmt.Errorf("get next task: %w", err)
		}
		if task == nil {
			ui.LogSuccess("All tasks completed!")
			break
		}

		iteration++
		remaining, err := opts.TaskSource.CountRemaining()
		if err != nil {
			return result, fmt.Errorf("count remaining: %w", err)
		}
		ui.LogInfo(fmt.Sprintf("Task %d: %s (%d remaining)", iteration, task.Title, remaining))
		if emitWatcher != nil {
			emitWatcher.SetCurrentTask(task.ID, task.Title)
		}

		// Create branch if needed
		var branch string
		if opts.BranchPerTask && opts.BaseBranch != "" {
			b, err := git.CreateTaskBranch(task.Title, opts.BaseBranch, opts.WorkDir)
			if err != nil {
				ui.LogError(fmt.Sprintf("Failed to create branch: %s", err))
			} else {
				branch = b
				ui.LogDebug(fmt.Sprintf("Created branch: %s", branch))
			}
		}

		// Check for human guidance to inject into prompt context.
		guidanceMsgs := drainGuidance()
		var guidanceText string
		if len(guidanceMsgs) > 0 {
			var parts []string
			for _, g := range guidanceMsgs {
				parts = append(parts, fmt.Sprintf("[%s]: %s", g.Source, g.Text))
				emitEvent("human.guidance", map[string]any{
					"loopId": eventLoopID,
					"text":   g.Text,
					"source": g.Source,
				})
			}
			guidanceText = "\n\n--- Human Guidance ---\n" + strings.Join(parts, "\n") + "\n--- End Guidance ---\n"
		}

		// Build prompt
		taskBody := task.Body
		if taskBody == "" {
			taskBody = task.Title
		}
		// Inject continuation context from the previous interrupted session.
		if resumeFirstTask {
			if ctxFile := os.Getenv("YARA_CONTINUE_CONTEXT_FILE"); ctxFile != "" {
				if data, err := os.ReadFile(ctxFile); err == nil && len(data) > 0 {
					taskBody = string(data) + taskBody
				}
				os.Remove(ctxFile) // clean up temp file
			}
		}
		if guidanceText != "" {
			taskBody = taskBody + guidanceText
		}
		prompt := BuildPrompt(PromptOptions{
			Task:           taskBody,
			AutoCommit:     &opts.AutoCommit,
			WorkDir:        opts.WorkDir,
			BrowserEnabled: opts.BrowserEnabled,
			TaskFile:        opts.TaskFile,
			AgentQuestions:  opts.HITLConfig.Enabled && opts.HITLConfig.AgentQuestions,
		})

		// Execute with spinner
		spinner := ui.NewProgressSpinner(task.Title, opts.ActiveSettings)
		var aiResult *engine.AIResult

		// Monitor tracking
		monitorID := "seq"
		writeAgentMetaFn(monitorID, task.Title, "running", iteration, opts.Engine.Name())

		// Dashboard event
		emitEvent("task.started", map[string]any{
			"taskId":    task.ID,
			"taskTitle": task.Title,
			"agentId":   monitorID,
			"agentNum":  1,
			"iteration": iteration,
			"remaining": remaining,
		})

		if opts.DryRun {
			spinner.Success("(dry run) Skipped", false)
			// Mark task complete so the source advances to the next task.
			opts.TaskSource.MarkComplete(task.ID)
			result.TasksCompleted++
		} else {
			// Resolve hook configuration for this task
			hookCfg := hooks.ResolveConfig(opts.Hooks, opts.LoopHooks, task.Hooks, task.SkipHooks)

			// Run pre_task hooks
			if !hookCfg.SkipHooks && len(hookCfg.PreTask) > 0 {
				hookEnv := hooks.HookEnv{
					TaskID:    task.ID,
					TaskTitle: task.Title,
					WorkDir:   opts.WorkDir,
					Attempt:   iteration,
					Engine:    opts.Engine.Name(),
					LoopID:    eventLoopID,
				}
				if opts.ModelOverride != "" {
					hookEnv.Model = opts.ModelOverride
				}
				emitEvent("hook.started", map[string]any{
					"hookType": string(hooks.HookPreTask),
					"taskId":   task.ID,
				})
				preResult := hooks.Run(ctx, hooks.HookPreTask, hookCfg.PreTask, opts.WorkDir, hookEnv, hookCfg.Timeout)
				if !preResult.Passed {
					failed := preResult.FailedCommand()
					failOutput := ""
					if failed != nil {
						failOutput = failed.Output
					}
					emitEvent("hook.failed", map[string]any{
						"hookType": string(hooks.HookPreTask),
						"taskId":   task.ID,
						"output":   truncateOutput(failOutput, 1000),
					})
					ui.LogWarn(fmt.Sprintf("Pre-task hook failed for %q, skipping task", task.Title))
					spinner.Error("pre_task hook failed")
					result.TasksFailed++
					if err := opts.TaskSource.MarkComplete(task.ID); err != nil {
						ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", err))
					}
					// Return to base branch if needed, then continue
					if opts.BranchPerTask && opts.BaseBranch != "" {
						git.ReturnToBaseBranch(opts.BaseBranch, opts.WorkDir)
					}
					continue
				}
				emitEvent("hook.passed", map[string]any{
					"hookType": string(hooks.HookPreTask),
					"taskId":   task.ID,
				})
			}

			// Capture HEAD before task execution for diff computation
			beforeSHA, _ := git.RunGit(opts.WorkDir, "rev-parse", "HEAD")
			beforeSHA = strings.TrimSpace(beforeSHA)

			aiResult, err = executeTask(opts, task, prompt, spinner, monitorID)
		resumeFirstTask = false // only inject context for the first (interrupted) task

			var action taskAction
			if err != nil {
				// Exception/catch path — error thrown from withRetry
				action = handleTaskError(opts, task, &result, spinner, err.Error())
			} else if aiResult.Success {
				action = handleTaskSuccessWithHooks(ctx, opts, task, &result, spinner, aiResult, monitorID, branch, beforeSHA, hookCfg)
			} else {
				// aiResult.Success == false — the engine returned a non-success result
				errMsg := aiResult.Error
				if errMsg == "" {
					errMsg = "Unknown error"
				}
				action = handleTaskError(opts, task, &result, spinner, errMsg)
			}

			if action == actionAbortImmediate {
				// Fatal error — return immediately (matches TS: return result)
				return result, nil
			}
			if action == actionAbortLoop {
				abortDueToRetryableFailure = true
			}
		}

		// Return to base branch if we created one
		if opts.BranchPerTask && opts.BaseBranch != "" {
			git.ReturnToBaseBranch(opts.BaseBranch, opts.WorkDir)
		}

		if abortDueToRetryableFailure {
			break
		}

		// Check cost limits after each task
		if opts.CostTracker != nil {
			if limitResult, exceeded := opts.CostTracker.CheckLimits(); exceeded {
				action := opts.CostTracker.Limits().Action()
				ui.LogWarn(fmt.Sprintf("Cost limit reached: %s (%.2f / %.2f)", limitResult.Kind, limitResult.CurrentValue, limitResult.LimitValue))

				emitEvent("cost.limit_reached", map[string]any{
					"limitType":    string(limitResult.Kind),
					"limitValue":   limitResult.LimitValue,
					"currentValue": limitResult.CurrentValue,
					"action":       action,
				})

				switch action {
				case cost.LimitActionStop:
					emitEvent("loop.state_changed", map[string]any{
						"previousState": "running",
						"newState":      "stopped",
						"reason":        fmt.Sprintf("cost limit: %s exceeded (%.2f / %.2f)", limitResult.Kind, limitResult.CurrentValue, limitResult.LimitValue),
					})
				case cost.LimitActionPause:
					ui.LogInfo("Loop paused due to cost limit. Waiting for resume from dashboard...")
					emitEvent("loop.state_changed", map[string]any{
						"previousState": "running",
						"newState":      "paused",
						"reason":        fmt.Sprintf("cost limit: %s", limitResult.Kind),
					})
					// Block until resume or stop (reuse existing pause mechanism)
					if checkPauseOrStop() {
						break
					}
				case cost.LimitActionNotify:
					// Continue running — the event was already emitted above
				}

				if action == cost.LimitActionStop {
					break
				}
			}
		}
	}

	return result, nil
}

// resolveTaskEngine returns the engine to use for a task, creating a new one if
// the task specifies a per-task engine override. Falls back to the global engine.
func resolveTaskEngine(globalEngine engine.AIEngine, taskEngine string) (engine.AIEngine, error) {
	if taskEngine == "" {
		return globalEngine, nil
	}
	if !engine.ValidEngineName(taskEngine) {
		return nil, fmt.Errorf("unknown per-task engine: %s", taskEngine)
	}
	return engine.CreateEngine(engine.AIEngineName(taskEngine))
}

// executeTask runs the AI engine with retry logic.
func executeTask(opts ExecutionOptions, task *tasks.Task, prompt string, spinner *ui.ProgressSpinner, monitorID string) (*engine.AIResult, error) {
	return WithRetry(func() (*engine.AIResult, error) {
		spinner.UpdateStep("Working")

		// Per-task engine takes priority over global engine
		eng, engErr := resolveTaskEngine(opts.Engine, task.Engine)
		if engErr != nil {
			return nil, engErr
		}

		// Per-task model takes priority over global --model flag
		effectiveModel := opts.ModelOverride
		if task.Model != "" {
			effectiveModel = task.Model
		}

		engineOpts := &engine.EngineOptions{
			MonitorAgentID: monitorID,
		}
		if effectiveModel != "" {
			engineOpts.ModelOverride = effectiveModel
		}
		if len(opts.EngineArgs) > 0 {
			engineOpts.EngineArgs = opts.EngineArgs
		}

		// Try streaming first (matches TS: if engine.executeStreaming exists, use it)
		res, err := eng.ExecuteStreaming(prompt, opts.WorkDir, func(step string) {
			spinner.UpdateStep(step)
			emitEvent("agent.progress", map[string]any{
				"agentId": monitorID,
				"step":    step,
			})
		}, engineOpts)

		if err == nil {
			// Streaming returned a result — check if it's a retryable failure.
			// Engine adapters return (result, nil) even on failure (Success=false),
			// so we must convert retryable errors to Go errors for WithRetry to fire.
			if res != nil && !res.Success && res.Error != "" && IsRetryableError(res.Error) {
				return nil, fmt.Errorf("%s", res.Error)
			}
			return res, nil
		}

		if !isStreamingNotSupported(err) {
			// Streaming failed with a real error — propagate to trigger retry
			return nil, err
		}

		// Fall back to non-streaming
		res, err = eng.Execute(prompt, opts.WorkDir, engineOpts)
		if err != nil {
			return nil, err
		}

		// Only for non-streaming: retryable errors trigger retry via WithRetry
		if !res.Success && res.Error != "" && IsRetryableError(res.Error) {
			return nil, fmt.Errorf("%s", res.Error)
		}

		return res, nil
	}, RetryOptions{
		MaxRetries: opts.MaxRetries,
		RetryDelay: opts.RetryDelay,
		OnRetry: func(attempt int, errMsg string, nextDelayMs int) {
			spinner.UpdateStep(fmt.Sprintf("Retry %d", attempt))
		},
	})
}

// handleTaskSuccess processes a successful task result.
func handleTaskSuccess(opts ExecutionOptions, task *tasks.Task, result *ExecutionResult, spinner *ui.ProgressSpinner, aiResult *engine.AIResult, monitorID string, branch string, beforeSHA string) {
	spinner.Success("", true) // Show timing breakdown
	updateAgentStatusFn(monitorID, "done")
	result.TotalInputTokens += aiResult.InputTokens
	result.TotalOutputTokens += aiResult.OutputTokens

	// Record cost if tracker is configured
	var taskCostUSD, sessionCostUSD float64
	if opts.CostTracker != nil {
		rec := opts.CostTracker.RecordTask(aiResult.InputTokens, aiResult.OutputTokens)
		taskCostUSD = rec.CostUSD
		sessionCostUSD = opts.CostTracker.SessionCost()
		result.TotalCostUSD = sessionCostUSD
	}

	// Compute diff between before and after task execution
	var diffContent string
	var diffStatsMap map[string]any
	afterSHA, _ := git.RunGit(opts.WorkDir, "rev-parse", "HEAD")
	afterSHA = strings.TrimSpace(afterSHA)

	if branch != "" && opts.BaseBranch != "" {
		// Branch-per-task mode: diff base branch vs task branch
		diffContent, _ = git.GetDiffBetween(opts.WorkDir, opts.BaseBranch, branch)
		filesChanged, insertions, deletions, _ := git.GetDiffStats(opts.WorkDir, opts.BaseBranch, branch)
		diffStatsMap = map[string]any{
			"filesChanged": filesChanged,
			"insertions":   insertions,
			"deletions":    deletions,
		}
	} else if beforeSHA != "" && afterSHA != "" && beforeSHA != afterSHA {
		// Same-branch mode: diff before vs after SHA
		diffContent, _ = git.GetDiffBetween(opts.WorkDir, beforeSHA, afterSHA)
		filesChanged, insertions, deletions, _ := git.GetDiffStats(opts.WorkDir, beforeSHA, afterSHA)
		diffStatsMap = map[string]any{
			"filesChanged": filesChanged,
			"insertions":   insertions,
			"deletions":    deletions,
		}
	}

	emitEvent("task.completed", map[string]any{
		"taskId":         task.ID,
		"taskTitle":      task.Title,
		"agentId":        monitorID,
		"inputTokens":    aiResult.InputTokens,
		"outputTokens":   aiResult.OutputTokens,
		"branchName":     branch,
		"diff":           diffContent,
		"diffStats":      diffStatsMap,
		"costUSD":        taskCostUSD,
		"sessionCostUSD": sessionCostUSD,
	})

	// Mark task complete
	if err := opts.TaskSource.MarkComplete(task.ID); err != nil {
		ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", err))
	}
	result.TasksCompleted++

	// Sync PRD to GitHub issue if configured
	if opts.SyncIssue > 0 && opts.TaskFile != "" {
		git.SyncPrdToIssue(opts.TaskFile, opts.SyncIssue, opts.WorkDir)
	}

	ui.NotifyTaskComplete(task.Title)
	_ = ClearDeferredTask(opts.TaskSource.Type(), *task, opts.WorkDir, opts.TaskFile)

	// Create PR if needed
	if opts.CreatePR && branch != "" && opts.BaseBranch != "" {
		prBody := fmt.Sprintf("Automated PR created by Yara\n\n%s", aiResult.Response)
		prURL := git.CreatePullRequest(branch, opts.BaseBranch, task.Title, prBody, opts.DraftPR, opts.WorkDir)
		if prURL != "" {
			ui.LogSuccess(fmt.Sprintf("PR created: %s", prURL))
		}
	}
}

// handleTaskError processes a failed task result.
func handleTaskError(opts ExecutionOptions, task *tasks.Task, result *ExecutionResult, spinner *ui.ProgressSpinner, errMsg string) taskAction {
	emitEvent("task.failed", map[string]any{
		"taskId":    task.ID,
		"taskTitle": task.Title,
		"error":     errMsg,
		"retryable": IsRetryableError(errMsg),
	})

	if IsRetryableError(errMsg) {
		deferrals, deferErr := RecordDeferredTask(opts.TaskSource.Type(), *task, opts.WorkDir, opts.TaskFile)
		if deferErr != nil {
			ui.LogError(fmt.Sprintf("Failed to record deferred task: %s", deferErr))
		}
		spinner.Error(errMsg)
		if deferrals >= opts.MaxRetries {
			ui.LogError(fmt.Sprintf("Task %q failed after %d deferrals: %s", task.Title, deferrals, errMsg))
			result.TasksFailed++
			ui.NotifyTaskFailed(task.Title, errMsg)
			if err := opts.TaskSource.MarkComplete(task.ID); err != nil {
				ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", err))
			}
			_ = ClearDeferredTask(opts.TaskSource.Type(), *task, opts.WorkDir, opts.TaskFile)
		} else {
			ui.LogWarn(fmt.Sprintf("Temporary failure, stopping early (%d/%d): %s", deferrals, opts.MaxRetries, errMsg))
			result.TasksFailed++
			return actionAbortLoop
		}
	} else if IsFatalError(errMsg) {
		// Fatal error (auth, config) - abort all remaining tasks
		spinner.Error(errMsg)
		ui.LogError(fmt.Sprintf("Fatal error: %s", errMsg))
		ui.LogError("Aborting remaining tasks due to configuration/authentication issue.")
		result.TasksFailed++
		ui.NotifyTaskFailed(task.Title, errMsg)
		return actionAbortImmediate
	} else {
		spinner.Error(errMsg)
		result.TasksFailed++
		ui.NotifyTaskFailed(task.Title, errMsg)
		// Mark task complete so we don't retry it infinitely
		if err := opts.TaskSource.MarkComplete(task.ID); err != nil {
			ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", err))
		}
		_ = ClearDeferredTask(opts.TaskSource.Type(), *task, opts.WorkDir, opts.TaskFile)
	}
	return actionContinue
}

// computeChangedFiles returns the list of files changed between two SHAs.
func computeChangedFiles(workDir, beforeSHA string) []string {
	afterSHA, _ := git.RunGit(workDir, "rev-parse", "HEAD")
	afterSHA = strings.TrimSpace(afterSHA)
	var files []string
	if beforeSHA != "" && afterSHA != "" && beforeSHA != afterSHA {
		diffOutput, _ := git.RunGit(workDir, "diff", "--name-only", beforeSHA, afterSHA)
		if diffOutput != "" {
			for _, f := range strings.Split(strings.TrimSpace(diffOutput), "\n") {
				if f != "" {
					files = append(files, f)
				}
			}
		}
	}
	return files
}

// handleTaskSuccessWithHooks processes a successful engine result, runs post_task hooks,
// and only marks the task complete if hooks pass (or on_failure=skip).
// This ensures the ai-fix loop can run BEFORE the task is marked done.
func handleTaskSuccessWithHooks(ctx context.Context, opts ExecutionOptions, task *tasks.Task, result *ExecutionResult, spinner *ui.ProgressSpinner, aiResult *engine.AIResult, monitorID string, branch string, beforeSHA string, hookCfg hooks.Config) taskAction {
	// Show spinner success and accumulate tokens immediately (engine work is done)
	spinner.Success("", true)
	updateAgentStatusFn(monitorID, "done")
	result.TotalInputTokens += aiResult.InputTokens
	result.TotalOutputTokens += aiResult.OutputTokens

	// If no post_task hooks, proceed directly to marking complete
	if hookCfg.SkipHooks || len(hookCfg.PostTask) == 0 {
		finalizeTaskSuccess(opts, task, result, aiResult, monitorID, branch, beforeSHA)
		return actionContinue
	}

	// Compute changed files for hook env
	changedFiles := computeChangedFiles(opts.WorkDir, beforeSHA)

	hookEnv := hooks.HookEnv{
		TaskID:       task.ID,
		TaskTitle:    task.Title,
		WorkDir:      opts.WorkDir,
		FilesChanged: changedFiles,
		Engine:       opts.Engine.Name(),
		LoopID:       eventLoopID,
	}
	if opts.ModelOverride != "" {
		hookEnv.Model = opts.ModelOverride
	}

	emitEvent("hook.started", map[string]any{
		"hookType": string(hooks.HookPostTask),
		"taskId":   task.ID,
	})
	postResult := hooks.Run(ctx, hooks.HookPostTask, hookCfg.PostTask, opts.WorkDir, hookEnv, hookCfg.Timeout)

	if postResult.Passed {
		emitEvent("hook.passed", map[string]any{
			"hookType": string(hooks.HookPostTask),
			"taskId":   task.ID,
		})
		finalizeTaskSuccess(opts, task, result, aiResult, monitorID, branch, beforeSHA)
		return actionContinue
	}

	// Post-task hook failed
	failed := postResult.FailedCommand()
	failOutput := ""
	if failed != nil {
		failOutput = failed.Output
	}
	emitEvent("hook.failed", map[string]any{
		"hookType": string(hooks.HookPostTask),
		"taskId":   task.ID,
		"output":   truncateOutput(failOutput, 1000),
	})

	switch hookCfg.OnFailure {
	case hooks.OnFailureAbort:
		failCmd := ""
		if failed != nil {
			failCmd = failed.Command
		}
		ui.LogError(fmt.Sprintf("Post-task hook failed (abort): %s", failCmd))
		// Do NOT mark complete — task failed validation
		result.TasksFailed++
		return actionAbortImmediate

	case hooks.OnFailureSkip:
		emitEvent("hook.skipped", map[string]any{
			"hookType": string(hooks.HookPostTask),
			"taskId":   task.ID,
			"reason":   "on_failure=skip",
		})
		ui.LogWarn(fmt.Sprintf("Post-task hook failed for %q, skipping (on_failure=skip)", task.Title))
		// Mark complete anyway — skip means accept despite hook failure
		finalizeTaskSuccess(opts, task, result, aiResult, monitorID, branch, beforeSHA)
		return actionContinue

	case hooks.OnFailureRetry:
		ui.LogWarn(fmt.Sprintf("Post-task hook failed for %q, will retry task", task.Title))
		// Do NOT mark complete — task will be retried
		result.TasksFailed++
		return actionAbortLoop

	case hooks.OnFailureAIFix:
		// AI-fix loop
		for fixAttempt := 1; fixAttempt <= hookCfg.MaxFixAttempts; fixAttempt++ {
			emitEvent("hook.fix_cycle", map[string]any{
				"hookType":   string(hooks.HookPostTask),
				"taskId":     task.ID,
				"fixAttempt": fixAttempt,
			})
			ui.LogInfo(fmt.Sprintf("AI-fix attempt %d/%d for %q", fixAttempt, hookCfg.MaxFixAttempts, task.Title))

			fixPrompt := hooks.BuildAIFixPrompt(task.Title, postResult, changedFiles, fixAttempt, hookCfg.MaxFixAttempts)

			fixSpinner := ui.NewProgressSpinner(fmt.Sprintf("AI-fix #%d: %s", fixAttempt, task.Title), opts.ActiveSettings)
			fixResult, fixErr := executeTask(opts, task, fixPrompt, fixSpinner, monitorID)
			if fixErr != nil || fixResult == nil || !fixResult.Success {
				fixSpinner.Error("AI-fix failed")
				ui.LogWarn(fmt.Sprintf("AI-fix attempt %d failed for %q", fixAttempt, task.Title))
				break
			}
			fixSpinner.Success("", false)

			// Update tokens
			result.TotalInputTokens += fixResult.InputTokens
			result.TotalOutputTokens += fixResult.OutputTokens

			// Recompute changed files after fix
			changedFiles = computeChangedFiles(opts.WorkDir, beforeSHA)
			hookEnv.FilesChanged = changedFiles

			// Re-run post_task hooks
			hookEnv.FixAttempt = fixAttempt
			postResult = hooks.Run(ctx, hooks.HookPostTask, hookCfg.PostTask, opts.WorkDir, hookEnv, hookCfg.Timeout)
			if postResult.Passed {
				emitEvent("hook.passed", map[string]any{
					"hookType":   string(hooks.HookPostTask),
					"taskId":     task.ID,
					"fixAttempt": fixAttempt,
				})
				ui.LogSuccess(fmt.Sprintf("AI-fix succeeded on attempt %d for %q", fixAttempt, task.Title))
				finalizeTaskSuccess(opts, task, result, aiResult, monitorID, branch, beforeSHA)
				return actionContinue
			}
			emitEvent("hook.failed", map[string]any{
				"hookType":   string(hooks.HookPostTask),
				"taskId":     task.ID,
				"fixAttempt": fixAttempt,
			})
		}

		// Exhausted fix attempts — do NOT mark complete
		ui.LogError(fmt.Sprintf("Post-task hooks still failing after %d ai-fix attempts for %q", hookCfg.MaxFixAttempts, task.Title))
		result.TasksFailed++
		return actionAbortImmediate

	default:
		// No on_failure strategy — log warning and mark complete (backward compat)
		ui.LogWarn(fmt.Sprintf("Post-task hook failed for %q (no on_failure strategy, marking complete)", task.Title))
		finalizeTaskSuccess(opts, task, result, aiResult, monitorID, branch, beforeSHA)
		return actionContinue
	}
}

// finalizeTaskSuccess performs the mark-complete, event emission, PR creation, and
// notification steps that should only happen when a task is truly done.
func finalizeTaskSuccess(opts ExecutionOptions, task *tasks.Task, result *ExecutionResult, aiResult *engine.AIResult, monitorID string, branch string, beforeSHA string) {
	// Compute diff between before and after task execution
	var diffContent string
	var diffStatsMap map[string]any
	afterSHA, _ := git.RunGit(opts.WorkDir, "rev-parse", "HEAD")
	afterSHA = strings.TrimSpace(afterSHA)

	if branch != "" && opts.BaseBranch != "" {
		diffContent, _ = git.GetDiffBetween(opts.WorkDir, opts.BaseBranch, branch)
		filesChanged, insertions, deletions, _ := git.GetDiffStats(opts.WorkDir, opts.BaseBranch, branch)
		diffStatsMap = map[string]any{
			"filesChanged": filesChanged,
			"insertions":   insertions,
			"deletions":    deletions,
		}
	} else if beforeSHA != "" && afterSHA != "" && beforeSHA != afterSHA {
		diffContent, _ = git.GetDiffBetween(opts.WorkDir, beforeSHA, afterSHA)
		filesChanged, insertions, deletions, _ := git.GetDiffStats(opts.WorkDir, beforeSHA, afterSHA)
		diffStatsMap = map[string]any{
			"filesChanged": filesChanged,
			"insertions":   insertions,
			"deletions":    deletions,
		}
	}

	// Check HITL approval gates before marking complete.
	CheckApprovalGates(opts, task.ID, task.Title, diffStatsMap)

	emitEvent("task.completed", map[string]any{
		"taskId":       task.ID,
		"taskTitle":    task.Title,
		"agentId":      monitorID,
		"inputTokens":  aiResult.InputTokens,
		"outputTokens": aiResult.OutputTokens,
		"branchName":   branch,
		"diff":         diffContent,
		"diffStats":    diffStatsMap,
	})

	// Mark task complete
	if err := opts.TaskSource.MarkComplete(task.ID); err != nil {
		ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", err))
	}
	result.TasksCompleted++

	// Sync PRD to GitHub issue if configured
	if opts.SyncIssue > 0 && opts.TaskFile != "" {
		git.SyncPrdToIssue(opts.TaskFile, opts.SyncIssue, opts.WorkDir)
	}

	ui.NotifyTaskComplete(task.Title)
	_ = ClearDeferredTask(opts.TaskSource.Type(), *task, opts.WorkDir, opts.TaskFile)

	// Create PR if needed
	if opts.CreatePR && branch != "" && opts.BaseBranch != "" {
		prBody := fmt.Sprintf("Automated PR created by Yara\n\n%s", aiResult.Response)
		prURL := git.CreatePullRequest(branch, opts.BaseBranch, task.Title, prBody, opts.DraftPR, opts.WorkDir)
		if prURL != "" {
			ui.LogSuccess(fmt.Sprintf("PR created: %s", prURL))
		}
	}
}

// CheckApprovalGates evaluates HITL approval gates for a completed task.
// Called from all execution modes (sequential, parallel, DAG, pipeline).
func CheckApprovalGates(opts ExecutionOptions, taskID, taskTitle string, diffStatsMap map[string]any) {
	hitlSvc := opts.HITLService
	if hitlSvc == nil {
		hitlSvc = globalHITLService
	}
	if hitlSvc == nil || !opts.HITLConfig.Enabled {
		return
	}

	filesChanged := 0
	if diffStatsMap != nil {
		if fc, ok := diffStatsMap["filesChanged"].(int); ok {
			filesChanged = fc
		}
	}

	for _, gate := range opts.HITLConfig.ApprovalGates {
		if matchesApprovalGate(gate.Pattern, filesChanged) {
			timeout := time.Duration(gate.Timeout) * time.Second
			if timeout == 0 {
				timeout = time.Duration(opts.HITLConfig.DefaultTimeout) * time.Second
			}
			if timeout == 0 {
				timeout = 5 * time.Minute
			}
			urgency := hitl.Urgency(gate.Urgency)
			if urgency == "" {
				urgency = hitl.UrgencyNormal
			}

			ui.LogInfo(fmt.Sprintf("Approval required for task %q (%d files changed)", taskTitle, filesChanged))
			emitEvent("loop.state_changed", map[string]any{"state": "waiting_human"})

			resp, err := hitlSvc.AskQuestion(context.Background(), hitl.Question{
				ID:        fmt.Sprintf("approval-%s-%d", taskID, time.Now().UnixNano()),
				LoopID:    eventLoopID,
				TaskID:    taskID,
				TaskTitle: taskTitle,
				Text:      fmt.Sprintf("Task %q completed with %d files changed. Approve to continue?", taskTitle, filesChanged),
				Options:   []string{"approve", "reject"},
				Urgency:   urgency,
				Timeout:   timeout,
				Context: map[string]string{
					"filesChanged": strconv.Itoa(filesChanged),
					"gate":         gate.Pattern,
				},
			})

			emitEvent("loop.state_changed", map[string]any{"state": "running"})

			if err != nil {
				ui.LogWarn(fmt.Sprintf("Approval timed out for task %q, continuing", taskTitle))
			} else if resp.Decision == hitl.DecisionReject {
				ui.LogWarn(fmt.Sprintf("Task %q was rejected by %s", taskTitle, resp.RespondedBy))
			} else {
				ui.LogSuccess(fmt.Sprintf("Task %q approved by %s", taskTitle, resp.RespondedBy))
			}
			break
		}
	}
}

// matchesApprovalGate evaluates a simple pattern like "files_changed > 1" against
// the actual number of files changed.
func matchesApprovalGate(pattern string, filesChanged int) bool {
	// Support patterns: "files_changed > N", "files_changed >= N"
	var op string
	var threshold int
	if _, err := fmt.Sscanf(pattern, "files_changed >= %d", &threshold); err == nil {
		op = ">="
	} else if _, err := fmt.Sscanf(pattern, "files_changed > %d", &threshold); err == nil {
		op = ">"
	} else {
		return false
	}
	switch op {
	case ">":
		return filesChanged > threshold
	case ">=":
		return filesChanged >= threshold
	}
	return false
}

// runOnMergeHooks runs on_merge hooks and returns an error if the OnFailure
// strategy requires aborting. Returns nil if hooks pass or strategy is skip.
func runOnMergeHooks(opts ExecutionOptions) error {
	if len(opts.Hooks.OnMerge) == 0 {
		return nil
	}

	ctx := context.Background()
	hookEnv := hooks.HookEnv{
		WorkDir: opts.WorkDir,
		Engine:  opts.Engine.Name(),
		LoopID:  eventLoopID,
	}
	if opts.ModelOverride != "" {
		hookEnv.Model = opts.ModelOverride
	}
	timeout := opts.Hooks.Timeout
	if timeout <= 0 {
		timeout = 300
	}

	ui.LogInfo("Running on_merge hooks...")
	emitEvent("hook.started", map[string]any{
		"hookType": string(hooks.HookOnMerge),
	})
	mergeHookResult := hooks.Run(ctx, hooks.HookOnMerge, opts.Hooks.OnMerge, opts.WorkDir, hookEnv, timeout)
	if mergeHookResult.Passed {
		emitEvent("hook.passed", map[string]any{
			"hookType": string(hooks.HookOnMerge),
		})
		ui.LogSuccess("On-merge hooks passed")
		return nil
	}

	failed := mergeHookResult.FailedCommand()
	failCmd := ""
	if failed != nil {
		failCmd = failed.Command
	}
	emitEvent("hook.failed", map[string]any{
		"hookType": string(hooks.HookOnMerge),
		"output":   failCmd,
	})

	onFailure := hooks.OnFailure(opts.Hooks.OnFailure)
	switch onFailure {
	case hooks.OnFailureSkip, "":
		ui.LogWarn(fmt.Sprintf("On-merge hook failed: %s (continuing)", failCmd))
		return nil
	case hooks.OnFailureAbort, hooks.OnFailureRetry, hooks.OnFailureAIFix:
		// retry and ai-fix don't apply to merge hooks — treat as abort
		ui.LogError(fmt.Sprintf("On-merge hook failed (abort): %s", failCmd))
		return fmt.Errorf("on_merge hook failed: %s", failCmd)
	default:
		ui.LogWarn(fmt.Sprintf("On-merge hook failed: %s (continuing)", failCmd))
		return nil
	}
}

// truncateOutput limits output string length for event payloads.
func truncateOutput(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return "...(truncated)\n" + s[len(s)-maxLen:]
}
