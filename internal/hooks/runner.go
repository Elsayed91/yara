package hooks

import (
	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/tasks"
)

// Config holds the resolved hook configuration for a task.
type Config struct {
	PreTask        []string
	PostTask       []string
	OnFailure      OnFailure
	MaxFixAttempts int
	Timeout        int
	SkipHooks      bool
}

// ResolveConfig merges global (profile + loop config) and per-task hooks.
// Per-task hooks override global. SkipHooks disables everything.
func ResolveConfig(globalHooks config.HooksConfig, loopHooks tasks.HooksConfig, taskHooks *tasks.TaskHooks, skipHooks bool) Config {
	cfg := Config{
		SkipHooks: skipHooks,
	}
	if skipHooks {
		return cfg
	}

	// Start with profile-level hooks
	cfg.PreTask = globalHooks.PreTask
	cfg.PostTask = globalHooks.PostTask
	cfg.Timeout = globalHooks.Timeout
	cfg.MaxFixAttempts = globalHooks.MaxFixAttempts
	if globalHooks.OnFailure != "" {
		cfg.OnFailure = OnFailure(globalHooks.OnFailure)
	}

	// Loop-level hooks override profile-level
	if len(loopHooks.PreTask) > 0 {
		cfg.PreTask = loopHooks.PreTask
	}
	if len(loopHooks.PostTask) > 0 {
		cfg.PostTask = loopHooks.PostTask
	}
	if loopHooks.OnFailure != "" {
		cfg.OnFailure = OnFailure(loopHooks.OnFailure)
	}
	if loopHooks.MaxFixAttempts > 0 {
		cfg.MaxFixAttempts = loopHooks.MaxFixAttempts
	}
	if loopHooks.Timeout > 0 {
		cfg.Timeout = loopHooks.Timeout
	}

	// Per-task hooks override everything
	if taskHooks != nil {
		if len(taskHooks.PreTask) > 0 {
			cfg.PreTask = taskHooks.PreTask
		}
		if len(taskHooks.PostTask) > 0 {
			cfg.PostTask = taskHooks.PostTask
		}
		if taskHooks.OnFailure != "" {
			cfg.OnFailure = OnFailure(taskHooks.OnFailure)
		}
	}

	// Defaults
	if cfg.MaxFixAttempts <= 0 {
		cfg.MaxFixAttempts = 3
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 300
	}

	return cfg
}

// ResolveLoopHooks extracts the loop-level hook lists (pre_loop, post_loop, on_merge)
// by merging profile and loop config. Returns the merged config.HooksConfig.
func ResolveLoopHooks(profileHooks config.HooksConfig, loopHooks tasks.HooksConfig) config.HooksConfig {
	resolved := profileHooks

	if len(loopHooks.PreLoop) > 0 {
		resolved.PreLoop = loopHooks.PreLoop
	}
	if len(loopHooks.PostLoop) > 0 {
		resolved.PostLoop = loopHooks.PostLoop
	}
	if len(loopHooks.OnMerge) > 0 {
		resolved.OnMerge = loopHooks.OnMerge
	}
	if len(loopHooks.PreTask) > 0 {
		resolved.PreTask = loopHooks.PreTask
	}
	if len(loopHooks.PostTask) > 0 {
		resolved.PostTask = loopHooks.PostTask
	}
	if loopHooks.OnFailure != "" {
		resolved.OnFailure = loopHooks.OnFailure
	}
	if loopHooks.MaxFixAttempts > 0 {
		resolved.MaxFixAttempts = loopHooks.MaxFixAttempts
	}
	if loopHooks.Timeout > 0 {
		resolved.Timeout = loopHooks.Timeout
	}

	return resolved
}
