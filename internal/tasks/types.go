package tasks

import (
	"fmt"

	"github.com/Elsayed91/yara/internal/config"
)

// ExecutionMode defines how tasks are orchestrated.
type ExecutionMode string

const (
	ModeSequential ExecutionMode = "sequential"
	ModeParallel   ExecutionMode = "parallel"
	ModePipeline   ExecutionMode = "pipeline"
	ModeDAG        ExecutionMode = "dag"
)

// ValidExecutionMode reports whether m is a supported execution mode.
func ValidExecutionMode(m string) bool {
	switch ExecutionMode(m) {
	case ModeSequential, ModeParallel, ModePipeline, ModeDAG:
		return true
	}
	return false
}

// HooksConfig holds validation hook configuration at the loop level.
// This mirrors config.HooksConfig to avoid circular imports.
type HooksConfig struct {
	PreLoop        []string `json:"pre_loop,omitempty" yaml:"pre_loop,omitempty"`
	PreTask        []string `json:"pre_task,omitempty" yaml:"pre_task,omitempty"`
	PostTask       []string `json:"post_task,omitempty" yaml:"post_task,omitempty"`
	OnMerge        []string `json:"on_merge,omitempty" yaml:"on_merge,omitempty"`
	PostLoop       []string `json:"post_loop,omitempty" yaml:"post_loop,omitempty"`
	OnFailure      string   `json:"on_failure,omitempty" yaml:"on_failure,omitempty"`
	MaxFixAttempts int      `json:"max_fix_attempts,omitempty" yaml:"max_fix_attempts,omitempty"`
	Timeout        int      `json:"timeout,omitempty" yaml:"timeout,omitempty"`
}

// TaskHooks holds per-task hook overrides.
type TaskHooks struct {
	PreTask   []string `json:"pre_task,omitempty" yaml:"pre_task,omitempty"`
	PostTask  []string `json:"post_task,omitempty" yaml:"post_task,omitempty"`
	OnFailure string   `json:"on_failure,omitempty" yaml:"on_failure,omitempty"`
}

// ValidOnFailure checks if a hook on_failure value is valid.
func ValidOnFailure(s string) bool {
	switch s {
	case "", "retry", "skip", "abort", "ai-fix":
		return true
	}
	return false
}

// MergeConfig controls how merge conflicts are handled.
type MergeConfig struct {
	// AIResolve enables AI-assisted conflict resolution. If false or AI fails,
	// conflicts are escalated to the user via the web UI.
	AIResolve *bool `json:"ai_resolve,omitempty" yaml:"ai_resolve,omitempty"`
}

// GetAIResolve returns the effective ai_resolve value (defaults to true).
func (m MergeConfig) GetAIResolve() bool {
	if m.AIResolve == nil {
		return true
	}
	return *m.AIResolve
}

// LoopConfig holds file-level configuration for a loop/task file.
// CLI flags override these values.
type LoopConfig struct {
	// Mode determines the execution strategy: sequential, parallel, or pipeline.
	Mode ExecutionMode `json:"mode,omitempty" yaml:"mode,omitempty"`
	// MaxParallel caps concurrent agents in parallel/pipeline modes.
	MaxParallel int `json:"max_parallel,omitempty" yaml:"max_parallel,omitempty"`
	// Engine is the default AI engine for all tasks (overridable per-task).
	Engine string `json:"engine,omitempty" yaml:"engine,omitempty"`
	// Model is the default model for all tasks (overridable per-task).
	Model string `json:"model,omitempty" yaml:"model,omitempty"`
	// EngineArgs are extra CLI arguments passed to the engine.
	EngineArgs []string `json:"engine_args,omitempty" yaml:"engine_args,omitempty"`
	// Merge controls conflict resolution behavior.
	Merge MergeConfig `json:"merge,omitempty" yaml:"merge,omitempty"`
	// Worktree runs sequential tasks in an isolated git worktree.
	Worktree *bool `json:"worktree,omitempty" yaml:"worktree,omitempty"`
	// BranchPerTask creates a git branch per task (sequential mode).
	BranchPerTask *bool `json:"branch_per_task,omitempty" yaml:"branch_per_task,omitempty"`
	// BaseBranch is the target branch for merges.
	BaseBranch string `json:"base_branch,omitempty" yaml:"base_branch,omitempty"`
	// CreatePR auto-creates a pull request after completion.
	CreatePR *bool `json:"create_pr,omitempty" yaml:"create_pr,omitempty"`
	// DraftPR creates PRs as drafts.
	DraftPR *bool `json:"draft_pr,omitempty" yaml:"draft_pr,omitempty"`
	// MaxRetries is the maximum number of retry attempts per task.
	MaxRetries *int `json:"max_retries,omitempty" yaml:"max_retries,omitempty"`
	// RetryDelay is the delay in seconds between retries.
	RetryDelay *float64 `json:"retry_delay,omitempty" yaml:"retry_delay,omitempty"`
	// QuotaWait makes the loop wait indefinitely on provider quota/rate-limit
	// errors instead of aborting after MaxRetries. Transient network/timeout
	// errors keep their bounded retry behavior.
	QuotaWait *bool `json:"quota_wait,omitempty" yaml:"quota_wait,omitempty"`
	// QuotaCheckInterval is the delay in seconds between quota-wait retries
	// (default 1800 = 30 minutes). Ignored when QuotaWait is false.
	QuotaCheckInterval *float64 `json:"quota_check_interval,omitempty" yaml:"quota_check_interval,omitempty"`
	// MaxIterations limits the total number of iterations (0 = unlimited).
	MaxIterations *int `json:"max_iterations,omitempty" yaml:"max_iterations,omitempty"`
	// Hooks holds validation hook configuration for the loop.
	Hooks HooksConfig `json:"hooks,omitempty" yaml:"hooks,omitempty"`
	// CostLimits holds budget and token limits for this loop.
	CostLimits *config.CostLimits `json:"cost_limits,omitempty" yaml:"cost_limits,omitempty"`
}

