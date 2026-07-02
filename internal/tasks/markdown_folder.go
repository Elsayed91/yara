package tasks

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// fileCacheEntry holds parsed data for a single markdown file.
type fileCacheEntry struct {
	content         string
	lines           []string
	incompleteTasks []Task
	remainingCount  int
	completedCount  int
}

// folderCache holds cached data for the entire folder.
type folderCache struct {
	files          map[string]*fileCacheEntry
	fileMtimes     map[string]int64
	allTasks       []Task
	totalRemaining int
	totalCompleted int
}

// MarkdownFolderTaskSource reads tasks from multiple markdown files in a folder.
// Each task ID includes the source file for proper tracking: "filename.md:lineNumber".
//
// Performance optimized: caches all file contents and task counts to avoid
// redundant file reads across GetAllTasks(), CountRemaining(), and CountCompleted().
type MarkdownFolderTaskSource struct {
	folderPath    string
	markdownFiles []string
	cache         *folderCache
}

// NewMarkdownFolderTaskSource creates a new MarkdownFolderTaskSource for the given folder path.
func NewMarkdownFolderTaskSource(folderPath string) *MarkdownFolderTaskSource {
	m := &MarkdownFolderTaskSource{folderPath: folderPath}
	m.markdownFiles = m.scanForMarkdownFiles()
	return m
}

// Type returns TaskSourceMarkdownFolder.
func (m *MarkdownFolderTaskSource) Type() TaskSourceType {
	return TaskSourceMarkdownFolder
}

// scanForMarkdownFiles scans the folder for .md files, sorted alphabetically.
func (m *MarkdownFolderTaskSource) scanForMarkdownFiles() []string {
	var files []string

	entries, err := os.ReadDir(m.folderPath)
	if err != nil {
		// Folder doesn't exist or can't be read.
		return files
	}

	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
			files = append(files, filepath.Join(m.folderPath, entry.Name()))
		}
	}

	sort.Strings(files)
	return files
}

// parseTaskId parses a task ID ("filename.md:lineNumber") into file path and line number.
func (m *MarkdownFolderTaskSource) parseTaskId(id string) (filePath string, lineNumber int, err error) {
	lastColon := strings.LastIndex(id, ":")
	if lastColon == -1 {
		return "", 0, fmt.Errorf("invalid task ID format: %s", id)
	}
	fileName := id[:lastColon]
	lineStr := id[lastColon+1:]

	n := 0
	for _, c := range lineStr {
		if c < '0' || c > '9' {
			return "", 0, fmt.Errorf("invalid task ID format: %s", id)
		}
		n = n*10 + int(c-'0')
	}

	return filepath.Join(m.folderPath, fileName), n, nil
}

// createTaskId creates a task ID from file path and line number.
func (m *MarkdownFolderTaskSource) createTaskId(filePath string, lineNumber int) string {
	fileName := filepath.Base(filePath)
	return fmt.Sprintf("%s:%d", fileName, lineNumber)
}

// getFileMtime returns the file's modification time in milliseconds, or 0 on error.
func getFileMtime(filePath string) int64 {
	info, err := os.Stat(filePath)
	if err != nil {
		return 0
	}
	return info.ModTime().UnixMilli()
}

// loadCache reads and parses all files, populating the folder cache.
func (m *MarkdownFolderTaskSource) loadCache() (*folderCache, error) {
	files := make(map[string]*fileCacheEntry)
	fileMtimes := make(map[string]int64)
	var allTasks []Task
	totalRemaining := 0
	totalCompleted := 0

	for _, filePath := range m.markdownFiles {
		fileMtimes[filePath] = getFileMtime(filePath)
		content, err := readFileNormalized(filePath)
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
				task := Task{
					ID:        m.createTaskId(filePath, i+1),
					Title:     strings.TrimSpace(matches[1]),
					Completed: false,
				}
				incompleteTasks = append(incompleteTasks, task)
				allTasks = append(allTasks, task)
				remainingCount++
			}

			// Match completed tasks: ^- \[x\] (case-insensitive)
			if completeTaskRe.MatchString(line) {
				completedCount++
			}
		}

		files[filePath] = &fileCacheEntry{
			content:         content,
			lines:           lines,
			incompleteTasks: incompleteTasks,
			remainingCount:  remainingCount,
			completedCount:  completedCount,
		}

		totalRemaining += remainingCount
		totalCompleted += completedCount
	}

	m.cache = &folderCache{
		files:          files,
		fileMtimes:     fileMtimes,
		allTasks:       allTasks,
		totalRemaining: totalRemaining,
		totalCompleted: totalCompleted,
	}
	return m.cache, nil
}

