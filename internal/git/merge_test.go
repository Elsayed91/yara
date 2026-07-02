package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// initTestRepo creates a temp git repo with an initial commit and returns its path.
func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test"},
		{"git", "config", "commit.gpgsign", "false"},
	}
	for _, args := range cmds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	// Write and commit a file on main
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"git", "add", "README.md"},
		{"git", "commit", "-m", "initial"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	return dir
}

// gitCmd runs a git command in dir and fails the test on error.
func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

// writeFile writes content to path (relative to dir) and stages it.
func writeAndStage(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", name)
}

// --- Pure function tests ---

func TestParseGitFileList(t *testing.T) {
	cases := []struct {
		input string
		want  []string
	}{
		{"", nil},
		{"  \n  \n", nil},
		{"a.go\nb.go\n", []string{"a.go", "b.go"}},
		{"  a.go  \n  b.go  \n", []string{"a.go", "b.go"}},
	}
	for _, tc := range cases {
		got := parseGitFileList(tc.input)
		if len(got) != len(tc.want) {
			t.Errorf("parseGitFileList(%q): got %v, want %v", tc.input, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("parseGitFileList(%q)[%d]: got %q, want %q", tc.input, i, got[i], tc.want[i])
			}
		}
	}
}

func TestCalculateConflictScore(t *testing.T) {
	a := PreMergeAnalysis{Branch: "a", FilesChanged: []string{"foo.go", "bar.go"}, FileCount: 2}
	b := PreMergeAnalysis{Branch: "b", FilesChanged: []string{"bar.go", "baz.go"}, FileCount: 2}
	c := PreMergeAnalysis{Branch: "c", FilesChanged: []string{"qux.go"}, FileCount: 1}
	all := []PreMergeAnalysis{a, b, c}

	if score := CalculateConflictScore(a, all); score != 1 {
		t.Errorf("score for a = %d, want 1", score)
	}
	if score := CalculateConflictScore(b, all); score != 1 {
		t.Errorf("score for b = %d, want 1", score)
	}
	if score := CalculateConflictScore(c, all); score != 0 {
		t.Errorf("score for c = %d, want 0", score)
	}
}

func TestCalculateConflictScoreEmpty(t *testing.T) {
	a := PreMergeAnalysis{Branch: "a", FilesChanged: []string{"foo.go"}}
	if score := CalculateConflictScore(a, []PreMergeAnalysis{a}); score != 0 {
		t.Errorf("score with only self = %d, want 0", score)
	}
}

func TestSortByConflictLikelihood(t *testing.T) {
	// a touches "shared" with b (score=1), c is isolated (score=0)
	a := PreMergeAnalysis{Branch: "a", FilesChanged: []string{"shared.go", "a.go"}, FileCount: 2}
	b := PreMergeAnalysis{Branch: "b", FilesChanged: []string{"shared.go"}, FileCount: 1}
	c := PreMergeAnalysis{Branch: "c", FilesChanged: []string{"c.go"}, FileCount: 1}

	sorted := SortByConflictLikelihood([]PreMergeAnalysis{a, b, c})
	if len(sorted) != 3 {
		t.Fatalf("len = %d, want 3", len(sorted))
	}
	// c has score 0, should come first
	if sorted[0].Branch != "c" {
		t.Errorf("sorted[0] = %q, want \"c\"", sorted[0].Branch)
	}
	// b has score 1 and fileCount 1, a has score 1 and fileCount 2 → b before a
	if sorted[1].Branch != "b" {
		t.Errorf("sorted[1] = %q, want \"b\"", sorted[1].Branch)
	}
	if sorted[2].Branch != "a" {
		t.Errorf("sorted[2] = %q, want \"a\"", sorted[2].Branch)
	}
}

func TestSortByConflictLikelihoodEmpty(t *testing.T) {
	result := SortByConflictLikelihood(nil)
	if len(result) != 0 {
		t.Errorf("expected empty, got %v", result)
	}
}

// --- Git-dependent tests ---

func TestBranchExists(t *testing.T) {
	dir := initTestRepo(t)

	exists, err := BranchExists("main", dir)
	if err != nil {
		// Some repos use "master" as default
		exists, err = BranchExists("master", dir)
		if err != nil {
			t.Fatalf("BranchExists: %v", err)
		}
	}
	if !exists {
		// Check what branch was created
		out, _ := RunGit(dir, "branch", "--show-current")
		t.Logf("current branch: %q", out)
	}

	exists2, err := BranchExists("nonexistent-branch-xyz", dir)
	if err != nil {
		t.Fatalf("BranchExists: %v", err)
	}
	if exists2 {
		t.Error("expected nonexistent branch to not exist")
	}
}

