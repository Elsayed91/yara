package execution

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/ui"
)

// GitMutex serializes git operations across sandbox agents.
// Prevents race conditions when multiple agents commit through shared .git.
type GitMutex struct {
	mu sync.Mutex
}

// Acquire holds the mutex for the duration of fn.
func (gm *GitMutex) Acquire(fn func() error) error {
	gm.mu.Lock()
	defer gm.mu.Unlock()
	return fn()
}

var gitMutex = &GitMutex{}

// SandboxCommitResult is the result of committing sandbox changes to a branch.
type SandboxCommitResult struct {
	Success        bool
	BranchName     string
	FilesCommitted int
	Error          string
}

// CommitSandboxChanges commits changes from a sandbox to a new branch in the original repo.
//
// This:
//  1. Creates a new branch from the base branch
//  2. Copies modified files from sandbox to original
//  3. Stages and commits the changes
//  4. Returns to the original branch
func CommitSandboxChanges(originalDir string, modifiedFiles []string, sandboxDir, taskName string, agentNum int, baseBranch string) SandboxCommitResult {
	if len(modifiedFiles) == 0 {
		return SandboxCommitResult{
			Success:        true,
			BranchName:     "",
			FilesCommitted: 0,
		}
	}

	uniqueID := git.GenerateUniqueID()
	branchName := fmt.Sprintf("yara/agent-%d-%s-%s", agentNum, uniqueID, git.Slugify(taskName))

	var result SandboxCommitResult

	// Serialize git operations to prevent race conditions
	err := gitMutex.Acquire(func() error {
		// Save current branch
		currentBranch, err := git.GetCurrentBranch(originalDir)
		if err != nil {
			return fmt.Errorf("get current branch: %w", err)
		}

		// Create and checkout new branch from base
		if _, err := git.RunGit(originalDir, "checkout", "-B", branchName, baseBranch); err != nil {
			return fmt.Errorf("checkout -B %s %s: %w", branchName, baseBranch, err)
		}

		// Copy modified files from sandbox to original
		for _, relPath := range modifiedFiles {
			sandboxPath := filepath.Join(sandboxDir, relPath)
			originalPath := filepath.Join(originalDir, relPath)

			if _, err := os.Stat(sandboxPath); err == nil {
				parentDir := filepath.Dir(originalPath)
				if err := os.MkdirAll(parentDir, 0o755); err != nil {
					return fmt.Errorf("mkdir %s: %w", parentDir, err)
				}

				// Read from sandbox and write to original
				content, err := os.ReadFile(sandboxPath)
				if err != nil {
					return fmt.Errorf("read %s: %w", sandboxPath, err)
				}
				if err := os.WriteFile(originalPath, content, 0o644); err != nil {
					return fmt.Errorf("write %s: %w", originalPath, err)
				}
			}
		}

		// Stage all modified files
		addArgs := append([]string{"add"}, modifiedFiles...)
		if _, err := git.RunGit(originalDir, addArgs...); err != nil {
			return fmt.Errorf("git add: %w", err)
		}

		// Commit
		commitMessage := fmt.Sprintf("feat: %s\n\nAutomated commit by Yara agent %d", taskName, agentNum)
		if _, err := git.RunGit(originalDir, "commit", "-m", commitMessage); err != nil {
			return fmt.Errorf("git commit: %w", err)
		}

		ui.LogDebug(fmt.Sprintf("Agent %d: Committed %d files to %s", agentNum, len(modifiedFiles), branchName))

		// Return to original branch
		if currentBranch != "" {
			if _, err := git.RunGit(originalDir, "checkout", currentBranch); err != nil {
				return fmt.Errorf("checkout %s: %w", currentBranch, err)
			}
		}

		result = SandboxCommitResult{
			Success:        true,
			BranchName:     branchName,
			FilesCommitted: len(modifiedFiles),
		}
		return nil
	})

	if err != nil {
		// Try to return to a safe state
		branches, branchErr := git.RunGit(originalDir, "branch", "--show-current")
		if branchErr == nil && branches != baseBranch {
			_, _ = git.RunGit(originalDir, "checkout", baseBranch)
		}

		return SandboxCommitResult{
			Success:        false,
			BranchName:     branchName,
			FilesCommitted: 0,
			Error:          err.Error(),
		}
	}

	return result
}

// HasSandboxChanges checks if there are uncommitted changes in a sandbox.
// Since sandboxes don't have proper git, we check if any files were modified compared to original.
func HasSandboxChanges(sandboxDir, originalDir string, modifiedFiles []string) bool {
	return len(modifiedFiles) > 0
}

// InitSandboxGit initializes git configuration in sandbox (if needed).
// This is mainly for agents that require git to be present.
func InitSandboxGit(sandboxDir, originalDir string) error {
	// The .git directory should already be symlinked from CreateSandbox.
	// This function is here for any additional git setup needed.

	gitDir := filepath.Join(sandboxDir, ".git")
	if _, err := os.Stat(gitDir); err != nil {
		// If .git wasn't symlinked, create a minimal git init
		if _, err := git.RunGit(sandboxDir, "init"); err != nil {
			return fmt.Errorf("git init: %w", err)
		}

		// Copy user config from original if available
		userName, err := git.RunGit(originalDir, "config", "user.name")
		if err == nil && userName != "" {
			_, _ = git.RunGit(sandboxDir, "config", "user.name", userName)
		}

		userEmail, err := git.RunGit(originalDir, "config", "user.email")
		if err == nil && userEmail != "" {
			_, _ = git.RunGit(sandboxDir, "config", "user.email", userEmail)
		}
	}

	return nil
}
