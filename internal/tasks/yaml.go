package tasks

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// yamlTask is the on-disk YAML representation of a single task.
type yamlTask struct {
	ID            string     `yaml:"id,omitempty"`
	Title         string     `yaml:"title"`
	Completed     bool       `yaml:"completed"`
	ParallelGroup int        `yaml:"parallel_group,omitempty"`
	Pipeline      string     `yaml:"pipeline,omitempty"`
	DependsOn     []string   `yaml:"depends_on,omitempty"`
	Description   string     `yaml:"description,omitempty"`
	Model         string     `yaml:"model,omitempty"`
	Engine        string     `yaml:"engine,omitempty"`
	Hooks         *TaskHooks `yaml:"hooks,omitempty"`
	SkipHooks     bool       `yaml:"skip_hooks,omitempty"`
}

// yamlTaskFile is the top-level YAML structure.
type yamlTaskFile struct {
	Config *LoopConfig `yaml:"config,omitempty"`
	Tasks  []yamlTask  `yaml:"tasks"`
	// Top-level convenience fields (merged into Config if Config block is absent or missing the field)
	Engine      string   `yaml:"engine,omitempty"`
	Model       string   `yaml:"model,omitempty"`
	MaxParallel int      `yaml:"max_parallel,omitempty"`
	EngineArgs  []string `yaml:"engine_args,omitempty"`
}

// YamlTaskSource reads tasks from YAML files.
// Format:
//
//	tasks:
//	  - title: "Task description"
//	    completed: false
//	    parallel_group: 1  # optional
type YamlTaskSource struct {
	filePath string
}

// NewYamlTaskSource creates a new YamlTaskSource for the given file path.
func NewYamlTaskSource(filePath string) *YamlTaskSource {
	return &YamlTaskSource{filePath: filePath}
}

// Type returns TaskSourceYAML.
func (y *YamlTaskSource) Type() TaskSourceType {
	return TaskSourceYAML
}

// readFile reads and parses the YAML task file.
func (y *YamlTaskSource) readFile() (yamlTaskFile, error) {
	data, err := os.ReadFile(y.filePath)
	if err != nil {
		return yamlTaskFile{}, err
	}
	var file yamlTaskFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return yamlTaskFile{}, err
	}
	return file, nil
}

// writeFile serializes and writes the YAML task file.
func (y *YamlTaskSource) writeFile(data yamlTaskFile) error {
	out, err := yaml.Marshal(data)
	if err != nil {
		return err
	}
	return atomicWriteFile(y.filePath, out, 0644)
}

// yamlTaskID returns the effective ID for a YAML task: explicit ID if set,
// otherwise a stable index-based ID to avoid collisions between tasks with
// the same title.
func yamlTaskID(t yamlTask, index int) string {
	if t.ID != "" {
		return t.ID
	}
	return fmt.Sprintf("task-%d", index)
}

// validateNoDuplicateYamlTaskIDs rejects duplicate resulting task IDs —
// either two explicit IDs colliding, or an explicit ID colliding with an
// auto-generated "task-N" ID. A collision would make MarkComplete update
// the wrong task, so it must be caught up front.
func validateNoDuplicateYamlTaskIDs(ts []yamlTask) error {
	seen := make(map[string]bool, len(ts))
	for i, t := range ts {
		id := yamlTaskID(t, i)
		if seen[id] {
			return fmt.Errorf("duplicate YAML task id: %s", id)
		}
		seen[id] = true
	}
	return nil
}

// GetAllTasks returns all incomplete tasks.
func (y *YamlTaskSource) GetAllTasks() ([]Task, error) {
	data, err := y.readFile()
	if err != nil {
		return nil, err
	}
	if err := validateNoDuplicateYamlTaskIDs(data.Tasks); err != nil {
		return nil, err
	}
	var tasks []Task
	for i, t := range data.Tasks {
		if t.Completed {
			continue
		}
		tasks = append(tasks, Task{
			ID:            yamlTaskID(t, i),
			Title:         t.Title,
			Body:          t.Description,
			ParallelGroup: t.ParallelGroup,
			Pipeline:      t.Pipeline,
			DependsOn:     t.DependsOn,
			Completed:     false,
			Model:         t.Model,
			Engine:        t.Engine,
			Hooks:         t.Hooks,
			SkipHooks:     t.SkipHooks,
		})
	}
	return tasks, nil
}

// GetNextTask returns the first incomplete task, or nil if none remain.
func (y *YamlTaskSource) GetNextTask() (*Task, error) {
	tasks, err := y.GetAllTasks()
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	return &tasks[0], nil
}

// MarkComplete marks a task as complete by ID.
func (y *YamlTaskSource) MarkComplete(id string) error {
	data, err := y.readFile()
	if err != nil {
		return err
	}
	for i := range data.Tasks {
		if yamlTaskID(data.Tasks[i], i) == id {
			data.Tasks[i].Completed = true
			return y.writeFile(data)
		}
	}
	return nil
}

// CountRemaining returns the number of incomplete tasks.
func (y *YamlTaskSource) CountRemaining() (int, error) {
	data, err := y.readFile()
	if err != nil {
		return 0, err
	}
	count := 0
	for _, t := range data.Tasks {
		if !t.Completed {
			count++
		}
	}
	return count, nil
}

// CountCompleted returns the number of completed tasks.
func (y *YamlTaskSource) CountCompleted() (int, error) {
	data, err := y.readFile()
	if err != nil {
		return 0, err
	}
	count := 0
	for _, t := range data.Tasks {
		if t.Completed {
			count++
		}
	}
	return count, nil
}

