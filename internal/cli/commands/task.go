package commands

import (
	"fmt"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/execution"
	"github.com/Elsayed91/yara/internal/notifications"
	"github.com/Elsayed91/yara/internal/ui"
)

// RunTask runs a single task (brownfield mode).
// Mirrors runTask() from cli/src/cli/commands/task.ts.
func RunTask(task string, workDir string, options config.RuntimeOptions) error {
	cfg := config.LoadProfile(workDir)

	// Apply profile defaults for engine/model if CLI didn't set them
	if cfg != nil {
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
		if cfg.Engine != "" && !engineExplicit {
			options.AIEngine = cfg.Engine
		}
		if cfg.Model != "" && options.ModelOverride == nil {
			m := cfg.Model
			options.ModelOverride = &m
		}
	}

	// Set verbose mode
	ui.SetVerbose(options.Verbose)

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
		ui.LogError(fmt.Sprintf("%s CLI not found. Make sure '%s' is in your PATH.", eng.Name(), eng.CLICommand()))
		return fmt.Errorf("engine not available: %s", options.AIEngine)
	}

	ui.LogInfo(fmt.Sprintf("Running task with %s...", eng.Name()))

	// Check browser availability
	if execution.IsBrowserAvailable(options.BrowserEnabled) {
		ui.LogInfo("Browser automation enabled (agent-browser)")
	}

	// Build prompt
	autoCommitPtr := &options.AutoCommit
	prompt := execution.BuildPrompt(execution.PromptOptions{
		Task:           task,
		AutoCommit:     autoCommitPtr,
		WorkDir:        workDir,
		BrowserEnabled: options.BrowserEnabled,
	})

	// Build active settings for display
	activeSettings := ui.BuildActiveSettings(options)

	// Execute with spinner
	spinner := ui.NewProgressSpinner(task, activeSettings)

	if options.DryRun {
		spinner.Success("(dry run) Would execute task", false)
		fmt.Println("\nPrompt:")
		fmt.Println(prompt)
		return nil
	}

	// Build model override
	var modelOverride string
	if options.ModelOverride != nil {
		modelOverride = *options.ModelOverride
	}

	// Build engine options
	engineOpts := &engine.EngineOptions{
		ModelOverride: modelOverride,
		EngineArgs:    options.EngineArgs,
	}

	// Execute with retry
	result, err := execution.WithRetry(
		func() (*engine.AIResult, error) {
			spinner.UpdateStep("Working")

			// Try streaming first (if available)
			res, err := eng.ExecuteStreaming(prompt, workDir, func(step string) {
				spinner.UpdateStep(step)
			}, engineOpts)

			// If streaming not supported, fall back to regular execute
			if err != nil && err.Error() == "streaming not supported" {
				return eng.Execute(prompt, workDir, engineOpts)
			}

			if err != nil {
				return nil, err
			}

			if !res.Success && res.Error != "" && engine.IsRetryableError(res.Error) {
				return nil, fmt.Errorf("%s", res.Error)
			}

			return res, nil
		},
		execution.RetryOptions{
			MaxRetries: options.MaxRetries,
			RetryDelay: float64(options.RetryDelay),
			OnRetry: func(attempt int, errMsg string, nextDelayMs int) {
				spinner.UpdateStep(fmt.Sprintf("Retry %d", attempt))
			},
		},
	)

	if err != nil {
		errorMsg := err.Error()
		spinner.Error(errorMsg)
		notifications.SendNotifications(cfg, notifications.StatusFailed, &notifications.NotificationResult{
			TasksCompleted: 0,
			TasksFailed:    1,
		})
		ui.NotifyTaskFailed(task, errorMsg)
		return fmt.Errorf("task failed: %w", err)
	}

	if result.Success {
		tokens := ui.FormatTokens(result.InputTokens, result.OutputTokens)
		spinner.Success(fmt.Sprintf("Done %s", tokens), false)

		notifications.SendNotifications(cfg, notifications.StatusCompleted, &notifications.NotificationResult{
			TasksCompleted: 1,
			TasksFailed:    0,
		})
		ui.NotifyTaskComplete(task)

		// Show response summary
		if result.Response != "" && result.Response != "Task completed" {
			fmt.Println("\nResult:")
			if len(result.Response) > 500 {
				fmt.Println(result.Response[:500])
				fmt.Println("...")
			} else {
				fmt.Println(result.Response)
			}
		}
	} else {
		errorMsg := result.Error
		if errorMsg == "" {
			errorMsg = "Unknown error"
		}
		spinner.Error(errorMsg)
		notifications.SendNotifications(cfg, notifications.StatusFailed, &notifications.NotificationResult{
			TasksCompleted: 0,
			TasksFailed:    1,
		})
		ui.NotifyTaskFailed(task, errorMsg)
		return fmt.Errorf("task failed: %s", errorMsg)
	}

	return nil
}
