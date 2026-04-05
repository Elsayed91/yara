package git

import (
	"os"
	"path/filepath"
	"strings"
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

func TestCreateAgentWorktree(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatalf("GetWorktreeBase: %v", err)
	}

	wtDir, branchName, err := CreateAgentWorktree("test-task", 1, defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatalf("CreateAgentWorktree: %v", err)
	}

	// Branch name format: yara/agent-{num}-{uniqueId}-{slug}
	if !strings.HasPrefix(branchName, "yara/agent-1-") {
		t.Errorf("branch %q doesn't match expected prefix", branchName)
	}
	if !strings.HasSuffix(branchName, "-test-task") {
		t.Errorf("branch %q doesn't end with slug", branchName)
	}

	// Worktree directory should exist
	if _, err := os.Stat(wtDir); err != nil {
		t.Errorf("worktree dir does not exist: %v", err)
	}

	// Worktree dir format: {worktreeBase}/agent-{num}-{uniqueId}
	if !strings.HasPrefix(filepath.Base(wtDir), "agent-1-") {
		t.Errorf("worktree dir %q doesn't match expected format", wtDir)
	}

	// Cleanup
	_, _ = CleanupAgentWorktree(wtDir, branchName, dir)
}

func TestCleanupAgentWorktreeClean(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	worktreeBase, err := GetWorktreeBase(dir)
	if err != nil {
		t.Fatal(err)
	}

	wtDir, branchName, err := CreateAgentWorktree("cleanup-test", 1, defaultBranch, worktreeBase, dir)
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

	wtDir, branchName, err := CreateAgentWorktree("dirty-test", 1, defaultBranch, worktreeBase, dir)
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

	wtDir, branchName, err := CreateAgentWorktree("yara-dirt-test", 1, defaultBranch, worktreeBase, dir)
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
	wtDir, branchName, err := CreateAgentWorktree("list-test", 1, defaultBranch, worktreeBase, dir)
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
	_, _, err = CreateAgentWorktree("all-1", 1, defaultBranch, worktreeBase, dir)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = CreateAgentWorktree("all-2", 2, defaultBranch, worktreeBase, dir)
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

func TestGenerateUniqueId(t *testing.T) {
	id1 := GenerateUniqueID()
	id2 := GenerateUniqueID()

	if id1 == id2 {
		t.Error("expected different IDs")
	}

	// Format: {timestamp}-{6 random chars}
	parts := strings.SplitN(id1, "-", 2)
	if len(parts) != 2 {
		t.Errorf("expected format timestamp-random, got %q", id1)
	}
	if len(parts[1]) != 6 {
		t.Errorf("expected 6 char random suffix, got %d chars", len(parts[1]))
	}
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
