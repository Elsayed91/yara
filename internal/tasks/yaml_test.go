package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempYAML(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestYamlGetAllTasks(t *testing.T) {
	content := `tasks:
  - title: "First task"
    description: "Do first thing"
    model: "haiku"
  - title: "Done task"
    completed: true
  - title: "Second task"
    parallel_group: 1
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}

	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}

	// First incomplete task (index 0 in YAML).
	if tasks[0].ID != "task-0" {
		t.Errorf("tasks[0].ID = %q, want %q", tasks[0].ID, "task-0")
	}
	if tasks[0].Title != "First task" {
		t.Errorf("tasks[0].Title = %q, want %q", tasks[0].Title, "First task")
	}
	if tasks[0].Body != "Do first thing" {
		t.Errorf("tasks[0].Body = %q, want %q", tasks[0].Body, "Do first thing")
	}
	if tasks[0].Model != "haiku" {
		t.Errorf("tasks[0].Model = %q, want %q", tasks[0].Model, "haiku")
	}
	if tasks[0].Completed {
		t.Error("tasks[0].Completed should be false")
	}

	// Second incomplete task (index 2 in YAML, "Done task" is index 1).
	if tasks[1].ID != "task-2" {
		t.Errorf("tasks[1].ID = %q, want %q", tasks[1].ID, "task-2")
	}
	if tasks[1].ParallelGroup != 1 {
		t.Errorf("tasks[1].ParallelGroup = %d, want 1", tasks[1].ParallelGroup)
	}
}

func TestYamlDuplicateIDs(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name: "duplicate explicit ids",
			content: `tasks:
  - id: "dup"
    title: "First"
  - id: "dup"
    title: "Second"
`,
			wantErr: "duplicate YAML task id: dup",
		},
		{
			name: "explicit id collides with auto-generated id",
			content: `tasks:
  - title: "First"
  - id: "task-0"
    title: "Second"
`,
			wantErr: "duplicate YAML task id: task-0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTempYAML(t, tt.content)
			src := NewYamlTaskSource(path)

			_, err := src.GetAllTasks()
			if err == nil {
				t.Fatal("expected error for duplicate ids")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tt.wantErr)
			}

			// Validate() must reject it too, since it's the load-time check.
			if err := src.Validate(); err == nil {
				t.Fatal("expected Validate() error for duplicate ids")
			}
		})
	}
}

func TestYamlEngineField(t *testing.T) {
	content := `tasks:
  - title: "Claude task"
    model: "sonnet"
    engine: "claude"
  - title: "Gemini task"
    engine: "gemini"
  - title: "Default task"
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("got %d tasks, want 3", len(tasks))
	}
	if tasks[0].Engine != "claude" {
		t.Errorf("tasks[0].Engine = %q, want %q", tasks[0].Engine, "claude")
	}
	if tasks[1].Engine != "gemini" {
		t.Errorf("tasks[1].Engine = %q, want %q", tasks[1].Engine, "gemini")
	}
	if tasks[2].Engine != "" {
		t.Errorf("tasks[2].Engine = %q, want empty", tasks[2].Engine)
	}
}

func TestYamlGetNextTask(t *testing.T) {
	content := `tasks:
  - title: "First"
  - title: "Second"
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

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
	if task.ID != "task-0" {
		t.Errorf("ID = %q, want %q", task.ID, "task-0")
	}
}

func TestYamlGetNextTaskEmpty(t *testing.T) {
	content := `tasks:
  - title: "Done"
    completed: true
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task != nil {
		t.Errorf("GetNextTask = %v, want nil", task)
	}
}

