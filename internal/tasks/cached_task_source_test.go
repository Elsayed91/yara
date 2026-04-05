package tasks

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// mockTaskSource is a controllable TaskSource for testing CachedTaskSource.
type mockTaskSource struct {
	mu             sync.Mutex
	sourceType     TaskSourceType
	tasks          []Task
	completedIDs   map[string]bool
	markCompleteFn func(id string) error // optional override
}

func newMockTaskSource(tasks []Task) *mockTaskSource {
	return &mockTaskSource{
		sourceType:   TaskSourceYAML,
		tasks:        tasks,
		completedIDs: make(map[string]bool),
	}
}

func (m *mockTaskSource) Type() TaskSourceType {
	return m.sourceType
}

func (m *mockTaskSource) GetAllTasks() ([]Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []Task
	for _, t := range m.tasks {
		if !m.completedIDs[t.ID] {
			result = append(result, t)
		}
	}
	return result, nil
}

func (m *mockTaskSource) GetNextTask() (*Task, error) {
	tasks, err := m.GetAllTasks()
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	return &tasks[0], nil
}

func (m *mockTaskSource) MarkComplete(id string) error {
	if m.markCompleteFn != nil {
		return m.markCompleteFn(id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.completedIDs[id] = true
	return nil
}

func (m *mockTaskSource) CountRemaining() (int, error) {
	tasks, err := m.GetAllTasks()
	if err != nil {
		return 0, err
	}
	return len(tasks), nil
}

func (m *mockTaskSource) CountCompleted() (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.completedIDs), nil
}

// mockGroupableSource adds parallel group support to mockTaskSource.
type mockGroupableSource struct {
	mockTaskSource
}

func newMockGroupableSource(tasks []Task) *mockGroupableSource {
	return &mockGroupableSource{
		mockTaskSource: mockTaskSource{
			sourceType:   TaskSourceYAML,
			tasks:        tasks,
			completedIDs: make(map[string]bool),
		},
	}
}

func (m *mockGroupableSource) GetTasksInGroup(group int) ([]Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []Task
	for _, t := range m.tasks {
		if !m.completedIDs[t.ID] && t.ParallelGroup == group {
			result = append(result, t)
		}
	}
	return result, nil
}

func (m *mockGroupableSource) GetParallelGroup(title string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tasks {
		if t.Title == title {
			return t.ParallelGroup, nil
		}
	}
	return 0, nil
}

func TestCachedTaskSource_Type(t *testing.T) {
	inner := newMockTaskSource(nil)
	inner.sourceType = TaskSourceJSON
	cached := NewCachedTaskSource(inner, nil)

	if cached.Type() != TaskSourceJSON {
		t.Errorf("Type() = %q, want %q", cached.Type(), TaskSourceJSON)
	}
}

func TestCachedTaskSource_Inner(t *testing.T) {
	inner := newMockTaskSource(nil)
	cached := NewCachedTaskSource(inner, nil)

	if cached.Inner() != inner {
		t.Error("Inner() did not return the wrapped source")
	}
}

func TestCachedTaskSource_GetAllTasks_Caching(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
		{ID: "2", Title: "Task B"},
	}
	inner := newMockTaskSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	// First call loads from inner.
	got, err := cached.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d tasks, want 2", len(got))
	}

	// Modify inner directly — cached should NOT see the change.
	inner.mu.Lock()
	inner.tasks = append(inner.tasks, Task{ID: "3", Title: "Task C"})
	inner.mu.Unlock()

	got, err = cached.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d tasks after cache, want 2 (cached)", len(got))
	}
}

func TestCachedTaskSource_GetAllTasks_FiltersPending(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
		{ID: "2", Title: "Task B"},
		{ID: "3", Title: "Task C"},
	}
	inner := newMockTaskSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	if err := cached.MarkComplete("2"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	got, err := cached.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d tasks, want 2", len(got))
	}
	if got[0].ID != "1" || got[1].ID != "3" {
		t.Errorf("got IDs [%s, %s], want [1, 3]", got[0].ID, got[1].ID)
	}
}

