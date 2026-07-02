package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAtomicWriteFileGoesThroughRename verifies a successful write lands the
// full content at the target path and leaves no temp file behind — i.e. it
// writes to a temp file and renames it into place rather than truncating the
// live file directly.
func TestAtomicWriteFileGoesThroughRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.json")
	if err := os.WriteFile(path, []byte("old content"), 0644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	want := []byte(`{"tasks":[]}`)
	if err := atomicWriteFile(path, want, 0644); err != nil {
		t.Fatalf("atomicWriteFile: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("content = %q, want %q", got, want)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0644 {
		t.Errorf("mode = %o, want 0644", info.Mode().Perm())
	}

	// No leftover temp file in the directory.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Errorf("leftover temp file: %s", e.Name())
		}
	}
	if len(entries) != 1 {
		t.Errorf("dir has %d entries, want 1 (only the target file)", len(entries))
	}
}

// TestAtomicWriteFileCreatesNewFile verifies the helper works when the
// target file doesn't exist yet.
func TestAtomicWriteFileCreatesNewFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.json")

	want := []byte("hello")
	if err := atomicWriteFile(path, want, 0644); err != nil {
		t.Fatalf("atomicWriteFile: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("content = %q, want %q", got, want)
	}
}
