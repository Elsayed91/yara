package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"context"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/cost"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/execution"
	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/hooks"
	"github.com/Elsayed91/yara/internal/notifications"
	"github.com/Elsayed91/yara/internal/signals"
	"github.com/Elsayed91/yara/internal/tasks"
	"github.com/Elsayed91/yara/internal/ui"
)

// loadFileConfig reads the config block from a YAML or JSON task file.
// Returns a zero-value LoopConfig if the file has no config block or on error.
func loadFileConfig(taskFile string, sourceType tasks.TaskSourceType) (tasks.LoopConfig, error) {
	switch sourceType {
	case tasks.TaskSourceYAML:
		src := tasks.NewYamlTaskSource(taskFile)
		return src.GetConfig()
	case tasks.TaskSourceJSON:
		src := tasks.NewJsonTaskSource(taskFile)
		return src.GetConfig()
	default:
		return tasks.LoopConfig{}, nil
	}
}

// applyFileConfig applies file-level config as defaults — CLI flags take precedence.
// Only sets values that weren't explicitly provided by the user via CLI flags.
func applyFileConfig(opts *config.RuntimeOptions, cfg tasks.LoopConfig, changedFlags map[string]bool) {
	// Engine: file config only if no engine flag was explicitly set.
	engineFlags := []string{"claude", "ccs", "opencode", "cursor", "codex", "qwen", "droid", "copilot", "gemini", "sonnet"}
	engineExplicit := false
	for _, f := range engineFlags {
		if changedFlags[f] {
			engineExplicit = true
			break
		}
	}
	if cfg.Engine != "" && !engineExplicit {
		opts.AIEngine = cfg.Engine
	}

	// Model: file config only if CLI didn't set --model.
	if cfg.Model != "" && opts.ModelOverride == nil {
		m := cfg.Model
		opts.ModelOverride = &m
	}

	// MaxParallel: file config only if CLI didn't explicitly set --max-parallel.
	if cfg.MaxParallel > 0 && !changedFlags["max-parallel"] {
		opts.MaxParallel = cfg.MaxParallel
	}

	// Worktree isolation.
	if cfg.Worktree != nil && !opts.Worktree {
		opts.Worktree = *cfg.Worktree
	}

	// Branch per task.
	if cfg.BranchPerTask != nil && !opts.BranchPerTask {
		opts.BranchPerTask = *cfg.BranchPerTask
	}

	// Base branch.
	if cfg.BaseBranch != "" && opts.BaseBranch == "" {
		opts.BaseBranch = cfg.BaseBranch
	}

	// Create PR.
	if cfg.CreatePR != nil && !opts.CreatePR {
		opts.CreatePR = *cfg.CreatePR
	}

	// Draft PR.
	if cfg.DraftPR != nil && !opts.DraftPR {
		opts.DraftPR = *cfg.DraftPR
	}

	// Max retries: file config only if CLI didn't explicitly set --max-retries.
	if cfg.MaxRetries != nil && !changedFlags["max-retries"] {
		opts.MaxRetries = *cfg.MaxRetries
	}

	// Retry delay: file config only if CLI didn't explicitly set --retry-delay.
	if cfg.RetryDelay != nil && !changedFlags["retry-delay"] {
		opts.RetryDelay = int(*cfg.RetryDelay)
	}

	// Quota wait: file config only if CLI didn't explicitly set --quota-wait.
	if cfg.QuotaWait != nil && !changedFlags["quota-wait"] {
		opts.QuotaWait = *cfg.QuotaWait
	}

	// Quota check interval: file config only if CLI didn't explicitly set it.
	if cfg.QuotaCheckInterval != nil && !changedFlags["quota-check-interval"] {
		opts.QuotaCheckInterval = *cfg.QuotaCheckInterval
	}

	// Max iterations: file config only if CLI didn't set a limit.
	if cfg.MaxIterations != nil && opts.MaxIterations == 0 {
		opts.MaxIterations = *cfg.MaxIterations
	}

	// Engine args: file config only if CLI didn't pass any.
	if len(cfg.EngineArgs) > 0 && len(opts.EngineArgs) == 0 {
		opts.EngineArgs = cfg.EngineArgs
	}

	// Cost limits: loop config fills in any limits not already set by profile/CLI.
	if cfg.CostLimits != nil {
		if cfg.CostLimits.MaxCostPerSession != nil && opts.CostLimits.MaxCostPerSession == nil {
			opts.CostLimits.MaxCostPerSession = cfg.CostLimits.MaxCostPerSession
		}
		if cfg.CostLimits.MaxCostPerTask != nil && opts.CostLimits.MaxCostPerTask == nil {
			opts.CostLimits.MaxCostPerTask = cfg.CostLimits.MaxCostPerTask
		}
		if cfg.CostLimits.MaxTokensIn != nil && opts.CostLimits.MaxTokensIn == nil {
			opts.CostLimits.MaxTokensIn = cfg.CostLimits.MaxTokensIn
		}
		if cfg.CostLimits.MaxTokensOut != nil && opts.CostLimits.MaxTokensOut == nil {
			opts.CostLimits.MaxTokensOut = cfg.CostLimits.MaxTokensOut
		}
		if cfg.CostLimits.OnLimitReached != "" && opts.CostLimits.OnLimitReached == "" {
			opts.CostLimits.OnLimitReached = cfg.CostLimits.OnLimitReached
		}
	}
}

