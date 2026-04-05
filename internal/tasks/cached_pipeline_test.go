package tasks

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}
	return path
}

func TestCachedTaskSourceImplementsPipelineTaskSource(t *testing.T) {
	yaml := `
config:
  mode: pipeline
  max_parallel: 2
tasks:
  - title: "Backend Step 1"
    description: "backend work"
    pipeline: backend
  - title: "Backend Step 2"
    description: "more backend"
    pipeline: backend
  - title: "Frontend Step 1"
    description: "frontend work"
    pipeline: frontend
`
	tmpFile := writeTempFile(t, yaml)
	inner := NewYamlTaskSource(tmpFile)
	cached := NewCachedTaskSource(inner, nil)

	// Verify CachedTaskSource satisfies PipelineTaskSource
	var _ PipelineTaskSource = cached

	// Test GetPipelineNames
	names, err := cached.GetPipelineNames()
	if err != nil {
		t.Fatalf("GetPipelineNames failed: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("expected 2 pipelines, got %d", len(names))
	}
	if names[0] != "backend" || names[1] != "frontend" {
		t.Errorf("expected [backend, frontend], got %v", names)
	}

	// Test GetTasksInPipeline
	backendTasks, err := cached.GetTasksInPipeline("backend")
	if err != nil {
		t.Fatalf("GetTasksInPipeline(backend) failed: %v", err)
	}
	if len(backendTasks) != 2 {
		t.Fatalf("expected 2 backend tasks, got %d", len(backendTasks))
	}

	frontendTasks, err := cached.GetTasksInPipeline("frontend")
	if err != nil {
		t.Fatalf("GetTasksInPipeline(frontend) failed: %v", err)
	}
	if len(frontendTasks) != 1 {
		t.Fatalf("expected 1 frontend task, got %d", len(frontendTasks))
	}

	// Test that completing a task filters it from pipeline results
	if err := cached.MarkComplete(backendTasks[0].ID); err != nil {
		t.Fatalf("MarkComplete failed: %v", err)
	}
	backendTasks2, err := cached.GetTasksInPipeline("backend")
	if err != nil {
		t.Fatalf("GetTasksInPipeline after MarkComplete failed: %v", err)
	}
	if len(backendTasks2) != 1 {
		t.Fatalf("expected 1 remaining backend task after MarkComplete, got %d", len(backendTasks2))
	}
}

func TestCachedTaskSourcePipelineWithNonPipelineInner(t *testing.T) {
	md := `- [ ] Task 1
- [ ] Task 2
`
	tmpFile := writeTempFile(t, md)
	inner := NewMarkdownTaskSource(tmpFile)
	cached := NewCachedTaskSource(inner, nil)

	_, err := cached.GetPipelineNames()
	if err == nil {
		t.Error("expected error for non-pipeline source, got nil")
	}
}
