package tasks

import (
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const maxFlushRetries = 3

// CachedTaskSourceOptions configures a CachedTaskSource.
type CachedTaskSourceOptions struct {
	// FlushIntervalMs is how often to flush pending completions to disk (ms).
	// Set to 0 to disable auto-flush (manual flush only).
	// Default: 1000ms
	FlushIntervalMs int
}

// CachedTaskSource wraps any TaskSource with in-memory caching.
// It loads tasks once and caches them, tracks completions in memory
// for instant filtering, and batches MarkComplete writes with debouncing.
//
// Caller must call Flush() before process exit to persist changes.
type CachedTaskSource struct {
	mu                 sync.Mutex
	inner              TaskSource
	cachedTasks        []Task
	cacheValid         bool
	pendingCompletions map[string]struct{}
	flushTimer         *time.Timer
	flushIntervalMs    int
	flushRetryCount    int
	isFlushing         bool
	flushQueued        bool
	// flushErrCh receives fatal flush errors (after all retries exhausted).
	// The execution loop should select on this to abort when persistence fails.
	flushErrCh chan error
}

// NewCachedTaskSource creates a new CachedTaskSource wrapping the given source.
func NewCachedTaskSource(inner TaskSource, opts *CachedTaskSourceOptions) *CachedTaskSource {
	intervalMs := 1000
	if opts != nil {
		intervalMs = opts.FlushIntervalMs
	}
	return &CachedTaskSource{
		inner:              inner,
		pendingCompletions: make(map[string]struct{}),
		flushIntervalMs:    intervalMs,
		flushErrCh:         make(chan error, 1),
	}
}

// Type returns the inner source's type.
func (c *CachedTaskSource) Type() TaskSourceType {
	return c.inner.Type()
}

// Inner returns the underlying task source.
func (c *CachedTaskSource) Inner() TaskSource {
	return c.inner
}

// IsYamlSource checks if the inner source is a YamlTaskSource.
func (c *CachedTaskSource) IsYamlSource() bool {
	_, ok := c.inner.(*YamlTaskSource)
	return ok
}

// IsJsonSource checks if the inner source is a JsonTaskSource.
func (c *CachedTaskSource) IsJsonSource() bool {
	_, ok := c.inner.(*JsonTaskSource)
	return ok
}

// SupportsParallelGroups checks if the inner source supports parallel groups (YAML or JSON).
func (c *CachedTaskSource) SupportsParallelGroups() bool {
	_, ok := c.inner.(GroupableTaskSource)
	return ok
}

// GetAllTasks returns all remaining tasks, filtering out pending completions.
func (c *CachedTaskSource) GetAllTasks() ([]Task, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.cacheValid {
		tasks, err := c.inner.GetAllTasks()
		if err != nil {
			return nil, err
		}
		c.cachedTasks = tasks
		c.cacheValid = true
	}

	var result []Task
	for _, t := range c.cachedTasks {
		if _, pending := c.pendingCompletions[t.ID]; !pending {
			result = append(result, t)
		}
	}
	return result, nil
}

// GetNextTask returns the next task to execute, or nil if none remain.
func (c *CachedTaskSource) GetNextTask() (*Task, error) {
	tasks, err := c.GetAllTasks()
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	return &tasks[0], nil
}

// MarkComplete marks a task as complete (buffered, flushed on timer or explicit Flush).
func (c *CachedTaskSource) MarkComplete(id string) error {
	c.mu.Lock()
	c.pendingCompletions[id] = struct{}{}
	c.scheduleFlushLocked()
	c.mu.Unlock()
	return nil
}

// CountRemaining returns the number of remaining tasks.
func (c *CachedTaskSource) CountRemaining() (int, error) {
	tasks, err := c.GetAllTasks()
	if err != nil {
		return 0, err
	}
	return len(tasks), nil
}

// CountCompleted returns the number of completed tasks (inner + pending).
func (c *CachedTaskSource) CountCompleted() (int, error) {
	innerCompleted, err := c.inner.CountCompleted()
	if err != nil {
		return 0, err
	}
	c.mu.Lock()
	pendingCount := len(c.pendingCompletions)
	c.mu.Unlock()
	return innerCompleted + pendingCount, nil
}

// GetTasksInGroup returns tasks in a specific parallel group, filtering pending completions.
func (c *CachedTaskSource) GetTasksInGroup(group int) ([]Task, error) {
	groupable, ok := c.inner.(GroupableTaskSource)
	if !ok {
		return nil, fmt.Errorf("Inner task source does not support getTasksInGroup")
	}
	tasks, err := groupable.GetTasksInGroup(group)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var result []Task
	for _, t := range tasks {
		if _, pending := c.pendingCompletions[t.ID]; !pending {
			result = append(result, t)
		}
	}
	return result, nil
}

// parallelGrouper is implemented by task sources that support GetParallelGroup.
type parallelGrouper interface {
	GetParallelGroup(title string) (int, error)
}

// GetParallelGroup returns the parallel group of a task (YAML or JSON sources).
func (c *CachedTaskSource) GetParallelGroup(title string) (int, error) {
	if pg, ok := c.inner.(parallelGrouper); ok {
		return pg.GetParallelGroup(title)
	}
	return 0, nil
}

// GetPipelineNames delegates to the inner source if it supports pipelines.
func (c *CachedTaskSource) GetPipelineNames() ([]string, error) {
	pipelineSrc, ok := c.inner.(PipelineTaskSource)
	if !ok {
		return nil, fmt.Errorf("inner task source does not support pipeline mode")
	}
	return pipelineSrc.GetPipelineNames()
}

// GetTasksInPipeline returns incomplete tasks in a pipeline, filtering pending completions.
func (c *CachedTaskSource) GetTasksInPipeline(pipeline string) ([]Task, error) {
	pipelineSrc, ok := c.inner.(PipelineTaskSource)
	if !ok {
		return nil, fmt.Errorf("inner task source does not support pipeline mode")
	}
	tasks, err := pipelineSrc.GetTasksInPipeline(pipeline)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var result []Task
	for _, t := range tasks {
		if _, pending := c.pendingCompletions[t.ID]; !pending {
			result = append(result, t)
		}
	}
	return result, nil
}

// Flush writes all pending completions to the underlying source.
// Safe to call multiple times; no-op if nothing pending.
// Always call this before process exit to ensure data is persisted.
func (c *CachedTaskSource) Flush() error {
	c.mu.Lock()

	if c.isFlushing {
		c.flushQueued = true
		c.mu.Unlock()
		return nil
	}
	c.isFlushing = true

	if c.flushTimer != nil {
		c.flushTimer.Stop()
		c.flushTimer = nil
	}

	if len(c.pendingCompletions) == 0 {
		c.isFlushing = false
		if c.flushQueued {
			c.flushQueued = false
			c.scheduleFlushLocked()
		}
		c.mu.Unlock()
		return nil
	}

	// Snapshot pending IDs to flush while releasing the lock for I/O.
	toFlush := make([]string, 0, len(c.pendingCompletions))
	for id := range c.pendingCompletions {
		toFlush = append(toFlush, id)
	}
	c.mu.Unlock()

	// Write pending completions, removing each after success to avoid duplicates on retry.
	var flushErr error
	for _, id := range toFlush {
		if err := c.inner.MarkComplete(id); err != nil {
			flushErr = err
			break
		}
		c.mu.Lock()
		delete(c.pendingCompletions, id)
		c.mu.Unlock()
	}

	c.mu.Lock()
	if flushErr == nil {
		// Invalidate cache so next read picks up any external changes.
		c.cachedTasks = nil
		c.cacheValid = false
	}
	c.isFlushing = false
	if c.flushQueued {
		c.flushQueued = false
		c.scheduleFlushLocked()
	}
	c.mu.Unlock()

	return flushErr
}

// InvalidateCache clears the cache without flushing pending completions.
func (c *CachedTaskSource) InvalidateCache() {
	c.mu.Lock()
	c.cachedTasks = nil
	c.cacheValid = false
	c.mu.Unlock()
}

// HasPendingWrites returns true if there are pending completions waiting to be flushed.
func (c *CachedTaskSource) HasPendingWrites() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.pendingCompletions) > 0
}

