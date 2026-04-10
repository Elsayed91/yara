package execution

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/tasks"
	"github.com/Elsayed91/yara/internal/ui"
)

// PipelineResult holds the outcome of a single pipeline's sequential execution.
type PipelineResult struct {
	PipelineName     string
	BranchName       string
	WorktreeDir      string
	TasksCompleted   int
	TasksFailed      int
	TotalInputTokens int
	TotalOutputTokens int
	Error            string
}

// pipelineRunnerOptions holds parameters for running a single pipeline.
type pipelineRunnerOptions struct {
	PipelineName   string
	PipelineNum    int
	Tasks          []tasks.Task
	Engine         engine.AIEngine
	TaskSource     tasks.TaskSource
	BaseBranch     string
	WorktreeBase   string
	OriginalDir    string
	TaskSourceType string
	TaskFile       string
	TaskIsFolder   bool
	MaxRetries     int
	RetryDelay     float64
	BrowserEnabled config.BrowserMode
	ModelOverride  string
	EngineArgs     []string
	DryRun         bool
	HITLConfig     config.HITL
}

// RunPipeline runs tasks in pipeline mode: multiple sequential chains execute
// in parallel, each in its own worktree. After all pipelines finish, their
// branches are merged back to the base branch.
//
// Pipeline mode bridges sequential and parallel: tasks within a pipeline see
// each other's changes (sequential), while different pipelines are isolated
// (parallel worktrees). This is ideal for feature work split by domain
// (backend, frontend, infra) where each domain's tasks build on each other.
func RunPipeline(opts ExecutionOptions) (ExecutionResult, error) {
	result := ExecutionResult{}

	// Start emit watcher for agent questions.
	emitWatcher := StartEmitWatcherIfEnabled(opts)
	if emitWatcher != nil {
		defer emitWatcher.Stop()
	}

	// Require a PipelineTaskSource.
	pipelineSrc, ok := opts.TaskSource.(tasks.PipelineTaskSource)
	if !ok {
		return result, fmt.Errorf("task source does not support pipeline mode")
	}

	// Get pipeline names in declaration order.
	pipelineNames, err := pipelineSrc.GetPipelineNames()
	if err != nil {
		return result, fmt.Errorf("get pipeline names: %w", err)
	}
	if len(pipelineNames) == 0 {
		ui.LogSuccess("No pipelines to execute.")
		return result, nil
	}

	// Verify worktrees are usable.
	if !git.CanUseWorktrees(opts.WorkDir) {
		return result, fmt.Errorf("pipeline mode requires git worktrees, but they are unavailable in this repo")
	}

	worktreeBase, err := git.GetWorktreeBase(opts.WorkDir)
	if err != nil {
		return result, fmt.Errorf("get worktree base: %w", err)
	}

	// Save starting branch to restore after merge phase.
	startingBranch, err := git.GetCurrentBranch(opts.WorkDir)
	if err != nil {
		return result, fmt.Errorf("get current branch: %w", err)
	}

	originalBaseBranch := opts.BaseBranch
	if originalBaseBranch == "" {
		originalBaseBranch = startingBranch
	}

	// Cap concurrent pipelines.
	maxP := opts.MaxParallel
	if maxP <= 0 {
		maxP = len(pipelineNames) // default: all pipelines concurrently
	}

	ui.LogInfo(fmt.Sprintf("Pipeline mode: %d pipeline(s), max %d concurrent", len(pipelineNames), maxP))
	for _, name := range pipelineNames {
		tasksInPipeline, _ := pipelineSrc.GetTasksInPipeline(name)
		ui.LogInfo(fmt.Sprintf("  -> %s (%d tasks)", name, len(tasksInPipeline)))
	}
	fmt.Println()

	if opts.DryRun {
		ui.LogInfo("(dry run) Skipping pipeline execution")
		return result, nil
	}

	// Build pipeline task lists.
	type pipelineWork struct {
		name  string
		tasks []tasks.Task
	}
	var pipelines []pipelineWork
	for _, name := range pipelineNames {
		ptasks, err := pipelineSrc.GetTasksInPipeline(name)
		if err != nil {
			return result, fmt.Errorf("get tasks for pipeline %q: %w", name, err)
		}
		if len(ptasks) == 0 {
			continue
		}
		pipelines = append(pipelines, pipelineWork{name: name, tasks: ptasks})
	}

	if len(pipelines) == 0 {
		ui.LogSuccess("All pipeline tasks completed!")
		return result, nil
	}

	// Run pipelines in parallel with a semaphore for max concurrency.
	pipelineResults := make([]PipelineResult, len(pipelines))
	sem := make(chan struct{}, maxP)
	var wg sync.WaitGroup

	startTime := time.Now()

	for i, pw := range pipelines {
		wg.Add(1)
		go func(idx int, p pipelineWork) {
			defer wg.Done()
			sem <- struct{}{}        // acquire
			defer func() { <-sem }() // release

			pipelineResults[idx] = runSinglePipeline(pipelineRunnerOptions{
				PipelineName:   p.name,
				PipelineNum:    idx + 1,
				Tasks:          p.tasks,
				Engine:         opts.Engine,
				TaskSource:     opts.TaskSource,
				BaseBranch:     originalBaseBranch,
				WorktreeBase:   worktreeBase,
				OriginalDir:    opts.WorkDir,
				TaskSourceType: opts.TaskSourceType,
				TaskFile:       opts.TaskFile,
				TaskIsFolder:   opts.TaskIsFolder,
				MaxRetries:     opts.MaxRetries,
				RetryDelay:     opts.RetryDelay,
				BrowserEnabled: opts.BrowserEnabled,
				ModelOverride:  opts.ModelOverride,
				EngineArgs:     opts.EngineArgs,
				DryRun:         opts.DryRun,
				HITLConfig:     opts.HITLConfig,
			})
		}(i, pw)
	}
	wg.Wait()

	pipelineDuration := ui.FormatDuration(time.Since(startTime).Milliseconds())
	ui.LogInfo(fmt.Sprintf("All pipelines finished in %s", pipelineDuration))
	fmt.Println()

	// Aggregate results, mark tasks complete, collect branches to merge.
	var completedBranches []BranchMeta
	var failedPipelines []string

	for _, pr := range pipelineResults {
		result.TasksCompleted += pr.TasksCompleted
		result.TasksFailed += pr.TasksFailed
		result.TotalInputTokens += pr.TotalInputTokens
		result.TotalOutputTokens += pr.TotalOutputTokens

		if pr.Error != "" {
			failedPipelines = append(failedPipelines, pr.PipelineName)
			ui.LogError(fmt.Sprintf("Pipeline %q failed: %s", pr.PipelineName, pr.Error))
		}

		// Collect branch even if some tasks failed — partial work may be mergeable.
		if pr.BranchName != "" && pr.TasksCompleted > 0 {
			completedBranches = append(completedBranches, BranchMeta{
				Branch:    pr.BranchName,
				TaskTitle: pr.PipelineName + " pipeline",
				Pipeline:  pr.PipelineName,
			})
		}
	}

	// Log pipeline summary before merge.
	for _, pr := range pipelineResults {
		status := "done"
		if pr.Error != "" {
			status = "failed"
		}
		ui.LogInfo(fmt.Sprintf("  %s: %d completed, %d failed [%s]",
			pr.PipelineName, pr.TasksCompleted, pr.TasksFailed, status))
	}

	// Cleanup worktrees (after collecting branches, before merge).
	if !opts.SkipCleanup {
		var cleanupWg sync.WaitGroup
		for _, pr := range pipelineResults {
			if pr.WorktreeDir == "" {
				continue
			}
			cleanupWg.Add(1)
			go func(wtDir, branch string) {
				defer cleanupWg.Done()
				leftInPlace, _ := git.CleanupAgentWorktree(wtDir, branch, opts.WorkDir)
				if leftInPlace {
					ui.LogInfo(fmt.Sprintf("Worktree left in place (uncommitted changes): %s", wtDir))
				}
			}(pr.WorktreeDir, pr.BranchName)
		}
		cleanupWg.Wait()
	}

	// Merge phase.
	if !opts.SkipMerge && len(completedBranches) > 0 {
		// Stash any local changes before merge.
		stashed := false
		hasChanges, _ := git.HasUncommittedChanges(opts.WorkDir)
		if hasChanges {
			if _, stashErr := git.RunGit(opts.WorkDir, "stash", "push", "-u", "-m", "yara-pipeline-merge-stash"); stashErr != nil {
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
				Mode:          "pipeline",
				AllTasks:      allCandidates,
			})

			// Run on_merge hooks after merge phase
			// Note: errors are logged but not propagated from within the deferred closure.
			// The merge phase is best-effort; hook failures are logged as warnings.
			_ = runOnMergeHooks(opts)

			// Restore starting branch.
			currentBranch, _ := git.GetCurrentBranch(opts.WorkDir)
			if currentBranch != startingBranch {
				git.ReturnToBaseBranch(startingBranch, opts.WorkDir)
			}
		}()
	}

	if len(failedPipelines) > 0 {
		ui.LogWarn(fmt.Sprintf("Failed pipelines: %s", strings.Join(failedPipelines, ", ")))
	}

	return result, nil
}