func TestYamlMarkComplete(t *testing.T) {
	content := `tasks:
  - title: "First"
  - title: "Second"
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	if err := src.MarkComplete("task-0"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Verify the task is now completed.
	remaining, err := src.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}

	completed, err := src.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if completed != 1 {
		t.Errorf("CountCompleted = %d, want 1", completed)
	}

	// Next task should be "Second".
	task, err := src.GetNextTask()
	if err != nil {
		t.Fatalf("GetNextTask: %v", err)
	}
	if task == nil {
		t.Fatal("GetNextTask returned nil")
	}
	if task.Title != "Second" {
		t.Errorf("Title = %q, want %q", task.Title, "Second")
	}
}

func TestYamlMarkCompleteNonExistent(t *testing.T) {
	content := `tasks:
  - title: "First"
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	// Marking a non-existent task should be a no-op (matches TS behavior).
	if err := src.MarkComplete("nonexistent"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	remaining, _ := src.CountRemaining()
	if remaining != 1 {
		t.Errorf("CountRemaining = %d, want 1", remaining)
	}
}

func TestYamlCounts(t *testing.T) {
	content := `tasks:
  - title: "Todo 1"
  - title: "Done 1"
    completed: true
  - title: "Todo 2"
  - title: "Done 2"
    completed: true
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	remaining, err := src.CountRemaining()
	if err != nil {
		t.Fatalf("CountRemaining: %v", err)
	}
	if remaining != 2 {
		t.Errorf("CountRemaining = %d, want 2", remaining)
	}

	completed, err := src.CountCompleted()
	if err != nil {
		t.Fatalf("CountCompleted: %v", err)
	}
	if completed != 2 {
		t.Errorf("CountCompleted = %d, want 2", completed)
	}
}

func TestYamlType(t *testing.T) {
	src := NewYamlTaskSource("/nonexistent")
	if src.Type() != TaskSourceYAML {
		t.Errorf("Type() = %q, want %q", src.Type(), TaskSourceYAML)
	}
}

func TestYamlGetTasksInGroup(t *testing.T) {
	content := `tasks:
  - title: "Sequential"
  - title: "Group 1 A"
    parallel_group: 1
  - title: "Group 1 B"
    parallel_group: 1
  - title: "Group 2"
    parallel_group: 2
  - title: "Done in group 1"
    parallel_group: 1
    completed: true
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	// Group 0 (sequential) — only tasks without parallel_group.
	group0, err := src.GetTasksInGroup(0)
	if err != nil {
		t.Fatalf("GetTasksInGroup(0): %v", err)
	}
	if len(group0) != 1 {
		t.Fatalf("group 0: got %d tasks, want 1", len(group0))
	}
	if group0[0].Title != "Sequential" {
		t.Errorf("group0[0].Title = %q, want %q", group0[0].Title, "Sequential")
	}

	// Group 1 — excludes completed tasks.
	group1, err := src.GetTasksInGroup(1)
	if err != nil {
		t.Fatalf("GetTasksInGroup(1): %v", err)
	}
	if len(group1) != 2 {
		t.Fatalf("group 1: got %d tasks, want 2", len(group1))
	}

	// Group 2.
	group2, err := src.GetTasksInGroup(2)
	if err != nil {
		t.Fatalf("GetTasksInGroup(2): %v", err)
	}
	if len(group2) != 1 {
		t.Fatalf("group 2: got %d tasks, want 1", len(group2))
	}

	// Non-existent group.
	group99, err := src.GetTasksInGroup(99)
	if err != nil {
		t.Fatalf("GetTasksInGroup(99): %v", err)
	}
	if len(group99) != 0 {
		t.Errorf("group 99: got %d tasks, want 0", len(group99))
	}
}

func TestYamlGetParallelGroup(t *testing.T) {
	content := `tasks:
  - title: "Sequential"
  - title: "Parallel"
    parallel_group: 3
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	group, err := src.GetParallelGroup("Sequential")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 0 {
		t.Errorf("group = %d, want 0", group)
	}

	group, err = src.GetParallelGroup("Parallel")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 3 {
		t.Errorf("group = %d, want 3", group)
	}

	// Non-existent task returns 0.
	group, err = src.GetParallelGroup("nonexistent")
	if err != nil {
		t.Fatalf("GetParallelGroup: %v", err)
	}
	if group != 0 {
		t.Errorf("group = %d, want 0", group)
	}
}

// -- Config block tests --

func TestYamlGetConfigFull(t *testing.T) {
	content := `config:
  mode: pipeline
  max_parallel: 4
  engine: claude
  model: sonnet
  engine_args:
    - "--max-tokens"
    - "8192"
  merge:
    ai_resolve: false
  branch_per_task: true
  base_branch: main
  create_pr: true
  draft_pr: true
  max_retries: 3
  retry_delay: 5.0
  max_iterations: 10
tasks:
  - title: "Task A"
    pipeline: backend
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	cfg, err := src.GetConfig()
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}

	if cfg.Mode != ModePipeline {
		t.Errorf("Mode = %q, want %q", cfg.Mode, ModePipeline)
	}
	if cfg.MaxParallel != 4 {
		t.Errorf("MaxParallel = %d, want 4", cfg.MaxParallel)
	}
	if cfg.Engine != "claude" {
		t.Errorf("Engine = %q, want %q", cfg.Engine, "claude")
	}
	if cfg.Model != "sonnet" {
		t.Errorf("Model = %q, want %q", cfg.Model, "sonnet")
	}
	if len(cfg.EngineArgs) != 2 || cfg.EngineArgs[0] != "--max-tokens" {
		t.Errorf("EngineArgs = %v, want [--max-tokens 8192]", cfg.EngineArgs)
	}
	if cfg.Merge.GetAIResolve() {
		t.Error("Merge.GetAIResolve() should be false")
	}
	if cfg.BranchPerTask == nil || !*cfg.BranchPerTask {
		t.Error("BranchPerTask should be true")
	}
	if cfg.BaseBranch != "main" {
		t.Errorf("BaseBranch = %q, want %q", cfg.BaseBranch, "main")
	}
	if cfg.CreatePR == nil || !*cfg.CreatePR {
		t.Error("CreatePR should be true")
	}
	if cfg.DraftPR == nil || !*cfg.DraftPR {
		t.Error("DraftPR should be true")
	}
	if cfg.MaxRetries == nil || *cfg.MaxRetries != 3 {
		t.Errorf("MaxRetries = %v, want 3", cfg.MaxRetries)
	}
	if cfg.RetryDelay == nil || *cfg.RetryDelay != 5.0 {
		t.Errorf("RetryDelay = %v, want 5.0", cfg.RetryDelay)
	}
	if cfg.MaxIterations == nil || *cfg.MaxIterations != 10 {
		t.Errorf("MaxIterations = %v, want 10", cfg.MaxIterations)
	}
}

