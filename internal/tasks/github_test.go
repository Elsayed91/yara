package tasks

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// mockRunner records gh CLI calls and returns canned responses.
type mockRunner struct {
	calls   [][]string
	outputs map[string]string
	errors  map[string]error
}

func newMockRunner() *mockRunner {
	return &mockRunner{
		outputs: make(map[string]string),
		errors:  make(map[string]error),
	}
}

func (m *mockRunner) Run(name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	m.calls = append(m.calls, append([]string{name}, args...))
	if err, ok := m.errors[key]; ok {
		return nil, err
	}
	if out, ok := m.outputs[key]; ok {
		return []byte(out), nil
	}
	return []byte("[]"), nil
}

// setOutput sets the canned output for a specific command.
func (m *mockRunner) setOutput(command string, output string) {
	m.outputs[command] = output
}

// setError sets the canned error for a specific command.
func (m *mockRunner) setError(command string, err error) {
	m.errors[command] = err
}

func TestGitHubNewInvalidRepo(t *testing.T) {
	tests := []struct {
		name     string
		repoPath string
	}{
		{"empty", ""},
		{"no slash", "noslash"},
		{"empty owner", "/repo"},
		{"empty repo", "owner/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewGitHubTaskSource(tt.repoPath, "")
			if err == nil {
				t.Errorf("expected error for repo path %q", tt.repoPath)
			}
			if err != nil && !strings.Contains(err.Error(), "Invalid repo format") {
				t.Errorf("error = %q, want it to contain 'Invalid repo format'", err.Error())
			}
		})
	}
}

func TestGitHubNewValidRepo(t *testing.T) {
	src, err := NewGitHubTaskSource("owner/repo", "bug")
	if err != nil {
		t.Fatalf("NewGitHubTaskSource: %v", err)
	}
	if src.owner != "owner" {
		t.Errorf("owner = %q, want %q", src.owner, "owner")
	}
	if src.repo != "repo" {
		t.Errorf("repo = %q, want %q", src.repo, "repo")
	}
	if src.label != "bug" {
		t.Errorf("label = %q, want %q", src.label, "bug")
	}
}

func TestGitHubType(t *testing.T) {
	src, _ := NewGitHubTaskSource("owner/repo", "")
	if src.Type() != TaskSourceGitHub {
		t.Errorf("Type() = %q, want %q", src.Type(), TaskSourceGitHub)
	}
}

func TestGitHubGetAllTasks(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		`[{"number":1,"title":"Fix bug","body":"Details here"},{"number":2,"title":"Add feature","body":""}]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}

	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}

	if tasks[0].ID != "1:Fix bug" {
		t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "1:Fix bug")
	}
	if tasks[0].Title != "Fix bug" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "Fix bug")
	}
	if tasks[0].Body != "Details here" {
		t.Errorf("tasks[0].Body = %q, want %q", tasks[0].Body, "Details here")
	}
	if tasks[0].Completed {
		t.Error("tasks[0].Completed should be false")
	}

	if tasks[1].ID != "2:Add feature" {
		t.Errorf("tasks[1].ID = %q, want %q", tasks[1].ID, "2:Add feature")
	}
	if tasks[1].Body != "" {
		t.Errorf("tasks[1].Body = %q, want empty", tasks[1].Body)
	}
}

func TestGitHubGetAllTasksWithLabel(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000 --label bug",
		`[{"number":5,"title":"Labeled issue","body":""}]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "bug")
	src.cmd = mock

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}

	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}
	if tasks[0].ID != "5:Labeled issue" {
		t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "5:Labeled issue")
	}

	// Verify the label flag was passed.
	if len(mock.calls) == 0 {
		t.Fatal("expected at least one call")
	}
	found := false
	for _, arg := range mock.calls[0] {
		if arg == "bug" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected --label bug in args: %v", mock.calls[0])
	}
}

func TestGitHubGetAllTasksEmpty(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		`[]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("got %d tasks, want 0", len(tasks))
	}
}

func TestGitHubGetNextTask(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		`[{"number":1,"title":"First","body":""},{"number":2,"title":"Second","body":""}]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task == nil {
		t.Fatal("GetNextTask returned nil")
	}
	if task.Title != "First" {
		t.Errorf("Title = %q, want %q", task.Title, "First")
	}
	if task.ID != "1:First" {
		t.Errorf("ID = %q, want %q", task.ID, "1:First")
	}
}

