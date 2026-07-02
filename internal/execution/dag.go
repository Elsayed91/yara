package execution

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Elsayed91/yara/internal/dag"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/hooks"
	"github.com/Elsayed91/yara/internal/tasks"
	"github.com/Elsayed91/yara/internal/ui"
)

// RunDAG runs tasks following their dependency graph using wave-based execution.
// Tasks with satisfied dependencies are launched in parallel up to MaxParallel,
// and as each completes, newly-ready tasks are dispatched.
func RunDAG(opts ExecutionOptions) (ExecutionResult, error) {
	result := ExecutionResult{}

	// Start emit watcher for agent questions.
	emitWatcher := StartEmitWatcherIfEnabled(opts)
	if emitWatcher != nil {
		defer emitWatcher.Stop()
	}

	// The task source must support DAG mode.
	dagSource, ok := opts.TaskSource.(tasks.DAGTaskSource)
	if !ok {
		return result, fmt.Errorf("task source does not support DAG mode (GetAllTasksIncludingCompleted)")
	}

	// Get all tasks including already-completed ones for graph construction.
	allTasks, err := dagSource.GetAllTasksIncludingCompleted()
	if err != nil {
		return result, fmt.Errorf("get all tasks: %w", err)
	}

	if len(allTasks) == 0 {
		ui.LogSuccess("No tasks to execute.")
		return result, nil
	}

	// Build the DAG graph.
	nodes := make([]dag.Node, len(allTasks))
	taskByID := make(map[string]tasks.Task, len(allTasks))
	for i, t := range allTasks {
		nodes[i] = dag.Node{
			ID:        t.ID,
			DependsOn: t.DependsOn,
		}
		taskByID[t.ID] = t
	}

	graph, err := dag.Build(nodes)
	if err != nil {
		return result, fmt.Errorf("build DAG: %w", err)
	}
	if err := graph.Validate(); err != nil {
		return result, fmt.Errorf("validate DAG: %w", err)
	}

	// Initialize completed set from already-completed tasks.
	completed := make(map[string]bool)
	for _, t := range allTasks {
		if t.Completed {
			completed[t.ID] = true
		}
	}

	// Check if all tasks are already done.
	if len(completed) == len(allTasks) {
		ui.LogSuccess("All tasks already completed!")
		return result, nil
	}

	if !git.CanUseWorktrees(opts.WorkDir) {
		return result, fmt.Errorf("DAG mode requires git worktrees, but they are unavailable in this repo")
	}

	isolationBase, err := git.GetWorktreeBase(opts.WorkDir)
	if err != nil {
		return result, fmt.Errorf("get worktree base: %w", err)
	}

	// Save starting branch for merge phase.
	startingBranch, err := git.GetCurrentBranch(opts.WorkDir)
	if err != nil {
		return result, fmt.Errorf("get current branch: %w", err)
	}
	originalBaseBranch := opts.BaseBranch
	if originalBaseBranch == "" {
		originalBaseBranch = startingBranch
	}

	maxParallel := opts.MaxParallel
	if maxParallel <= 0 {
		maxParallel = 3
	}

	// Blocked and failed sets for failure propagation.
	blocked := make(map[string]bool)
	failed := make(map[string]bool)
	inFlight := make(map[string]bool)

	// Global agent counter.
	globalAgentNum := 0

	// Track completed branches for merge phase.
	var completedBranches []BranchMeta

	ui.LogInfo(fmt.Sprintf("DAG execution: %d tasks, %d already completed", len(allTasks), len(completed)))

	// Wave loop.
	wave := 0
	for {
		// Check for pause/stop.
		if checkPauseOrStop() {
			ui.LogInfo("Loop terminated by dashboard.")
			break
		}

		// Get ready tasks (not completed, not in-flight, all deps satisfied).
		readyIDs := graph.ReadySet(completed, inFlight)

		// Filter out blocked tasks.
		var filteredReady []string
		for _, id := range readyIDs {
			if !blocked[id] && !failed[id] {
				filteredReady = append(filteredReady, id)
			}
		}
		readyIDs = filteredReady

		// If nothing ready and nothing in-flight, we're done.
		if len(readyIDs) == 0 && len(inFlight) == 0 {
			break
		}

		// If nothing ready but tasks are in-flight, wait for results (shouldn't happen in wave-based).
		if len(readyIDs) == 0 {
			break
		}

		// Cap to available slots.
		slots := maxParallel - len(inFlight)
		if slots <= 0 {
			break
		}
		if len(readyIDs) > slots {
			readyIDs = readyIDs[:slots]
		}

		wave++
		waveStart := time.Now()
		ui.LogInfo(fmt.Sprintf("Wave %d: launching %d task(s)", wave, len(readyIDs)))

		if opts.DryRun {
			for _, id := range readyIDs {
				t := taskByID[id]
				ui.LogInfo(fmt.Sprintf("  -> (dry run) %s", t.Title))
				completed[id] = true
			}
			continue
		}

		// Log tasks being launched.
		for _, id := range readyIDs {
			t := taskByID[id]
			ui.LogInfo(fmt.Sprintf("  -> %s", t.Title))
		}

		// Build agent assignments.
		type agentAssignment struct {
			task     tasks.Task
			agentNum int
			model    string
			engine   engine.AIEngine
		}
		assignments := make([]agentAssignment, len(readyIDs))
		for i, id := range readyIDs {
			globalAgentNum++
			task := taskByID[id]
			effectiveModel := task.Model
			if effectiveModel == "" {
				effectiveModel = opts.ModelOverride
			}
			eng, engErr := resolveTaskEngine(opts.Engine, task.Engine)
			if engErr != nil {
				ui.LogError(fmt.Sprintf("Task %q: %s, using global engine", task.Title, engErr))
				eng = opts.Engine
			}
			assignments[i] = agentAssignment{
				task:     task,
				agentNum: globalAgentNum,
				model:    effectiveModel,
				engine:   eng,
			}
			inFlight[id] = true
		}

		// Run pre_task hooks for each assignment; skip tasks whose hooks fail.
		ctx := context.Background()
		var launchable []agentAssignment
		for _, a := range assignments {
			hookCfg := hooks.ResolveConfig(opts.Hooks, opts.LoopHooks, a.task.Hooks, a.task.SkipHooks)
			if !hookCfg.SkipHooks && len(hookCfg.PreTask) > 0 {
				hookEnv := hooks.HookEnv{
					TaskID:    a.task.ID,
					TaskTitle: a.task.Title,
					WorkDir:   opts.WorkDir,
					Engine:    a.engine.Name(),
					LoopID:    eventLoopID,
				}
				if a.model != "" {
					hookEnv.Model = a.model
				}
				emitEvent("hook.started", map[string]any{
					"hookType": string(hooks.HookPreTask),
					"taskId":   a.task.ID,
				})
				preResult := hooks.Run(ctx, hooks.HookPreTask, hookCfg.PreTask, opts.WorkDir, hookEnv, hookCfg.Timeout)
				if !preResult.Passed {
					failedCmd := preResult.FailedCommand()
					failOutput := ""
					if failedCmd != nil {
						failOutput = failedCmd.Output
					}
					emitEvent("hook.failed", map[string]any{
						"hookType": string(hooks.HookPreTask),
						"taskId":   a.task.ID,
						"output":   truncateOutput(failOutput, 1000),
					})
					ui.LogWarn(fmt.Sprintf("Pre-task hook failed for %q, marking as failed", a.task.Title))
					delete(inFlight, a.task.ID)
					failed[a.task.ID] = true
					result.TasksFailed++
					if markErr := opts.TaskSource.MarkComplete(a.task.ID); markErr != nil {
						ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", markErr))
					}
					// Block descendants.
					for _, descID := range graph.Descendants(a.task.ID) {
						if !completed[descID] && !blocked[descID] {
							blocked[descID] = true
							result.TasksFailed++
							ui.LogWarn(fmt.Sprintf("Task %q blocked: dependency %q hook failed", taskByID[descID].Title, a.task.Title))
							emitEvent("task.blocked", map[string]any{
								"taskId":         descID,
								"taskTitle":      taskByID[descID].Title,
								"blockedBy":      a.task.ID,
								"blockedByTitle": a.task.Title,
							})
						}
					}
					continue
				}
				emitEvent("hook.passed", map[string]any{
					"hookType": string(hooks.HookPreTask),
					"taskId":   a.task.ID,
				})
			}
			launchable = append(launchable, a)
		}

		// Run agents in parallel via result channel.
		resultCh := make(chan ParallelAgentResult, len(launchable))
		for _, a := range launchable {
			go func(assign agentAssignment) {
				resultCh <- runAgentInWorktree(agentWorktreeOptions{
					Engine:         assign.engine,
					Task:           assign.task,
					AgentNum:       assign.agentNum,
					BaseBranch:     opts.BaseBranch,
					WorktreeBase:   isolationBase,
					OriginalDir:    opts.WorkDir,
					TaskSourceType: opts.TaskSourceType,
					TaskFile:       opts.TaskFile,
					TaskIsFolder:   opts.TaskIsFolder,
					MaxRetries:     opts.MaxRetries,
					RetryDelay:     opts.RetryDelay,
					BrowserEnabled: opts.BrowserEnabled,
					ModelOverride:  assign.model,
					EngineArgs:     opts.EngineArgs,
				})
			}(a)
		}

		// Collect results for this wave.
		for range launchable {
			agentResult := <-resultCh

			task := agentResult.Task
			worktreeDir := agentResult.WorktreeDir
			aiResult := agentResult.Result
			branchName := agentResult.BranchName
			failureReason := agentResult.Error

			// Remove from in-flight.
			delete(inFlight, task.ID)

			if failureReason != "" {
				ui.LogError(fmt.Sprintf("Task %q failed: %s", task.Title, failureReason))
				result.TasksFailed++
				failed[task.ID] = true

				emitEvent("task.failed", map[string]any{
					"taskId":    task.ID,
					"taskTitle": task.Title,
					"error":     failureReason,
				})

				// Mark complete so it's not retried.
				if markErr := opts.TaskSource.MarkComplete(task.ID); markErr != nil {
					ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", markErr))
				}

				// Block all descendants.
				descendants := graph.Descendants(task.ID)
				newlyBlocked := 0
				for _, descID := range descendants {
					if !completed[descID] && !blocked[descID] {
						blocked[descID] = true
						newlyBlocked++
						descTask := taskByID[descID]
						ui.LogWarn(fmt.Sprintf("Task %q blocked: dependency %q failed", descTask.Title, task.Title))
						emitEvent("task.blocked", map[string]any{
							"taskId":         descID,
							"taskTitle":      descTask.Title,
							"blockedBy":      task.ID,
							"blockedByTitle": task.Title,
						})
					}
				}
				result.TasksFailed += newlyBlocked
			} else if aiResult != nil && aiResult.Success {
				ui.LogSuccess(fmt.Sprintf("Task %q completed", task.Title))
				completed[task.ID] = true
				result.TotalInputTokens += aiResult.InputTokens
				result.TotalOutputTokens += aiResult.OutputTokens

				// Compute diff. The branch lives in the worktree directory.
				var diffContent string
				var diffStatsMap map[string]any
				if branchName != "" && originalBaseBranch != "" {
					diffDir := opts.WorkDir
					if worktreeDir != "" {
						diffDir = worktreeDir
					}
					var diffErr error
					diffContent, diffErr = git.GetDiffBetween(diffDir, originalBaseBranch, branchName)
					if diffErr != nil {
						ui.LogWarn(fmt.Sprintf("Failed to compute diff for %q: %s", task.Title, diffErr))
					}
					filesChanged, insertions, deletions, statsErr := git.GetDiffStats(diffDir, originalBaseBranch, branchName)
					if statsErr != nil {
						ui.LogWarn(fmt.Sprintf("Failed to compute diff stats for %q: %s", task.Title, statsErr))
					}
					diffStatsMap = map[string]any{
						"filesChanged": filesChanged,
						"insertions":   insertions,
						"deletions":    deletions,
					}
				}

				// Check HITL approval gates.
				CheckApprovalGates(opts, task.ID, task.Title, diffStatsMap)

				emitEvent("task.completed", map[string]any{
					"taskId":       task.ID,
					"taskTitle":    task.Title,
					"agentId":      strconv.Itoa(agentResult.AgentNum),
					"inputTokens":  aiResult.InputTokens,
					"outputTokens": aiResult.OutputTokens,
					"branchName":   branchName,
					"diff":         diffContent,
					"diffStats":    diffStatsMap,
				})

				if markErr := opts.TaskSource.MarkComplete(task.ID); markErr != nil {
					ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", markErr))
				}
				result.TasksCompleted++

				ui.NotifyTaskComplete(task.Title)

				if branchName != "" {
					completedBranches = append(completedBranches, BranchMeta{
						Branch:    branchName,
						TaskTitle: task.Title,
						TaskID:    task.ID,
					})
				}
			} else {
				// aiResult is nil or success == false.
				errMsg := "Unknown error"
				if aiResult != nil && aiResult.Error != "" {
					errMsg = aiResult.Error
				}
				ui.LogError(fmt.Sprintf("Task %q failed: %s", task.Title, errMsg))
				result.TasksFailed++
				failed[task.ID] = true

				emitEvent("task.failed", map[string]any{
					"taskId":    task.ID,
					"taskTitle": task.Title,
					"error":     errMsg,
				})

				if markErr := opts.TaskSource.MarkComplete(task.ID); markErr != nil {
					ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", markErr))
				}

				// Block descendants.
				descendants := graph.Descendants(task.ID)
				newlyBlocked := 0
				for _, descID := range descendants {
					if !completed[descID] && !blocked[descID] {
						blocked[descID] = true
						newlyBlocked++
						descTask := taskByID[descID]
						ui.LogWarn(fmt.Sprintf("Task %q blocked: dependency %q failed", descTask.Title, task.Title))
						emitEvent("task.blocked", map[string]any{
							"taskId":         descID,
							"taskTitle":      descTask.Title,
							"blockedBy":      task.ID,
							"blockedByTitle": task.Title,
						})
					}
				}
				result.TasksFailed += newlyBlocked
			}

			// Cleanup worktree.
			if worktreeDir != "" && !opts.SkipCleanup {
				_, _ = git.CleanupAgentWorktree(worktreeDir, branchName, opts.WorkDir)
			}
		}

		waveDuration := ui.FormatDuration(time.Since(waveStart).Milliseconds())
		ui.LogInfo(fmt.Sprintf("Wave %d completed in %s", wave, waveDuration))

		// Merge completed branches after each wave.
		if !opts.SkipMerge && len(completedBranches) > 0 {
			stashed := false
			hasChanges, _ := git.HasUncommittedChanges(opts.WorkDir)
			if hasChanges {
				if _, stashErr := git.RunGit(opts.WorkDir, "stash", "push", "-u", "-m", "yara-dag-merge-stash"); stashErr != nil {
					ui.LogWarn(fmt.Sprintf("Failed to stash local changes: %s", stashErr))
				} else {
					stashed = true
				}
			}

			func() {
				defer func() {
					if stashed {
						if _, popErr := git.RunGit(opts.WorkDir, "stash", "pop"); popErr != nil {
							ui.LogWarn(fmt.Sprintf("Failed to restore stashed changes: %s", popErr))
						}
					}
				}()

				var allCandidates []BlockedTaskCandidate
				if remainingTasks, err := opts.TaskSource.GetAllTasks(); err == nil {
					for _, t := range remainingTasks {
						allCandidates = append(allCandidates, BlockedTaskCandidate{
							ID:    t.ID,
							Title: t.Title,
						})
					}
				}

				aiResolve := true
				if opts.AIResolve != nil {
					aiResolve = *opts.AIResolve
				}

				MergeWithConflictTracking(MergeOptions{
					Branches:      completedBranches,
					TargetBranch:  originalBaseBranch,
					Engine:        opts.Engine,
					WorkDir:       opts.WorkDir,
					ModelOverride: opts.ModelOverride,
					EngineArgs:    opts.EngineArgs,
					AIResolve:     aiResolve,
					ConflictState: opts.ConflictState,
					Mode:          "dag",
					AllTasks:      allCandidates,
				})

				currentBranch, _ := git.GetCurrentBranch(opts.WorkDir)
				if currentBranch != startingBranch {
					git.ReturnToBaseBranch(startingBranch, opts.WorkDir)
				}
			}()
		}

		// Always clear completed branches after each wave, even if merge was skipped.
		completedBranches = completedBranches[:0]
	}

	// Log summary of blocked tasks.
	blockedCount := 0
	for id := range blocked {
		if !completed[id] {
			blockedCount++
		}
	}
	if blockedCount > 0 {
		ui.LogWarn(fmt.Sprintf("%d task(s) were blocked due to dependency failures", blockedCount))
	}

	return result, nil
}
