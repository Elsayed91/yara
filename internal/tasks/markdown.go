package tasks

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Regex patterns matching the TypeScript reference exactly:
//
//	incomplete: /^- \[ \] (.+)$/
//	complete:   /^- \[x\] /i
var (
	incompleteTaskRe      = regexp.MustCompile(`^- \[ \] (.+)$`)
	completeTaskRe        = regexp.MustCompile(`(?i)^- \[x\] `)
	completeTaskCaptureRe = regexp.MustCompile(`(?i)^- \[x\] (.+)$`)
)

// cachedContent holds parsed file data for performance, matching the TS CachedContent interface.
type cachedContent struct {
	content         string
	lines           []string
	incompleteTasks []Task
	remainingCount  int
	completedCount  int
	fileMtime       int64
}

// MarkdownTaskSource reads tasks from markdown files with checkbox format.
// Format: "- [ ] Task description" (incomplete) or "- [x] Task description" (complete).
type MarkdownTaskSource struct {
	filePath string
	cache    *cachedContent
}

// NewMarkdownTaskSource creates a new MarkdownTaskSource for the given file path.
func NewMarkdownTaskSource(filePath string) *MarkdownTaskSource {
	return &MarkdownTaskSource{filePath: filePath}
}

// Type returns TaskSourceMarkdown.
func (m *MarkdownTaskSource) Type() TaskSourceType {
	return TaskSourceMarkdown
}

// readFileNormalized reads file content and normalizes line endings to Unix format.
func readFileNormalized(filePath string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	content := string(data)
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	return content, nil
}

// getFileMtime returns the file's modification time in nanoseconds, or 0 on error.
func (m *MarkdownTaskSource) getFileMtime() int64 {
	info, err := os.Stat(m.filePath)
	if err != nil {
		return 0
	}
	return info.ModTime().UnixMilli()
}

// loadCache reads and parses the file, populating the cache.
func (m *MarkdownTaskSource) loadCache() (*cachedContent, error) {
	fileMtime := m.getFileMtime()
	content, err := readFileNormalized(m.filePath)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(content, "\n")
	var incompleteTasks []Task
	remainingCount := 0
	completedCount := 0

	for i, line := range lines {
		// Match incomplete tasks: ^- \[ \] (.+)$
		if matches := incompleteTaskRe.FindStringSubmatch(line); matches != nil {
			incompleteTasks = append(incompleteTasks, Task{
				ID:        strconv.Itoa(i + 1), // 1-based line number as ID
				Title:     strings.TrimSpace(matches[1]),
				Completed: false,
			})
			remainingCount++
		}

		// Match completed tasks: ^- \[x\] (case-insensitive)
		if completeTaskRe.MatchString(line) {
			completedCount++
		}
	}

	m.cache = &cachedContent{
		content:         content,
		lines:           lines,
		incompleteTasks: incompleteTasks,
		remainingCount:  remainingCount,
		completedCount:  completedCount,
		fileMtime:       fileMtime,
	}
	return m.cache, nil
}

// getCache returns the cached content, reloading if the file was modified externally.
func (m *MarkdownTaskSource) getCache() (*cachedContent, error) {
	if m.cache == nil {
		return m.loadCache()
	}
	// Check if file was modified externally.
	currentMtime := m.getFileMtime()
	if currentMtime != m.cache.fileMtime {
		return m.loadCache()
	}
	return m.cache, nil
}

// invalidateCache clears the cached content.
func (m *MarkdownTaskSource) invalidateCache() {
	m.cache = nil
}

// GetAllTasks returns all incomplete tasks.
func (m *MarkdownTaskSource) GetAllTasks() ([]Task, error) {
	cache, err := m.getCache()
	if err != nil {
		return nil, err
	}
	// Return a copy to prevent mutation of the cache.
	result := make([]Task, len(cache.incompleteTasks))
	copy(result, cache.incompleteTasks)
	return result, nil
}

// GetNextTask returns the first incomplete task, or nil if none remain.
func (m *MarkdownTaskSource) GetNextTask() (*Task, error) {
	cache, err := m.getCache()
	if err != nil {
		return nil, err
	}
	if len(cache.incompleteTasks) == 0 {
		return nil, nil
	}
	task := cache.incompleteTasks[0]
	return &task, nil
}

// MarkComplete marks a task as complete by replacing "- [ ]" with "- [x]" at the given line.
func (m *MarkdownTaskSource) MarkComplete(id string) error {
	// Force fresh read to avoid stale data.
	m.invalidateCache()
	content, err := readFileNormalized(m.filePath)
	if err != nil {
		return err
	}
	lines := strings.Split(content, "\n")
	lineNumber, err := strconv.Atoi(id)
	if err != nil {
		return fmt.Errorf("invalid task id %q: %w", id, err)
	}
	lineIndex := lineNumber - 1

	if lineIndex >= 0 && lineIndex < len(lines) {
		// Replace "- [ ]" with "- [x]" — matches TS: lines[lineNumber].replace(/^- \[ \] /, "- [x] ")
		lines[lineIndex] = strings.Replace(lines[lineIndex], "- [ ] ", "- [x] ", 1)
		if err := atomicWriteFile(m.filePath, []byte(strings.Join(lines, "\n")), 0644); err != nil {
			return err
		}
		// Invalidate cache after modification.
		m.invalidateCache()
	}
	return nil
}

// CountRemaining returns the number of incomplete tasks.
func (m *MarkdownTaskSource) CountRemaining() (int, error) {
	cache, err := m.getCache()
	if err != nil {
		return 0, err
	}
	return cache.remainingCount, nil
}

// CountCompleted returns the number of completed tasks.
func (m *MarkdownTaskSource) CountCompleted() (int, error) {
	cache, err := m.getCache()
	if err != nil {
		return 0, err
	}
	return cache.completedCount, nil
}

// GetAllTasksIncludingCompleted returns ALL tasks regardless of completion status.
func (m *MarkdownTaskSource) GetAllTasksIncludingCompleted() ([]Task, error) {
	cache, err := m.getCache()
	if err != nil {
		return nil, err
	}
	var all []Task
	for i, line := range cache.lines {
		if matches := incompleteTaskRe.FindStringSubmatch(line); matches != nil {
			all = append(all, Task{
				ID:        strconv.Itoa(i + 1),
				Title:     strings.TrimSpace(matches[1]),
				Completed: false,
			})
		} else if matches := completeTaskCaptureRe.FindStringSubmatch(line); matches != nil {
			all = append(all, Task{
				ID:        strconv.Itoa(i + 1),
				Title:     strings.TrimSpace(matches[1]),
				Completed: true,
			})
		}
	}
	return all, nil
}

// Compile-time interface check.
var _ TaskSource = (*MarkdownTaskSource)(nil)