// FlushErrCh returns a channel that receives a fatal flush error after all
// retries are exhausted.  The execution loop should select on this between
// tasks and abort if an error arrives.
func (c *CachedTaskSource) FlushErrCh() <-chan error {
	return c.flushErrCh
}

// Dispose cancels any pending flush timer. Call when done with the source.
func (c *CachedTaskSource) Dispose() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.flushTimer != nil {
		c.flushTimer.Stop()
		c.flushTimer = nil
	}
}

// scheduleFlushLocked schedules a debounced flush. Caller must hold c.mu.
func (c *CachedTaskSource) scheduleFlushLocked() {
	if c.flushIntervalMs == 0 || c.flushTimer != nil {
		return
	}
	c.flushTimer = time.AfterFunc(time.Duration(c.flushIntervalMs)*time.Millisecond, c.timerFlush)
}

// timerFlush is the callback for the debounced flush timer.
func (c *CachedTaskSource) timerFlush() {
	c.mu.Lock()
	c.flushTimer = nil
	c.mu.Unlock()

	err := c.Flush()

	c.mu.Lock()
	defer c.mu.Unlock()

	if err != nil {
		c.flushRetryCount++
		if c.flushRetryCount < maxFlushRetries {
			slog.Warn("CachedTaskSource: failed to flush", "retry", c.flushRetryCount, "maxRetries", maxFlushRetries, "error", err)
			c.scheduleFlushLocked()
		} else {
			slog.Error("CachedTaskSource: failed to flush after all retries", "retries", maxFlushRetries, "error", err)
			c.flushRetryCount = 0
			// Signal the execution loop that persistence is broken.
			select {
			case c.flushErrCh <- fmt.Errorf("flush failed after %d retries: %w", maxFlushRetries, err):
			default: // don't block if already signaled
			}
		}
	} else {
		c.flushRetryCount = 0
	}
}

// WithCache wraps a TaskSource with caching.
func WithCache(source TaskSource, opts *CachedTaskSourceOptions) *CachedTaskSource {
	return NewCachedTaskSource(source, opts)
}

// GetAllTasksIncludingCompleted delegates to the inner source if it supports DAG mode.
func (c *CachedTaskSource) GetAllTasksIncludingCompleted() ([]Task, error) {
	dagSrc, ok := c.inner.(DAGTaskSource)
	if !ok {
		return nil, fmt.Errorf("inner task source does not support DAG mode")
	}
	return dagSrc.GetAllTasksIncludingCompleted()
}

// Compile-time interface checks.
var (
	_ TaskSource          = (*CachedTaskSource)(nil)
	_ GroupableTaskSource = (*CachedTaskSource)(nil)
	_ PipelineTaskSource  = (*CachedTaskSource)(nil)
	_ DAGTaskSource       = (*CachedTaskSource)(nil)
)
