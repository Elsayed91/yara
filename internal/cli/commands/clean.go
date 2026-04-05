package commands

import (
	"fmt"
	"path/filepath"

	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/ui"
)

// RunCleanWorktrees removes agent worktrees.
// If target is empty and all is true, removes all worktrees.
// If target is a specific path/name, removes just that one.
func RunCleanWorktrees(workDir string, target string, all bool) error {
	if all {
		return cleanAllWorktrees(workDir)
	}
	if target == "" {
		return fmt.Errorf("specify a worktree path or use --all")
	}
	return cleanSingleWorktree(workDir, target)
}

func cleanAllWorktrees(workDir string) error {
	wts, err := git.ListWorktrees(workDir)
	if err != nil {
		return fmt.Errorf("list worktrees: %w", err)
	}
	if len(wts) == 0 {
		ui.LogInfo("No worktrees to clean")
		return nil
	}

	if err := git.CleanupAllWorktrees(workDir); err != nil {
		return err
	}
	ui.LogSuccess(fmt.Sprintf("Removed %d worktree(s)", len(wts)))
	return nil
}

func cleanSingleWorktree(workDir, target string) error {
	// Find matching worktree
	wts, err := git.ListWorktrees(workDir)
	if err != nil {
		return fmt.Errorf("list worktrees: %w", err)
	}

	for _, wt := range wts {
		if wt == target || filepath.Base(wt) == target {
			if _, rmErr := git.RunGit(workDir, "worktree", "remove", "-f", wt); rmErr != nil {
				return fmt.Errorf("remove worktree %s: %w", wt, rmErr)
			}
			ui.LogSuccess(fmt.Sprintf("Removed worktree: %s", wt))
			return nil
		}
	}

	return fmt.Errorf("worktree %q not found", target)
}
