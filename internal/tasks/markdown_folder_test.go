package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeTempFolder creates a temp directory with markdown files and returns the folder path.
func writeTempFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write temp file %s: %v", name, err)
		}
	}
	return dir
}

func TestFolderGetAllTasks(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"alpha.md": "- [ ] Task A1\n- [x] Done A\n- [ ] Task A2\n",
		"beta.md":  "- [ ] Task B1\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}

	if len(tasks) != 3 {
		t.Fatalf("got %d tasks, want 3", len(tasks))
	}

	// Tasks from alpha.md come first (alphabetical order).
	if tasks[0].ID != "alpha.md:1" {
		t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "alpha.md:1")
	}
	if tasks[0].Title != "Task A1" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "Task A1")
	}
	if tasks[1].ID != "alpha.md:3" {
		t.Errorf("tasks[1].ID = %q, want %q", tasks[1].ID, "alpha.md:3")
	}
	if tasks[2].ID != "beta.md:1" {
		t.Errorf("tasks[2].ID = %q, want %q", tasks[2].ID, "beta.md:1")
	}
	if tasks[2].Title != "Task B1" {
		t.Errorf("tasks[2].Title = %q, want %q", tasks[2].Title, "Task B1")
	}
}

func TestFolderGetNextTask(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"alpha.md": "- [ ] First\n- [ ] Second\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task == nil {
		t.Fatal("GetNextTask returned nil, want first task")
	}
	if task.Title != "First" {
		t.Errorf("Title = %q, want %q", task.Title, "First")
	}
	if task.ID != "alpha.md:1" {
		t.Errorf("ID = %q, want %q", task.ID, "alpha.md:1")
	}
}

func TestFolderGetNextTaskEmpty(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"done.md": "- [x] Done\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task != nil {
		t.Errorf("GetNextTask = %v, want nil", task)
	}
}

func TestFolderMarkComplete(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md": "- [ ] First\n- [ ] Second\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	if err := src.MarkComplete("tasks.md:1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Verify file was rewritten.
	data, err := os.ReadFile(filepath.Join(dir, "tasks.md"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(string(data), "\n")
	if lines[0] != "- [x] First" {
		t.Errorf("line 0 = %q, want %q", lines[0], "- [x] First")
	}
	if lines[1] != "- [ ] Second" {
		t.Errorf("line 1 = %q, want %q", lines[1], "- [ ] Second")
	}

	// Verify cache was invalidated — remaining count should update.
	remaining, err := src.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}
}

func TestFolderCounts(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"a.md": "- [ ] Todo 1\n- [x] Done 1\n- [ ] Todo 2\n",
		"b.md": "- [x] Done 2\n- [X] Done 3\n- [ ] Todo 3\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	remaining, err := src.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if remaining != 3 {
		t.Errorf("CountRemaining = %d, want 3", remaining)
	}

	completed, err := src.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if completed != 3 {
		t.Errorf("CountCompleted = %d, want 3", completed)
	}
}

func TestFolderType(t *testing.T) {
	src := NewMarkdownFolderTaskSource("/nonexistent")
	if src.Type() != TaskSourceMarkdownFolder {
		t.Errorf("Type() = %q, want %q", src.Type(), TaskSourceMarkdownFolder)
	}
}

func TestFolderCacheInvalidationOnExternalModify(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md": "- [ ] Original\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	// Load cache.
	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}

	// HFS+ has 1-second mtime resolution; sleep long enough to guarantee a different mtime.
	time.Sleep(1100 * time.Millisecond)

	// Modify file externally.
	newContent := "- [ ] Original\n- [ ] Added externally\n"
	if err := os.WriteFile(filepath.Join(dir, "tasks.md"), []byte(newContent), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Cache should auto-refresh.
	tasks, err = src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks after modify: %v", err)
	}
	if len(tasks) != 2 {
		t.Errorf("got %d tasks after external modify, want 2", len(tasks))
	}
}

func TestFolderAlphabeticalOrdering(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"zebra.md": "- [ ] Zebra task\n",
		"alpha.md": "- [ ] Alpha task\n",
		"mid.md":   "- [ ] Mid task\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}

	if len(tasks) != 3 {
		t.Fatalf("got %d tasks, want 3", len(tasks))
	}
	if tasks[0].ID != "alpha.md:1" {
		t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "alpha.md:1")
	}
	if tasks[1].ID != "mid.md:1" {
		t.Errorf("tasks[1].ID = %q, want %q", tasks[1].ID, "mid.md:1")
	}
	if tasks[2].ID != "zebra.md:1" {
		t.Errorf("tasks[2].ID = %q, want %q", tasks[2].ID, "zebra.md:1")
	}
}

func TestFolderIgnoresNonMarkdownFiles(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md":  "- [ ] Real task\n",
		"notes.txt": "- [ ] Not a task\n",
		"data.json": `{"not": "markdown"}`,
	})
	src := NewMarkdownFolderTaskSource(dir)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}
	if tasks[0].ID != "tasks.md:1" {
		t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "tasks.md:1")
	}
}

