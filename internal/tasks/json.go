package tasks

import (
	"encoding/json"
	"fmt"
	"os"
)

// jsonTask is the on-disk JSON representation of a single task.
type jsonTask struct {
	ID            string     `json:"id,omitempty"`
	Title         string     `json:"title"`
	Completed     bool       `json:"completed"`
	ParallelGroup int        `json:"parallel_group,omitempty"`
	Pipeline      string     `json:"pipeline,omitempty"`
	DependsOn     []string   `json:"depends_on,omitempty"`
	Description   string     `json:"description,omitempty"`
	Model         string     `json:"model,omitempty"`
	Engine        string     `json:"engine,omitempty"`
	Hooks         *TaskHooks `json:"hooks,omitempty"`
	SkipHooks     bool       `json:"skip_hooks,omitempty"`
}

// jsonTaskFile is the top-level JSON structure.
type jsonTaskFile struct {
	Name        string      `json:"name,omitempty"`
	Description string      `json:"description,omitempty"`
	Config      *LoopConfig `json:"config,omitempty"`
	Tasks       []jsonTask  `json:"tasks"`
}

// JsonTaskSource reads tasks from JSON files.
// Format:
//
//	{
//	  "tasks": [
//	    {"title": "Task description", "completed": false, "parallel_group": 1}
//	  ]
//	}
type JsonTaskSource struct {
	filePath string
}

// NewJsonTaskSource creates a new JsonTaskSource for the given file path.
func NewJsonTaskSource(filePath string) *JsonTaskSource {
	return &JsonTaskSource{filePath: filePath}
}

// Type returns TaskSourceJSON.
func (j *JsonTaskSource) Type() TaskSourceType {
	return TaskSourceJSON
}

// readFile reads and parses the JSON task file.
func (j *JsonTaskSource) readFile() (jsonTaskFile, error) {
	data, err := os.ReadFile(j.filePath)
	if err != nil {
		return jsonTaskFile{}, fmt.Errorf("failed to read JSON task file: %w", err)
	}
	var file jsonTaskFile
	if err := json.Unmarshal(data, &file); err != nil {
		return jsonTaskFile{}, fmt.Errorf("failed to read JSON task file: %w", err)
	}
	return file, nil
}

// writeFile serializes and writes the JSON task file.
func (j *JsonTaskSource) writeFile(data jsonTaskFile) error {
	out, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to write JSON task file: %w", err)
	}
	if err := atomicWriteFile(j.filePath, out, 0644); err != nil {
		return fmt.Errorf("failed to write JSON task file: %w", err)
	}
	return nil
}

// validateJsonTasks checks that the tasks array is present.
func validateJsonTasks(data jsonTaskFile) error {
	if data.Tasks == nil {
		return fmt.Errorf("invalid JSON task file: 'tasks' array is required")
	}
	return nil
}

// jsonTaskID returns the effective ID for a JSON task: explicit ID if set, otherwise Title.
func jsonTaskID(t jsonTask) string {
	if t.ID != "" {
		return t.ID
	}
	return t.Title
}

// validateNoDuplicateJsonTasks rejects duplicate titles and duplicate
// explicit task IDs. A duplicate ID would make MarkComplete update the
// wrong task (or the first match forever), so it must be caught up front.
func validateNoDuplicateJsonTasks(ts []jsonTask) error {
	titles := make(map[string]bool, len(ts))
	ids := make(map[string]bool, len(ts))
	for _, t := range ts {
		if titles[t.Title] {
			return fmt.Errorf("duplicate JSON task title: %s", t.Title)
		}
		titles[t.Title] = true
		if t.ID == "" {
			continue
		}
		if ids[t.ID] {
			return fmt.Errorf("duplicate JSON task id: %s", t.ID)
		}
		ids[t.ID] = true
	}
	return nil
}