func TestYamlGetConfigMissing(t *testing.T) {
	content := `tasks:
  - title: "Task A"
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	cfg, err := src.GetConfig()
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	// Zero-value config when no config block.
	if cfg.Mode != "" {
		t.Errorf("Mode = %q, want empty", cfg.Mode)
	}
	if cfg.MaxParallel != 0 {
		t.Errorf("MaxParallel = %d, want 0", cfg.MaxParallel)
	}
}

func TestYamlGetConfigMergeDefaultsToAI(t *testing.T) {
	content := `config:
  mode: parallel
tasks:
  - title: "Task A"
    parallel_group: 1
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	cfg, err := src.GetConfig()
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if !cfg.Merge.GetAIResolve() {
		t.Error("Merge.GetAIResolve() should default to true")
	}
}

// -- Pipeline tests --

func TestYamlPipelineField(t *testing.T) {
	content := `config:
  mode: pipeline
tasks:
  - title: "Backend setup"
    pipeline: backend
  - title: "Frontend setup"
    pipeline: frontend
  - title: "Backend API"
    pipeline: backend
  - title: "Done"
    pipeline: backend
    completed: true
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("got %d tasks, want 3", len(tasks))
	}
	if tasks[0].Pipeline != "backend" {
		t.Errorf("tasks[0].Pipeline = %q, want %q", tasks[0].Pipeline, "backend")
	}
	if tasks[1].Pipeline != "frontend" {
		t.Errorf("tasks[1].Pipeline = %q, want %q", tasks[1].Pipeline, "frontend")
	}
}

func TestYamlGetPipelineNames(t *testing.T) {
	content := `tasks:
  - title: "A"
    pipeline: backend
  - title: "B"
    pipeline: frontend
  - title: "C"
    pipeline: backend
  - title: "D"
    pipeline: infra
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	names, err := src.GetPipelineNames()
	if err != nil {
		t.Fatalf("GetPipelineNames: %v", err)
	}
	want := []string{"backend", "frontend", "infra"}
	if len(names) != len(want) {
		t.Fatalf("got %d names, want %d", len(names), len(want))
	}
	for i, w := range want {
		if names[i] != w {
			t.Errorf("names[%d] = %q, want %q", i, names[i], w)
		}
	}
}

