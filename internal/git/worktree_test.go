package git

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestCanUseWorktrees(t *testing.T) {
	dir := initTestRepo(t)
	if !CanUseWorktrees(dir) {
		t.Error("expected CanUseWorktrees=true for normal repo")
	}
}

func TestCanUseWorktreesNoGit(t *testing.T) {
	dir := t.TempDir()
	if CanUseWorktrees(dir) {
		t.Error("expected CanUseWorktrees=false without .git")
	}
}

func TestCanUseWorktreesGitFile(t *testing.T) {
	// Simulate a linked worktree where .git is a file
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /some/path\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if CanUseWorktrees(dir) {
		t.Error("expected CanUseWorktrees=false when .git is a file")
	}
}

func TestGetWorktreeBase(t *testing.T) {
	dir := t.TempDir()
	base, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatalf("GetWorktreeBase: %v", err)
	}
	expected := filepath.Join(dir, ".yara/worktrees")
	if base != expected {
		t.Errorf("base = %q, want %q", base, expected)
	}
	// Directory should have been created
	info, err := os.Stat(base)
	if err != nil {
		t.Fatalf("stat worktree base: %v", err)
	}
	if !info.IsDir() {
		t.Error("expected worktree base to be a directory")
	}
}

func TestWorktreeKey(t *testing.T) {
	k1 := WorktreeKey("task-alpha")
	k2 := WorktreeKey("task-beta")
	k3 := WorktreeKey("task-alpha") // same input

	if k1 == k2 {
		t.Error("different inputs should produce different keys")
	}
	if k1 != k3 {
		t.Error("same input should produce same key")
	}
	if len(k1) != 12 {
		t.Errorf("expected 12-char hex key, got %d chars: %q", len(k1), k1)
	}
}

func TestFindOrCreateWorktree(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatalf("GetWorktreeBase: %v", err)
	}

	wtDir, branchName, reused, err := FindOrCreateWorktree("test-task", "test-task", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatalf("FindOrCreateWorktree: %v", err)
	}
	if reused {
		t.Error("expected reused=false on first creation")
	}

	// Branch name format: yara/wt-{hash}-{slug}
	hash := WorktreeKey("test-task")
	expectedPrefix := "yara/wt-" + hash
	if !strings.HasPrefix(branchName, expectedPrefix) {
		t.Errorf("branch %q doesn't have expected prefix %q", branchName, expectedPrefix)
	}

	// Worktree directory should exist
	if _, err := os.Stat(wtDir); err != nil {
		t.Errorf("worktree dir does not exist: %v", err)
	}

	// Dir format: {worktreeBase}/wt-{hash}
	expectedDirName := "wt-" + hash
	if filepath.Base(wtDir) != expectedDirName {
		t.Errorf("worktree dir base %q != expected %q", filepath.Base(wtDir), expectedDirName)
	}

	// Cleanup
	_, _ = CleanupAgentWorktree(wtDir, branchName, dir)
}

func TestFindOrCreateWorktree_Reuse(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	// First creation.
	wtDir1, branch1, reused1, err := FindOrCreateWorktree("reuse-task", "reuse-task", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}
	if reused1 {
		t.Error("expected reused=false on first call")
	}

	// Second call with same key — should reuse.
	wtDir2, branch2, reused2, err := FindOrCreateWorktree("reuse-task", "reuse-task", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reused2 {
		t.Error("expected reused=true on second call")
	}
	if wtDir1 != wtDir2 {
		t.Errorf("worktree dirs differ: %q vs %q", wtDir1, wtDir2)
	}
	if branch1 != branch2 {
		t.Errorf("branch names differ: %q vs %q", branch1, branch2)
	}

	// Cleanup
	_, _ = CleanupAgentWorktree(wtDir1, branch1, dir)
}

// TestFindOrCreateWorktree_PreservesBranchAfterCleanup reproduces the data-loss
// path: a task's worktree is removed (after a retryable failure, or in --no-merge
// mode) while its branch with commits is kept. On the next run the same task title
// resolves to the same branch — FindOrCreateWorktree must REATTACH to it, not reset
// it with `worktree add -B` and discard the agent's commits.
func TestFindOrCreateWorktree_PreservesBranchAfterCleanup(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)
	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Run 1: create worktree, agent commits work.
	wtDir, branch, _, err := FindOrCreateWorktree("ship-feature", "ship-feature", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}
	writeAndStage(t, wtDir, "feature.txt", "agent work\n")
	gitCmd(t, wtDir, "commit", "-m", "agent: implement feature")
	wantSHA, err := RunGit(dir, "rev-parse", branch)
	if err != nil {
		t.Fatal(err)
	}
	wantSHA = strings.TrimSpace(wantSHA)

	// Cleanup removes the worktree dir but keeps the branch (the failure / --no-merge path).
	if _, err := CleanupAgentWorktree(wtDir, branch, dir); err != nil {
		t.Fatal(err)
	}

	// Run 2 (continuation): same task title -> same branch. Commits must survive.
	wtDir2, branch2, _, err := FindOrCreateWorktree("ship-feature", "ship-feature", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}
	if branch2 != branch {
		t.Fatalf("branch changed across runs: %q vs %q", branch2, branch)
	}
	gotSHA, err := RunGit(dir, "rev-parse", branch2)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(gotSHA) != wantSHA {
		t.Fatalf("branch was reset, agent commit lost: HEAD %s, want %s", strings.TrimSpace(gotSHA), wantSHA)
	}
	if _, err := os.Stat(filepath.Join(wtDir2, "feature.txt")); err != nil {
		t.Errorf("agent work missing from recreated worktree: %v", err)
	}
}

