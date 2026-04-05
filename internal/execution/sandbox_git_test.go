package execution

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Elsayed91/yara/internal/git"
)

// initTestRepo creates a temp git repo with an initial commit and returns
// the directory path and the name of the default branch.
func initTestRepo(t *testing.T) (dir, defaultBranch string) {
	t.Helper()
	dir = t.TempDir()

	run := func(args ...string) {
		t.Helper()
		out, err := git.RunGit(dir, args...)
		if err != nil {
			t.Fatalf("git %v: %v (output: %s)", args, err, out)
		}
	}

	run("init")
	run("config", "user.name", "Test User")
	run("config", "user.email", "test@example.com")

	// Create initial commit
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "initial commit")

	// Detect default branch name
	out, err := git.RunGit(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		t.Fatalf("get default branch: %v", err)
	}
	defaultBranch = strings.TrimSpace(out)
	return dir, defaultBranch
}

func TestCommitSandboxChanges_NoFiles(t *testing.T) {
	result := CommitSandboxChanges("/tmp/fake", nil, "/tmp/sandbox", "task", 1, "main")
	if !result.Success {
		t.Error("expected success for empty modified files")
	}
	if result.BranchName != "" {
		t.Errorf("expected empty branch name, got %q", result.BranchName)
	}
	if result.FilesCommitted != 0 {
		t.Errorf("expected 0 files committed, got %d", result.FilesCommitted)
	}
}