// isCacheStale checks if any cached file has been modified externally.
func (m *MarkdownFolderTaskSource) isCacheStale() bool {
	if m.cache == nil {
		return true
	}
	for filePath, cachedMtime := range m.cache.fileMtimes {
		if getFileMtime(filePath) != cachedMtime {
			return true
		}
	}
	return false
}

// getCache returns the cached data, reloading if any file was modified externally.
func (m *MarkdownFolderTaskSource) getCache() (*folderCache, error) {
	if m.cache == nil || m.isCacheStale() {
		return m.loadCache()
	}
	return m.cache, nil
}

// invalidateCache clears the cached data.
func (m *MarkdownFolderTaskSource) invalidateCache() {
	m.cache = nil
}

// GetAllTasks returns all incomplete tasks across all files.
func (m *MarkdownFolderTaskSource) GetAllTasks() ([]Task, error) {
	cache, err := m.getCache()
	if err != nil {
		return nil, err
	}
	result := make([]Task, len(cache.allTasks))
	copy(result, cache.allTasks)
	return result, nil
}

// GetNextTask returns the first incomplete task, or nil if none remain.
func (m *MarkdownFolderTaskSource) GetNextTask() (*Task, error) {
	cache, err := m.getCache()
	if err != nil {
		return nil, err
	}
	if len(cache.allTasks) == 0 {
		return nil, nil
	}
	task := cache.allTasks[0]
	return &task, nil
}

// MarkComplete marks a task as complete by replacing "- [ ]" with "- [x]" at the given line.
func (m *MarkdownFolderTaskSource) MarkComplete(id string) error {
	filePath, lineNumber, err := m.parseTaskId(id)
	if err != nil {
		return err
	}
	// Force fresh read for modification to avoid stale data.
	m.invalidateCache()
	content, err := readFileNormalized(filePath)
	if err != nil {
		return err
	}
	lines := strings.Split(content, "\n")
	lineIndex := lineNumber - 1

	if lineIndex >= 0 && lineIndex < len(lines) {
		lines[lineIndex] = strings.Replace(lines[lineIndex], "- [ ] ", "- [x] ", 1)
		if err := atomicWriteFile(filePath, []byte(strings.Join(lines, "\n")), 0644); err != nil {
			return err
		}
		// Invalidate cache after modification.
		m.invalidateCache()
	}
	return nil
}

// CountRemaining returns the total number of incomplete tasks across all files.
func (m *MarkdownFolderTaskSource) CountRemaining() (int, error) {
	cache, err := m.getCache()
	if err != nil {
		return 0, err
	}
	return cache.totalRemaining, nil
}

// CountCompleted returns the total number of completed tasks across all files.
func (m *MarkdownFolderTaskSource) CountCompleted() (int, error) {
	cache, err := m.getCache()
	if err != nil {
		return 0, err
	}
	return cache.totalCompleted, nil
}

// GetMarkdownFiles returns the list of markdown files in the folder.
func (m *MarkdownFolderTaskSource) GetMarkdownFiles() []string {
	result := make([]string, len(m.markdownFiles))
	copy(result, m.markdownFiles)
	return result
}

// Compile-time interface check.
var _ TaskSource = (*MarkdownFolderTaskSource)(nil)
