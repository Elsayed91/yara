package git

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/Elsayed91/yara/internal/ui"
)

// worktreeKeyLocks serializes FindOrCreateWorktree calls that share the same hash,
// so two goroutines can't both pass the "does it exist" check and race on `git
// worktree add`/branch creation. Keyed (not global) so unrelated tasks in the same
// parallel batch still create their worktrees concurrently.
var worktreeKeyLocks sync.Map // map[string]*sync.Mutex

func lockForWorktreeKey(hash string) *sync.Mutex {
	mu, _ := worktreeKeyLocks.LoadOrStore(hash, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

// isYaraPath reports whether a porcelain path is under .yara/. Callers must pass
// -c core.quotepath=false to git status so non-ASCII paths arrive as raw UTF-8
// instead of C-quoted octal escapes.
func isYaraPath(path string) bool {
	return path == ".yara" || strings.HasPrefix(path, ".yara/")
}

// hasNonYaraChanges returns true if git status porcelain output contains changes
// outside the .yara/ directory. Infrastructure files like .yara/profile.yaml and
// .yara/tasks/ are copied into worktrees by the runner and should not prevent cleanup.
func hasNonYaraChanges(porcelainOutput string) bool {
	for _, line := range strings.Split(porcelainOutput, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Porcelain format: "XY path" or "XY oldPath -> newPath" (renames) — path(s) start at index 3.
		if len(line) < 4 {
			continue
		}
		path := line[3:]
		if oldPath, newPath, isRename := strings.Cut(path, " -> "); isRename {
			// A rename only stays yara-only if BOTH sides are under .yara/ — a rename
			// out of .yara/ into a real file (or vice versa) is a non-yara change.
			if !isYaraPath(oldPath) || !isYaraPath(newPath) {
				return true
			}
			continue
		}
		if !isYaraPath(path) {
			return true
		}
	}
	return false
}

// WorktreeKey generates a deterministic 12-char hex key from content.
// Uses SHA-256 to be stable across runs. For parallel tasks, pass the task title;
// for pipelines, the pipeline name; for sequential loops, the task file path.
func WorktreeKey(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:6]) // 12 hex chars
}

// FindOrCreateWorktree finds an existing worktree for the given key or creates a new one.
// The key is hashed for the directory/branch name; displayName provides a human-readable
// slug suffix. Returns reused=true if an existing worktree was found and validated.
//
// Validation on reuse: the worktree must be on the expected branch and that branch must
// descend from baseBranch. If validation fails, the stale worktree is removed and a
// fresh one is created.
//
// Returns ErrWorktreeLocked if the worktree exists but is locked by a running process.
func FindOrCreateWorktree(key, displayName, baseBranch, worktreeBase, originalDir string) (worktreeDir, branchName string, reused bool, err error) {
	hash := WorktreeKey(key)

	keyMu := lockForWorktreeKey(hash)
	keyMu.Lock()
	defer keyMu.Unlock()

	slug := Slugify(displayName)

	branchName = fmt.Sprintf("yara/wt-%s-%s", hash, slug)
	worktreeDir = filepath.Join(worktreeBase, "wt-"+hash)

	// Check if worktree already exists on disk.
	if info, statErr := os.Lstat(worktreeDir); statErr == nil && info.IsDir() {
		// Refuse to reuse if another process holds the lock.
		if IsWorktreeLocked(worktreeDir) {
			return "", "", false, ErrWorktreeLocked
		}

		// Validate: correct branch and ancestry.
		if validateWorktreeAncestry(worktreeDir, branchName, baseBranch) {
			return worktreeDir, branchName, true, nil
		}

		// Invalid — tear down and recreate.
		ui.LogDebug(fmt.Sprintf("Worktree %s failed validation, recreating", worktreeDir))
		_ = os.RemoveAll(worktreeDir)
		if _, prunErr := RunGit(originalDir, "worktree", "prune"); prunErr != nil {
			return "", "", false, fmt.Errorf("git worktree prune: %w", prunErr)
		}
	}

	// Create the worktree. If the branch already exists — its worktree was removed
	// but the branch kept (after a retryable failure, an unmerged abort, or in
	// --no-merge mode) — attach to it WITHOUT -B so the agent's prior commits
	// survive. `-B` would reset the branch to baseBranch and silently discard them.
	// Only create the branch fresh from baseBranch when it doesn't exist yet.
	if branchExists(originalDir, branchName) {
		if _, gitErr := RunGit(originalDir, "worktree", "add", worktreeDir, branchName); gitErr != nil {
			return "", "", false, fmt.Errorf("git worktree add (existing branch): %w", gitErr)
		}
		return worktreeDir, branchName, true, nil
	}
	if _, gitErr := RunGit(originalDir, "worktree", "add", "-B", branchName, worktreeDir, baseBranch); gitErr != nil {
		return "", "", false, fmt.Errorf("git worktree add: %w", gitErr)
	}

	return worktreeDir, branchName, false, nil
}

// branchExists reports whether a local branch ref exists in the repo at dir.
func branchExists(dir, branch string) bool {
	_, err := RunGit(dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	return err == nil
}

// ErrWorktreeLocked is returned when a worktree is locked by another running process.
var ErrWorktreeLocked = errors.New("worktree is locked by another process")

// validateWorktreeAncestry checks that an existing worktree is on the expected branch
// and that HEAD descends from the expected base branch.
func validateWorktreeAncestry(worktreeDir, expectedBranch, baseBranch string) bool {
	// Check current branch matches.
	currentBranch, err := RunGit(worktreeDir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return false
	}
	if strings.TrimSpace(currentBranch) != expectedBranch {
		return false
	}

	// Check that base branch is an ancestor of HEAD.
	_, err = RunGit(worktreeDir, "merge-base", "--is-ancestor", baseBranch, "HEAD")
	return err == nil
}

// LockWorktree writes a PID lock file into the worktree's .yara/ directory.
// The lock prevents concurrent reuse by another yara process.
func LockWorktree(worktreeDir string) error {
	lockDir := filepath.Join(worktreeDir, ".yara")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		return fmt.Errorf("create lock dir: %w", err)
	}
	lockFile := filepath.Join(lockDir, "lock")
	return os.WriteFile(lockFile, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

// UnlockWorktree removes the PID lock file.
func UnlockWorktree(worktreeDir string) {
	_ = os.Remove(filepath.Join(worktreeDir, ".yara", "lock"))
}

// IsWorktreeLocked returns true if the worktree has a lock file whose PID is still alive.
// Stale locks (dead PIDs) are treated as unlocked.
func IsWorktreeLocked(worktreeDir string) bool {
	lockFile := filepath.Join(worktreeDir, ".yara", "lock")
	data, err := os.ReadFile(lockFile)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return false // corrupt lock file
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// Signal 0 tests whether the process exists without actually signaling it.
	err = process.Signal(syscall.Signal(0))
	if err == nil {
		return true
	}
	// EPERM means process exists but we lack permission to signal it — still locked.
	if errors.Is(err, syscall.EPERM) {
		return true
	}
	// ESRCH or other error — process is dead, lock is stale.
	return false
}

// CleanupAgentWorktree removes a worktree after an agent completes.
// If there are uncommitted changes it leaves the worktree in place and returns leftInPlace=true.
func CleanupAgentWorktree(worktreeDir, branchName, originalDir string) (leftInPlace bool, err error) {
	// Check for uncommitted changes (ignoring .yara/ infrastructure files)
	if _, statErr := os.Lstat(worktreeDir); statErr == nil {
		out, statusErr := RunGit(worktreeDir, "-c", "core.quotepath=false", "status", "--porcelain")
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