// Task represents a single task to be executed.
type Task struct {
	// Unique identifier (line number for markdown, index for yaml, issue number for github).
	ID string `json:"id" yaml:"id"`
	// Task title/description.
	Title string `json:"title" yaml:"title"`
	// Full task body (for github issues).
	Body string `json:"body,omitempty" yaml:"body,omitempty"`
	// Parallel group number (0 = sequential, >0 = can run in parallel with same group).
	ParallelGroup int `json:"parallelGroup,omitempty" yaml:"parallel_group,omitempty"`
	// Pipeline name for pipeline execution mode. Tasks in the same pipeline
	// run sequentially in a shared worktree; different pipelines run in parallel.
	Pipeline string `json:"pipeline,omitempty" yaml:"pipeline,omitempty"`
	// DependsOn lists task IDs that must complete before this task can run (DAG mode).
	DependsOn []string `json:"dependsOn,omitempty" yaml:"depends_on,omitempty"`
	// Whether the task is completed.
	Completed bool `json:"completed" yaml:"completed"`
	// Override model for this specific task (YAML/JSON only).
	Model string `json:"model,omitempty" yaml:"model,omitempty"`
	// Override engine for this specific task (YAML/JSON only).
	Engine string `json:"engine,omitempty" yaml:"engine,omitempty"`
	// Hooks holds per-task hook overrides (YAML/JSON only).
	Hooks *TaskHooks `json:"hooks,omitempty" yaml:"hooks,omitempty"`
	// SkipHooks disables all hooks for this specific task.
	SkipHooks bool `json:"skipHooks,omitempty" yaml:"skip_hooks,omitempty"`
}

// ValidateTask checks that a task's fields are consistent.
func ValidateTask(t Task, mode ExecutionMode) error {
	if t.Pipeline != "" && t.ParallelGroup > 0 {
		return fmt.Errorf("task %q: pipeline and parallel_group are mutually exclusive", t.Title)
	}
	if mode == ModePipeline && t.Pipeline == "" && t.ParallelGroup == 0 {
		return fmt.Errorf("task %q: pipeline mode requires a pipeline field on each task", t.Title)
	}
	if mode == ModeParallel && t.Pipeline != "" {
		return fmt.Errorf("task %q: parallel mode does not support the pipeline field, use parallel_group instead", t.Title)
	}
	if len(t.DependsOn) > 0 && t.ParallelGroup > 0 {
		return fmt.Errorf("task %q: depends_on and parallel_group are mutually exclusive", t.Title)
	}
	if len(t.DependsOn) > 0 && t.Pipeline != "" {
		return fmt.Errorf("task %q: depends_on and pipeline are mutually exclusive", t.Title)
	}
	if t.Hooks != nil && t.Hooks.OnFailure != "" && !ValidOnFailure(t.Hooks.OnFailure) {
		return fmt.Errorf("task %q: invalid hooks on_failure value %q: must be one of retry, skip, abort, ai-fix", t.Title, t.Hooks.OnFailure)
	}
	return nil
}

