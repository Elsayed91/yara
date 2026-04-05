package tasks

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// cacheTTL is how long cached GitHub issue data stays valid.
const cacheTTL = 30 * time.Second

// ghIssue is the JSON structure returned by `gh issue list --json`.
type ghIssue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

// githubCache holds cached issue data to avoid redundant API calls.
type githubCache struct {
	openIssues  []Task
	closedCount int
	lastFetched time.Time
}

// CommandRunner abstracts command execution for testability.
type CommandRunner interface {
	Run(name string, args ...string) ([]byte, error)
}

// execRunner is the default CommandRunner using os/exec.
type execRunner struct{}

func (e *execRunner) Run(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

// GitHubTaskSource reads tasks from GitHub issues via the gh CLI.
//
// Caches issue data to avoid redundant API calls.
// Cache is invalidated after TTL or when MarkComplete is called.
type GitHubTaskSource struct {
	owner string
	repo  string
	label string
	cmd   CommandRunner

	mu    sync.Mutex
	cache *githubCache
}

// NewGitHubTaskSource creates a new GitHubTaskSource.
// repoPath must be in "owner/repo" format. label is optional (empty string means no filter).
func NewGitHubTaskSource(repoPath string, label string) (*GitHubTaskSource, error) {
	parts := strings.SplitN(repoPath, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("Invalid repo format: %s. Expected owner/repo", repoPath)
	}
	return &GitHubTaskSource{
		owner: parts[0],
		repo:  parts[1],
		label: label,
		cmd:   &execRunner{},
	}, nil
}

// Type returns TaskSourceGitHub.
func (g *GitHubTaskSource) Type() TaskSourceType {
	return TaskSourceGitHub
}

// isCacheValid reports whether the cache is still fresh.
func (g *GitHubTaskSource) isCacheValid() bool {
	return g.cache != nil && time.Since(g.cache.lastFetched) < cacheTTL
}

// invalidateCache clears the cache.
func (g *GitHubTaskSource) invalidateCache() {
	g.cache = nil
}

// repoFlag returns the --repo flag value.
func (g *GitHubTaskSource) repoFlag() string {
	return g.owner + "/" + g.repo
}

// fetchOpenIssues fetches open issues, using cache if valid.
func (g *GitHubTaskSource) fetchOpenIssues() ([]Task, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.isCacheValid() {
		return g.cache.openIssues, nil
	}

	args := []string{
		"issue", "list",
		"--repo", g.repoFlag(),
		"--state", "open",
		"--json", "number,title,body",
		"--limit", "1000",
	}
	if g.label != "" {
		args = append(args, "--label", g.label)
	}

	out, err := g.cmd.Run("gh", args...)
	if err != nil {
		return nil, fmt.Errorf("gh issue list: %w", err)
	}

	var issues []ghIssue
	if err := json.Unmarshal(out, &issues); err != nil {
		return nil, fmt.Errorf("parse gh output: %w", err)
	}

	tasks := make([]Task, len(issues))
	for i, issue := range issues {
		tasks[i] = Task{
			ID:        fmt.Sprintf("%d:%s", issue.Number, issue.Title),
			Title:     issue.Title,
			Body:      issue.Body,
			Completed: false,
		}
	}

	// Preserve closed count if we have it.
	closedCount := -1
	if g.cache != nil {
		closedCount = g.cache.closedCount
	}
	g.cache = &githubCache{
		openIssues:  tasks,
		closedCount: closedCount,
		lastFetched: time.Now(),
	}

	return tasks, nil
}

// GetAllTasks returns all open issues as tasks.
func (g *GitHubTaskSource) GetAllTasks() ([]Task, error) {
	return g.fetchOpenIssues()
}

// GetNextTask returns the first open issue, or nil if none remain.
func (g *GitHubTaskSource) GetNextTask() (*Task, error) {
	tasks, err := g.fetchOpenIssues()
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	return &tasks[0], nil
}

// MarkComplete closes a GitHub issue. id must be in "number:title" format.
func (g *GitHubTaskSource) MarkComplete(id string) error {
	numStr, _, _ := strings.Cut(id, ":")
	issueNumber, err := strconv.Atoi(numStr)
	if err != nil {
		return fmt.Errorf("Invalid issue ID: %s", id)
	}

	_, err = g.cmd.Run("gh", "issue", "close",
		strconv.Itoa(issueNumber),
		"--repo", g.repoFlag(),
	)
	if err != nil {
		return fmt.Errorf("gh issue close: %w", err)
	}

	g.mu.Lock()
	g.invalidateCache()
	g.mu.Unlock()

	return nil
}

// CountRemaining returns the number of open issues.
func (g *GitHubTaskSource) CountRemaining() (int, error) {
	tasks, err := g.fetchOpenIssues()
	if err != nil {
		return 0, err
	}
	return len(tasks), nil
}

// CountCompleted returns the number of closed issues.
func (g *GitHubTaskSource) CountCompleted() (int, error) {
	g.mu.Lock()
	if g.isCacheValid() && g.cache.closedCount >= 0 {
		count := g.cache.closedCount
		g.mu.Unlock()
		return count, nil
	}
	g.mu.Unlock()

	args := []string{
		"issue", "list",
		"--repo", g.repoFlag(),
		"--state", "closed",
		"--json", "number",
		"--limit", "1000",
	}
	if g.label != "" {
		args = append(args, "--label", g.label)
	}

	out, err := g.cmd.Run("gh", args...)
	if err != nil {
		return 0, fmt.Errorf("gh issue list (closed): %w", err)
	}

	var issues []ghIssue
	if err := json.Unmarshal(out, &issues); err != nil {
		return 0, fmt.Errorf("parse gh output: %w", err)
	}

	closedCount := len(issues)

	g.mu.Lock()
	if g.cache != nil {
		g.cache.closedCount = closedCount
	}
	g.mu.Unlock()

	return closedCount, nil
}

// GetIssueBody fetches the full body of a specific issue.
func (g *GitHubTaskSource) GetIssueBody(id string) (string, error) {
	numStr, _, _ := strings.Cut(id, ":")
	issueNumber, err := strconv.Atoi(numStr)
	if err != nil {
		return "", nil
	}

	out, err := g.cmd.Run("gh", "issue", "view",
		strconv.Itoa(issueNumber),
		"--repo", g.repoFlag(),
		"--json", "body",
	)
	if err != nil {
		return "", fmt.Errorf("gh issue view: %w", err)
	}

	var result struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return "", fmt.Errorf("parse gh output: %w", err)
	}

	return result.Body, nil
}

// Compile-time interface check.
var _ TaskSource = (*GitHubTaskSource)(nil)
