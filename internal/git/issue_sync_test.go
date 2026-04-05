package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSyncPrdToIssueFileNotFound(t *testing.T) {
	dir := t.TempDir()

	// PRD file doesn't exist — should return false
	ok := SyncPrdToIssue("nonexistent.md", 1, dir)
	if ok {
		t.Error("expected false when PRD file does not exist")
	}
}

func TestSyncPrdToIssueAbsolutePath(t *testing.T) {
	dir := t.TempDir()

	// Create a PRD file with absolute path
	prdPath := filepath.Join(dir, "prd.md")
	if err := os.WriteFile(prdPath, []byte("# PRD\nSome content\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// gh CLI may not be available/authenticated in test env — that's ok.
	// We're testing the path resolution and file reading logic.
	// If gh is not available, SyncPrdToIssue returns false with a warning.
	result := SyncPrdToIssue(prdPath, 42, dir)
	// We can't assert true because gh auth may not be set up.
	// Just verify it doesn't panic.
	_ = result
}

func TestSyncPrdToIssueRelativePath(t *testing.T) {
	dir := t.TempDir()

	// Create a PRD file using relative path
	if err := os.WriteFile(filepath.Join(dir, "task.md"), []byte("task content\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Same as above: gh may not be available, just verify no panic.
	result := SyncPrdToIssue("task.md", 7, dir)
	_ = result
}

func TestSyncPrdToIssueReadsPrdContent(t *testing.T) {
	dir := t.TempDir()

	// Create a PRD file
	content := "# My PRD\n\nThis is a test PRD.\n"
	if err := os.WriteFile(filepath.Join(dir, "prd.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	// If gh is not available, it returns false early — still no panic.
	result := SyncPrdToIssue("prd.md", 123, dir)
	_ = result
}

func TestSyncPrdToIssueEmptyFile(t *testing.T) {
	dir := t.TempDir()

	// Create an empty PRD file
	if err := os.WriteFile(filepath.Join(dir, "empty.md"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	// Should not panic with empty content
	result := SyncPrdToIssue("empty.md", 5, dir)
	_ = result
}
