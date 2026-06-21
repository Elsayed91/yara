package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Elsayed91/yara/internal/config"
)

// TestRunLoop_ReturnsErrorInsteadOfOsExit verifies that RunLoop returns errors
// for validation failures rather than calling os.Exit(1).
//
// Bug: RunLoop calls os.Exit(1) in several validation branches despite having
// an error return type. This makes the function untestable and inconsistent
// with the codebase convention of returning errors.

func TestRunLoop_NoTaskFile_ReturnsError(t *testing.T) {
	dir := t.TempDir()
	opts := config.DefaultRuntimeOptions()
	opts.TaskFile = ""
	opts.GitHubRepo = ""

	err := RunLoop(dir, opts)
	if err == nil {
		t.Fatal("expected error when no task file specified, got nil (os.Exit was likely called)")
	}
}

func TestRunLoop_MissingTaskFile_ReturnsError(t *testing.T) {
	dir := t.TempDir()
	opts := config.DefaultRuntimeOptions()
	opts.TaskFile = filepath.Join(dir, "nonexistent.yaml")

	err := RunLoop(dir, opts)
	if err == nil {
		t.Fatal("expected error for nonexistent task file, got nil (os.Exit was likely called)")
	}
}

func TestRunLoop_TaskFileExistence_CheckedBeforeTypeDetection(t *testing.T) {
	// When a task file doesn't exist, we should get a clear "not found" error,
	// not a confusing error from trying to parse a nonexistent file.
	dir := t.TempDir()
	opts := config.DefaultRuntimeOptions()
	opts.TaskFile = filepath.Join(dir, "missing.yaml")

	err := RunLoop(dir, opts)
	if err == nil {
		t.Fatal("expected error for missing task file")
	}
}

func TestRunLoop_FolderTaskSource_Detected(t *testing.T) {
	// A directory should be detected as a folder task source without
	// a redundant second os.Stat call.
	dir := t.TempDir()
	tasksDir := filepath.Join(dir, "my-tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}

	opts := config.DefaultRuntimeOptions()
	opts.TaskFile = tasksDir

	// This will fail later (no engine available, etc.) but it should NOT
	// os.Exit or fail with "file not found" for a valid directory.
	err := RunLoop(dir, opts)
	if err == nil {
		return // passed further validation, fine
	}
	// Should not be a task-file "not found" error for a directory that exists.
	// (Match the specific message — the engine-availability error also contains
	// "CLI not found" when the engine binary isn't installed, e.g. in CI.)
	if contains(err.Error(), "task file not found") {
		t.Errorf("valid directory reported as not found: %v", err)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
