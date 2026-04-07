package execution

import (
	"fmt"
	"strconv"
	"time"

	"github.com/Elsayed91/yara/internal/dag"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/git"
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

	// Determine isolation mode (worktree vs sandbox).
	effectiveUseSandbox := opts.UseSandbox
	if !effectiveUseSandbox && !git.CanUseWorktrees(opts.WorkDir) {
		ui.LogWarn("Worktrees unavailable in this repo; falling back to sandbox mode.")
		effectiveUseSandbox = true
	}

	var isolationBase string
	if effectiveUseSandbox {
		isolationBase, err = GetSandboxBase(opts.WorkDir)
	} else {
		isolationBase, err = git.GetWorktreeBase(opts.WorkDir)
	}
	if err != nil {
		return result, fmt.Errorf("get isolation base: %w", err)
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

		// Run agents in parallel via result channel.
		resultCh := make(chan ParallelAgentResult, len(assignments))
		for _, a := range assignments {
			go func(assign agentAssignment) {
				runInSandbox := func() ParallelAgentResult {
					sandboxBase, sbErr := GetSandboxBase(opts.WorkDir)
					if sbErr != nil {
						return ParallelAgentResult{
							Task:     assign.task,
							AgentNum: assign.agentNum,
							Error:    sbErr.Error(),
						}
					}
					return runAgentInSandbox(agentSandboxOptions{
						Engine:         assign.engine,
						Task:           assign.task,
						AgentNum:       assign.agentNum,
						SandboxBase:    sandboxBase,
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
				}

				if effectiveUseSandbox {
					resultCh <- runInSandbox()
					return
				}

				res := runAgentInWorktree(agentWorktreeOptions{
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

				if shouldFallbackToSandbox(res.Error) {
					ui.LogWarn(fmt.Sprintf("Agent %d: Worktree unavailable, retrying in sandbox mode.", assign.agentNum))
					if res.WorktreeDir != "" {
						git.CleanupAgentWorktree(res.WorktreeDir, res.BranchName, opts.WorkDir)
					}
					resultCh <- runInSandbox()
					return
				}

				resultCh <- res
			}(a)
		}

		// Collect results for this wave.
		for range assignments {
			agentResult := <-resultCh

			task := agentResult.Task
			agentNum := agentResult.AgentNum
			worktreeDir := agentResult.WorktreeDir
			aiResult := agentResult.Result
			branchName := agentResult.BranchName
			failureReason := agentResult.Error
			agentUsedSandbox := agentResult.UsedSandbox

			// Sandbox commit phase.
			if failureReason == "" && aiResult != nil && aiResult.Success && agentUsedSandbox && worktreeDir != "" {
				modifiedFiles, modErr := GetModifiedFiles(worktreeDir, opts.WorkDir, nil)
				if modErr != nil {
					failureReason = modErr.Error()
				} else if len(modifiedFiles) > 0 {
					commitResult := CommitSandboxChanges(
						opts.WorkDir,
						modifiedFiles,
						worktreeDir,
						task.Title,
						agentNum,
						originalBaseBranch,
					)
					if commitResult.Success {
						branchName = commitResult.BranchName
					} else {
						failureReason = commitResult.Error
						if failureReason == "" {
							failureReason = "Failed to commit sandbox changes"
						}
					}
				}
			}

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
							"taskId":       descID,
							"taskTitle":    descTask.Title,
							"blockedBy":    task.ID,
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

				// Compute diff.
				// For worktrees the branch lives in the worktree directory, so we
				// must run git there; for sandboxes the branch was committed into the
				// main repo so opts.WorkDir is correct.
				var diffContent string
				var diffStatsMap map[string]any
				if branchName != "" && originalBaseBranch != "" {
					diffDir := opts.WorkDir
					if !agentUsedSandbox && worktreeDir != "" {
						diffDir = worktreeDir
					}
					diffContent, _ = git.GetDiffBetween(diffDir, originalBaseBranch, branchName)
					filesChanged, insertions, deletions, _ := git.GetDiffStats(diffDir, originalBaseBranch, branchName)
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
							"taskId":       descID,
							"taskTitle":    descTask.Title,
							"blockedBy":    task.ID,
							"blockedByTitle": task.Title,
						})
					}
				}
				result.TasksFailed += newlyBlocked
			}

			// Cleanup worktree/sandbox.
			if worktreeDir != "" && !opts.SkipCleanup {
				if agentUsedSandbox {
					if failureReason != "" {
						ui.LogWarn(fmt.Sprintf("Sandbox preserved for manual review: %s", worktreeDir))
					} else {
						if cleanErr := CleanupSandbox(worktreeDir); cleanErr != nil {
							ui.LogDebug(fmt.Sprintf("Failed to cleanup sandbox: %s", cleanErr))
						}
					}
				} else {
					git.CleanupAgentWorktree(worktreeDir, branchName, opts.WorkDir)
				}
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
