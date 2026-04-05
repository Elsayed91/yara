package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"Hello World", "hello-world"},
		{"My Task #1", "my-task-1"},
		{"  leading/trailing  ", "leading-trailing"},
		{"UPPERCASE", "uppercase"},
		{"a-b-c", "a-b-c"},
		{"special!@#$chars", "special-chars"},
		{"", ""},
		{"---", ""},
		// Truncation to 50 chars
		{strings.Repeat("a", 60), strings.Repeat("a", 50)},
		{"already-clean", "already-clean"},
	}
	for _, tc := range cases {
		got := Slugify(tc.input)
		if got != tc.want {
			t.Errorf("Slugify(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestSlugifyMaxLength(t *testing.T) {
	long := strings.Repeat("x", 100)
	result := Slugify(long)
	if len(result) > 50 {
		t.Errorf("Slugify produced %d chars, want <=50", len(result))
	}
}

func TestCreateTaskBranch(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	branchName, err := CreateTaskBranch("My Task", defaultBranch, dir)
	if err != nil {
		t.Fatalf("CreateTaskBranch: %v", err)
	}

	// Branch name must match yara/{slug} format
	expected := "yara/my-task"
	if branchName != expected {
		t.Errorf("branch = %q, want %q", branchName, expected)
	}

	// Should be on the new branch now
	current, err := GetCurrentBranch(dir)
	if err != nil {
		t.Fatalf("GetCurrentBranch: %v", err)
	}
	if current != expected {
		t.Errorf("current branch = %q, want %q", current, expected)
	}
}

func TestCreateTaskBranchExisting(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	// Create branch first time
	_, err := CreateTaskBranch("existing", defaultBranch, dir)
	if err != nil {
		t.Fatalf("first CreateTaskBranch: %v", err)
	}

	// Return to base
	ReturnToBaseBranch(defaultBranch, dir)

	// Create same branch again — should checkout existing
	branchName, err := CreateTaskBranch("existing", defaultBranch, dir)
	if err != nil {
		t.Fatalf("second CreateTaskBranch: %v", err)
	}
	if branchName != "yara/existing" {
		t.Errorf("branch = %q, want %q", branchName, "yara/existing")
	}
}

func TestCreateTaskBranchWithStash(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	// Create uncommitted changes
	if err := os.WriteFile(filepath.Join(dir, "dirty.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	branchName, err := CreateTaskBranch("stash-test", defaultBranch, dir)
	if err != nil {
		t.Fatalf("CreateTaskBranch with dirty tree: %v", err)
	}
	if branchName != "yara/stash-test" {
		t.Errorf("branch = %q, want %q", branchName, "yara/stash-test")
	}
}

func TestReturnToBaseBranch(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	// Create and switch to a task branch
	_, err := CreateTaskBranch("temp", defaultBranch, dir)
	if err != nil {
		t.Fatalf("CreateTaskBranch: %v", err)
	}

	// Return to base
	ReturnToBaseBranch(defaultBranch, dir)

	current, err := GetCurrentBranch(dir)
	if err != nil {
		t.Fatalf("GetCurrentBranch: %v", err)
	}
	if current != defaultBranch {
		t.Errorf("current = %q, want %q", current, defaultBranch)
	}
}

func TestGetCurrentBranch(t *testing.T) {
	dir := initTestRepo(t)

	branch, err := GetCurrentBranch(dir)
	if err != nil {
		t.Fatalf("GetCurrentBranch: %v", err)
	}
	if branch != "main" && branch != "master" {
		t.Errorf("branch = %q, want main or master", branch)
	}
}

func TestHasCommits(t *testing.T) {
	dir := initTestRepo(t)
	if !HasCommits(dir) {
		t.Error("expected HasCommits=true for repo with commits")
	}
}

func TestHasCommitsEmpty(t *testing.T) {
	dir := t.TempDir()
	gitCmd(t, dir, "init")
	gitCmd(t, dir, "config", "user.email", "test@example.com")
	gitCmd(t, dir, "config", "user.name", "Test")

	if HasCommits(dir) {
		t.Error("expected HasCommits=false for empty repo")
	}
}

func TestGetDefaultBaseBranch(t *testing.T) {
	dir := initTestRepo(t)
	branch, err := GetDefaultBaseBranch(dir)
	if err != nil {
		t.Fatalf("GetDefaultBaseBranch: %v", err)
	}
	if branch != "main" && branch != "master" {
		t.Errorf("branch = %q, want main or master", branch)
	}
}

func TestGetDefaultBaseBranchNoCommits(t *testing.T) {
	dir := t.TempDir()
	gitCmd(t, dir, "init")
	gitCmd(t, dir, "config", "user.email", "test@example.com")
	gitCmd(t, dir, "config", "user.name", "Test")

	branch, err := GetDefaultBaseBranch(dir)
	if err != nil {
		t.Fatalf("GetDefaultBaseBranch: %v", err)
	}
	if branch != "" {
		t.Errorf("branch = %q, want empty for no-commit repo", branch)
	}
}

func TestHasUncommittedChanges(t *testing.T) {
	dir := initTestRepo(t)

	// Clean repo
	dirty, err := HasUncommittedChanges(dir)
	if err != nil {
		t.Fatalf("HasUncommittedChanges: %v", err)
	}
	if dirty {
		t.Error("expected clean repo")
	}

	// Make it dirty
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dirty, err = HasUncommittedChanges(dir)
	if err != nil {
		t.Fatalf("HasUncommittedChanges: %v", err)
	}
	if !dirty {
		t.Error("expected dirty repo")
	}
}
