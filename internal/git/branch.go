package git

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// Slugify converts text to a URL-safe branch name segment.
// Matches the TS reference: lowercase, replace non-alphanumeric with "-",
// strip leading/trailing "-", truncate to 50 chars.
func Slugify(text string) string {
	re := regexp.MustCompile(`[^a-z0-9]+`)
	s := re.ReplaceAllString(strings.ToLower(text), "-")
	s = strings.Trim(s, "-")
	if len(s) > 50 {
		s = s[:50]
	}
	return s
}

// CreateTaskBranch creates a task branch named yara/<slug> off baseBranch.
// Stashes uncommitted changes, checks out baseBranch, pulls, creates the branch,
// then pops the stash. Matches the TS reference exactly.
func CreateTaskBranch(task, baseBranch, workDir string) (string, error) {
	branchName := "yara/" + Slugify(task)

	// Check for uncommitted changes
	statusOut, err := RunGit(workDir, "status", "--porcelain")
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	stashed := false
	if strings.TrimSpace(statusOut) != "" {
		if _, err := RunGit(workDir, "stash", "push", "-m", "yara-autostash"); err != nil {
			return "", fmt.Errorf("git stash push: %w", err)
		}
		stashed = true
	}

	// Ensure stash is popped even on error
	defer func() {
		if stashed {
			if _, err := RunGit(workDir, "stash", "pop"); err != nil {
				// Stash pop failed (likely merge conflict). Reset the working
				// tree so we don't leave unresolved conflict markers, then drop
				// the stash entry.  The stashed changes are lost, but the repo
				// stays in a usable state.
				fmt.Fprintf(os.Stderr, "yara: stash pop failed (%v), resetting working tree — stashed changes lost\n", err)
				_, _ = RunGit(workDir, "reset", "--hard")
				_, _ = RunGit(workDir, "stash", "drop")
			}
		}
	}()

	// Checkout base branch
	if _, err := RunGit(workDir, "checkout", baseBranch); err != nil {
		return "", fmt.Errorf("git checkout %s: %w", baseBranch, err)
	}

	// Pull (ignore errors)
	_, _ = RunGit(workDir, "pull", "origin", baseBranch)

	// Create new branch or checkout if it already exists
	if _, err := RunGit(workDir, "checkout", "-b", branchName); err != nil {
		// Branch may already exist — try plain checkout
		if _, err2 := RunGit(workDir, "checkout", branchName); err2 != nil {
			return "", fmt.Errorf("create branch %s: %w", branchName, err)
		}
	}

	return branchName, nil
}

// ReturnToBaseBranch checks out baseBranch, ignoring errors.
func ReturnToBaseBranch(baseBranch, workDir string) {
	// Ignore checkout errors — matches TS reference
	_, _ = RunGit(workDir, "checkout", baseBranch)
}

// GetCurrentBranch returns the current branch name, or "" if detached.
func GetCurrentBranch(workDir string) (string, error) {
	out, err := RunGit(workDir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	branch := strings.TrimSpace(out)
	if branch == "HEAD" {
		return "", nil
	}
	return branch, nil
}

// HasCommits returns true if the repo has at least one commit.
func HasCommits(workDir string) bool {
	_, err := RunGit(workDir, "rev-parse", "HEAD")
	return err == nil
}

// GetDefaultBaseBranch returns "main", "master", or the current branch.
// Returns "" if the repo has no commits yet.
func GetDefaultBaseBranch(workDir string) (string, error) {
	if !HasCommits(workDir) {
		return "", nil
	}

	// List local branches
	out, err := RunGit(workDir, "branch", "--format=%(refname:short)")
	if err != nil {
		return "", fmt.Errorf("git branch: %w", err)
	}
	branches := strings.Fields(out)
	for _, b := range branches {
		if b == "main" {
			return "main", nil
		}
	}
	for _, b := range branches {
		if b == "master" {
			return "master", nil
		}
	}

	// Fall back to current branch
	return GetCurrentBranch(workDir)
}

// HasUncommittedChanges returns true if there are uncommitted changes.
func HasUncommittedChanges(workDir string) (bool, error) {
	out, err := RunGit(workDir, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// RunGit executes a git command in workDir and returns stdout.
func RunGit(workDir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = workDir
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("%s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", err
	}
	return string(out), nil
}
