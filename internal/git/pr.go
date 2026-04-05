package git

import (
	"os/exec"
	"strings"
)

// runCommand executes an arbitrary command in workDir and returns stdout, exit code, and stderr.
func runCommand(workDir, command string, args ...string) (stdout string, exitCode int, stderr string) {
	cmd := exec.Command(command, args...)
	cmd.Dir = workDir
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return string(out), exitErr.ExitCode(), strings.TrimSpace(string(exitErr.Stderr))
		}
		return "", 1, err.Error()
	}
	return string(out), 0, ""
}

// PushBranch pushes a branch to origin with --set-upstream.
func PushBranch(branch, workDir string) bool {
	_, err := RunGit(workDir, "push", "origin", branch, "--set-upstream")
	return err == nil
}

// CreatePullRequest creates a pull request using the gh CLI.
// Pushes the branch first, then runs gh pr create.
// Returns the PR URL on success, or empty string on failure.
func CreatePullRequest(branch, baseBranch, title, body string, draft bool, workDir string) string {
	// Push branch first
	if !PushBranch(branch, workDir) {
		return ""
	}

	// Build gh pr create command args
	args := []string{
		"pr", "create",
		"--base", baseBranch,
		"--head", branch,
		"--title", title,
		"--body", body,
	}

	if draft {
		args = append(args, "--draft")
	}

	// Execute gh CLI
	stdout, exitCode, _ := runCommand(workDir, "gh", args...)

	if exitCode != 0 {
		return ""
	}

	// Return the PR URL (gh outputs the URL on success)
	result := strings.TrimSpace(stdout)
	if result == "" {
		return ""
	}
	return result
}

// IsGhAvailable checks if gh CLI is available and authenticated.
func IsGhAvailable() bool {
	_, exitCode, _ := runCommand(".", "gh", "auth", "status")
	return exitCode == 0
}

// GetOriginURL returns the remote URL for origin, or empty string if not found.
func GetOriginURL(workDir string) string {
	out, err := RunGit(workDir, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	result := strings.TrimSpace(out)
	if result == "" {
		return ""
	}
	return result
}
