package ui

import "github.com/Elsayed91/yara/internal/config"

// BuildActiveSettings returns a list of active setting labels for display
// in the spinner. Shows settings like [dry-run], [parallel], etc.
func BuildActiveSettings(options config.RuntimeOptions) []string {
	var activeSettings []string

	if options.DryRun {
		activeSettings = append(activeSettings, "dry-run")
	}
	if options.Worktree {
		activeSettings = append(activeSettings, "worktree")
	}
	if options.BranchPerTask {
		activeSettings = append(activeSettings, "branch")
	}
	if options.CreatePR {
		activeSettings = append(activeSettings, "pr")
	}
	if options.Parallel {
		activeSettings = append(activeSettings, "parallel")
	}
	if !options.AutoCommit {
		activeSettings = append(activeSettings, "no-commit")
	}

	return activeSettings
}
