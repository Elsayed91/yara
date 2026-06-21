package tasks

import (
	"encoding/json"
	"testing"
)

func TestTaskSourceTypeValues(t *testing.T) {
	want := []struct {
		name TaskSourceType
		str  string
	}{
		{TaskSourceMarkdown, "markdown"},
		{TaskSourceMarkdownFolder, "markdown-folder"},
		{TaskSourceYAML, "yaml"},
		{TaskSourceJSON, "json"},
		{TaskSourceGitHub, "github"},
	}

	if len(AllTaskSourceTypes) != len(want) {
		t.Fatalf("AllTaskSourceTypes has %d entries, want %d", len(AllTaskSourceTypes), len(want))
	}

	for i, w := range want {
		if AllTaskSourceTypes[i] != w.name {
			t.Errorf("AllTaskSourceTypes[%d] = %q, want %q", i, AllTaskSourceTypes[i], w.name)
		}
		if string(w.name) != w.str {
			t.Errorf("task source type %q != expected string %q", w.name, w.str)
		}
	}
}

func TestValidTaskSourceType(t *testing.T) {
	tests := []struct {
		input string
		valid bool
	}{
		{"markdown", true},
		{"markdown-folder", true},
		{"yaml", true},
		{"json", true},
		{"github", true},
		{"unknown", false},
		{"", false},
		{"Markdown", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := ValidTaskSourceType(tt.input)
			if got != tt.valid {
				t.Errorf("ValidTaskSourceType(%q) = %v, want %v", tt.input, got, tt.valid)
			}
		})
	}
}

func TestTaskZeroValue(t *testing.T) {
	var task Task
	if task.ID != "" {
		t.Error("zero-value Task.ID should be empty")
	}
	if task.Title != "" {
		t.Error("zero-value Task.Title should be empty")
	}
	if task.Body != "" {
		t.Error("zero-value Task.Body should be empty")
	}
	if task.ParallelGroup != 0 {
		t.Error("zero-value Task.ParallelGroup should be 0")
	}
	if task.Pipeline != "" {
		t.Error("zero-value Task.Pipeline should be empty")
	}
	if task.Completed {
		t.Error("zero-value Task.Completed should be false")
	}
	if task.Model != "" {
		t.Error("zero-value Task.Model should be empty")
	}
	if task.Engine != "" {
		t.Error("zero-value Task.Engine should be empty")
	}
}

func TestTaskFieldAssignment(t *testing.T) {
	task := Task{
		ID:            "42",
		Title:         "Implement feature X",
		Body:          "Full description here",
		ParallelGroup: 2,
		Completed:     true,
		Model:         "haiku",
		Engine:        "gemini",
	}

	if task.ID != "42" {
		t.Errorf("Task.ID = %q, want %q", task.ID, "42")
	}
	if task.Title != "Implement feature X" {
		t.Errorf("Task.Title = %q, want %q", task.Title, "Implement feature X")
	}
	if task.Body != "Full description here" {
		t.Errorf("Task.Body = %q, want %q", task.Body, "Full description here")
	}
	if task.ParallelGroup != 2 {
		t.Errorf("Task.ParallelGroup = %d, want %d", task.ParallelGroup, 2)
	}
	if !task.Completed {
		t.Error("Task.Completed should be true")
	}
	if task.Model != "haiku" {
		t.Errorf("Task.Model = %q, want %q", task.Model, "haiku")
	}
	if task.Engine != "gemini" {
		t.Errorf("Task.Engine = %q, want %q", task.Engine, "gemini")
	}

	// Pipeline field.
	pipeTask := Task{Pipeline: "backend"}
	if pipeTask.Pipeline != "backend" {
		t.Errorf("Task.Pipeline = %q, want %q", pipeTask.Pipeline, "backend")
	}
}

func TestTaskJSONTagsMatchTS(t *testing.T) {
	task := Task{
		ID:            "1",
		Title:         "Test task",
		Body:          "body text",
		ParallelGroup: 2,
		Pipeline:      "backend",
		Completed:     true,
		Model:         "haiku",
		Engine:        "gemini",
	}

	data, err := json.Marshal(task)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	// Verify JSON keys match the TS property names exactly.
	wantKeys := []string{"id", "title", "body", "parallelGroup", "pipeline", "completed", "model", "engine"}
	for _, key := range wantKeys {
		if _, ok := raw[key]; !ok {
			t.Errorf("expected JSON key %q to be present", key)
		}
	}

	// Verify no extra keys.
	if len(raw) != len(wantKeys) {
		t.Errorf("JSON has %d keys, want %d", len(raw), len(wantKeys))
	}
}