// ValidateLoopConfig checks that the config block is internally consistent.
func ValidateLoopConfig(cfg LoopConfig) error {
	if cfg.Mode != "" && !ValidExecutionMode(string(cfg.Mode)) {
		return fmt.Errorf("invalid execution mode %q: must be one of sequential, parallel, pipeline, dag", cfg.Mode)
	}
	if cfg.MaxParallel < 0 {
		return fmt.Errorf("max_parallel must be >= 0, got %d", cfg.MaxParallel)
	}
	if cfg.MaxRetries != nil && *cfg.MaxRetries < 0 {
		return fmt.Errorf("max_retries must be >= 0, got %d", *cfg.MaxRetries)
	}
	if cfg.RetryDelay != nil && *cfg.RetryDelay < 0 {
		return fmt.Errorf("retry_delay must be >= 0, got %f", *cfg.RetryDelay)
	}
	if cfg.QuotaCheckInterval != nil && *cfg.QuotaCheckInterval < 0 {
		return fmt.Errorf("quota_check_interval must be >= 0, got %f", *cfg.QuotaCheckInterval)
	}
	if cfg.MaxIterations != nil && *cfg.MaxIterations < 0 {
		return fmt.Errorf("max_iterations must be >= 0, got %d", *cfg.MaxIterations)
	}
	if cfg.Hooks.OnFailure != "" && !ValidOnFailure(cfg.Hooks.OnFailure) {
		return fmt.Errorf("invalid hooks on_failure value %q: must be one of retry, skip, abort, ai-fix", cfg.Hooks.OnFailure)
	}
	return nil
}

// ValidatableTaskSource extends TaskSource with a Validate method.
// Task sources that support structural validation implement this interface.
type ValidatableTaskSource interface {
	TaskSource
	// Validate checks that the task file's config and tasks are consistent.
	Validate() error
}

// TaskSourceType identifies the format of a task source.
type TaskSourceType string

const (
	TaskSourceMarkdown       TaskSourceType = "markdown"
	TaskSourceMarkdownFolder TaskSourceType = "markdown-folder"
	TaskSourceYAML           TaskSourceType = "yaml"
	TaskSourceJSON           TaskSourceType = "json"
	TaskSourceGitHub         TaskSourceType = "github"
)

// AllTaskSourceTypes lists every supported task source type.
var AllTaskSourceTypes = []TaskSourceType{
	TaskSourceMarkdown,
	TaskSourceMarkdownFolder,
	TaskSourceYAML,
	TaskSourceJSON,
	TaskSourceGitHub,
}

// ValidTaskSourceType reports whether s is a supported task source type.
func ValidTaskSourceType(s string) bool {
	for _, t := range AllTaskSourceTypes {
		if string(t) == s {
			return true
		}
	}
	return false
}

// TaskSource is the interface every task format adapter must implement.
type TaskSource interface {
	// Type returns the task source type.
	Type() TaskSourceType
	// GetAllTasks returns all remaining (incomplete) tasks.
	GetAllTasks() ([]Task, error)
	// GetNextTask returns the next task to execute, or nil if none remain.
	GetNextTask() (*Task, error)
	// MarkComplete marks a task as complete by ID.
	MarkComplete(id string) error
	// CountRemaining returns the number of remaining tasks.
	CountRemaining() (int, error)
	// CountCompleted returns the number of completed tasks.
	CountCompleted() (int, error)
}

// GroupableTaskSource extends TaskSource with parallel group support.
// Mirrors the optional getTasksInGroup method from the TypeScript TaskSource.
type GroupableTaskSource interface {
	TaskSource
	// GetTasksInGroup returns tasks in a specific parallel group.
	GetTasksInGroup(group int) ([]Task, error)
}

// ConfigurableTaskSource extends TaskSource with loop config support.
// Task sources that support an embedded config block implement this interface.
type ConfigurableTaskSource interface {
	TaskSource
	// GetConfig returns the parsed loop config, or a zero-value LoopConfig
	// if no config block is present.
	GetConfig() (LoopConfig, error)
}

// PipelineTaskSource extends TaskSource with pipeline support.
// Task sources that support the pipeline field implement this interface.
type PipelineTaskSource interface {
	TaskSource
	// GetPipelineNames returns the unique pipeline names in declaration order.
	GetPipelineNames() ([]string, error)
	// GetTasksInPipeline returns incomplete tasks in the named pipeline,
	// in their declared order.
	GetTasksInPipeline(pipeline string) ([]Task, error)
}

// DAGTaskSource extends TaskSource with DAG execution support.
// Task sources that support depends_on implement this interface.
type DAGTaskSource interface {
	TaskSource
	// GetAllTasksIncludingCompleted returns ALL tasks regardless of completion status.
	GetAllTasksIncludingCompleted() ([]Task, error)
}
