package execution

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/tasks"
	"github.com/Elsayed91/yara/internal/ui"
)

// RunParallel runs tasks in parallel using goroutines.
func RunParallel(opts ExecutionOptions) (ExecutionResult, error) {
	result := ExecutionResult{}

	// Start emit watcher for agent questions.
	emitWatcher := StartEmitWatcherIfEnabled(opts)
	if emitWatcher != nil {
		defer emitWatcher.Stop()
	}

	if !git.CanUseWorktrees(opts.WorkDir) {
		return result, fmt.Errorf("parallel mode requires git worktrees, but they are unavailable in this repo")
	}

	isolationBase, err := git.GetWorktreeBase(opts.WorkDir)
	if err != nil {
		return result, fmt.Errorf("get worktree base: %w", err)
	}
	ui.LogDebug(fmt.Sprintf("Worktree base: %s", isolationBase))

	// Save starting branch to restore after merge phase
	startingBranch, err := git.GetCurrentBranch(opts.WorkDir)
	if err != nil {
		return result, fmt.Errorf("get current branch: %w", err)
	}

	// Save original base branch for merge phase
	originalBaseBranch := opts.BaseBranch
	if originalBaseBranch == "" {
		originalBaseBranch = startingBranch
	}

	// Track completed branches for merge phase (with task metadata).
	var completedBranches []BranchMeta

	// Global agent counter to ensure unique numbering across batches
	globalAgentNum := 0

	// Track processed tasks in dry-run mode (since we don't modify the source file)
	dryRunProcessedIds := make(map[string]bool)

	// Process tasks in batches
	// Account for already-completed tasks so continued loops show correct numbering.
	iteration, _ := opts.TaskSource.CountCompleted()

	for {
		// Check iteration limit
		if opts.MaxIterations > 0 && iteration >= opts.MaxIterations {
			ui.LogInfo(fmt.Sprintf("Reached max iterations (%d)", opts.MaxIterations))
			break
		}

		// Get tasks for this batch
		var batchTasks []tasks.Task

		if groupable, ok := opts.TaskSource.(tasks.GroupableTaskSource); ok {
			nextTask, err := opts.TaskSource.GetNextTask()
			if err != nil {
				return result, fmt.Errorf("get next task: %w", err)
			}
			if opts.DryRun && nextTask != nil && dryRunProcessedIds[nextTask.ID] {
				allTasks, err := opts.TaskSource.GetAllTasks()
				if err != nil {
					return result, fmt.Errorf("get all tasks: %w", err)
				}
				nextTask = nil
				for i := range allTasks {
					if !dryRunProcessedIds[allTasks[i].ID] {
						nextTask = &allTasks[i]
						break
					}
				}
			}
			if nextTask == nil {
				break
			}

			group := nextTask.ParallelGroup
			if group > 0 {
				batchTasks, err = groupable.GetTasksInGroup(group)
				if err != nil {
					return result, fmt.Errorf("get tasks in group %d: %w", group, err)
				}
				if opts.DryRun {
					var filtered []tasks.Task
					for _, t := range batchTasks {
						if !dryRunProcessedIds[t.ID] {
							filtered = append(filtered, t)
						}
					}
					batchTasks = filtered
				}
			} else {
				batchTasks = []tasks.Task{*nextTask}
			}
		} else {
			allTasks, err := opts.TaskSource.GetAllTasks()
			if err != nil {
				return result, fmt.Errorf("get all tasks: %w", err)
			}
			if opts.DryRun {
				var filtered []tasks.Task
				for _, t := range allTasks {
					if !dryRunProcessedIds[t.ID] {
						filtered = append(filtered, t)
					}
				}
				batchTasks = filtered
			} else {
				batchTasks = allTasks
			}
		}

		if len(batchTasks) == 0 {
			ui.LogSuccess("All tasks completed!")
			break
		}

		// Limit to maxParallel
		maxP := opts.MaxParallel
		if maxP <= 0 {
			maxP = 3
		}
		batch := batchTasks
		if len(batch) > maxP {
			batch = batch[:maxP]
		}

		// Task titles double as the worktree/branch key (see FindOrCreateWorktree
		// callers in parallel.go), so two tasks sharing a title in the same batch
		// would race to create the same worktree. Fail fast instead of hitting a
		// random "fatal: cannot lock ref" from git.
		seenTitles := make(map[string]bool, len(batch))
		for _, t := range batch {
			if seenTitles[t.Title] {
				return result, fmt.Errorf("duplicate task title %q in parallel batch — task titles must be unique within a parallel_group", t.Title)
			}
			seenTitles[t.Title] = true
		}

		iteration++

		batchStartTime := time.Now()
		ui.LogInfo(fmt.Sprintf("Batch %d: %d tasks in parallel", iteration, len(batch)))

		if opts.DryRun {
			ui.LogInfo("(dry run) Skipping batch")
			for _, task := range batch {
				dryRunProcessedIds[task.ID] = true
			}
			continue
		}

		// Log task names being processed
		for _, task := range batch {
			ui.LogInfo(fmt.Sprintf("  -> %s", task.Title))
		}

		// Pre-assign agent numbers sequentially before spawning goroutines
		type agentAssignment struct {
			task     tasks.Task
			agentNum int
			model    string
			engine   engine.AIEngine
		}
		assignments := make([]agentAssignment, len(batch))
		for i, task := range batch {
			globalAgentNum++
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
		}

		// Run agents in parallel using goroutines
		agentResults := make([]ParallelAgentResult, len(assignments))
		var wg sync.WaitGroup
		for i, a := range assignments {
			wg.Add(1)
			go func(idx int, assign agentAssignment) {
				defer wg.Done()

				agentResults[idx] = runAgentInWorktree(agentWorktreeOptions{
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
			}(i, a)
		}
		wg.Wait()

		// Process results SERIALLY, after all agents have joined. This loop
		// mutates shared state with no synchronization — `result` counters,
		// the task source via MarkComplete, and the worktree/branch slices —
		// so it must not run concurrently. The RecordDeferredTask /
		// ClearDeferredTask calls below rely on this too: deferred.json itself
		// is now guarded by a cross-process flock (see acquireDeferredLock), but
		// the surrounding bookkeeping is not. Do NOT move this work into the
		// worker goroutines above.
		sawRetryableFailure := false
		type worktreeCleanupItem struct {
			worktreeDir string
			branchName  string
		}
		var worktreesToCleanup []worktreeCleanupItem

		for _, agentResult := range agentResults {
			task := agentResult.Task
			worktreeDir := agentResult.WorktreeDir
			aiResult := agentResult.Result
			branchName := agentResult.BranchName
			failureReason := agentResult.Error
			retryableFailure := false

			if failureReason != "" {
				retryableFailure = engine.IsRetryableError(failureReason)
				if retryableFailure {
					deferrals, deferErr := RecordDeferredTask(opts.TaskSource.Type(), task, opts.WorkDir, opts.TaskFile)
					if deferErr != nil {
						ui.LogError(fmt.Sprintf("Failed to record deferred task: %s", deferErr))
					}
					if deferrals >= opts.MaxRetries {
						ui.LogError(fmt.Sprintf("Task %q failed after %d deferrals: %s", task.Title, deferrals, failureReason))
						result.TasksFailed++
						ui.NotifyTaskFailed(task.Title, failureReason)
						if markErr := opts.TaskSource.MarkComplete(task.ID); markErr != nil {
							ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", markErr))
						}
						_ = ClearDeferredTask(opts.TaskSource.Type(), task, opts.WorkDir, opts.TaskFile)
						retryableFailure = false
					} else {
						ui.LogWarn(fmt.Sprintf("Task %q deferred (%d/%d): %s", task.Title, deferrals, opts.MaxRetries, failureReason))
						result.TasksFailed++
					}
				} else {
					ui.LogError(fmt.Sprintf("Task %q failed: %s", task.Title, failureReason))
					result.TasksFailed++
					ui.NotifyTaskFailed(task.Title, failureReason)
					if markErr := opts.TaskSource.MarkComplete(task.ID); markErr != nil {
						ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", markErr))
					}
					_ = ClearDeferredTask(opts.TaskSource.Type(), task, opts.WorkDir, opts.TaskFile)
				}
			} else if aiResult != nil && aiResult.Success {
				ui.LogSuccess(fmt.Sprintf("Task %q completed", task.Title))
				result.TotalInputTokens += aiResult.InputTokens
				result.TotalOutputTokens += aiResult.OutputTokens

				// Compute diff for the task branch.
				// The branch lives in the worktree directory, so run git there.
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
				_ = ClearDeferredTask(opts.TaskSource.Type(), task, opts.WorkDir, opts.TaskFile)

				if branchName != "" {
					completedBranches = append(completedBranches, BranchMeta{
						Branch:    branchName,
						TaskTitle: task.Title,
						TaskID:    task.ID,
						Pipeline:  task.Pipeline,
					})
				}
			} else {
				// aiResult is nil or aiResult.Success == false
				errMsg := "Unknown error"
				if aiResult != nil && aiResult.Error != "" {
					errMsg = aiResult.Error
				}
				retryableFailure = engine.IsRetryableError(errMsg)
				if retryableFailure {
					deferrals, deferErr := RecordDeferredTask(opts.TaskSource.Type(), task, opts.WorkDir, opts.TaskFile)
					if deferErr != nil {
						ui.LogError(fmt.Sprintf("Failed to record deferred task: %s", deferErr))
					}
					if deferrals >= opts.MaxRetries {
						ui.LogError(fmt.Sprintf("Task %q failed after %d deferrals: %s", task.Title, deferrals, errMsg))
						result.TasksFailed++
						ui.NotifyTaskFailed(task.Title, errMsg)
						if markErr := opts.TaskSource.MarkComplete(task.ID); markErr != nil {
							ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", markErr))
						}
						_ = ClearDeferredTask(opts.TaskSource.Type(), task, opts.WorkDir, opts.TaskFile)
						retryableFailure = false
					} else {
						ui.LogWarn(fmt.Sprintf("Task %q deferred (%d/%d): %s", task.Title, deferrals, opts.MaxRetries, errMsg))
						result.TasksFailed++
					}
				} else {
					ui.LogError(fmt.Sprintf("Task %q failed: %s", task.Title, errMsg))
					result.TasksFailed++
					ui.NotifyTaskFailed(task.Title, errMsg)
					if markErr := opts.TaskSource.MarkComplete(task.ID); markErr != nil {
						ui.LogError(fmt.Sprintf("Failed to mark task complete: %s", markErr))
					}
					_ = ClearDeferredTask(opts.TaskSource.Type(), task, opts.WorkDir, opts.TaskFile)
				}
			}

			// Collect worktree for parallel cleanup
			if worktreeDir != "" {
				worktreesToCleanup = append(worktreesToCleanup, worktreeCleanupItem{
					worktreeDir: worktreeDir,
					branchName:  branchName,
				})
			}

			if retryableFailure {
				sawRetryableFailure = true
			}
		}

		// Cleanup all worktrees in parallel
		if len(worktreesToCleanup) > 0 && !opts.SkipCleanup {
			type cleanupResultItem struct {
				worktreeDir string
				leftInPlace bool
			}
			cleanupResults := make([]cleanupResultItem, len(worktreesToCleanup))
			var cleanupWg sync.WaitGroup
			for i, item := range worktreesToCleanup {
				cleanupWg.Add(1)
				go func(idx int, wt worktreeCleanupItem) {
					defer cleanupWg.Done()
					leftInPlace, _ := git.CleanupAgentWorktree(wt.worktreeDir, wt.branchName, opts.WorkDir)
					cleanupResults[idx] = cleanupResultItem{
						worktreeDir: wt.worktreeDir,
						leftInPlace: leftInPlace,
					}
				}(i, item)
			}
			cleanupWg.Wait()

			for _, cr := range cleanupResults {
				if cr.leftInPlace {
					ui.LogInfo(fmt.Sprintf("Worktree left in place (uncommitted changes): %s", cr.worktreeDir))
				}
			}
		}

		// Sync PRD to GitHub issue once per batch (after all tasks processed)
		if opts.SyncIssue > 0 && opts.TaskFile != "" && result.TasksCompleted > 0 {
			git.SyncPrdToIssue(opts.TaskFile, opts.SyncIssue, opts.WorkDir)
		}

		// Log batch completion time
		batchDuration := ui.FormatDuration(time.Since(batchStartTime).Milliseconds())
		ui.LogInfo(fmt.Sprintf("Batch %d completed in %s", iteration, batchDuration))

		// Merge completed branches after each batch so subsequent batches
		// can access artifacts produced by earlier agents
		if !opts.SkipMerge && !opts.DryRun && len(completedBranches) > 0 {
			stashed := false
			hasChanges, _ := git.HasUncommittedChanges(opts.WorkDir)
			if hasChanges {
				if _, stashErr := git.RunGit(opts.WorkDir, "stash", "push", "-u", "-m", "yara-merge-stash"); stashErr != nil {
					ui.LogWarn(fmt.Sprintf("Failed to stash local changes: %s", stashErr))
				} else {
					stashed = true
					ui.LogDebug("Stashed local changes before merge phase")
				}
			}

			func() {
				defer func() {
					if stashed {
						if _, popErr := git.RunGit(opts.WorkDir, "stash", "pop"); popErr != nil {
							ui.LogWarn(fmt.Sprintf("Failed to restore stashed changes: %s", popErr))
						} else {
							ui.LogDebug("Restored stashed changes after merge phase")
						}
					}
				}()

				// Build task candidates for blocked-task computation.
				var allCandidates []BlockedTaskCandidate
				if allTasks, err := opts.TaskSource.GetAllTasks(); err == nil {
					for _, t := range allTasks {
						allCandidates = append(allCandidates, BlockedTaskCandidate{
							ID:            t.ID,
							Title:         t.Title,
							Pipeline:      t.Pipeline,
							ParallelGroup: t.ParallelGroup,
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
					Mode:          "parallel",
					AllTasks:      allCandidates,
				})

				// Restore starting branch if we're not already on it
				currentBranch, _ := git.GetCurrentBranch(opts.WorkDir)
				if currentBranch != startingBranch {
					ui.LogDebug(fmt.Sprintf("Restoring starting branch: %s", startingBranch))
					git.ReturnToBaseBranch(startingBranch, opts.WorkDir)
				}
			}()

			// Clear completed branches since they've been merged
			completedBranches = completedBranches[:0]

			// Run on_merge hooks after merge phase
			if mergeHookErr := runOnMergeHooks(opts); mergeHookErr != nil {
				return result, mergeHookErr
			}
		}

		// If any retryable failure occurred, stop the run to allow retry later
		if sawRetryableFailure {
			ui.LogWarn("Stopping early due to retryable errors. Try again later.")
			break
		}
	}

	return result, nil
}

// mergeCompletedBranches merges agent branches back to the base branch.
// Matches the TS mergeCompletedBranches() from parallel.ts lines 703-801.
//
// Optimized merge phase:
// 1. Parallel pre-merge analysis (git diff doesn't require locks)
// 2. Sort branches by conflict likelihood (merge clean ones first)
// 3. Sequential merges (git locking requirement)
// 4. Parallel branch deletion
func mergeCompletedBranches(
	branches []string,
	targetBranch string,
	eng engine.AIEngine,
	workDir string,
	modelOverride string,
	engineArgs []string,
) {
	if len(branches) == 0 {
		return
	}

	mergeStartTime := time.Now()
	ui.LogInfo(fmt.Sprintf("\nMerge phase: merging %d branch(es) into %s", len(branches), targetBranch))

	// Stage 1: Parallel pre-merge analysis
	// Run git diff for all branches in parallel (doesn't require locks)
	ui.LogDebug("Analyzing branches for potential conflicts...")
	analyses := make([]git.PreMergeAnalysis, len(branches))
	var analysisWg sync.WaitGroup
	for i, branch := range branches {
		analysisWg.Add(1)
		go func(idx int, b string) {
			defer analysisWg.Done()
			analyses[idx] = git.AnalyzePreMerge(b, targetBranch, workDir)
		}(i, branch)
	}
	analysisWg.Wait()

	// Stage 2: Sort by conflict likelihood (merge clean ones first)
	sortedAnalyses := git.SortByConflictLikelihood(analyses)
	sortedBranches := make([]string, len(sortedAnalyses))
	for i, a := range sortedAnalyses {
		sortedBranches[i] = a.Branch
	}

	if len(sortedBranches) > 0 && sortedBranches[0] != branches[0] {
		ui.LogDebug("Reordered branches to minimize conflicts")
	}

	// Stage 3: Sequential merges (git operations require this)
	var merged []string
	var failed []string

	for _, branch := range sortedBranches {
		var fileCount int
		for _, a := range analyses {
			if a.Branch == branch {
				fileCount = a.FileCount
				break
			}
		}

		fileSuffix := "s"
		if fileCount == 1 {
			fileSuffix = ""
		}
		ui.LogInfo(fmt.Sprintf("Merging %s... (%d file%s changed)", branch, fileCount, fileSuffix))

		mergeResult := git.MergeAgentBranch(branch, targetBranch, workDir)

		if mergeResult.Success {
			ui.LogSuccess(fmt.Sprintf("Merged %s", branch))
			merged = append(merged, branch)
		} else if mergeResult.HasConflicts && len(mergeResult.ConflictedFiles) > 0 {
			// Try AI-assisted conflict resolution
			ui.LogWarn(fmt.Sprintf("Merge conflict in %s, attempting AI resolution...", branch))

			resolved, _ := ResolveConflictsWithAI(eng, mergeResult.ConflictedFiles, branch, workDir, modelOverride, engineArgs)

			if resolved {
				ui.LogSuccess(fmt.Sprintf("Resolved conflicts and merged %s", branch))
				merged = append(merged, branch)
			} else {
				ui.LogError(fmt.Sprintf("Failed to resolve conflicts for %s", branch))
				git.AbortMerge(workDir)
				failed = append(failed, branch)
			}
		} else {
			errMsg := mergeResult.Error
			if errMsg == "" {
				errMsg = "Unknown error"
			}
			ui.LogError(fmt.Sprintf("Failed to merge %s: %s", branch, errMsg))
			git.AbortMerge(workDir)
			failed = append(failed, branch)
		}
	}

	// Stage 4: Parallel branch deletion
	if len(merged) > 0 {
		type deleteResultItem struct {
			branch  string
			deleted bool
		}
		deleteResults := make([]deleteResultItem, len(merged))
		var deleteWg sync.WaitGroup
		for i, branch := range merged {
			deleteWg.Add(1)
			go func(idx int, b string) {
				defer deleteWg.Done()
				deleted := git.DeleteLocalBranch(b, workDir, true)
				deleteResults[idx] = deleteResultItem{branch: b, deleted: deleted}
			}(i, branch)
		}
		deleteWg.Wait()

		for _, dr := range deleteResults {
			if dr.deleted {
				ui.LogDebug(fmt.Sprintf("Deleted merged branch: %s", dr.branch))
			}
		}
	}

	// Summary
	mergeDuration := ui.FormatDuration(time.Since(mergeStartTime).Milliseconds())
	if len(merged) > 0 {
		ui.LogSuccess(fmt.Sprintf("Successfully merged %d branch(es) in %s", len(merged), mergeDuration))
	}
	if len(failed) > 0 {
		ui.LogWarn(fmt.Sprintf("Failed to merge %d branch(es): %s", len(failed), strings.Join(failed, ", ")))
		ui.LogInfo("These branches have been preserved for manual review.")
	}
}