func TestTaskJSONOmitsOptionals(t *testing.T) {
	task := Task{
		ID:        "1",
		Title:     "minimal",
		Completed: false,
	}

	data, err := json.Marshal(task)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	// Optional fields with zero values should be omitted.
	for _, key := range []string{"body", "parallelGroup", "pipeline", "model", "engine"} {
		if _, ok := raw[key]; ok {
			t.Errorf("expected JSON key %q to be omitted when zero", key)
		}
	}
}

// -- ExecutionMode tests --

func TestValidExecutionMode(t *testing.T) {
	tests := []struct {
		input string
		valid bool
	}{
		{"sequential", true},
		{"parallel", true},
		{"pipeline", true},
		{"", false},
		{"unknown", false},
		{"Sequential", false},
	}
	for _, tt := range tests {
		if got := ValidExecutionMode(tt.input); got != tt.valid {
			t.Errorf("ValidExecutionMode(%q) = %v, want %v", tt.input, got, tt.valid)
		}
	}
}

// -- MergeConfig tests --

func TestMergeConfigDefaults(t *testing.T) {
	// Zero-value: ai_resolve defaults to true.
	var m MergeConfig
	if !m.GetAIResolve() {
		t.Error("zero-value MergeConfig.GetAIResolve() should be true")
	}

	// Explicit false.
	f := false
	m.AIResolve = &f
	if m.GetAIResolve() {
		t.Error("MergeConfig.GetAIResolve() should be false when set to false")
	}

	// Explicit true.
	tr := true
	m.AIResolve = &tr
	if !m.GetAIResolve() {
		t.Error("MergeConfig.GetAIResolve() should be true when set to true")
	}
}

// -- ValidateLoopConfig tests --

func TestValidateLoopConfig(t *testing.T) {
	tests := []struct {
		name    string
		cfg     LoopConfig
		wantErr bool
	}{
		{"zero value is valid", LoopConfig{}, false},
		{"valid sequential", LoopConfig{Mode: ModeSequential}, false},
		{"valid parallel", LoopConfig{Mode: ModeParallel, MaxParallel: 4}, false},
		{"valid pipeline", LoopConfig{Mode: ModePipeline}, false},
		{"invalid mode", LoopConfig{Mode: "unknown"}, true},
		{"negative max_parallel", LoopConfig{MaxParallel: -1}, true},
		{"negative max_retries", LoopConfig{MaxRetries: intPtr(-1)}, true},
		{"negative retry_delay", LoopConfig{RetryDelay: float64Ptr(-1)}, true},
		{"negative max_iterations", LoopConfig{MaxIterations: intPtr(-1)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateLoopConfig(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateLoopConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// -- ValidateTask tests --

func TestValidateTask(t *testing.T) {
	tests := []struct {
		name    string
		task    Task
		mode    ExecutionMode
		wantErr bool
	}{
		{"sequential task", Task{Title: "A"}, ModeSequential, false},
		{"parallel task with group", Task{Title: "A", ParallelGroup: 1}, ModeParallel, false},
		{"pipeline task", Task{Title: "A", Pipeline: "backend"}, ModePipeline, false},
		{"pipeline+parallel_group", Task{Title: "A", Pipeline: "be", ParallelGroup: 1}, ModePipeline, true},
		{"pipeline mode missing pipeline field", Task{Title: "A"}, ModePipeline, true},
		{"parallel mode with pipeline field", Task{Title: "A", Pipeline: "be"}, ModeParallel, true},
		{"no mode no validation on pipeline", Task{Title: "A", Pipeline: "be"}, "", false},
		{"no mode no validation on group", Task{Title: "A", ParallelGroup: 1}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateTask(tt.task, tt.mode)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateTask() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func intPtr(v int) *int             { return &v }
func float64Ptr(v float64) *float64 { return &v }

// Compile-time checks: interface embedding.
var (
	_ TaskSource = (GroupableTaskSource)(nil)
	_ TaskSource = (ConfigurableTaskSource)(nil)
	_ TaskSource = (PipelineTaskSource)(nil)
)
