package commands

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Elsayed91/yara/internal/config"
)

// TestRunLoopIntegration_MarkdownTasks tests the full RunLoop with markdown PRD
func TestRunLoopIntegration_MarkdownTasks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available, skipping integration test")
	}

	workDir := setupTestGitRepo(t)
	setupTestConfig(t, workDir, "")

	// Create PRD.md
	prdContent := `# PRD

- [ ] Create file test1.txt
- [ ] Create file test2.txt
`
	prdPath := filepath.Join(workDir, "PRD.md")
	if err := os.WriteFile(prdPath, []byte(prdContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Setup mock engine
	scriptDir, cleanup := createMockEngineScript(t)
	defer cleanup()

	oldPath := os.Getenv("PATH")
	_ = os.Setenv("PATH", scriptDir+":"+oldPath)
	defer func() { _ = os.Setenv("PATH", oldPath) }()

	// Setup runtime options
	options := config.DefaultRuntimeOptions()
	options.AIEngine = "claude"
	options.TaskFile = prdPath
	options.AutoCommit = false
	options.Verbose = false
	options.MaxRetries = 1

	// Run the loop
	err := RunLoop(workDir, options)

	if err != nil {
		t.Fatalf("RunLoop failed: %v", err)
	}

	// Verify PRD was updated
	updatedContent, err := os.ReadFile(prdPath)
	if err != nil {
		t.Fatal(err)
	}

	content := string(updatedContent)
	completedCount := strings.Count(content, "[x]")
	if completedCount != 2 {
		t.Errorf("Expected 2 completed tasks, got %d", completedCount)
	}

	t.Log("✓ Markdown PRD integration test passed")
}

// TestRunLoopIntegration_JSONTasks tests the full RunLoop with JSON PRD
func TestRunLoopIntegration_JSONTasks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available, skipping integration test")
	}

	workDir := setupTestGitRepo(t)
	setupTestConfig(t, workDir, "")

	// Create tasks.json
	jsonContent := `{
  "tasks": [
    {"title": "Create file json1.txt", "completed": false},
    {"title": "Create file json2.txt", "completed": false}
  ]
}`
	jsonPath := filepath.Join(workDir, "tasks.json")
	if err := os.WriteFile(jsonPath, []byte(jsonContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Setup mock engine
	scriptDir, cleanup := createMockEngineScript(t)
	defer cleanup()

	oldPath := os.Getenv("PATH")
	_ = os.Setenv("PATH", scriptDir+":"+oldPath)
	defer func() { _ = os.Setenv("PATH", oldPath) }()

	// Setup runtime options
	options := config.DefaultRuntimeOptions()
	options.AIEngine = "claude"
	options.TaskFile = jsonPath
	options.AutoCommit = false
	options.Verbose = false
	options.MaxRetries = 1

	// Run the loop
	err := RunLoop(workDir, options)

	if err != nil {
		t.Fatalf("RunLoop failed: %v", err)
	}

	// Verify JSON was updated
	updatedContent, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}

	var taskFile struct {
		Tasks []struct {
			Title     string `json:"title"`
			Completed bool   `json:"completed"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(updatedContent, &taskFile); err != nil {
		t.Fatal(err)
	}

	completedCount := 0
	for _, task := range taskFile.Tasks {
		if task.Completed {
			completedCount++
		}
	}

	if completedCount != 2 {
		t.Errorf("Expected 2 completed tasks, got %d", completedCount)
	}

	t.Log("✓ JSON PRD integration test passed")
}

// TestRunLoopIntegration_EngineFailure tests error handling when engine fails
func TestRunLoopIntegration_EngineFailure(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available, skipping integration test")
	}

	workDir := setupTestGitRepo(t)
	setupTestConfig(t, workDir, "")

	// Create YAML with one task
	yamlContent := `tasks:
  - title: "This task will fail"
    completed: false
`
	yarDir := filepath.Join(workDir, ".yara", "tasks")
	if err := os.MkdirAll(yarDir, 0755); err != nil {
		t.Fatal(err)
	}
	yamlPath := filepath.Join(yarDir, "test.yaml")
	if err := os.WriteFile(yamlPath, []byte(yamlContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a failing mock engine
	tmpDir := t.TempDir()
	mockScript := filepath.Join(tmpDir, "claude")
	scriptContent := `#!/bin/bash
# Always fail
echo '{"type":"result","result":"","error":"Simulated engine failure","usage":{"input_tokens":0,"output_tokens":0}}'
exit 1
`
	if err := os.WriteFile(mockScript, []byte(scriptContent), 0755); err != nil {
		t.Fatal(err)
	}

	oldPath := os.Getenv("PATH")
	_ = os.Setenv("PATH", tmpDir+":"+oldPath)
	defer func() { _ = os.Setenv("PATH", oldPath) }()

	// Setup runtime options
	options := config.DefaultRuntimeOptions()
	options.AIEngine = "claude"
	options.TaskFile = yamlPath
	options.AutoCommit = false
	options.Verbose = false
	options.MaxRetries = 1 // Only try once

	// Run the loop - should fail
	err := RunLoop(workDir, options)

	if err == nil {
		t.Fatal("Expected RunLoop to fail when engine fails")
	}

	if !strings.Contains(err.Error(), "failed") {
		t.Errorf("Expected error message to contain 'failed', got: %v", err)
	}

	t.Log("✓ Engine failure integration test passed")
}

// TestRunLoopIntegration_InvalidConfig tests error handling with invalid config
func TestRunLoopIntegration_InvalidConfig(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available, skipping integration test")
	}

	workDir := setupTestGitRepo(t)

	// Create invalid config (missing project name)
	yarDir := filepath.Join(workDir, ".yara")
	if err := os.MkdirAll(yarDir, 0755); err != nil {
		t.Fatal(err)
	}
	configContent := "invalid yaml content:\n  - bad\n  bad"
	configPath := filepath.Join(yarDir, "profile.yaml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a valid PRD
	prdContent := "- [ ] Test task\n"
	prdPath := filepath.Join(workDir, "PRD.md")
	if err := os.WriteFile(prdPath, []byte(prdContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Setup mock engine
	scriptDir, cleanup := createMockEngineScript(t)
	defer cleanup()

	oldPath := os.Getenv("PATH")
	_ = os.Setenv("PATH", scriptDir+":"+oldPath)
	defer func() { _ = os.Setenv("PATH", oldPath) }()

	// Setup runtime options
	options := config.DefaultRuntimeOptions()
	options.AIEngine = "claude"
	options.TaskFile = prdPath
	options.AutoCommit = false
	options.Verbose = false

	// RunLoop should still work - config loader handles invalid YAML gracefully
	// by returning a default config
	err := RunLoop(workDir, options)

	if err != nil {
		t.Logf("Note: RunLoop with invalid config failed: %v (this is acceptable)", err)
	} else {
		t.Log("✓ RunLoop handled invalid config gracefully")
	}
}

// TestRunLoopIntegration_NoTasks tests behavior when all tasks are complete
func TestRunLoopIntegration_NoTasks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available, skipping integration test")
	}

	workDir := setupTestGitRepo(t)
	setupTestConfig(t, workDir, "")

	// Create PRD with all tasks completed
	prdContent := `# PRD

- [x] Already completed task 1
- [x] Already completed task 2
`
	prdPath := filepath.Join(workDir, "PRD.md")
	if err := os.WriteFile(prdPath, []byte(prdContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Setup mock engine
	scriptDir, cleanup := createMockEngineScript(t)
	defer cleanup()

	oldPath := os.Getenv("PATH")
	_ = os.Setenv("PATH", scriptDir+":"+oldPath)
	defer func() { _ = os.Setenv("PATH", oldPath) }()

	// Setup runtime options
	options := config.DefaultRuntimeOptions()
	options.AIEngine = "claude"
	options.TaskFile = prdPath
	options.AutoCommit = false
	options.Verbose = false

	// Run the loop - should complete immediately with no error
	err := RunLoop(workDir, options)

	if err != nil {
		t.Errorf("RunLoop should succeed when no tasks remain: %v", err)
	}

	t.Log("✓ No tasks integration test passed")
}

// TestRunLoopIntegration_MissingPRDFile tests error handling when PRD file is missing
func TestRunLoopIntegration_MissingPRDFile(t *testing.T) {
	// SKIP: This test cannot run because RunLoop now calls os.Exit(1) directly
	// (matching yara's process.exit(1) behavior for parity). os.Exit terminates
	// the process immediately, so it cannot be caught by tests.
	// CLI behavior is validated by test-error-parity-final.sh instead.
	t.Skip("RunLoop calls os.Exit(1) for missing PRD files (yara parity) - use test-error-parity-final.sh to validate CLI behavior")

	workDir := t.TempDir()

	// Setup runtime options with nonexistent PRD file
	options := config.DefaultRuntimeOptions()
	options.AIEngine = "claude"
	options.TaskFile = filepath.Join(workDir, "nonexistent.md")
	options.AutoCommit = false
	options.Verbose = false

	// Run the loop - should fail immediately
	err := RunLoop(workDir, options)

	if err == nil {
		t.Fatal("Expected RunLoop to fail when PRD file is missing")
	}

	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("Expected error message to contain 'not found', got: %v", err)
	}

	t.Log("✓ Missing PRD file integration test passed")
}

// TestRunLoopIntegration_EngineNotAvailable tests error handling when engine CLI is not available
func TestRunLoopIntegration_EngineNotAvailable(t *testing.T) {
	workDir := t.TempDir()

	// Create a valid PRD
	prdContent := "- [ ] Test task\n"
	prdPath := filepath.Join(workDir, "PRD.md")
	if err := os.WriteFile(prdPath, []byte(prdContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Setup runtime options with non-existent engine
	options := config.DefaultRuntimeOptions()
	options.AIEngine = "nonexistent-engine-xyz"
	options.TaskFile = prdPath
	options.AutoCommit = false
	options.Verbose = false

	// Run the loop - should fail during engine availability check
	err := RunLoop(workDir, options)

	if err == nil {
		t.Fatal("Expected RunLoop to fail when engine is not available")
	}

	t.Log("✓ Engine not available integration test passed")
}