func TestGitHubGetNextTaskEmpty(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		`[]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task != nil {
		t.Errorf("GetNextTask = %v, want nil", task)
	}
}

func TestGitHubMarkComplete(t *testing.T) {
	mock := newMockRunner()
	// Seed the cache with open issues first.
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		`[{"number":42,"title":"Fix it","body":""}]`,
	)
	mock.setOutput(
		"gh issue close 42 --repo owner/repo",
		"",
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	// Populate cache.
	_, _ = src.GetAllTasks()

	// Mark complete should close the issue and invalidate cache.
	if err := src.MarkComplete("42:Fix it"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Cache should be invalidated.
	if src.cache != nil {
		t.Error("cache should be nil after MarkComplete")
	}
}

func TestGitHubMarkCompleteInvalidID(t *testing.T) {
	mock := newMockRunner()
	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	err := src.MarkComplete("not-a-number:title")
	if err == nil {
		t.Fatal("expected error for invalid ID")
	}
	if !strings.Contains(err.Error(), "Invalid issue ID") {
		t.Errorf("error = %q, want it to contain 'Invalid issue ID'", err.Error())
	}
}

func TestGitHubCountRemaining(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		`[{"number":1,"title":"A","body":""},{"number":2,"title":"B","body":""}]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	count, err := src.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if count != 2 {
		t.Errorf("CountRemaining = %d, want 2", count)
	}
}

func TestGitHubCountCompleted(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state closed --json number --limit 1000",
		`[{"number":10},{"number":11},{"number":12}]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	count, err := src.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if count != 3 {
		t.Errorf("CountCompleted = %d, want 3", count)
	}
}

func TestGitHubCountCompletedWithLabel(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state closed --json number --limit 1000 --label enhancement",
		`[{"number":20}]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "enhancement")
	src.cmd = mock

	count, err := src.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if count != 1 {
		t.Errorf("CountCompleted = %d, want 1", count)
	}
}

func TestGitHubCountCompletedCached(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		`[{"number":1,"title":"A","body":""}]`,
	)
	mock.setOutput(
		"gh issue list --repo owner/repo --state closed --json number --limit 1000",
		`[{"number":10},{"number":11}]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	// First call to populate cache.
	_, _ = src.GetAllTasks()
	// First CountCompleted call fetches from gh.
	count, _ := src.CountCompleted()
	if count != 2 {
		t.Fatalf("CountCompleted = %d, want 2", count)
	}

	// Second CountCompleted should use cached value.
	callsBefore := len(mock.calls)
	count, _ = src.CountCompleted()
	if count != 2 {
		t.Errorf("CountCompleted (cached) = %d, want 2", count)
	}
	if len(mock.calls) != callsBefore {
		t.Error("expected no new gh calls for cached CountCompleted")
	}
}

func TestGitHubGetIssueBody(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue view 7 --repo owner/repo --json body",
		`{"body":"Full issue description here"}`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	body, err := src.GetIssueBody("7:Some title")
	if err != nil {
		t.Fatalf("GetIssueBody: %v", err)
	}
	if body != "Full issue description here" {
		t.Errorf("body = %q, want %q", body, "Full issue description here")
	}
}

func TestGitHubGetIssueBodyInvalidID(t *testing.T) {
	mock := newMockRunner()
	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	body, err := src.GetIssueBody("invalid:title")
	if err != nil {
		t.Fatalf("GetIssueBody should not error for invalid ID: %v", err)
	}
	if body != "" {
		t.Errorf("body = %q, want empty", body)
	}
}

func TestGitHubCacheTTL(t *testing.T) {
	mock := newMockRunner()
	mock.setOutput(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		`[{"number":1,"title":"A","body":""}]`,
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	// First call fetches.
	_, _ = src.GetAllTasks()
	if len(mock.calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(mock.calls))
	}

	// Second call uses cache.
	_, _ = src.GetAllTasks()
	if len(mock.calls) != 1 {
		t.Errorf("expected 1 call (cached), got %d", len(mock.calls))
	}

	// Expire cache manually.
	src.mu.Lock()
	src.cache.lastFetched = time.Now().Add(-2 * cacheTTL)
	src.mu.Unlock()

	// Third call re-fetches.
	_, _ = src.GetAllTasks()
	if len(mock.calls) != 2 {
		t.Errorf("expected 2 calls after cache expiry, got %d", len(mock.calls))
	}
}

func TestGitHubGhError(t *testing.T) {
	mock := newMockRunner()
	mock.setError(
		"gh issue list --repo owner/repo --state open --json number,title,body --limit 1000",
		fmt.Errorf("gh: not logged in"),
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	_, err := src.GetAllTasks()
	if err == nil {
		t.Fatal("expected error when gh fails")
	}
	if !strings.Contains(err.Error(), "gh issue list") {
		t.Errorf("error = %q, want it to contain 'gh issue list'", err.Error())
	}
}

func TestGitHubMarkCompleteGhError(t *testing.T) {
	mock := newMockRunner()
	mock.setError(
		"gh issue close 42 --repo owner/repo",
		fmt.Errorf("gh: issue not found"),
	)

	src, _ := NewGitHubTaskSource("owner/repo", "")
	src.cmd = mock

	err := src.MarkComplete("42:Some issue")
	if err == nil {
		t.Fatal("expected error when gh issue close fails")
	}
	if !strings.Contains(err.Error(), "gh issue close") {
		t.Errorf("error = %q, want it to contain 'gh issue close'", err.Error())
	}
}