func TestCachedTaskSource_GetNextTask(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
		{ID: "2", Title: "Task B"},
	}
	inner := newMockTaskSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	task, err := cached.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task == nil || task.ID != "1" {
		t.Fatalf("GetNextTask = %v, want task with ID 1", task)
	}

	// Mark first complete, next should be second.
	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}
	task, err = cached.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task == nil || task.ID != "2" {
		t.Fatalf("GetNextTask = %v, want task with ID 2", task)
	}
}

func TestCachedTaskSource_GetNextTask_Empty(t *testing.T) {
	inner := newMockTaskSource(nil)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	task, err := cached.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task != nil {
		t.Fatalf("GetNextTask = %v, want nil", task)
	}
}

func TestCachedTaskSource_CountRemaining(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
		{ID: "2", Title: "Task B"},
		{ID: "3", Title: "Task C"},
	}
	inner := newMockTaskSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	count, err := cached.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if count != 3 {
		t.Errorf("CountRemaining = %d, want 3", count)
	}

	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}
	count, err = cached.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if count != 2 {
		t.Errorf("CountRemaining = %d, want 2", count)
	}
}

func TestCachedTaskSource_CountCompleted(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
		{ID: "2", Title: "Task B"},
	}
	inner := newMockTaskSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	count, err := cached.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if count != 0 {
		t.Errorf("CountCompleted = %d, want 0", count)
	}

	// Pending completion (not flushed) still counts.
	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}
	count, err = cached.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if count != 1 {
		t.Errorf("CountCompleted = %d, want 1 (0 inner + 1 pending)", count)
	}

	// After flush, inner source has the completion.
	if err := cached.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	count, err = cached.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if count != 1 {
		t.Errorf("CountCompleted = %d, want 1 (1 inner + 0 pending)", count)
	}
}

func TestCachedTaskSource_Flush(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
		{ID: "2", Title: "Task B"},
	}
	inner := newMockTaskSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}
	if !cached.HasPendingWrites() {
		t.Error("HasPendingWrites = false, want true")
	}

	if err := cached.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	if cached.HasPendingWrites() {
		t.Error("HasPendingWrites = true after flush, want false")
	}

	// Inner source should have the completion.
	inner.mu.Lock()
	if !inner.completedIDs["1"] {
		t.Error("inner source did not receive completion for ID 1")
	}
	inner.mu.Unlock()
}

func TestCachedTaskSource_Flush_NoOp(t *testing.T) {
	inner := newMockTaskSource(nil)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	// Flush with nothing pending should be a no-op.
	if err := cached.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
}

func TestCachedTaskSource_Flush_InvalidatesCache(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
		{ID: "2", Title: "Task B"},
	}
	inner := newMockTaskSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	// Load cache.
	if _, err := cached.GetAllTasks(); err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}

	// Mark and flush.
	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}
	if err := cached.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	// After flush, cache is invalidated. Next call reloads from inner.
	got, err := cached.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d tasks after flush, want 1", len(got))
	}
	if got[0].ID != "2" {
		t.Errorf("got task ID %q, want %q", got[0].ID, "2")
	}
}

func TestCachedTaskSource_Flush_PartialFailure(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
		{ID: "2", Title: "Task B"},
		{ID: "3", Title: "Task C"},
	}
	inner := newMockTaskSource(tasks)

	callCount := 0
	inner.markCompleteFn = func(id string) error {
		callCount++
		if callCount == 2 {
			return fmt.Errorf("disk error")
		}
		inner.mu.Lock()
		inner.completedIDs[id] = true
		inner.mu.Unlock()
		return nil
	}

	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	// Mark all three complete.
	for _, id := range []string{"1", "2", "3"} {
		if err := cached.MarkComplete(id); err != nil {
			t.Fatalf("MarkComplete(%s): %v", id, err)
		}
	}

	// Flush should fail partway through.
	err := cached.Flush()
	if err == nil {
		t.Fatal("expected flush error, got nil")
	}

	// One completion was written before the failure (order is map iteration, so at least 1).
	if cached.HasPendingWrites() != true {
		t.Error("should still have pending writes after partial failure")
	}
}