func TestYamlGetTasksInPipeline(t *testing.T) {
	content := `tasks:
  - title: "A"
    pipeline: backend
  - title: "B"
    pipeline: frontend
  - title: "C"
    pipeline: backend
  - title: "D"
    pipeline: backend
    completed: true
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	tasks, err := src.GetTasksInPipeline("backend")
	if err != nil {
		t.Fatalf("GetTasksInPipeline: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
	if tasks[0].Title != "A" || tasks[1].Title != "C" {
		t.Errorf("unexpected tasks: %v", tasks)
	}

	// Empty pipeline.
	tasks, err = src.GetTasksInPipeline("nonexistent")
	if err != nil {
		t.Fatalf("GetTasksInPipeline: %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("got %d tasks, want 0", len(tasks))
	}
}

// -- Validation tests --

func TestYamlValidatePipelineAndGroupMutuallyExclusive(t *testing.T) {
	content := `tasks:
  - title: "Bad task"
    pipeline: backend
    parallel_group: 1
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	err := src.Validate()
	if err == nil {
		t.Fatal("expected validation error for pipeline+parallel_group")
	}
	if !strings.Contains(err.Error(), "mutually exclusive") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestYamlValidatePipelineModeMissingField(t *testing.T) {
	content := `config:
  mode: pipeline
tasks:
  - title: "Missing pipeline field"
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	err := src.Validate()
	if err == nil {
		t.Fatal("expected validation error for missing pipeline field in pipeline mode")
	}
}

func TestYamlValidateParallelModeWithPipelineField(t *testing.T) {
	content := `config:
  mode: parallel
tasks:
  - title: "Wrong field"
    pipeline: backend
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	err := src.Validate()
	if err == nil {
		t.Fatal("expected validation error for pipeline field in parallel mode")
	}
}

func TestYamlValidateInvalidMode(t *testing.T) {
	content := `config:
  mode: invalid
tasks:
  - title: "Task"
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	err := src.Validate()
	if err == nil {
		t.Fatal("expected validation error for invalid mode")
	}
}

func TestYamlValidateValidFile(t *testing.T) {
	content := `config:
  mode: pipeline
  merge:
    ai_resolve: true
tasks:
  - title: "A"
    pipeline: backend
  - title: "B"
    pipeline: frontend
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	if err := src.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestYamlValidateNoConfigBlock(t *testing.T) {
	// Backward compat: no config block, no pipeline — should pass.
	content := `tasks:
  - title: "A"
  - title: "B"
    parallel_group: 1
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	if err := src.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

// -- Backward compatibility --

func TestYamlBackwardCompatNoConfig(t *testing.T) {
	// Existing task files without config block must still work identically.
	content := `tasks:
  - title: "First"
    model: haiku
  - title: "Second"
    parallel_group: 1
    model: haiku
  - title: "Third"
    parallel_group: 1
    model: haiku
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("got %d tasks, want 3", len(tasks))
	}
	if tasks[1].ParallelGroup != 1 {
		t.Errorf("tasks[1].ParallelGroup = %d, want 1", tasks[1].ParallelGroup)
	}
	if tasks[0].Pipeline != "" {
		t.Errorf("tasks[0].Pipeline = %q, want empty", tasks[0].Pipeline)
	}

	cfg, err := src.GetConfig()
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if cfg.Mode != "" {
		t.Errorf("cfg.Mode = %q, want empty", cfg.Mode)
	}
}

func TestYamlEmptyFile(t *testing.T) {
	path := writeTempYAML(t, "")
	src := NewYamlTaskSource(path)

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

func TestYamlEmptyTasksArray(t *testing.T) {
	content := "tasks: []\n"
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	tasks, err := src.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("got %d tasks, want 0", len(tasks))
	}
}

func TestYamlFileNotFound(t *testing.T) {
	src := NewYamlTaskSource("/nonexistent/tasks.yaml")

	_, err := src.GetAllTasks()
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestYamlMarkCompleteWritesBack(t *testing.T) {
	content := `tasks:
  - title: "First"
  - title: "Second"
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	if err := src.MarkComplete("task-0"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	// Read back and parse to verify the file was updated.
	src2 := NewYamlTaskSource(path)
	tasks, err := src2.GetAllTasks()
	if err != nil {
		t.Fatalf("GetAllTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}
	if tasks[0].Title != "Second" {
		t.Errorf("Title = %q, want %q", tasks[0].Title, "Second")
	}
}

func TestYamlCompletedFalsePreserved(t *testing.T) {
	// Parity: TS YAML.stringify preserves "completed: false". Go must too.
	content := `tasks:
  - title: "First"
    completed: false
  - title: "Second"
    completed: false
`
	path := writeTempYAML(t, content)
	src := NewYamlTaskSource(path)

	if err := src.MarkComplete("task-0"); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	output := string(raw)

	// "First" should be completed: true.
	if !strings.Contains(output, "completed: true") {
		t.Error("completed: true not found for marked task")
	}
	// "Second" must still have "completed: false" (not stripped by omitempty).
	trueCount := strings.Count(output, "completed: true")
	falseCount := strings.Count(output, "completed: false")
	if trueCount != 1 {
		t.Errorf("expected 1 'completed: true', got %d", trueCount)
	}
	if falseCount != 1 {
		t.Errorf("expected 1 'completed: false', got %d — omitempty bug?", falseCount)
	}
}