// GetTasksInGroup returns incomplete tasks in a specific parallel group.
func (y *YamlTaskSource) GetTasksInGroup(group int) ([]Task, error) {
	data, err := y.readFile()
	if err != nil {
		return nil, err
	}
	var tasks []Task
	for i, t := range data.Tasks {
		if t.Completed {
			continue
		}
		if t.ParallelGroup != group {
			continue
		}
		tasks = append(tasks, Task{
			ID:            yamlTaskID(t, i),
			Title:         t.Title,
			Body:          t.Description,
			ParallelGroup: t.ParallelGroup,
			Pipeline:      t.Pipeline,
			DependsOn:     t.DependsOn,
			Completed:     false,
			Model:         t.Model,
			Engine:        t.Engine,
			Hooks:         t.Hooks,
			SkipHooks:     t.SkipHooks,
		})
	}
	return tasks, nil
}

// GetConfig returns the parsed loop config from the YAML file.
// Returns a zero-value LoopConfig if no config block is present.
func (y *YamlTaskSource) GetConfig() (LoopConfig, error) {
	data, err := y.readFile()
	if err != nil {
		return LoopConfig{}, err
	}

	cfg := LoopConfig{}
	if data.Config != nil {
		cfg = *data.Config
	}

	// Top-level fields act as defaults — config: block takes precedence
	if cfg.Engine == "" && data.Engine != "" {
		cfg.Engine = data.Engine
	}
	if cfg.Model == "" && data.Model != "" {
		cfg.Model = data.Model
	}
	if cfg.MaxParallel == 0 && data.MaxParallel > 0 {
		cfg.MaxParallel = data.MaxParallel
	}
	if len(cfg.EngineArgs) == 0 && len(data.EngineArgs) > 0 {
		cfg.EngineArgs = data.EngineArgs
	}

	return cfg, nil
}

// GetPipelineNames returns unique pipeline names in declaration order.
func (y *YamlTaskSource) GetPipelineNames() ([]string, error) {
	data, err := y.readFile()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var names []string
	for _, t := range data.Tasks {
		if t.Pipeline != "" && !seen[t.Pipeline] {
			seen[t.Pipeline] = true
			names = append(names, t.Pipeline)
		}
	}
	return names, nil
}

// GetTasksInPipeline returns incomplete tasks in the named pipeline.
func (y *YamlTaskSource) GetTasksInPipeline(pipeline string) ([]Task, error) {
	data, err := y.readFile()
	if err != nil {
		return nil, err
	}
	var tasks []Task
	for i, t := range data.Tasks {
		if t.Completed || t.Pipeline != pipeline {
			continue
		}
		tasks = append(tasks, Task{
			ID:        yamlTaskID(t, i),
			Title:     t.Title,
			Body:      t.Description,
			Pipeline:  t.Pipeline,
			DependsOn: t.DependsOn,
			Model:     t.Model,
			Engine:    t.Engine,
			Hooks:     t.Hooks,
			SkipHooks: t.SkipHooks,
		})
	}
	return tasks, nil
}

// Validate checks that the YAML file's config and tasks are consistent.
func (y *YamlTaskSource) Validate() error {
	data, err := y.readFile()
	if err != nil {
		return err
	}
	if err := validateNoDuplicateYamlTaskIDs(data.Tasks); err != nil {
		return err
	}
	var cfg LoopConfig
	if data.Config != nil {
		cfg = *data.Config
		if err := ValidateLoopConfig(cfg); err != nil {
			return err
		}
	}
	for _, t := range data.Tasks {
		task := Task{
			Title:         t.Title,
			ParallelGroup: t.ParallelGroup,
			Pipeline:      t.Pipeline,
			DependsOn:     t.DependsOn,
			Hooks:         t.Hooks,
		}
		if err := ValidateTask(task, cfg.Mode); err != nil {
			return err
		}
	}
	return nil
}

// GetParallelGroup returns the parallel group of a task by title.
func (y *YamlTaskSource) GetParallelGroup(title string) (int, error) {
	data, err := y.readFile()
	if err != nil {
		return 0, err
	}
	for _, t := range data.Tasks {
		if t.Title == title {
			return t.ParallelGroup, nil
		}
	}
	return 0, nil
}

// GetAllTasksIncludingCompleted returns ALL tasks regardless of completion status.
func (y *YamlTaskSource) GetAllTasksIncludingCompleted() ([]Task, error) {
	data, err := y.readFile()
	if err != nil {
		return nil, err
	}
	var allTasks []Task
	for i, t := range data.Tasks {
		allTasks = append(allTasks, Task{
			ID:            yamlTaskID(t, i),
			Title:         t.Title,
			Body:          t.Description,
			ParallelGroup: t.ParallelGroup,
			Pipeline:      t.Pipeline,
			DependsOn:     t.DependsOn,
			Completed:     t.Completed,
			Model:         t.Model,
			Engine:        t.Engine,
			Hooks:         t.Hooks,
			SkipHooks:     t.SkipHooks,
		})
	}
	return allTasks, nil
}

// Compile-time interface checks.
var (
	_ TaskSource             = (*YamlTaskSource)(nil)
	_ GroupableTaskSource    = (*YamlTaskSource)(nil)
	_ ConfigurableTaskSource = (*YamlTaskSource)(nil)
	_ PipelineTaskSource     = (*YamlTaskSource)(nil)
	_ DAGTaskSource          = (*YamlTaskSource)(nil)
)