func TestCommitSandboxChanges_CommitsFiles(t *testing.T) {
	originalDir, baseBranch := initTestRepo(t)

	// Create a sandbox dir with a modified file
	sandboxDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(sandboxDir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sandboxDir, "src", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := CommitSandboxChanges(
		originalDir,
		[]string{"src/main.go"},
		sandboxDir,
		"test task",
		1,
		baseBranch,
	)

	if !result.Success {
		t.Fatalf("expected success, got error: %s", result.Error)
	}
	if result.FilesCommitted != 1 {
		t.Errorf("expected 1 file committed, got %d", result.FilesCommitted)
	}
	if !strings.HasPrefix(result.BranchName, "yara/agent-1-") {
		t.Errorf("branch name %q doesn't have expected prefix", result.BranchName)
	}
	if !strings.HasSuffix(result.BranchName, "-test-task") {
		t.Errorf("branch name %q doesn't have expected suffix", result.BranchName)
	}

	// Verify we're back on the original branch
	currentBranch, err := git.GetCurrentBranch(originalDir)
	if err != nil {
		t.Fatalf("get current branch: %v", err)
	}
	if currentBranch != baseBranch {
		t.Errorf("expected to be on %q, got %q", baseBranch, currentBranch)
	}

	// Verify the branch exists with the commit
	out, err := git.RunGit(originalDir, "log", result.BranchName, "--oneline", "-1")
	if err != nil {
		t.Fatalf("git log on branch: %v", err)
	}
	if !strings.Contains(out, "feat: test task") {
		t.Errorf("commit message not found in log: %s", out)
	}
}

func TestCommitSandboxChanges_MultipleFiles(t *testing.T) {
	originalDir, baseBranch := initTestRepo(t)

	sandboxDir := t.TempDir()
	files := map[string]string{
		"a.txt":     "file a\n",
		"dir/b.txt": "file b\n",
	}
	for path, content := range files {
		fullPath := filepath.Join(sandboxDir, path)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	modifiedFiles := []string{"a.txt", "dir/b.txt"}
	result := CommitSandboxChanges(originalDir, modifiedFiles, sandboxDir, "multi file", 2, baseBranch)

	if !result.Success {
		t.Fatalf("expected success, got error: %s", result.Error)
	}
	if result.FilesCommitted != 2 {
		t.Errorf("expected 2 files committed, got %d", result.FilesCommitted)
	}
}

func TestCommitSandboxChanges_MissingSandboxFile(t *testing.T) {
	originalDir, baseBranch := initTestRepo(t)
	sandboxDir := t.TempDir()

	// File listed in modifiedFiles but doesn't exist in sandbox — should be skipped
	result := CommitSandboxChanges(
		originalDir,
		[]string{"nonexistent.txt"},
		sandboxDir,
		"missing files",
		1,
		baseBranch,
	)

	// git commit will fail because there's nothing staged
	if result.Success {
		t.Error("expected failure when no files exist in sandbox")
	}
}

func TestCommitSandboxChanges_InvalidBaseBranch(t *testing.T) {
	originalDir, _ := initTestRepo(t)
	sandboxDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(sandboxDir, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := CommitSandboxChanges(originalDir, []string{"f.txt"}, sandboxDir, "task", 1, "nonexistent-branch")
	if result.Success {
		t.Error("expected failure for nonexistent base branch")
	}
	if result.Error == "" {
		t.Error("expected error message")
	}
}

func TestGitMutex_Serializes(t *testing.T) {
	mu := &GitMutex{}
	var order []int
	var wg sync.WaitGroup

	// Use a channel to control execution order
	ready := make(chan struct{})

	wg.Add(2)

	go func() {
		defer wg.Done()
		_ = mu.Acquire(func() error {
			order = append(order, 1)
			close(ready) // signal that first goroutine has the lock
			return nil
		})
	}()

	go func() {
		defer wg.Done()
		<-ready // wait for first goroutine
		_ = mu.Acquire(func() error {
			order = append(order, 2)
			return nil
		})
	}()

	wg.Wait()

	if len(order) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(order))
	}
	if order[0] != 1 || order[1] != 2 {
		t.Errorf("expected order [1, 2], got %v", order)
	}
}

func TestHasSandboxChanges(t *testing.T) {
	tests := []struct {
		name     string
		files    []string
		expected bool
	}{
		{"no files", nil, false},
		{"empty slice", []string{}, false},
		{"one file", []string{"a.txt"}, true},
		{"multiple files", []string{"a.txt", "b.txt"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HasSandboxChanges("/sandbox", "/original", tt.files)
			if got != tt.expected {
				t.Errorf("HasSandboxChanges() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestInitSandboxGit_WithSymlinkedGit(t *testing.T) {
	originalDir, _ := initTestRepo(t)
	sandboxDir := t.TempDir()

	// Symlink .git from original
	if err := os.Symlink(filepath.Join(originalDir, ".git"), filepath.Join(sandboxDir, ".git")); err != nil {
		t.Fatal(err)
	}

	// Should succeed without doing init (because .git exists)
	if err := InitSandboxGit(sandboxDir, originalDir); err != nil {
		t.Fatalf("InitSandboxGit: %v", err)
	}
}

func TestInitSandboxGit_WithoutGit(t *testing.T) {
	originalDir, _ := initTestRepo(t)
	sandboxDir := t.TempDir()

	// No .git in sandbox — should init
	if err := InitSandboxGit(sandboxDir, originalDir); err != nil {
		t.Fatalf("InitSandboxGit: %v", err)
	}

	// Verify git was initialized
	gitDir := filepath.Join(sandboxDir, ".git")
	if _, err := os.Stat(gitDir); err != nil {
		t.Errorf("expected .git to exist after InitSandboxGit")
	}

	// Verify user config was copied
	out, err := git.RunGit(sandboxDir, "config", "user.name")
	if err != nil {
		t.Fatalf("get user.name: %v", err)
	}
	if strings.TrimSpace(out) != "Test User" {
		t.Errorf("user.name = %q, want %q", strings.TrimSpace(out), "Test User")
	}
}

func TestSandboxCommitResult_Fields(t *testing.T) {
	r := SandboxCommitResult{
		Success:        true,
		BranchName:     "yara/agent-1-123-test",
		FilesCommitted: 3,
		Error:          "",
	}
	if !r.Success {
		t.Error("expected success")
	}
	if r.BranchName != "yara/agent-1-123-test" {
		t.Errorf("BranchName = %q, want %q", r.BranchName, "yara/agent-1-123-test")
	}
	if r.FilesCommitted != 3 {
		t.Errorf("FilesCommitted = %d, want 3", r.FilesCommitted)
	}
	if r.Error != "" {
		t.Errorf("Error = %q, want empty", r.Error)
	}
}