func TestFindOrCreateWorktree_DifferentKeysGetDifferentWorktrees(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	wtDir1, branch1, _, err := FindOrCreateWorktree("task-a", "task-a", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}
	wtDir2, branch2, _, err := FindOrCreateWorktree("task-b", "task-b", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}

	if wtDir1 == wtDir2 {
		t.Error("different keys should produce different worktree dirs")
	}
	if branch1 == branch2 {
		t.Error("different keys should produce different branches")
	}

	_, _ = CleanupAgentWorktree(wtDir1, branch1, dir)
	_, _ = CleanupAgentWorktree(wtDir2, branch2, dir)
}

func TestCleanupAgentWorktreeClean(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	wtDir, branchName, _, err := FindOrCreateWorktree("cleanup-test", "cleanup-test", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}

	leftInPlace, err := CleanupAgentWorktree(wtDir, branchName, dir)
	if err != nil {
		t.Fatalf("CleanupAgentWorktree: %v", err)
	}
	if leftInPlace {
		t.Error("expected leftInPlace=false for clean worktree")
	}
}

func TestCleanupAgentWorktreeDirty(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	wtDir, branchName, _, err := FindOrCreateWorktree("dirty-test", "dirty-test", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}

	// Create uncommitted changes in the worktree
	if err := os.WriteFile(filepath.Join(wtDir, "dirty.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	leftInPlace, err := CleanupAgentWorktree(wtDir, branchName, dir)
	if err != nil {
		t.Fatalf("CleanupAgentWorktree: %v", err)
	}
	if !leftInPlace {
		t.Error("expected leftInPlace=true for dirty worktree")
	}

	// Force cleanup for test cleanup
	_, _ = RunGit(dir, "worktree", "remove", "-f", wtDir)
}

func TestCleanupAgentWorktreeYaraOnlyDirt(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	wtDir, branchName, _, err := FindOrCreateWorktree("yara-dirt-test", "yara-dirt-test", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}

	// Create only .yara/ infrastructure files (as the runner does)
	yaraDir := filepath.Join(wtDir, ".yara", "tasks")
	if err := os.MkdirAll(yaraDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yaraDir, "test.yaml"), []byte("task: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	leftInPlace, err := CleanupAgentWorktree(wtDir, branchName, dir)
	if err != nil {
		t.Fatalf("CleanupAgentWorktree: %v", err)
	}
	if leftInPlace {
		t.Error("expected leftInPlace=false when only .yara/ files are dirty")
		// Force cleanup
		_, _ = RunGit(dir, "worktree", "remove", "-f", wtDir)
	}
}

func TestListWorktrees(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	// No worktrees initially
	wts, err := ListWorktrees(dir)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	if len(wts) != 0 {
		t.Errorf("expected 0 worktrees, got %d", len(wts))
	}

	// Create one
	wtDir, branchName, _, err := FindOrCreateWorktree("list-test", "list-test", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}

	wts, err = ListWorktrees(dir)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	if len(wts) != 1 {
		t.Errorf("expected 1 worktree, got %d", len(wts))
	}

	// Cleanup
	_, _ = CleanupAgentWorktree(wtDir, branchName, dir)
}

func TestCleanupAllWorktrees(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Create two worktrees
	_, _, _, err = FindOrCreateWorktree("all-1", "all-1", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = FindOrCreateWorktree("all-2", "all-2", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}

	// Cleanup all
	if err := CleanupAllWorktrees(dir); err != nil {
		t.Fatalf("CleanupAllWorktrees: %v", err)
	}

	wts, err := ListWorktrees(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(wts) != 0 {
		t.Errorf("expected 0 worktrees after cleanup, got %d", len(wts))
	}
}

func TestLockUnlock(t *testing.T) {
	dir := t.TempDir()

	// Not locked initially.
	if IsWorktreeLocked(dir) {
		t.Error("expected unlocked initially")
	}

	// Lock.
	if err := LockWorktree(dir); err != nil {
		t.Fatalf("LockWorktree: %v", err)
	}

	// Now locked (our own PID).
	if !IsWorktreeLocked(dir) {
		t.Error("expected locked after LockWorktree")
	}

	// Unlock.
	UnlockWorktree(dir)
	if IsWorktreeLocked(dir) {
		t.Error("expected unlocked after UnlockWorktree")
	}
}

func TestIsWorktreeLocked_StalePID(t *testing.T) {
	dir := t.TempDir()
	lockDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Write a PID that almost certainly doesn't exist (max PID).
	if err := os.WriteFile(filepath.Join(lockDir, "lock"), []byte("999999999"), 0o644); err != nil {
		t.Fatal(err)
	}

	if IsWorktreeLocked(dir) {
		t.Error("expected stale PID to be treated as unlocked")
	}
}

// TestHasNonYaraChanges_RenameOutOfYara reproduces the data-loss bug: a rename
// from a .yara/ path to a real file must NOT be treated as yara-only, since the
// naive `path := line[3:]` parsing sees ".yara/old -> newfile.go" and the
// ".yara/" prefix on the OLD path makes the whole line look ignorable.
func TestHasNonYaraChanges_RenameOutOfYara(t *testing.T) {
	if !hasNonYaraChanges("R  .yara/old -> newfile.go\n") {
		t.Error("rename from .yara/ to a real file must count as a non-yara change")
	}
	if !hasNonYaraChanges("R  newfile.go -> .yara/old\n") {
		t.Error("rename from a real file into .yara/ must count as a non-yara change")
	}
	if hasNonYaraChanges("R  .yara/old -> .yara/new\n") {
		t.Error("rename entirely within .yara/ should not count as a non-yara change")
	}
}

// TestCleanupAgentWorktree_RenameOutOfYaraSurvives is the end-to-end regression
// for the same bug: renaming a file out of .yara/ (uncommitted) must leave the
// worktree in place instead of being force-removed, and the renamed file must
// still exist afterward.
func TestCleanupAgentWorktree_RenameOutOfYaraSurvives(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	wtDir, branchName, _, err := FindOrCreateWorktree("rename-test", "rename-test", defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}

	// Seed a committed .yara/ file, then rename it out to a real source file
	// (uncommitted) — mirrors an agent moving generated content out of .yara/.
	yaraDir := filepath.Join(wtDir, ".yara")
	if err := os.MkdirAll(yaraDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(yaraDir, "old")
	if err := os.WriteFile(oldPath, []byte("content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, wtDir, "add", ".yara/old")
	gitCmd(t, wtDir, "commit", "-m", "seed .yara/old")
	gitCmd(t, wtDir, "mv", ".yara/old", "newfile.go")

	leftInPlace, err := CleanupAgentWorktree(wtDir, branchName, dir)
	if err != nil {
		t.Fatalf("CleanupAgentWorktree: %v", err)
	}
	if !leftInPlace {
		t.Fatal("expected leftInPlace=true for a rename out of .yara/")
	}
	if _, err := os.Stat(filepath.Join(wtDir, "newfile.go")); err != nil {
		t.Errorf("renamed file must survive cleanup: %v", err)
	}

	// Force cleanup for test hygiene.
	_, _ = RunGit(dir, "worktree", "remove", "-f", wtDir)
}

// TestFindOrCreateWorktree_ConcurrentSameKey reproduces the race between two
// goroutines calling FindOrCreateWorktree with the same key at the same time:
// without serialization both can pass the "does it exist" check and race on
// `git worktree add`, producing a random "fatal: cannot lock ref". Both calls
// must succeed and agree on the same worktree/branch.
func TestFindOrCreateWorktree_ConcurrentSameKey(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	results := make([]struct {
		wtDir, branch string
		err           error
	}, 2)

	for i := range results {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			wtDir, branch, _, err := FindOrCreateWorktree("concurrent-task", "concurrent-task", defaultBranch, worktreeBase, dir)
			results[idx].wtDir, results[idx].branch, results[idx].err = wtDir, branch, err
		}(i)
	}
	wg.Wait()

	for i, r := range results {
		if r.err != nil {
			t.Fatalf("goroutine %d: FindOrCreateWorktree failed: %v", i, r.err)
		}
	}
	if results[0].wtDir != results[1].wtDir {
		t.Errorf("worktree dirs differ: %q vs %q", results[0].wtDir, results[1].wtDir)
	}
	if results[0].branch != results[1].branch {
		t.Errorf("branches differ: %q vs %q", results[0].branch, results[1].branch)
	}

	_, _ = CleanupAgentWorktree(results[0].wtDir, results[0].branch, dir)
}

func TestHasNonYaraChanges(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect bool
	}{
		{"empty", "", false},
		{"only .yara untracked", "?? .yara/\n", false},
		{"only .yara file", "?? .yara/progress.txt\n", false},
		{"only .yara tasks", "?? .yara/tasks/e2e_test.yaml\n", false},
		{"real code file", "?? hello.go\n", true},
		{"modified tracked file", " M main.go\n", true},
		{".yara plus code", "?? .yara/\n?? hello.go\n", true},
		{"multiple .yara only", "?? .yara/progress.txt\n?? .yara/tasks/foo.yaml\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hasNonYaraChanges(tt.input)
			if got != tt.expect {
				t.Errorf("hasNonYaraChanges(%q) = %v, want %v", tt.input, got, tt.expect)
			}
		})
	}
}