// runSinglePipeline executes tasks sequentially in a dedicated worktree.
// This is the core of pipeline mode: each pipeline gets isolation via a
// persistent worktree, and tasks within it run one after another so each
// task sees the previous task's output.
func runSinglePipeline(opts pipelineRunnerOptions) PipelineResult {
	pr := PipelineResult{PipelineName: opts.PipelineName}

	monitorID := fmt.Sprintf("pipeline-%d", opts.PipelineNum)
	ui.LogInfo(fmt.Sprintf("[%s] Starting pipeline (%d tasks)", opts.PipelineName, len(opts.Tasks)))

	// Find or create a persistent worktree for this pipeline (deterministic: reuses on resume).
	worktreeDir, branchName, reused, err := git.FindOrCreateWorktree(
		opts.PipelineName,
		opts.PipelineName,
		opts.BaseBranch,
		opts.WorktreeBase,
		opts.OriginalDir,
	)
	if err != nil {
		pr.Error = fmt.Sprintf("create worktree: %s", err)
		return pr
	}
	if lockErr := git.LockWorktree(worktreeDir); lockErr != nil {
		pr.Error = fmt.Sprintf("lock worktree: %s", lockErr)
		return pr
	}
	defer git.UnlockWorktree(worktreeDir)

	pr.WorktreeDir = worktreeDir
	pr.BranchName = branchName

	verb := "Created"
	if reused {
		verb = "Reusing"
	}
	ui.LogDebug(fmt.Sprintf("[%s] %s worktree: %s, branch: %s", opts.PipelineName, verb, worktreeDir, branchName))

	// Copy task file into worktree.
	if err := copyTaskFileToWorktree(opts.TaskSourceType, opts.TaskFile, opts.TaskIsFolder, opts.OriginalDir, worktreeDir); err != nil {
		pr.Error = fmt.Sprintf("copy task file: %s", err)
		return pr
	}

	// Execute each task sequentially within this worktree.
	for i, task := range opts.Tasks {
		if checkPauseOrStop() {
			ui.LogInfo(fmt.Sprintf("[%s] Pipeline stopped by dashboard.", opts.PipelineName))
			break
		}

		taskNum := i + 1
		ui.LogInfo(fmt.Sprintf("[%s] Task %d/%d: %s", opts.PipelineName, taskNum, len(opts.Tasks), task.Title))

		emitEvent("task.started", map[string]any{
			"taskId":    task.ID,
			"taskTitle": task.Title,
			"agentId":   monitorID,
			"agentNum":  opts.PipelineNum,
			"iteration": taskNum,
			"pipeline":  opts.PipelineName,
		})

		writeAgentMetaFn(monitorID, task.Title, "running", opts.PipelineNum, opts.Engine.Name())

		// Resolve per-task engine/model overrides.
		eng, engErr := resolveTaskEngine(opts.Engine, task.Engine)
		if engErr != nil {
			ui.LogError(fmt.Sprintf("[%s] Task %q: %s, using global engine", opts.PipelineName, task.Title, engErr))
			eng = opts.Engine
		}

		effectiveModel := opts.ModelOverride
		if task.Model != "" {
			effectiveModel = task.Model
		}

		// Build prompt — use parallel prompt since we're in a worktree.
		prompt := BuildParallelPrompt(ParallelPromptOptions{
			Task:           task.Title,
			TaskFile:       opts.TaskFile,
			WorkDir:        worktreeDir,
			BrowserEnabled: opts.BrowserEnabled,
		})

		engineOpts := &engine.EngineOptions{
			MonitorAgentID: monitorID,
		}
		if effectiveModel != "" {
			engineOpts.ModelOverride = effectiveModel
		}
		if len(opts.EngineArgs) > 0 {
			engineOpts.EngineArgs = opts.EngineArgs
		}

		// Execute with retry.
		aiResult, execErr := WithRetry(func() (*engine.AIResult, error) {
			res, streamErr := eng.ExecuteStreaming(prompt, worktreeDir, func(step string) {
				emitEvent("agent.progress", map[string]any{
					"agentId":  monitorID,
					"step":     step,
					"pipeline": opts.PipelineName,
				})
			}, engineOpts)
			if streamErr == nil {
				return res, nil
			}
			if !isStreamingNotSupported(streamErr) {
				return nil, streamErr
			}
			// Fallback to non-streaming.
			res, err := eng.Execute(prompt, worktreeDir, engineOpts)
			if err != nil {
				return nil, err
			}
			if !res.Success && res.Error != "" && IsRetryableError(res.Error) {
				return nil, fmt.Errorf("%s", res.Error)
			}
			return res, nil
		}, RetryOptions{
			MaxRetries: opts.MaxRetries,
			RetryDelay: opts.RetryDelay,
		})

		if execErr != nil {
			pr.TasksFailed++
			ui.LogError(fmt.Sprintf("[%s] Task %q failed: %s", opts.PipelineName, task.Title, execErr))
			emitEvent("task.failed", map[string]any{
				"taskId":    task.ID,
				"taskTitle": task.Title,
				"pipeline":  opts.PipelineName,
				"error":     execErr.Error(),
			})

			if IsFatalError(execErr.Error()) {
				pr.Error = fmt.Sprintf("fatal error in task %q: %s", task.Title, execErr)
				ui.LogError(fmt.Sprintf("[%s] Fatal error — aborting pipeline.", opts.PipelineName))
				break
			}
			// Non-fatal: mark failed but continue to next task in pipeline.
			// The next task still sees all prior changes in the worktree.
			continue
		}

		if aiResult != nil && aiResult.Success {
			pr.TasksCompleted++
			pr.TotalInputTokens += aiResult.InputTokens
			pr.TotalOutputTokens += aiResult.OutputTokens

			// Mark complete immediately so completions survive pause/stop.
			if opts.TaskSource != nil {
				if markErr := opts.TaskSource.MarkComplete(task.ID); markErr != nil {
					ui.LogError(fmt.Sprintf("[%s] Failed to mark task %q complete: %s", opts.PipelineName, task.Title, markErr))
				}
			}

			ui.LogSuccess(fmt.Sprintf("[%s] Task %q completed", opts.PipelineName, task.Title))

			// Compute diff stats for approval gates.
			var diffStatsMap map[string]any
			if branchName != "" && opts.BaseBranch != "" {
				filesChanged, insertions, deletions, _ := git.GetDiffStats(worktreeDir, opts.BaseBranch, branchName)
				diffStatsMap = map[string]any{
					"filesChanged": filesChanged,
					"insertions":   insertions,
					"deletions":    deletions,
				}
			}

			// Check HITL approval gates.
			CheckApprovalGates(ExecutionOptions{HITLConfig: opts.HITLConfig}, task.ID, task.Title, diffStatsMap)

			emitEvent("task.completed", map[string]any{
				"taskId":       task.ID,
				"taskTitle":    task.Title,
				"agentId":      monitorID,
				"inputTokens":  aiResult.InputTokens,
				"outputTokens": aiResult.OutputTokens,
				"pipeline":     opts.PipelineName,
				"branchName":   branchName,
				"diffStats":    diffStatsMap,
			})

			// Task marking is handled by RunPipeline after the pipeline
			// finishes, since we only have a task slice here — not the source.
		} else {
			pr.TasksFailed++
			errMsg := "unknown error"
			if aiResult != nil && aiResult.Error != "" {
				errMsg = aiResult.Error
			}
			ui.LogError(fmt.Sprintf("[%s] Task %q failed: %s", opts.PipelineName, task.Title, errMsg))

			emitEvent("task.failed", map[string]any{
				"taskId":    task.ID,
				"taskTitle": task.Title,
				"pipeline":  opts.PipelineName,
				"error":     errMsg,
			})
		}

		updateAgentStatusFn(monitorID, "done")
	}

	return pr
}

// MarkPipelineTasksComplete marks completed tasks in the task source after
// a pipeline finishes. It marks the first N incomplete tasks in the pipeline
// as complete, where N = tasksCompleted.
func MarkPipelineTasksComplete(
	taskSource tasks.TaskSource,
	pipelineSrc tasks.PipelineTaskSource,
	pipelineName string,
	tasksCompleted int,
) {
	if tasksCompleted == 0 {
		return
	}

	ptasks, err := pipelineSrc.GetTasksInPipeline(pipelineName)
	if err != nil {
		ui.LogError(fmt.Sprintf("Failed to get pipeline tasks for marking: %s", err))
		return
	}

	marked := 0
	for _, t := range ptasks {
		if marked >= tasksCompleted {
			break
		}
		if err := taskSource.MarkComplete(t.ID); err != nil {
			ui.LogError(fmt.Sprintf("Failed to mark task %q complete: %s", t.Title, err))
		} else {
			marked++
		}
	}

	// Log summary with agent ID format for consistency.
	if marked > 0 {
		ui.LogDebug(fmt.Sprintf("[%s] Marked %d task(s) complete", pipelineName, marked))
	}
}