// detectTaskSourceType determines the task source type from a file path.
func detectTaskSourceType(taskFile string) tasks.TaskSourceType {
	ext := strings.ToLower(filepath.Ext(taskFile))
	switch ext {
	case ".yaml", ".yml":
		return tasks.TaskSourceYAML
	case ".json":
		return tasks.TaskSourceJSON
	default:
		return tasks.TaskSourceMarkdown
	}
}

// RunLoop runs the task loop (multiple tasks from file/GitHub).
func RunLoop(workDir string, options config.RuntimeOptions) error {
	startTime := time.Now()
	profile := config.LoadProfile(workDir)

	// Apply profile defaults for engine/model if CLI didn't set them
	if profile != nil {
		engineFlags := []string{"claude", "ccs", "opencode", "cursor", "codex", "qwen", "droid", "copilot", "gemini", "sonnet"}
		engineExplicit := false
		if options.ChangedFlags != nil {
			for _, f := range engineFlags {
				if options.ChangedFlags[f] {
					engineExplicit = true
					break
				}
			}
		}
		if profile.Engine != "" && !engineExplicit {
			options.AIEngine = profile.Engine
		}
		if profile.Model != "" && options.ModelOverride == nil {
			m := profile.Model
			options.ModelOverride = &m
		}
	}

	// Merge cost limits: profile → CLI (loop config applied later in applyCostLimits)
	if profile != nil && profile.CostLimits.MaxCostPerSession != nil && options.CostLimits.MaxCostPerSession == nil {
		options.CostLimits.MaxCostPerSession = profile.CostLimits.MaxCostPerSession
	}
	if profile != nil && profile.CostLimits.MaxCostPerTask != nil && options.CostLimits.MaxCostPerTask == nil {
		options.CostLimits.MaxCostPerTask = profile.CostLimits.MaxCostPerTask
	}
	if profile != nil && profile.CostLimits.MaxTokensIn != nil && options.CostLimits.MaxTokensIn == nil {
		options.CostLimits.MaxTokensIn = profile.CostLimits.MaxTokensIn
	}
	if profile != nil && profile.CostLimits.MaxTokensOut != nil && options.CostLimits.MaxTokensOut == nil {
		options.CostLimits.MaxTokensOut = profile.CostLimits.MaxTokensOut
	}
	if profile != nil && profile.CostLimits.OnLimitReached != "" && options.CostLimits.OnLimitReached == "" {
		options.CostLimits.OnLimitReached = profile.CostLimits.OnLimitReached
	}

	// Apply idle timeout from profile.
	if profile != nil && profile.IdleTimeout != 0 {
		if profile.IdleTimeout < 0 {
			engine.IdleTimeout = 0 // disabled
		} else {
			engine.IdleTimeout = time.Duration(profile.IdleTimeout) * time.Second
		}
	}

	// Apply max task duration from profile.
	if profile != nil && profile.MaxTaskDuration > 0 {
		engine.MaxTaskDuration = time.Duration(profile.MaxTaskDuration) * time.Second
	}

	ui.SetVerbose(options.Verbose)

	// Determine task source type
	var taskSourceType tasks.TaskSourceType
	taskFile := options.TaskFile

	if options.GitHubRepo != "" {
		taskSourceType = tasks.TaskSourceGitHub
	} else if taskFile != "" {
		stat, err := os.Stat(taskFile)
		if err != nil {
			return fmt.Errorf("task file not found: %s", taskFile)
		}
		if stat.IsDir() {
			taskSourceType = tasks.TaskSourceMarkdownFolder
		} else {
			taskSourceType = detectTaskSourceType(taskFile)
		}
	} else {
		return fmt.Errorf("no task file specified, use --tasks <file> or --github <owner/repo>")
	}

	if taskSourceType == tasks.TaskSourceGitHub && options.GitHubRepo == "" {
		return fmt.Errorf("github repository not specified, use --github owner/repo")
	}

	// Apply file-level config (CLI flags override file config).
	var loopConfig tasks.LoopConfig
	if taskSourceType == tasks.TaskSourceYAML || taskSourceType == tasks.TaskSourceJSON {
		loopConfig, _ = loadFileConfig(taskFile, taskSourceType)
	}
	changedFlags := options.ChangedFlags
	if changedFlags == nil {
		changedFlags = make(map[string]bool)
	}
	applyFileConfig(&options, loopConfig, changedFlags)

	// Resolve hooks: merge profile hooks with loop config hooks
	var profileHooks config.HooksConfig
	if profile != nil {
		profileHooks = profile.Hooks
	}
	resolvedHooks := hooks.ResolveLoopHooks(profileHooks, loopConfig.Hooks)

	// Check engine availability
	if err := engine.CheckEngineEnabled(options.AIEngine); err != nil {
		return err
	}
	eng, err := engine.CreateEngine(engine.AIEngineName(options.AIEngine))
	if err != nil {
		return fmt.Errorf("create engine: %w", err)
	}

	available, err := engine.IsEngineAvailable(engine.AIEngineName(options.AIEngine))
	if err != nil {
		return fmt.Errorf("check engine availability: %w", err)
	}

	if !available {
		return fmt.Errorf("engine not available: %s CLI not found, make sure '%s' is in your PATH", eng.Name(), eng.CLICommand())
	}

	// Create task source with caching
	innerTaskSource, err := tasks.CreateTaskSource(tasks.TaskSourceOptions{
		Type:     taskSourceType,
		FilePath: taskFile,
		Repo:     options.GitHubRepo,
		Label:    options.GitHubLabel,
	})
	if err != nil {
		return fmt.Errorf("create task source: %w", err)
	}
	// Validate task source (catches invalid on_failure values, bad config, etc.)
	if validatable, ok := innerTaskSource.(tasks.ValidatableTaskSource); ok {
		if err := validatable.Validate(); err != nil {
			return fmt.Errorf("task file validation failed: %w", err)
		}
	}

	taskSource := tasks.NewCachedTaskSource(innerTaskSource, nil)
	defer taskSource.Dispose()
	signals.Register(func() error { return taskSource.Flush() })

	remaining, err := taskSource.CountRemaining()
	if err != nil {
		return fmt.Errorf("count remaining tasks: %w", err)
	}
	if remaining == 0 {
		ui.LogSuccess("No tasks remaining. All done!")
		return nil
	}

	// Determine effective execution mode.
	effectiveMode := tasks.ModeSequential
	if loopConfig.Mode != "" {
		effectiveMode = loopConfig.Mode
	}
	if options.Parallel {
		effectiveMode = tasks.ModeParallel // CLI --parallel flag overrides file config
	}

	// Auto-detect DAG mode: if any task has depends_on and mode isn't explicitly set,
	// switch to DAG mode. Don't override an explicit --parallel flag.
	if effectiveMode == tasks.ModeSequential {
		if dagSrc, ok := innerTaskSource.(tasks.DAGTaskSource); ok {
			allTasksForDetection, detErr := dagSrc.GetAllTasksIncludingCompleted()
			if detErr == nil {
				for _, t := range allTasksForDetection {
					if len(t.DependsOn) > 0 {
						effectiveMode = tasks.ModeDAG
						break
					}
				}
			}
		}
	}

	// --max-parallel 0 with parallel/pipeline/dag mode → fall back to sequential
	if options.MaxParallel <= 0 && (effectiveMode == tasks.ModeParallel || effectiveMode == tasks.ModePipeline || effectiveMode == tasks.ModeDAG) {
		ui.LogInfo("--max-parallel 0: falling back to sequential mode")
		effectiveMode = tasks.ModeSequential
	}

	// Get base branch if needed
	baseBranch := options.BaseBranch
	needsBaseBranch := options.Worktree || options.BranchPerTask || options.CreatePR || effectiveMode == tasks.ModeParallel || effectiveMode == tasks.ModePipeline || effectiveMode == tasks.ModeDAG
	if needsBaseBranch && baseBranch == "" {
		baseBranch, err = git.GetDefaultBaseBranch(workDir)
		if err != nil {
			return fmt.Errorf("get default base branch: %w", err)
		}

		if baseBranch == "" {
			ui.LogError("Cannot run in parallel/pipeline/branch mode: repository has no commits yet.")
			ui.LogInfo("Please make an initial commit first:")
			ui.LogInfo("  git add . && git commit -m \"Initial commit\"")
			return fmt.Errorf("repository has no commits")
		}
	}

	ui.LogInfo(fmt.Sprintf("Starting Yara with %s", eng.Name()))
	ui.LogInfo(fmt.Sprintf("Tasks remaining: %d", remaining))
	switch effectiveMode {
	case tasks.ModePipeline:
		ui.LogInfo(fmt.Sprintf("Mode: Pipeline (max %d concurrent)", options.MaxParallel))
	case tasks.ModeParallel:
		ui.LogInfo(fmt.Sprintf("Mode: Parallel (max %d agents)", options.MaxParallel))
	case tasks.ModeDAG:
		ui.LogInfo(fmt.Sprintf("Mode: DAG (max %d concurrent)", options.MaxParallel))
	default:
		ui.LogInfo("Mode: Sequential")
	}
	if execution.IsBrowserAvailable(options.BrowserEnabled) {
		ui.LogInfo("Browser automation enabled (agent-browser)")
	}
	fmt.Println()

	activeSettings := ui.BuildActiveSettings(options)

	var modelOverride string
	if options.ModelOverride != nil {
		modelOverride = *options.ModelOverride
	}

	execOpts := execution.ExecutionOptions{
		Engine:             eng,
		TaskSource:         taskSource,
		WorkDir:            workDir,
		DryRun:             options.DryRun,
		MaxIterations:      options.MaxIterations,
		MaxRetries:         options.MaxRetries,
		RetryDelay:         float64(options.RetryDelay),
		QuotaWait:          options.QuotaWait,
		QuotaCheckInterval: options.QuotaCheckInterval,
		BranchPerTask:      options.BranchPerTask,
		BaseBranch:         baseBranch,
		CreatePR:           options.CreatePR,
		DraftPR:            options.DraftPR,
		AutoCommit:         options.AutoCommit,
		BrowserEnabled:     options.BrowserEnabled,
		MaxParallel:        options.MaxParallel,
		TaskSourceType:     string(taskSourceType),
		TaskFile:           taskFile,
		TaskIsFolder:       options.TaskIsFolder,
		ActiveSettings:     activeSettings,
		ModelOverride:      modelOverride,
		SkipMerge:          options.SkipMerge != nil && *options.SkipMerge,
		EngineArgs:         options.EngineArgs,
		SyncIssue:          0,
		Hooks:              resolvedHooks,
		LoopHooks:          loopConfig.Hooks,
		ContinueLoop:       os.Getenv("YARA_CONTINUE_LOOP_ID") != "",
		ContinueTasksDone:  func() int { n, _ := strconv.Atoi(os.Getenv("YARA_CONTINUE_TASKS_DONE")); return n }(),
	}

	// Pass HITL config from profile.
	if profile != nil {
		execOpts.HITLConfig = profile.HITL
	}

	if options.SyncIssue != nil {
		execOpts.SyncIssue = *options.SyncIssue
	}

	// Create cost tracker if any limits are configured.
	effectiveModel := modelOverride
	if effectiveModel == "" {
		effectiveModel = options.AIEngine // fallback to engine name for pricing lookup
	}
	costLimits := cost.CostLimits{
		MaxCostPerTask:    options.CostLimits.MaxCostPerTask,
		MaxCostPerSession: options.CostLimits.MaxCostPerSession,
		MaxTokensIn:       options.CostLimits.MaxTokensIn,
		MaxTokensOut:      options.CostLimits.MaxTokensOut,
		OnLimitReached:    options.CostLimits.OnLimitReached,
	}
	execOpts.CostTracker = cost.NewTracker(costLimits, effectiveModel)

	if costLimits.HasLimits() {
		var limitParts []string
		if costLimits.MaxCostPerSession != nil {
			limitParts = append(limitParts, fmt.Sprintf("session: $%.2f", *costLimits.MaxCostPerSession))
		}
		if costLimits.MaxCostPerTask != nil {
			limitParts = append(limitParts, fmt.Sprintf("task: $%.2f", *costLimits.MaxCostPerTask))
		}
		if costLimits.MaxTokensIn != nil {
			limitParts = append(limitParts, fmt.Sprintf("tokens-in: %d", *costLimits.MaxTokensIn))
		}
		if costLimits.MaxTokensOut != nil {
			limitParts = append(limitParts, fmt.Sprintf("tokens-out: %d", *costLimits.MaxTokensOut))
		}
		ui.LogInfo(fmt.Sprintf("Cost limits: %s (on limit: %s)", strings.Join(limitParts, ", "), costLimits.Action()))
	}

	// Wire merge config from file-level config.
	if loopConfig.Merge.AIResolve != nil {
		execOpts.AIResolve = loopConfig.Merge.AIResolve
	}
	// Initialize conflict state for persistence.
	if effectiveMode == tasks.ModeParallel || effectiveMode == tasks.ModePipeline || effectiveMode == tasks.ModeDAG {
		cs, csErr := execution.NewConflictState(workDir)
		if csErr != nil {
			ui.LogWarn(fmt.Sprintf("Failed to initialize conflict state: %v", csErr))
		} else {
			execOpts.ConflictState = cs
		}
	}

	// Run pre_loop hooks
	if len(resolvedHooks.PreLoop) > 0 {
		ctx := context.Background()
		hookEnv := hooks.HookEnv{
			WorkDir: workDir,
			Engine:  options.AIEngine,
			LoopID:  execution.GetEventLoopID(),
		}
		if options.ModelOverride != nil {
			hookEnv.Model = *options.ModelOverride
		}
		ui.LogInfo("Running pre_loop hooks...")
		preLoopResult := hooks.Run(ctx, hooks.HookPreLoop, resolvedHooks.PreLoop, workDir, hookEnv, resolvedHooks.Timeout)
		if !preLoopResult.Passed {
			failed := preLoopResult.FailedCommand()
			failCmd := ""
			if failed != nil {
				failCmd = failed.Command
			}
			return fmt.Errorf("pre_loop hook failed: %s", failCmd)
		}
		ui.LogSuccess("Pre-loop hooks passed")
	}

	// Set up worktree isolation for sequential mode.
	var worktreeDir, worktreeBranch string
	if options.Worktree && effectiveMode == tasks.ModeSequential {
		if !git.CanUseWorktrees(workDir) {
			return fmt.Errorf("--worktree requires a git repository that supports worktrees")
		}
		worktreeBase, wtErr := git.GetWorktreeBase(workDir)
		if wtErr != nil {
			return fmt.Errorf("get worktree base: %w", wtErr)
		}
		// Use task file path as deterministic key so continue/resume reuses the same worktree.
		wDir, wBranch, reused, wtErr := git.FindOrCreateWorktree(taskFile, "loop", baseBranch, worktreeBase, workDir)
		if wtErr != nil {
			return fmt.Errorf("create worktree: %w", wtErr)
		}
		if lockErr := git.LockWorktree(wDir); lockErr != nil {
			return fmt.Errorf("lock worktree: %w", lockErr)
		}
		defer git.UnlockWorktree(wDir)
		worktreeDir = wDir
		worktreeBranch = wBranch
		execOpts.WorkDir = worktreeDir
		verb := "Running in"
		if reused {
			verb = "Resuming in existing"
		}
		ui.LogInfo(fmt.Sprintf("%s worktree: %s (branch: %s)", verb, worktreeDir, worktreeBranch))
	}

	var result execution.ExecutionResult
	switch effectiveMode {
	case tasks.ModeDAG:
		result, err = execution.RunDAG(execOpts)
	case tasks.ModePipeline:
		result, err = execution.RunPipeline(execOpts)
	case tasks.ModeParallel:
		result, err = execution.RunParallel(execOpts)
	default:
		result, err = execution.RunSequential(execOpts)
	}

	// Clean up worktree if we created one.
	if worktreeDir != "" {
		leftInPlace, cleanErr := git.CleanupAgentWorktree(worktreeDir, worktreeBranch, workDir)
		if cleanErr != nil {
			ui.LogWarn(fmt.Sprintf("Failed to clean up worktree: %v", cleanErr))
		} else if leftInPlace {
			ui.LogWarn(fmt.Sprintf("Worktree left in place (uncommitted changes): %s", worktreeDir))
		} else {
			ui.LogDebug("Worktree cleaned up")
		}
	}

	if err != nil {
		execution.EmitLoopFailed(err.Error())
		return fmt.Errorf("execution failed: %w", err)
	}

	// Run post_loop hooks
	if len(resolvedHooks.PostLoop) > 0 {
		ctx := context.Background()
		hookEnv := hooks.HookEnv{
			WorkDir: workDir,
			Engine:  options.AIEngine,
			LoopID:  execution.GetEventLoopID(),
		}
		if options.ModelOverride != nil {
			hookEnv.Model = *options.ModelOverride
		}
		ui.LogInfo("Running post_loop hooks...")
		postLoopResult := hooks.Run(ctx, hooks.HookPostLoop, resolvedHooks.PostLoop, workDir, hookEnv, resolvedHooks.Timeout)
		if !postLoopResult.Passed {
			failed := postLoopResult.FailedCommand()
			failCmd := ""
			if failed != nil {
				failCmd = failed.Command
			}
			ui.LogWarn(fmt.Sprintf("Post-loop hook failed: %s", failCmd))
		} else {
			ui.LogSuccess("Post-loop hooks passed")
		}
	}

	// Flush any pending task completions to disk
	if err := taskSource.Flush(); err != nil {
		ui.LogWarn(fmt.Sprintf("Failed to flush task source: %v", err))
	}

	// Summary
	duration := time.Since(startTime)
	fmt.Println()
	fmt.Println("==================================================")
	ui.LogInfo("Summary:")
	fmt.Printf("  Completed: %d\n", result.TasksCompleted)
	fmt.Printf("  Failed:    %d\n", result.TasksFailed)
	fmt.Printf("  Duration:  %s\n", ui.FormatDuration(duration.Milliseconds()))
	if result.TotalInputTokens > 0 || result.TotalOutputTokens > 0 {
		fmt.Printf("  Tokens:    %s\n", ui.FormatTokens(result.TotalInputTokens, result.TotalOutputTokens))
	}
	if result.TotalCostUSD > 0 {
		fmt.Printf("  Cost:      $%.4f\n", result.TotalCostUSD)
	}
	fmt.Println("==================================================")

	notifStatus := notifications.StatusCompleted
	if result.TasksFailed > 0 {
		notifStatus = notifications.StatusFailed
	}
	notifications.SendNotifications(profile, notifStatus, &notifications.NotificationResult{
		TasksCompleted: result.TasksCompleted,
		TasksFailed:    result.TasksFailed,
	})

	if result.TasksCompleted > 0 {
		ui.NotifyAllComplete(result.TasksCompleted)
	}

	if result.TasksFailed > 0 {
		return fmt.Errorf("%d task(s) failed", result.TasksFailed)
	}

	return nil
}