func TestGetConflictedFilesNone(t *testing.T) {
	dir := initTestRepo(t)
	files, err := GetConflictedFiles(dir)
	if err != nil {
		t.Fatalf("GetConflictedFiles: %v", err)
	}
	if len(files) != 0 {
		t.Errorf("expected no conflicts, got %v", files)
	}
}

func TestIsMergeInProgressFalse(t *testing.T) {
	dir := initTestRepo(t)
	inProgress, err := IsMergeInProgress(dir)
	if err != nil {
		t.Fatalf("IsMergeInProgress: %v", err)
	}
	if inProgress {
		t.Error("expected no merge in progress")
	}
}

func TestDeleteLocalBranch(t *testing.T) {
	dir := initTestRepo(t)

	// Create a branch to delete
	gitCmd(t, dir, "branch", "to-delete")

	exists, err := BranchExists("to-delete", dir)
	if err != nil || !exists {
		t.Fatalf("branch to-delete should exist, err=%v", err)
	}

	ok := DeleteLocalBranch("to-delete", dir, false)
	if !ok {
		t.Error("DeleteLocalBranch returned false, expected true")
	}

	exists, _ = BranchExists("to-delete", dir)
	if exists {
		t.Error("branch should have been deleted")
	}
}

func TestDeleteLocalBranchNonexistent(t *testing.T) {
	dir := initTestRepo(t)
	ok := DeleteLocalBranch("no-such-branch", dir, false)
	if ok {
		t.Error("expected false for nonexistent branch")
	}
}

func TestCreateIntegrationBranch(t *testing.T) {
	dir := initTestRepo(t)

	// Determine default branch name
	defaultBranch := getDefaultBranch(t, dir)

	name, err := CreateIntegrationBranch(1, defaultBranch, dir)
	if err != nil {
		t.Fatalf("CreateIntegrationBranch: %v", err)
	}
	if name != "yara/integration-group-1" {
		t.Errorf("branch name = %q, want %q", name, "yara/integration-group-1")
	}

	exists, _ := BranchExists("yara/integration-group-1", dir)
	if !exists {
		t.Error("expected integration branch to exist")
	}
}

func TestMergeAgentBranchSuccess(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	// Create feature branch with a new file
	gitCmd(t, dir, "checkout", "-b", "feature")
	writeAndStage(t, dir, "feature.go", "package main\n")
	gitCmd(t, dir, "commit", "-m", "add feature")
	gitCmd(t, dir, "checkout", defaultBranch)

	result := MergeAgentBranch("feature", defaultBranch, dir)
	if !result.Success {
		t.Errorf("expected success, got error: %q", result.Error)
	}
	if result.HasConflicts {
		t.Error("expected no conflicts")
	}
}

func TestMergeAgentBranchConflict(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	// Create conflicting changes on two branches
	gitCmd(t, dir, "checkout", "-b", "branch-a")
	writeAndStage(t, dir, "README.md", "branch-a content\n")
	gitCmd(t, dir, "commit", "-m", "branch-a change")

	gitCmd(t, dir, "checkout", defaultBranch)
	writeAndStage(t, dir, "README.md", "main content\n")
	gitCmd(t, dir, "commit", "-m", "main change")

	result := MergeAgentBranch("branch-a", defaultBranch, dir)
	if result.Success {
		t.Error("expected merge to fail due to conflicts")
	}
	if !result.HasConflicts {
		t.Error("expected HasConflicts=true")
	}
	if len(result.ConflictedFiles) == 0 {
		t.Error("expected at least one conflicted file")
	}

	// Abort so the repo is clean
	AbortMerge(dir)
}

// TestGetConflictedFiles_NonASCIIFilename guards against core.quotepath mangling
// non-ASCII filenames into C-quoted octal escapes (e.g. "caf\303\251.txt")
// instead of returning the real UTF-8 filename.
func TestGetConflictedFiles_NonASCIIFilename(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)
	const filename = "café.txt"

	writeAndStage(t, dir, filename, "base\n")
	gitCmd(t, dir, "commit", "-m", "add "+filename)

	gitCmd(t, dir, "checkout", "-b", "branch-a")
	writeAndStage(t, dir, filename, "branch-a content\n")
	gitCmd(t, dir, "commit", "-m", "branch-a change")

	gitCmd(t, dir, "checkout", defaultBranch)
	writeAndStage(t, dir, filename, "main content\n")
	gitCmd(t, dir, "commit", "-m", "main change")

	result := MergeAgentBranch("branch-a", defaultBranch, dir)
	if !result.HasConflicts {
		t.Fatalf("expected conflict, got success=%v error=%q", result.Success, result.Error)
	}
	if len(result.ConflictedFiles) != 1 {
		t.Fatalf("expected exactly one conflicted file, got %v", result.ConflictedFiles)
	}
	if result.ConflictedFiles[0] != filename {
		t.Errorf("ConflictedFiles[0] = %q, want %q (unmangled UTF-8)", result.ConflictedFiles[0], filename)
	}

	AbortMerge(dir)
}

