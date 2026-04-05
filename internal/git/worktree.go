package git

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Elsayed91/yara/internal/ui"
)

// hasNonYaraChanges returns true if git status porcelain output contains changes
// outside the .yara/ directory. Infrastructure files like .yara/profile.yaml and
// .yara/tasks/ are copied into worktrees by the runner and should not prevent cleanup.
func hasNonYaraChanges(porcelainOutput string) bool {
	for _, line := range strings.Split(porcelainOutput, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Porcelain format: "XY path" or "XY path -> path" — file path starts at index 3
		if len(line) < 4 {
			continue
		}
		path := line[3:]
		if !strings.HasPrefix(path, ".yara/") && path != ".yara" {
			return true
		}
	}
	return false
}

// GenerateUniqueID returns a timestamp-random suffix to prevent branch collisions.
// Matches the TS reference: `${Date.now()}-${Math.random().toString(36).substring(2, 8)}`
func GenerateUniqueID() string {
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	const chars = "0123456789abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, 6)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return ts + "-" + string(b)
}

// CreateAgentWorktree creates a git worktree for parallel agent execution.
// Branch name: yara/agent-{agentNum}-{uniqueId}-{slug}
// Worktree dir: {worktreeBase}/agent-{agentNum}-{uniqueId}
func CreateAgentWorktree(taskName string, agentNum int, baseBranch, worktreeBase, originalDir string) (worktreeDir, branchName string, err error) {
	uniqueId := GenerateUniqueID()
	branchName = fmt.Sprintf("yara/agent-%d-%s-%s", agentNum, uniqueId, Slugify(taskName))
	worktreeDir = filepath.Join(worktreeBase, fmt.Sprintf("agent-%d-%s", agentNum, uniqueId))

	// Remove existing worktree dir if any (from previous failed runs)
	if _, statErr := os.Lstat(worktreeDir); statErr == nil {
		if rmErr := os.RemoveAll(worktreeDir); rmErr != nil {
			return "", "", fmt.Errorf("remove old worktree dir: %w", rmErr)
		}
		// Prune stale worktrees after removing directory
		if _, prunErr := RunGit(originalDir, "worktree", "prune"); prunErr != nil {
			return "", "", fmt.Errorf("git worktree prune: %w", prunErr)
		}
	}

	// Use atomic -B flag to create/reset branch in one operation
	if _, gitErr := RunGit(originalDir, "worktree", "add", "-B", branchName, worktreeDir, baseBranch); gitErr != nil {
		return "", "", fmt.Errorf("git worktree add: %w", gitErr)
	}

	return worktreeDir, branchName, nil
}

// CleanupAgentWorktree removes a worktree after an agent completes.
// If there are uncommitted changes it leaves the worktree in place and returns leftInPlace=true.
func CleanupAgentWorktree(worktreeDir, branchName, originalDir string) (leftInPlace bool, err error) {
	// Check for uncommitted changes (ignoring .yara/ infrastructure files)
	if _, statErr := os.Lstat(worktreeDir); statErr == nil {
		out, statusErr := RunGit(worktreeDir, "status", "--porcelain")
		if statusErr == nil && hasNonYaraChanges(out) {
			// Leave worktree in place due to uncommitted changes
			return true, nil
		}
	}

	// Remove the worktree
	if _, rmErr := RunGit(originalDir, "worktree", "remove", "-f", worktreeDir); rmErr != nil {
		ui.LogDebug(fmt.Sprintf("Failed to remove worktree %s: %s", worktreeDir, rmErr))
	}

	// Don't delete branch — it may have commits we want to keep/PR
	return false, nil
}

// CanUseWorktrees returns true if git worktrees are usable for this repo.
// Returns false if .git does not exist or is a file/symlink (linked worktree).
func CanUseWorktrees(workDir string) bool {
	gitPath := filepath.Join(workDir, ".git")
	info, err := os.Lstat(gitPath)
	if err != nil {
		return false
	}
	// If .git is a file or symlink, nested worktrees can fail
	if info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	return true
}

// GetWorktreeBase returns the .yara/worktrees directory, creating it if needed.
func GetWorktreeBase(workDir string) (string, error) {
	worktreeBase := filepath.Join(workDir, ".yara/worktrees")
	if err := os.MkdirAll(worktreeBase, 0o755); err != nil {
		return "", fmt.Errorf("create worktree base: %w", err)
	}
	return worktreeBase, nil
}

// ListWorktrees returns paths of all yar-managed worktrees in workDir.
func ListWorktrees(workDir string) ([]string, error) {
	out, err := RunGit(workDir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}

	var worktrees []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "worktree ") && strings.Contains(line, ".yara/worktrees") {
			path := strings.TrimPrefix(line, "worktree ")
			worktrees = append(worktrees, path)
		}
	}
	return worktrees, nil
}

// CleanupAllWorktrees removes all yar-managed worktrees and prunes stale entries.
func CleanupAllWorktrees(workDir string) error {
	worktrees, err := ListWorktrees(workDir)
	if err != nil {
		return err
	}

	for _, wt := range worktrees {
		if _, rmErr := RunGit(workDir, "worktree", "remove", "-f", wt); rmErr != nil {
			ui.LogDebug(fmt.Sprintf("Failed to remove worktree %s: %s", wt, rmErr))
		}
	}

	// Prune any stale worktrees
	_, _ = RunGit(workDir, "worktree", "prune")
	return nil
}
