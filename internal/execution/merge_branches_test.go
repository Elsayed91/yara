package execution

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Elsayed91/yara/internal/engine"
)

// --- Helpers for merge branch tests ---

// initMergeTestRepo creates a git repo with an initial commit and returns (dir, baseBranch).
func initMergeTestRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := initParallelTestRepo(t)
	baseBranch := getParallelDefaultBranch(t, dir)
	return dir, baseBranch
}

// mergeGitCmd runs a git command in dir and returns trimmed stdout.
func mergeGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %s (%v)", strings.Join(args, " "), out, err)
	}
	return strings.TrimSpace(string(out))
}

// createTestBranch creates a branch from baseBranch with a single file change,
// then checks baseBranch back out.
func createTestBranch(t *testing.T, dir, baseBranch, branchName, fileName, content string) {
	t.Helper()
	mergeGitCmd(t, dir, "checkout", baseBranch)
	mergeGitCmd(t, dir, "checkout", "-b", branchName)
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	mergeGitCmd(t, dir, "add", fileName)
	mergeGitCmd(t, dir, "commit", "-m", fmt.Sprintf("changes on %s", branchName))
	mergeGitCmd(t, dir, "checkout", baseBranch)
}

// mergeBranchExists returns true if a local branch exists.
func mergeBranchExists(t *testing.T, dir, branchName string) bool {
	t.Helper()
	cmd := exec.Command("git", "branch", "--list", branchName)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git branch --list: %v", err)
	}
	return strings.TrimSpace(string(out)) != ""
}

// fileExistsOnBranch returns true if fileName is tracked on the given branch.
func fileExistsOnBranch(t *testing.T, dir, branch, fileName string) bool {
	t.Helper()
	cmd := exec.Command("git", "show", branch+":"+fileName)
	cmd.Dir = dir
	return cmd.Run() == nil
}

// --- Tests for mergeCompletedBranches ---

func TestMergeCompletedBranches_EmptyBranches(t *testing.T) {
	dir, baseBranch := initMergeTestRepo(t)
	mockEng := newParMockEngine(&engine.AIResult{Success: true})

	// Should return immediately without panic for nil and empty slices.
	mergeCompletedBranches(nil, baseBranch, mockEng, dir, "", nil)
	mergeCompletedBranches([]string{}, baseBranch, mockEng, dir, "", nil)

	// Engine should never have been called.
	if calls := mockEng.callCount.Load(); calls != 0 {
		t.Errorf("engine called %d times, want 0", calls)
	}
}

func TestMergeCompletedBranches_SingleCleanMerge(t *testing.T) {
	dir, baseBranch := initMergeTestRepo(t)
	createTestBranch(t, dir, baseBranch, "feature-1", "feature1.txt", "feature 1\n")

	mockEng := newParMockEngine(&engine.AIResult{Success: true})
	mergeCompletedBranches([]string{"feature-1"}, baseBranch, mockEng, dir, "", nil)

	// Branch should be deleted after successful merge.
	if mergeBranchExists(t, dir, "feature-1") {
		t.Error("feature-1 should have been deleted after merge")
	}

	// File should exist on base branch.
	if !fileExistsOnBranch(t, dir, baseBranch, "feature1.txt") {
		t.Error("feature1.txt should exist on base branch after merge")
	}
}

func TestMergeCompletedBranches_MultipleCleanMerges(t *testing.T) {
	dir, baseBranch := initMergeTestRepo(t)
	createTestBranch(t, dir, baseBranch, "feat-a", "a.txt", "a\n")
	createTestBranch(t, dir, baseBranch, "feat-b", "b.txt", "b\n")
	createTestBranch(t, dir, baseBranch, "feat-c", "c.txt", "c\n")

	mockEng := newParMockEngine(&engine.AIResult{Success: true})
	mergeCompletedBranches(
		[]string{"feat-a", "feat-b", "feat-c"},
		baseBranch, mockEng, dir, "", nil,
	)

	// All branches should be deleted.
	for _, b := range []string{"feat-a", "feat-b", "feat-c"} {
		if mergeBranchExists(t, dir, b) {
			t.Errorf("branch %s should have been deleted", b)
		}
	}

	// All files should exist on base branch.
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		if !fileExistsOnBranch(t, dir, baseBranch, f) {
			t.Errorf("%s should exist on base branch", f)
		}
	}
}

