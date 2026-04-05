package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCommand(t *testing.T) {
	// Test a simple command that should succeed
	stdout, exitCode, _ := runCommand(".", "echo", "hello")
	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d", exitCode)
	}
	if strings.TrimSpace(stdout) != "hello" {
		t.Errorf("expected %q, got %q", "hello", strings.TrimSpace(stdout))
	}
}

func TestRunCommandFailure(t *testing.T) {
	// Test a command that fails
	_, exitCode, _ := runCommand(".", "git", "log", "--oneline", "-1")
	// This may fail in some CI environments, so just verify we get an exit code
	_ = exitCode
}

func TestRunCommandNonexistent(t *testing.T) {
	// Test a nonexistent command
	_, exitCode, stderr := runCommand(".", "nonexistent-command-xyz-123")
	if exitCode != 1 {
		t.Errorf("expected exit code 1 for nonexistent command, got %d", exitCode)
	}
	if stderr == "" {
		t.Error("expected non-empty stderr for nonexistent command")
	}
}

func TestRunCommandStderr(t *testing.T) {
	// Test that stderr is captured for failing commands
	_, exitCode, stderr := runCommand(".", "git", "checkout", "nonexistent-branch-xyz-999")
	if exitCode == 0 {
		t.Skip("command unexpectedly succeeded")
	}
	if stderr == "" {
		t.Error("expected stderr to be captured for failed git command")
	}
}

func TestPushBranchNoRemote(t *testing.T) {
	dir := initTestRepo(t)

	// No remote configured, push should fail
	ok := PushBranch("main", dir)
	if ok {
		t.Error("expected PushBranch to fail with no remote")
	}
}

func TestPushBranchWithRemote(t *testing.T) {
	// Create a bare repo as remote
	bareDir := t.TempDir()
	cmd := exec.Command("git", "init", "--bare")
	cmd.Dir = bareDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %s", out)
	}

	// Create a working repo and add the bare as remote
	dir := initTestRepo(t)
	gitCmd(t, dir, "remote", "add", "origin", bareDir)

	// Get the default branch name
	defaultBranch := getDefaultBranch(t, dir)

	// Push should succeed
	ok := PushBranch(defaultBranch, dir)
	if !ok {
		t.Error("expected PushBranch to succeed with valid remote")
	}
}

func TestGetOriginURLNoRemote(t *testing.T) {
	dir := initTestRepo(t)

	url := GetOriginURL(dir)
	if url != "" {
		t.Errorf("expected empty string, got %q", url)
	}
}

func TestGetOriginURLWithRemote(t *testing.T) {
	dir := initTestRepo(t)
	gitCmd(t, dir, "remote", "add", "origin", "https://github.com/example/repo.git")

	url := GetOriginURL(dir)
	if url != "https://github.com/example/repo.git" {
		t.Errorf("expected %q, got %q", "https://github.com/example/repo.git", url)
	}
}

func TestGetOriginURLInvalidDir(t *testing.T) {
	url := GetOriginURL("/nonexistent-dir-xyz")
	if url != "" {
		t.Errorf("expected empty string for invalid dir, got %q", url)
	}
}

func TestCreatePullRequestPushFails(t *testing.T) {
	dir := initTestRepo(t)

	// No remote, push will fail, so CreatePullRequest should return ""
	url := CreatePullRequest("main", "main", "Test PR", "Body", false, dir)
	if url != "" {
		t.Errorf("expected empty string when push fails, got %q", url)
	}
}

func TestCreatePullRequestArgs(t *testing.T) {
	// Set up a repo with a bare remote so push succeeds
	bareDir := t.TempDir()
	cmd := exec.Command("git", "init", "--bare")
	cmd.Dir = bareDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %s", out)
	}

	dir := initTestRepo(t)
	gitCmd(t, dir, "remote", "add", "origin", bareDir)
	defaultBranch := getDefaultBranch(t, dir)

	// Create a feature branch
	gitCmd(t, dir, "checkout", "-b", "feature")
	writeAndStage(t, dir, "feature.go", "package main\n")
	gitCmd(t, dir, "commit", "-m", "add feature")

	// CreatePullRequest will push successfully but gh is not available in test
	// so it should return "" (gh fails)
	url := CreatePullRequest("feature", defaultBranch, "Test PR", "Test body", false, dir)
	// gh CLI likely not configured for this test repo, expect empty
	if url != "" {
		t.Logf("CreatePullRequest returned URL (gh may be available): %s", url)
	}
}

func TestCreatePullRequestDraftFlag(t *testing.T) {
	// Verify that draft flag doesn't cause crashes even when gh is unavailable
	bareDir := t.TempDir()
	cmd := exec.Command("git", "init", "--bare")
	cmd.Dir = bareDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %s", out)
	}

	dir := initTestRepo(t)
	gitCmd(t, dir, "remote", "add", "origin", bareDir)
	defaultBranch := getDefaultBranch(t, dir)

	gitCmd(t, dir, "checkout", "-b", "draft-feature")
	writeAndStage(t, dir, "draft.go", "package main\n")
	gitCmd(t, dir, "commit", "-m", "draft feature")

	// Should not panic with draft=true
	url := CreatePullRequest("draft-feature", defaultBranch, "Draft PR", "Draft body", true, dir)
	if url != "" {
		t.Logf("CreatePullRequest with draft returned URL: %s", url)
	}
}

func TestIsGhAvailable(t *testing.T) {
	// Just test that it doesn't panic — actual result depends on environment
	result := IsGhAvailable()
	_ = result // We just check it runs without panicking
}

// TestPushBranchIntegration tests the full push flow with a local bare remote.
func TestPushBranchIntegration(t *testing.T) {
	// Create a bare repo to act as "origin"
	bareDir := t.TempDir()
	cmd := exec.Command("git", "init", "--bare")
	cmd.Dir = bareDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %s", out)
	}

	dir := initTestRepo(t)
	gitCmd(t, dir, "remote", "add", "origin", bareDir)
	defaultBranch := getDefaultBranch(t, dir)

	// Push main
	ok := PushBranch(defaultBranch, dir)
	if !ok {
		t.Fatal("PushBranch failed for default branch")
	}

	// Create a feature branch, add commit, push it
	gitCmd(t, dir, "checkout", "-b", "test-feature")
	if err := os.WriteFile(filepath.Join(dir, "new.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", "new.go")
	gitCmd(t, dir, "commit", "-m", "add new.go")

	ok = PushBranch("test-feature", dir)
	if !ok {
		t.Error("PushBranch failed for feature branch")
	}

	// Verify the branch exists in the bare repo
	cmd = exec.Command("git", "branch", "--list", "test-feature")
	cmd.Dir = bareDir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git branch in bare: %v", err)
	}
	if !strings.Contains(string(out), "test-feature") {
		t.Error("expected test-feature branch in bare repo")
	}
}