func TestCachedTaskSource_InvalidateCache(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A"},
	}
	inner := newMockTaskSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	// Load cache.
	got, err := cached.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d tasks, want 1", len(got))
	}

	// Add a task to inner.
	inner.mu.Lock()
	inner.tasks = append(inner.tasks, Task{ID: "2", Title: "Task B"})
	inner.mu.Unlock()

	// Still cached — shouldn't see new task.
	got, err = cached.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d tasks (cached), want 1", len(got))
	}

	// Invalidate.
	cached.InvalidateCache()

	// Now should see both tasks.
	got, err = cached.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d tasks after invalidate, want 2", len(got))
	}
}

func TestCachedTaskSource_HasPendingWrites(t *testing.T) {
	inner := newMockTaskSource([]Task{{ID: "1", Title: "Task A"}})
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	if cached.HasPendingWrites() {
		t.Error("HasPendingWrites = true, want false (nothing pending)")
	}

	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}
	if !cached.HasPendingWrites() {
		t.Error("HasPendingWrites = false, want true")
	}

	if err := cached.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if cached.HasPendingWrites() {
		t.Error("HasPendingWrites = true after flush, want false")
	}
}

func TestCachedTaskSource_Dispose(t *testing.T) {
	inner := newMockTaskSource([]Task{{ID: "1", Title: "Task A"}})
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 50})

	// Schedule a flush.
	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Dispose should cancel the timer.
	cached.Dispose()

	// Wait longer than the flush interval.
	time.Sleep(100 * time.Millisecond)

	// The completion should NOT have been flushed.
	inner.mu.Lock()
	flushed := inner.completedIDs["1"]
	inner.mu.Unlock()
	if flushed {
		t.Error("completion was flushed after Dispose, expected timer to be cancelled")
	}
}

func TestCachedTaskSource_AutoFlush(t *testing.T) {
	inner := newMockTaskSource([]Task{{ID: "1", Title: "Task A"}})
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 50})
	defer cached.Dispose()

	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Wait for auto-flush.
	time.Sleep(150 * time.Millisecond)

	inner.mu.Lock()
	flushed := inner.completedIDs["1"]
	inner.mu.Unlock()
	if !flushed {
		t.Error("completion was not auto-flushed after interval")
	}
}

func TestCachedTaskSource_DefaultFlushInterval(t *testing.T) {
	inner := newMockTaskSource(nil)
	cached := NewCachedTaskSource(inner, nil)

	if cached.flushIntervalMs != 1000 {
		t.Errorf("default flushIntervalMs = %d, want 1000", cached.flushIntervalMs)
	}
}

func TestCachedTaskSource_DisabledAutoFlush(t *testing.T) {
	inner := newMockTaskSource([]Task{{ID: "1", Title: "Task A"}})
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	time.Sleep(50 * time.Millisecond)

	// Should NOT have auto-flushed.
	inner.mu.Lock()
	flushed := inner.completedIDs["1"]
	inner.mu.Unlock()
	if flushed {
		t.Error("completion was flushed with FlushIntervalMs=0, expected no auto-flush")
	}

	// Manual flush should still work.
	if err := cached.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	inner.mu.Lock()
	flushed = inner.completedIDs["1"]
	inner.mu.Unlock()
	if !flushed {
		t.Error("manual flush did not persist completion")
	}
}

func TestCachedTaskSource_GetTasksInGroup(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A", ParallelGroup: 1},
		{ID: "2", Title: "Task B", ParallelGroup: 1},
		{ID: "3", Title: "Task C", ParallelGroup: 2},
	}
	inner := newMockGroupableSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	got, err := cached.GetTasksInGroup(1)
	if err != nil {
		t.Fatalf("GetTasksInGroup: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d tasks in group 1, want 2", len(got))
	}

	// Mark one complete, should be filtered.
	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}
	got, err = cached.GetTasksInGroup(1)
	if err != nil {
		t.Fatalf("GetTasksInGroup: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d tasks in group 1, want 1", len(got))
	}
	if got[0].ID != "2" {
		t.Errorf("got task ID %q, want %q", got[0].ID, "2")
	}
}