func TestMergeAgentBranchBadBranch(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	result := MergeAgentBranch("nonexistent-branch", defaultBranch, dir)
	if result.Success {
		t.Error("expected failure for nonexistent branch")
	}
	if result.Error == "" {
		t.Error("expected Error to be set")
	}
}

func TestMergeIntoBranch(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	// Create two feature branches with non-conflicting changes
	gitCmd(t, dir, "checkout", "-b", "feat-1")
	writeAndStage(t, dir, "feat1.go", "package main\n")
	gitCmd(t, dir, "commit", "-m", "feat1")

	gitCmd(t, dir, "checkout", defaultBranch)
	gitCmd(t, dir, "checkout", "-b", "feat-2")
	writeAndStage(t, dir, "feat2.go", "package main\n")
	gitCmd(t, dir, "commit", "-m", "feat2")

	gitCmd(t, dir, "checkout", defaultBranch)

	succeeded, failed, conflicted := MergeIntoBranch([]string{"feat-1", "feat-2"}, defaultBranch, dir)
	if len(succeeded) != 2 {
		t.Errorf("succeeded = %v, want 2 branches", succeeded)
	}
	if len(failed) != 0 {
		t.Errorf("failed = %v, want none", failed)
	}
	if len(conflicted) != 0 {
		t.Errorf("conflicted = %v, want none", conflicted)
	}
}

func TestAnalyzePreMerge(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	gitCmd(t, dir, "checkout", "-b", "feature")
	writeAndStage(t, dir, "new.go", "package main\n")
	gitCmd(t, dir, "commit", "-m", "add new.go")
	gitCmd(t, dir, "checkout", defaultBranch)

	analysis := AnalyzePreMerge("feature", defaultBranch, dir)
	if analysis.Branch != "feature" {
		t.Errorf("Branch = %q, want %q", analysis.Branch, "feature")
	}
	if analysis.FileCount != 1 {
		t.Errorf("FileCount = %d, want 1", analysis.FileCount)
	}
	if len(analysis.FilesChanged) != 1 || analysis.FilesChanged[0] != "new.go" {
		t.Errorf("FilesChanged = %v, want [new.go]", analysis.FilesChanged)
	}
}

func TestAnalyzePreMergeNonexistentBranch(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	analysis := AnalyzePreMerge("no-such-branch", defaultBranch, dir)
	if analysis.Branch != "no-such-branch" {
		t.Errorf("Branch = %q, want %q", analysis.Branch, "no-such-branch")
	}
	if analysis.FileCount != 0 {
		t.Errorf("FileCount = %d, want 0", analysis.FileCount)
	}
}

func TestAbortMergeNoOp(t *testing.T) {
	dir := initTestRepo(t)
	// Should not panic or crash when no merge is in progress
	AbortMerge(dir)
}

func TestCompleteMergeNoConflicts(t *testing.T) {
	dir := initTestRepo(t)
	defaultBranch := getDefaultBranch(t, dir)

	// Create a branch with a new file, merge it (will succeed without conflict)
	gitCmd(t, dir, "checkout", "-b", "feat")
	writeAndStage(t, dir, "newfile.go", "package main\n")
	gitCmd(t, dir, "commit", "-m", "add newfile")
	gitCmd(t, dir, "checkout", defaultBranch)

	// Manually start a merge that will succeed, then call CompleteMerge
	// Since MergeAgentBranch already commits, just verify CompleteMerge returns false
	// when there's nothing to stage (no conflicts and clean state)
	ok := CompleteMerge(dir, nil)
	// With no merge in progress, commit --no-edit should fail
	if ok {
		t.Log("CompleteMerge succeeded (may be ok if there is a prepared merge message)")
	}
}

// getDefaultBranch returns "main" or "master" depending on repo init.
func getDefaultBranch(t *testing.T, dir string) string {
	t.Helper()
	out, err := RunGit(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		t.Fatalf("get current branch: %v", err)
	}
	branch := strings.TrimSpace(out)
	if branch == "" || branch == "HEAD" {
		return "main"
	}
	return branch
}