func TestFolderIgnoresSubdirectories(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md": "- [ ] Real task\n",
	})
	// Create a subdirectory with .md extension.
	subdir := filepath.Join(dir, "subdir.md")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	src := NewMarkdownFolderTaskSource(dir)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}
}

func TestFolderEmptyDirectory(t *testing.T) {
	dir := t.TempDir()
	src := NewMarkdownFolderTaskSource(dir)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("got %d tasks, want 0", len(tasks))
	}

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task != nil {
		t.Errorf("GetNextTask = %v, want nil", task)
	}

	remaining, _ := src.CountRemaining()
	completed, _ := src.CountCompleted()
	if remaining != 0 {
		t.Errorf("CountRemaining = %d, want 0", remaining)
	}
	if completed != 0 {
		t.Errorf("CountCompleted = %d, want 0", completed)
	}
}

func TestFolderNonexistentDirectory(t *testing.T) {
	src := NewMarkdownFolderTaskSource("/nonexistent/folder")

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks should not error for nonexistent folder: %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("got %d tasks, want 0", len(tasks))
	}
}

func TestFolderGetAllTasksReturnsACopy(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md": "- [ ] Task A\n- [ ] Task B\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	tasks1, _ := src.GetAllTasks()
	tasks2, _ := src.GetAllTasks()

	// Mutating the returned slice should not affect subsequent calls.
	tasks1[0].Title = "MUTATED"
	if tasks2[0].Title == "MUTATED" {
		t.Error("GetAllTasks should return a copy, not the cached slice")
	}
}

func TestFolderMarkCompleteInvalidID(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md": "- [ ] Task\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	// No colon separator.
	err := src.MarkComplete("no-colon")
	if err == nil {
		t.Error("MarkComplete with no colon should return error")
	}
}

func TestFolderMarkCompleteOutOfRange(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md": "- [ ] Task\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	// Line 999 doesn't exist — should be a no-op (matches TS behavior).
	if err := src.MarkComplete("tasks.md:999"); err != nil {
		t.Fatalf("MarkComplete out of range: %v", err)
	}

	// File should be unchanged.
	data, _ := os.ReadFile(filepath.Join(dir, "tasks.md"))
	if string(data) != "- [ ] Task\n" {
		t.Errorf("file was modified for out-of-range ID")
	}
}

func TestFolderMarkCompleteAcrossFiles(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"alpha.md": "- [ ] Alpha task\n",
		"beta.md":  "- [ ] Beta task\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	// Complete the task in beta.md.
	if err := src.MarkComplete("beta.md:1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Verify beta.md was modified.
	data, _ := os.ReadFile(filepath.Join(dir, "beta.md"))
	if string(data) != "- [x] Beta task\n" {
		t.Errorf("beta.md content = %q, want %q", string(data), "- [x] Beta task\n")
	}

	// Verify alpha.md is unchanged.
	data, _ = os.ReadFile(filepath.Join(dir, "alpha.md"))
	if string(data) != "- [ ] Alpha task\n" {
		t.Errorf("alpha.md content = %q, want %q", string(data), "- [ ] Alpha task\n")
	}

	// Remaining should now be 1.
	remaining, _ := src.CountRemaining()
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}
}

func TestFolderGetMarkdownFiles(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"beta.md":   "# Beta\n",
		"alpha.md":  "# Alpha\n",
		"notes.txt": "not markdown",
	})
	src := NewMarkdownFolderTaskSource(dir)

	files := src.GetMarkdownFiles()
	if len(files) != 2 {
		t.Fatalf("got %d files, want 2", len(files))
	}

	// Should be sorted alphabetically.
	if filepath.Base(files[0]) != "alpha.md" {
		t.Errorf("files[0] = %q, want alpha.md", filepath.Base(files[0]))
	}
	if filepath.Base(files[1]) != "beta.md" {
		t.Errorf("files[1] = %q, want beta.md", filepath.Base(files[1]))
	}

	// Should return a copy.
	files[0] = "MUTATED"
	files2 := src.GetMarkdownFiles()
	if files2[0] == "MUTATED" {
		t.Error("GetMarkdownFiles should return a copy")
	}
}

func TestFolderLineEndingNormalization(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md": "- [ ] Task A\r\n- [x] Done B\r\n- [ ] Task C\r\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
	if tasks[0].Title != "Task A" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "Task A")
	}
}

func TestFolderMarkCompletePreservesOtherContent(t *testing.T) {
	dir := writeTempFolder(t, map[string]string{
		"tasks.md": "# Project Tasks\n\n- [ ] First task\n- [ ] Second task\n\nSome notes here.\n",
	})
	src := NewMarkdownFolderTaskSource(dir)

	if err := src.MarkComplete("tasks.md:3"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(dir, "tasks.md"))
	got := string(data)
	want := "# Project Tasks\n\n- [x] First task\n- [ ] Second task\n\nSome notes here.\n"
	if got != want {
		t.Errorf("file content:\ngot:  %q\nwant: %q", got, want)
	}
}

// Compile-time interface check.
var _ TaskSource = (*MarkdownFolderTaskSource)(nil)