// GetAllTasks returns all incomplete tasks.
func (j *JsonTaskSource) GetAllTasks() ([]Task, error) {
	data, err := j.readFile()
	if err != nil {
		return nil, err
	}
	if err := validateJsonTasks(data); err != nil {
		return nil, err
	}
	if err := validateNoDuplicateJsonTasks(data.Tasks); err != nil {
		return nil, err
	}
	var tasks []Task
	for _, t := range data.Tasks {
		if t.Completed {
			continue
		}
		tasks = append(tasks, Task{
			ID:            jsonTaskID(t),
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
func (j *JsonTaskSource) GetNextTask() (*Task, error) {
	tasks, err := j.GetAllTasks()
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	return &tasks[0], nil
}

// MarkComplete marks a task as complete by ID.
func (j *JsonTaskSource) MarkComplete(id string) error {
	data, err := j.readFile()
	if err != nil {
		return err
	}
	for i := range data.Tasks {
		if jsonTaskID(data.Tasks[i]) == id {
			data.Tasks[i].Completed = true
			return j.writeFile(data)
		}
	}
	return nil
}

// CountRemaining returns the number of incomplete tasks.
func (j *JsonTaskSource) CountRemaining() (int, error) {
	data, err := j.readFile()
	if err != nil {
		return 0, err
	}
	if err := validateJsonTasks(data); err != nil {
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
func (j *JsonTaskSource) CountCompleted() (int, error) {
	data, err := j.readFile()
	if err != nil {
		return 0, err
	}
	if err := validateJsonTasks(data); err != nil {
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
func (j *JsonTaskSource) GetTasksInGroup(group int) ([]Task, error) {
	data, err := j.readFile()
	if err != nil {
		return nil, err
	}
	if err := validateJsonTasks(data); err != nil {
		return nil, err
	}
	var tasks []Task
	for _, t := range data.Tasks {
		if t.Completed {
			continue
		}
		if t.ParallelGroup != group {
			continue
		}
		tasks = append(tasks, Task{
			ID:            jsonTaskID(t),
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

// GetConfig returns the parsed loop config from the JSON file.
// Returns a zero-value LoopConfig if no config block is present.
func (j *JsonTaskSource) GetConfig() (LoopConfig, error) {
	data, err := j.readFile()
	if err != nil {
		return LoopConfig{}, err
	}
	if data.Config == nil {
		return LoopConfig{}, nil
	}
	return *data.Config, nil
}

// GetPipelineNames returns unique pipeline names in declaration order.
func (j *JsonTaskSource) GetPipelineNames() ([]string, error) {
	data, err := j.readFile()
	if err != nil {
		return nil, err
	}
	if err := validateJsonTasks(data); err != nil {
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
func (j *JsonTaskSource) GetTasksInPipeline(pipeline string) ([]Task, error) {
	data, err := j.readFile()
	if err != nil {
		return nil, err
	}
	if err := validateJsonTasks(data); err != nil {
		return nil, err
	}
	var tasks []Task
	for _, t := range data.Tasks {
		if t.Completed || t.Pipeline != pipeline {
			continue
		}
		tasks = append(tasks, Task{
			ID:        jsonTaskID(t),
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

// Validate checks that the JSON file's config and tasks are consistent.
func (j *JsonTaskSource) Validate() error {
	data, err := j.readFile()
	if err != nil {
		return err
	}
	if err := validateJsonTasks(data); err != nil {
		return err
	}
	if err := validateNoDuplicateJsonTasks(data.Tasks); err != nil {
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
func (j *JsonTaskSource) GetParallelGroup(title string) (int, error) {
	data, err := j.readFile()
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
func (j *JsonTaskSource) GetAllTasksIncludingCompleted() ([]Task, error) {
	data, err := j.readFile()
	if err != nil {
		return nil, err
	}
	if err := validateJsonTasks(data); err != nil {
		return nil, err
	}
	var allTasks []Task
	for _, t := range data.Tasks {
		allTasks = append(allTasks, Task{
			ID:            jsonTaskID(t),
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
	_ TaskSource             = (*JsonTaskSource)(nil)
	_ GroupableTaskSource    = (*JsonTaskSource)(nil)
	_ ConfigurableTaskSource = (*JsonTaskSource)(nil)
	_ PipelineTaskSource     = (*JsonTaskSource)(nil)
	_ DAGTaskSource          = (*JsonTaskSource)(nil)
)
