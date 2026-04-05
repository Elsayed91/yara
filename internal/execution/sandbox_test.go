package execution

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDefaultSymlinkDirs(t *testing.T) {
	expected := []string{
		"node_modules", ".git", ".yara", "vendor", ".venv", "venv",
		"__pycache__", ".pnpm-store", ".yarn", ".cache",
	}
	if len(DefaultSymlinkDirs) != len(expected) {
		t.Fatalf("DefaultSymlinkDirs length = %d, want %d", len(DefaultSymlinkDirs), len(expected))
	}
	for i, v := range expected {
		if DefaultSymlinkDirs[i] != v {
			t.Errorf("DefaultSymlinkDirs[%d] = %q, want %q", i, DefaultSymlinkDirs[i], v)
		}
	}
}

func TestGetSandboxBase(t *testing.T) {
	dir := t.TempDir()
	base, err := GetSandboxBase(dir)
	if err != nil {
		t.Fatalf("GetSandboxBase: %v", err)
	}
	want := filepath.Join(dir, ".yara/sandboxes")
	if base != want {
		t.Errorf("GetSandboxBase = %q, want %q", base, want)
	}
	// Directory should exist
	info, err := os.Stat(base)
	if err != nil {
		t.Fatalf("sandbox base dir does not exist: %v", err)
	}
	if !info.IsDir() {
		t.Errorf("sandbox base is not a directory")
	}
}

func TestGetSandboxBase_AlreadyExists(t *testing.T) {
	dir := t.TempDir()
	expected := filepath.Join(dir, ".yara/sandboxes")
	if err := os.MkdirAll(expected, 0o755); err != nil {
		t.Fatal(err)
	}
	base, err := GetSandboxBase(dir)
	if err != nil {
		t.Fatalf("GetSandboxBase: %v", err)
	}
	if base != expected {
		t.Errorf("GetSandboxBase = %q, want %q", base, expected)
	}
}

func TestRmRF_NonExistent(t *testing.T) {
	err := RmRF(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Errorf("RmRF on non-existent path should not error, got: %v", err)
	}
}

func TestRmRF_File(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RmRF(f); err != nil {
		t.Fatalf("RmRF: %v", err)
	}
	if _, err := os.Stat(f); !os.IsNotExist(err) {
		t.Errorf("file should be removed")
	}
}