func TestMergeCompletedBranches_ConflictBranchPreserved(t *testing.T) {
	dir, baseBranch := initMergeTestRepo(t)

	// Two branches modify the same file — the second merge will conflict.
	createTestBranch(t, dir, baseBranch, "branch-a", "README.md", "branch a version\n")
	createTestBranch(t, dir, baseBranch, "branch-b", "README.md", "branch b version\n")

	// Mock engine returns success but doesn't resolve files on disk, so
	// ResolveConflictsWithAI will see remaining conflicts and return false.
	mockEng := newParMockEngine(&engine.AIResult{Success: true})
	mergeCompletedBranches(
		[]string{"branch-a", "branch-b"},
		baseBranch, mockEng, dir, "", nil,
	)

	// First branch should merge cleanly and be deleted.
	if mergeBranchExists(t, dir, "branch-a") {
		t.Error("branch-a should have been deleted (merged cleanly)")
	}

	// Second branch should be preserved (conflict resolution failed).
	if !mergeBranchExists(t, dir, "branch-b") {
		t.Error("branch-b should have been preserved (unresolved conflict)")
	}
}

func TestMergeCompletedBranches_MixedResults(t *testing.T) {
	dir, baseBranch := initMergeTestRepo(t)

	// branch-clean: new file (no conflict).
	createTestBranch(t, dir, baseBranch, "branch-clean", "clean.txt", "clean\n")
	// branch-conflict-1: modifies README.md.
	createTestBranch(t, dir, baseBranch, "branch-conflict-1", "README.md", "version 1\n")
	// branch-conflict-2: also modifies README.md differently.
	createTestBranch(t, dir, baseBranch, "branch-conflict-2", "README.md", "version 2\n")

	// Conflict scores:
	//   branch-clean:      0 (no overlap)
	//   branch-conflict-1: 1 (overlaps with conflict-2 on README.md)
	//   branch-conflict-2: 1 (overlaps with conflict-1 on README.md)
	// Sorted order: branch-clean, branch-conflict-1, branch-conflict-2.
	// branch-conflict-2 will conflict because conflict-1 modifies README.md first.

	mockEng := newParMockEngine(&engine.AIResult{Success: true})
	mergeCompletedBranches(
		[]string{"branch-clean", "branch-conflict-1", "branch-conflict-2"},
		baseBranch, mockEng, dir, "", nil,
	)

	// Clean branches should be merged and deleted.
	if mergeBranchExists(t, dir, "branch-clean") {
		t.Error("branch-clean should have been deleted")
	}
	if mergeBranchExists(t, dir, "branch-conflict-1") {
		t.Error("branch-conflict-1 should have been deleted")
	}

	// Conflicting branch should be preserved.
	if !mergeBranchExists(t, dir, "branch-conflict-2") {
		t.Error("branch-conflict-2 should have been preserved")
	}

	// Clean file and conflict-1's change should be on base.
	if !fileExistsOnBranch(t, dir, baseBranch, "clean.txt") {
		t.Error("clean.txt should exist on base branch")
	}
}

func TestMergeCompletedBranches_NonexistentBranch(t *testing.T) {
	dir, baseBranch := initMergeTestRepo(t)
	// Also create a valid branch to ensure partial success still works.
	createTestBranch(t, dir, baseBranch, "valid-branch", "valid.txt", "valid\n")

	mockEng := newParMockEngine(&engine.AIResult{Success: true})
	mergeCompletedBranches(
		[]string{"nonexistent-branch", "valid-branch"},
		baseBranch, mockEng, dir, "", nil,
	)

	// Valid branch should still merge and be deleted.
	if mergeBranchExists(t, dir, "valid-branch") {
		t.Error("valid-branch should have been deleted after merge")
	}
	if !fileExistsOnBranch(t, dir, baseBranch, "valid.txt") {
		t.Error("valid.txt should exist on base branch")
	}
}

func TestMergeCompletedBranches_LeavesOnTargetBranch(t *testing.T) {
	dir, baseBranch := initMergeTestRepo(t)
	createTestBranch(t, dir, baseBranch, "merge-branch", "merged.txt", "merged\n")

	mockEng := newParMockEngine(&engine.AIResult{Success: true})
	mergeCompletedBranches([]string{"merge-branch"}, baseBranch, mockEng, dir, "", nil)

	// After merge, HEAD should be on the target branch.
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("get current branch: %v", err)
	}
	current := strings.TrimSpace(string(out))
	if current != baseBranch {
		t.Errorf("current branch = %q, want %q", current, baseBranch)
	}
}
