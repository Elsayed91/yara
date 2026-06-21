package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestAddToGitignore_ReturnsErrorOnWriteFailure verifies that addToGitignore
// returns an error when it cannot write the .gitignore file.
//
// Bug: the old implementation discarded os.WriteFile errors, so a write failure
// (permissions, disk full) was silently ignored — .yara/ would never be
// gitignored and sensitive config (webhook URLs) could leak into version control.
func TestAddToGitignore_ReturnsErrorOnWriteFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission-based test not reliable on Windows")
	}

	dir := t.TempDir()

	// Make the directory read-only so .gitignore cannot be created/written.
	gitignorePath := filepath.Join(dir, ".gitignore")
	// Create a .gitignore that does NOT contain .yara/ so the function tries to write.
	if err := os.WriteFile(gitignorePath, []byte("node_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Now make the file read-only to force write failure.
	if err := os.Chmod(gitignorePath, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(gitignorePath, 0o644) // restore for cleanup
	})

	err := addToGitignore(dir)
	if err == nil {
		t.Fatal("expected error when .gitignore is not writable, got nil")
	}
}

// TestAddToGitignore_ReturnsErrorOnCreateFailure verifies the error path when
// .gitignore doesn't exist and cannot be created.
func TestAddToGitignore_ReturnsErrorOnCreateFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission-based test not reliable on Windows")
	}

	dir := t.TempDir()

	// Make directory read-only so .gitignore cannot be created.
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o755) // restore for cleanup
	})

	err := addToGitignore(dir)
	if err == nil {
		t.Fatal("expected error when directory is read-only, got nil")
	}
}

// TestAddToGitignore_SuccessCreatesFile verifies the happy path still works.
func TestAddToGitignore_SuccessCreatesFile(t *testing.T) {
	dir := t.TempDir()

	err := addToGitignore(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("failed to read .gitignore: %v", err)
	}
	if !strings.Contains(string(data), ".yara/") {
		t.Errorf(".gitignore missing .yara/ entry, got: %q", string(data))
	}
}

// TestAddToGitignore_SuccessAppendsToExisting verifies appending to an existing .gitignore.
func TestAddToGitignore_SuccessAppendsToExisting(t *testing.T) {
	dir := t.TempDir()
	gitignorePath := filepath.Join(dir, ".gitignore")

	if err := os.WriteFile(gitignorePath, []byte("node_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := addToGitignore(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(gitignorePath)
	if err != nil {
		t.Fatalf("failed to read .gitignore: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "node_modules/") {
		t.Error("existing entry was lost")
	}
	if !strings.Contains(content, ".yara/") {
		t.Error(".yara/ entry not appended")
	}
}

// TestInitConfig_ReturnsErrorOnGitignoreFailure verifies that InitConfig
// propagates the error from addToGitignore.
func TestInitConfig_ReturnsErrorOnGitignoreFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission-based test not reliable on Windows")
	}

	dir := t.TempDir()

	// Create a read-only .gitignore without .yara/ to force write failure.
	gitignorePath := filepath.Join(dir, ".gitignore")
	if err := os.WriteFile(gitignorePath, []byte("node_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(gitignorePath, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(gitignorePath, 0o644)
	})

	_, err := InitConfig(dir)
	if err == nil {
		t.Fatal("expected InitConfig to return error when .gitignore write fails")
	}
	if !strings.Contains(err.Error(), "gitignore") {
		t.Errorf("error should mention gitignore, got: %v", err)
	}
}