func TestRmRF_Directory(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b", "c")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "a")
	if err := RmRF(target); err != nil {
		t.Fatalf("RmRF: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("directory should be removed")
	}
}

// setupTestProject creates a temporary project directory with various file types
// for testing sandbox operations.
func setupTestProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	// Create directories that should be symlinked
	for _, d := range []string{"node_modules", ".git", "vendor"} {
		p := filepath.Join(dir, d)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		// Put a file inside so we can verify the symlink works
		if err := os.WriteFile(filepath.Join(p, "marker.txt"), []byte(d), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Create source directories that should be copied
	srcDir := filepath.Join(dir, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create top-level files
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Test"), 0o644); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestCreateSandbox_Basic(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-1")

	result, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatalf("CreateSandbox: %v", err)
	}

	if result.SandboxDir != sandboxDir {
		t.Errorf("SandboxDir = %q, want %q", result.SandboxDir, sandboxDir)
	}
	if result.SymlinksCreated == 0 {
		t.Error("expected some symlinks to be created")
	}
	if result.FilesCopied == 0 {
		t.Error("expected some files to be copied")
	}

	// Verify symlinked dirs are symlinks
	for _, d := range []string{"node_modules", ".git", "vendor"} {
		p := filepath.Join(sandboxDir, d)
		info, err := os.Lstat(p)
		if err != nil {
			t.Errorf("expected %s to exist in sandbox: %v", d, err)
			continue
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("expected %s to be a symlink", d)
		}
		// Verify symlink target resolves
		target, err := os.Readlink(p)
		if err != nil {
			t.Errorf("Readlink(%s): %v", d, err)
			continue
		}
		expectedTarget := filepath.Join(originalDir, d)
		if target != expectedTarget {
			t.Errorf("symlink target for %s = %q, want %q", d, target, expectedTarget)
		}
	}

	// Verify copied directories are NOT symlinks
	srcPath := filepath.Join(sandboxDir, "src")
	info, err := os.Lstat(srcPath)
	if err != nil {
		t.Fatalf("src dir should exist: %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Error("src should be a copy, not a symlink")
	}

	// Verify file content was copied
	data, err := os.ReadFile(filepath.Join(sandboxDir, "src", "main.go"))
	if err != nil {
		t.Fatalf("read copied file: %v", err)
	}
	if string(data) != "package main" {
		t.Errorf("copied file content = %q, want %q", string(data), "package main")
	}
}

func TestCreateSandbox_CustomSymlinkDirs(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-custom")

	// Only symlink .git, copy everything else
	result, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    2,
		SymlinkDirs: []string{".git"},
	})
	if err != nil {
		t.Fatalf("CreateSandbox: %v", err)
	}

	// .git should be symlinked
	info, err := os.Lstat(filepath.Join(sandboxDir, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Error(".git should be a symlink")
	}

	// node_modules should be copied (not in custom symlink list)
	info, err = os.Lstat(filepath.Join(sandboxDir, "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Error("node_modules should be a copy when not in symlink list")
	}

	if result.SymlinksCreated != 1 {
		t.Errorf("SymlinksCreated = %d, want 1", result.SymlinksCreated)
	}
}

func TestCreateSandbox_CleansUpOnFailure(t *testing.T) {
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-fail")

	// Use a non-existent original dir to trigger failure
	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: "/nonexistent/path/that/does/not/exist",
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err == nil {
		t.Fatal("expected error for non-existent original dir")
	}

	// Sandbox should be cleaned up
	if _, statErr := os.Stat(sandboxDir); !os.IsNotExist(statErr) {
		t.Error("sandbox dir should be cleaned up after failure")
	}
}

func TestCreateSandbox_OverwritesExisting(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-overwrite")

	// Create sandbox dir with some content
	if err := os.MkdirAll(sandboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sandboxDir, "old.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	// CreateSandbox should remove the old content
	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatalf("CreateSandbox: %v", err)
	}

	// Old file should be gone
	if _, err := os.Stat(filepath.Join(sandboxDir, "old.txt")); !os.IsNotExist(err) {
		t.Error("old.txt should have been removed")
	}
}

func TestCreateSandbox_HandlesSymlinksInOriginal(t *testing.T) {
	dir := t.TempDir()

	// Create a real directory and a symlink to it
	realDir := filepath.Join(dir, "real-target")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "data.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	originalDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(originalDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a symlink in the project directory
	if err := os.Symlink(realDir, filepath.Join(originalDir, "linked-dir")); err != nil {
		t.Fatal(err)
	}

	// Also create a regular file
	if err := os.WriteFile(filepath.Join(originalDir, "file.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	sandboxDir := filepath.Join(dir, "sandbox")
	result, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
		SymlinkDirs: []string{}, // Don't symlink anything by default
	})
	if err != nil {
		t.Fatalf("CreateSandbox: %v", err)
	}

	// The original symlink should be preserved as a symlink in the sandbox
	info, err := os.Lstat(filepath.Join(sandboxDir, "linked-dir"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Error("linked-dir should be a symlink in sandbox")
	}

	if result.SymlinksCreated < 1 {
		t.Errorf("expected at least 1 symlink for the existing symlink, got %d", result.SymlinksCreated)
	}
}

func TestCreateSandbox_SkipsBrokenSymlinks(t *testing.T) {
	dir := t.TempDir()

	originalDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(originalDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a broken symlink
	if err := os.Symlink("/nonexistent/target", filepath.Join(originalDir, "broken-link")); err != nil {
		t.Fatal(err)
	}

	// Also create a regular file so sandbox creation does something
	if err := os.WriteFile(filepath.Join(originalDir, "good.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	sandboxDir := filepath.Join(dir, "sandbox")
	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
		SymlinkDirs: []string{},
	})
	if err != nil {
		t.Fatalf("CreateSandbox should succeed despite broken symlink: %v", err)
	}

	// Broken symlink should not exist in sandbox
	if _, err := os.Lstat(filepath.Join(sandboxDir, "broken-link")); !os.IsNotExist(err) {
		t.Error("broken symlink should be skipped")
	}

	// Good file should be copied
	if _, err := os.Stat(filepath.Join(sandboxDir, "good.txt")); err != nil {
		t.Error("good.txt should exist in sandbox")
	}
}

func TestVerifySandboxIsolation(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-verify")

	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatalf("CreateSandbox: %v", err)
	}

	if !VerifySandboxIsolation(sandboxDir, DefaultSymlinkDirs) {
		t.Error("VerifySandboxIsolation should return true for a valid sandbox")
	}
}

func TestVerifySandboxIsolation_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	if !VerifySandboxIsolation(dir, DefaultSymlinkDirs) {
		t.Error("should return true for empty dir (none of the symlink dirs exist)")
	}
}

func TestGetModifiedFiles_NoChanges(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-nomod")

	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatal(err)
	}

	modified, err := GetModifiedFiles(sandboxDir, originalDir, nil)
	if err != nil {
		t.Fatalf("GetModifiedFiles: %v", err)
	}
	if len(modified) != 0 {
		t.Errorf("expected no modified files, got %v", modified)
	}
}

func TestGetModifiedFiles_ModifiedFile(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-mod")

	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Modify a file in the sandbox (change content and touch to update mtime)
	modFile := filepath.Join(sandboxDir, "src", "main.go")
	if err := os.WriteFile(modFile, []byte("package main\n// modified"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Ensure mtime differs
	future := time.Now().Add(1 * time.Hour)
	if err := os.Chtimes(modFile, future, future); err != nil {
		t.Fatal(err)
	}

	modified, err := GetModifiedFiles(sandboxDir, originalDir, nil)
	if err != nil {
		t.Fatalf("GetModifiedFiles: %v", err)
	}

	found := false
	for _, m := range modified {
		if m == filepath.Join("src", "main.go") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected src/main.go in modified files, got %v", modified)
	}
}

func TestGetModifiedFiles_NewFile(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-new")

	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Add a new file in the sandbox
	newFile := filepath.Join(sandboxDir, "src", "new_file.go")
	if err := os.WriteFile(newFile, []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}

	modified, err := GetModifiedFiles(sandboxDir, originalDir, nil)
	if err != nil {
		t.Fatalf("GetModifiedFiles: %v", err)
	}

	found := false
	for _, m := range modified {
		if m == filepath.Join("src", "new_file.go") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected src/new_file.go in modified files, got %v", modified)
	}
}

func TestGetModifiedFiles_SkipsSymlinkedDirs(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-skip")

	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Symlinked dirs like node_modules, .git, vendor should be skipped
	modified, err := GetModifiedFiles(sandboxDir, originalDir, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, m := range modified {
		topLevel, _, _ := strings.Cut(m, string(filepath.Separator))
		for _, d := range DefaultSymlinkDirs {
			if topLevel == d {
				t.Errorf("modified files should not include entries from symlinked dir %q: %s", d, m)
			}
		}
	}
}

func TestSyncSandboxToOriginal(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-sync")

	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Modify a file in the sandbox
	modFile := filepath.Join(sandboxDir, "go.mod")
	newContent := "module test\n\ngo 1.23"
	if err := os.WriteFile(modFile, []byte(newContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Sync back
	synced, err := SyncSandboxToOriginal(sandboxDir, originalDir, []string{"go.mod"})
	if err != nil {
		t.Fatalf("SyncSandboxToOriginal: %v", err)
	}
	if synced != 1 {
		t.Errorf("synced = %d, want 1", synced)
	}

	// Verify original has the new content
	data, err := os.ReadFile(filepath.Join(originalDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != newContent {
		t.Errorf("synced content = %q, want %q", string(data), newContent)
	}
}

func TestSyncSandboxToOriginal_NewFile(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-sync-new")

	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create a new file in a new subdirectory
	newDir := filepath.Join(sandboxDir, "src", "newpkg")
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "new.go"), []byte("package newpkg"), 0o644); err != nil {
		t.Fatal(err)
	}

	relPath := filepath.Join("src", "newpkg", "new.go")
	synced, err := SyncSandboxToOriginal(sandboxDir, originalDir, []string{relPath})
	if err != nil {
		t.Fatalf("SyncSandboxToOriginal: %v", err)
	}
	if synced != 1 {
		t.Errorf("synced = %d, want 1", synced)
	}

	// Verify file was created in original
	data, err := os.ReadFile(filepath.Join(originalDir, relPath))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "package newpkg" {
		t.Errorf("synced content = %q, want %q", string(data), "package newpkg")
	}
}

func TestSyncSandboxToOriginal_SkipsMissing(t *testing.T) {
	originalDir := setupTestProject(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox-sync-skip")

	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Try to sync a file that doesn't exist in sandbox
	synced, err := SyncSandboxToOriginal(sandboxDir, originalDir, []string{"nonexistent.txt"})
	if err != nil {
		t.Fatalf("SyncSandboxToOriginal: %v", err)
	}
	if synced != 0 {
		t.Errorf("synced = %d, want 0", synced)
	}
}

func TestCleanupSandbox(t *testing.T) {
	dir := t.TempDir()
	sandboxDir := filepath.Join(dir, "sandbox-cleanup")
	if err := os.MkdirAll(filepath.Join(sandboxDir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sandboxDir, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := CleanupSandbox(sandboxDir); err != nil {
		t.Fatalf("CleanupSandbox: %v", err)
	}

	if _, err := os.Stat(sandboxDir); !os.IsNotExist(err) {
		t.Error("sandbox should be removed after cleanup")
	}
}

func TestCleanupSandbox_NonExistent(t *testing.T) {
	if err := CleanupSandbox(filepath.Join(t.TempDir(), "nope")); err != nil {
		t.Errorf("CleanupSandbox on non-existent should not error: %v", err)
	}
}

func TestCreateSandbox_PreservesTimestamps(t *testing.T) {
	dir := t.TempDir()
	originalDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(filepath.Join(originalDir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a file with a specific timestamp
	f := filepath.Join(originalDir, "src", "app.go")
	if err := os.WriteFile(f, []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	pastTime := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	if err := os.Chtimes(f, pastTime, pastTime); err != nil {
		t.Fatal(err)
	}

	sandboxDir := filepath.Join(dir, "sandbox")
	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
		SymlinkDirs: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Verify timestamp was preserved
	info, err := os.Stat(filepath.Join(sandboxDir, "src", "app.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(pastTime) {
		t.Errorf("mtime = %v, want %v", info.ModTime(), pastTime)
	}
}

func TestCopyDirRecursive(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source")
	dst := filepath.Join(dir, "dest")

	// Create nested structure
	if err := os.MkdirAll(filepath.Join(src, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "root.txt"), []byte("root"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a", "mid.txt"), []byte("mid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a", "b", "deep.txt"), []byte("deep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := copyDirRecursive(src, dst); err != nil {
		t.Fatalf("copyDirRecursive: %v", err)
	}

	// Verify all files exist with correct content
	for _, tc := range []struct {
		path    string
		content string
	}{
		{"root.txt", "root"},
		{filepath.Join("a", "mid.txt"), "mid"},
		{filepath.Join("a", "b", "deep.txt"), "deep"},
	} {
		data, err := os.ReadFile(filepath.Join(dst, tc.path))
		if err != nil {
			t.Errorf("read %s: %v", tc.path, err)
			continue
		}
		if string(data) != tc.content {
			t.Errorf("%s content = %q, want %q", tc.path, string(data), tc.content)
		}
	}
}

func TestCopyDirRecursive_WithSymlinks(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source")
	dst := filepath.Join(dir, "dest")

	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a file and a symlink to it
	if err := os.WriteFile(filepath.Join(src, "target.txt"), []byte("target"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(src, "link.txt")); err != nil {
		t.Fatal(err)
	}

	if err := copyDirRecursive(src, dst); err != nil {
		t.Fatalf("copyDirRecursive: %v", err)
	}

	// Verify symlink is preserved
	info, err := os.Lstat(filepath.Join(dst, "link.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Error("link.txt should be a symlink")
	}
	target, err := os.Readlink(filepath.Join(dst, "link.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if target != "target.txt" {
		t.Errorf("symlink target = %q, want %q", target, "target.txt")
	}
}

func TestGetModifiedFiles_MultipleChanges(t *testing.T) {
	dir := t.TempDir()
	originalDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(filepath.Join(originalDir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(originalDir, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(originalDir, "src", "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(originalDir, "c.txt"), []byte("c"), 0o644); err != nil {
		t.Fatal(err)
	}

	sandboxDir := filepath.Join(dir, "sandbox")
	_, err := CreateSandbox(SandboxOptions{
		OriginalDir: originalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    1,
		SymlinkDirs: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Modify two files and add a new one
	future := time.Now().Add(1 * time.Hour)
	if err := os.WriteFile(filepath.Join(sandboxDir, "a.txt"), []byte("modified-a"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(filepath.Join(sandboxDir, "a.txt"), future, future)

	if err := os.WriteFile(filepath.Join(sandboxDir, "src", "b.txt"), []byte("modified-b"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(filepath.Join(sandboxDir, "src", "b.txt"), future, future)

	if err := os.WriteFile(filepath.Join(sandboxDir, "new.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	modified, err := GetModifiedFiles(sandboxDir, originalDir, []string{})
	if err != nil {
		t.Fatal(err)
	}

	sort.Strings(modified)
	expected := []string{"a.txt", "new.txt", filepath.Join("src", "b.txt")}
	sort.Strings(expected)

	if len(modified) != len(expected) {
		t.Fatalf("modified = %v, want %v", modified, expected)
	}
	for i, m := range modified {
		if m != expected[i] {
			t.Errorf("modified[%d] = %q, want %q", i, m, expected[i])
		}
	}
}

func TestIsLockError(t *testing.T) {
	if !isLockError(syscall.EBUSY) {
		t.Error("EBUSY should be a lock error")
	}
	if !isLockError(syscall.EPERM) {
		t.Error("EPERM should be a lock error")
	}
	if !isLockError(syscall.ENOTEMPTY) {
		t.Error("ENOTEMPTY should be a lock error")
	}
	if isLockError(os.ErrNotExist) {
		t.Error("ErrNotExist should not be a lock error")
	}
}