func TestCachedTaskSource_GetTasksInGroup_Unsupported(t *testing.T) {
	inner := newMockTaskSource(nil)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	_, err := cached.GetTasksInGroup(1)
	if err == nil {
		t.Fatal("expected error for unsupported GetTasksInGroup")
	}
	want := "Inner task source does not support getTasksInGroup"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestCachedTaskSource_GetParallelGroup(t *testing.T) {
	tasks := []Task{
		{ID: "1", Title: "Task A", ParallelGroup: 1},
		{ID: "2", Title: "Task B", ParallelGroup: 2},
	}
	inner := newMockGroupableSource(tasks)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	group, err := cached.GetParallelGroup("Task A")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 1 {
		t.Errorf("GetParallelGroup(Task A) = %d, want 1", group)
	}

	group, err = cached.GetParallelGroup("Task B")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 2 {
		t.Errorf("GetParallelGroup(Task B) = %d, want 2", group)
	}

	// Unknown task returns 0.
	group, err = cached.GetParallelGroup("Unknown")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 0 {
		t.Errorf("GetParallelGroup(Unknown) = %d, want 0", group)
	}
}

func TestCachedTaskSource_GetParallelGroup_Unsupported(t *testing.T) {
	inner := newMockTaskSource(nil)
	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 0})

	group, err := cached.GetParallelGroup("anything")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 0 {
		t.Errorf("GetParallelGroup = %d, want 0 for unsupported source", group)
	}
}

func TestCachedTaskSource_SupportsParallelGroups(t *testing.T) {
	t.Run("groupable source", func(t *testing.T) {
		inner := newMockGroupableSource(nil)
		cached := NewCachedTaskSource(inner, nil)
		if !cached.SupportsParallelGroups() {
			t.Error("SupportsParallelGroups = false, want true for groupable source")
		}
	})

	t.Run("non-groupable source", func(t *testing.T) {
		inner := newMockTaskSource(nil)
		cached := NewCachedTaskSource(inner, nil)
		if cached.SupportsParallelGroups() {
			t.Error("SupportsParallelGroups = true, want false for non-groupable source")
		}
	})
}

func TestCachedTaskSource_IsYamlSource(t *testing.T) {
	yamlPath := writeTempYAML(t, "tasks: []")
	yamlSrc := NewYamlTaskSource(yamlPath)
	cached := NewCachedTaskSource(yamlSrc, nil)

	if !cached.IsYamlSource() {
		t.Error("IsYamlSource = false, want true")
	}
	if cached.IsJsonSource() {
		t.Error("IsJsonSource = true, want false for YAML source")
	}
}

func TestCachedTaskSource_IsJsonSource(t *testing.T) {
	jsonPath := writeTempJSON(t, `{"tasks": []}`)
	jsonSrc := NewJsonTaskSource(jsonPath)
	cached := NewCachedTaskSource(jsonSrc, nil)

	if !cached.IsJsonSource() {
		t.Error("IsJsonSource = false, want true")
	}
	if cached.IsYamlSource() {
		t.Error("IsYamlSource = true, want false for JSON source")
	}
}

func TestCachedTaskSource_WithCache(t *testing.T) {
	inner := newMockTaskSource(nil)
	cached := WithCache(inner, nil)

	if cached.Inner() != inner {
		t.Error("WithCache: Inner() did not return the wrapped source")
	}
	if cached.flushIntervalMs != 1000 {
		t.Errorf("WithCache: default flushIntervalMs = %d, want 1000", cached.flushIntervalMs)
	}
}

func TestCachedTaskSource_FlushRetry(t *testing.T) {
	tasks := []Task{{ID: "1", Title: "Task A"}}
	inner := newMockTaskSource(tasks)

	failCount := 0
	inner.markCompleteFn = func(id string) error {
		failCount++
		if failCount <= 2 {
			return fmt.Errorf("transient error %d", failCount)
		}
		inner.mu.Lock()
		inner.completedIDs[id] = true
		inner.mu.Unlock()
		return nil
	}

	cached := NewCachedTaskSource(inner, &CachedTaskSourceOptions{FlushIntervalMs: 20})
	defer cached.Dispose()

	if err := cached.MarkComplete("1"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Wait for auto-flush + retries (20ms interval, up to 3 attempts).
	time.Sleep(300 * time.Millisecond)

	inner.mu.Lock()
	flushed := inner.completedIDs["1"]
	inner.mu.Unlock()
	if !flushed {
		t.Error("completion was not flushed after retries")
	}
}

// Compile-time interface checks.
var (
	_ TaskSource          = (*CachedTaskSource)(nil)
	_ GroupableTaskSource = (*CachedTaskSource)(nil)
)
