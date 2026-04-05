package execution

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupTestDir creates a temp dir with a .yar subdirectory and returns
// the path and a cleanup function.
func setupTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".yara"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeConfig(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".yara", "profile.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// --- BuildPrompt tests ---

func TestBuildPrompt_Boundaries_SystemBoundariesPresent(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	for _, want := range []string{
		"## Boundaries",
		"Do NOT modify these files/directories:",
		"- the task file",
		"- .yara/",
	} {
		if !strings.Contains(result, want) {
			t.Errorf("expected prompt to contain %q", want)
		}
	}
}

func TestBuildPrompt_Boundaries_SpecificPrdFile(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
		TaskFile: "project.prd.md",
	})

	if !strings.Contains(result, "- project.prd.md") {
		t.Error("expected prompt to contain specific PRD file")
	}
	if strings.Contains(result, "- the task file") {
		t.Error("expected prompt NOT to contain default PRD placeholder")
	}
}

func TestBuildPrompt_Boundaries_UserBoundariesAfterSystem(t *testing.T) {
	workDir := setupTestDir(t)
	writeConfig(t, workDir, `
project:
  name: test
boundaries:
  - src/legacy/**
  - vendor/
`)

	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "- src/legacy/**") {
		t.Error("expected prompt to contain user boundary src/legacy/**")
	}
	if !strings.Contains(result, "- vendor/") {
		t.Error("expected prompt to contain user boundary vendor/")
	}

	// System boundaries should appear before user boundaries
	boundariesIdx := strings.Index(result, "## Boundaries")
	prdIdx := strings.Index(result, "- the task file")
	legacyIdx := strings.Index(result, "- src/legacy/**")

	if prdIdx <= boundariesIdx {
		t.Error("PRD boundary should appear after ## Boundaries header")
	}
	if legacyIdx <= prdIdx {
		t.Error("user boundary should appear after system boundaries")
	}
}

func TestBuildPrompt_Boundaries_AlwaysPresent(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "## Boundaries") {
		t.Error("expected prompt to always contain ## Boundaries")
	}
}

func TestBuildPrompt_TaskSection(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:    "Implement feature X",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "## Task") {
		t.Error("expected prompt to contain ## Task")
	}
	if !strings.Contains(result, "Implement feature X") {
		t.Error("expected prompt to contain the task text")
	}
}

func TestBuildPrompt_InstructionsSection(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "## Instructions") {
		t.Error("expected prompt to contain ## Instructions")
	}
	if !strings.Contains(result, "1. Implement the task described above") {
		t.Error("expected prompt to contain first instruction")
	}
}

func TestBuildPrompt_CommitInstruction_DefaultTrue(t *testing.T) {
	workDir := setupTestDir(t)
	// AutoCommit not set (nil) should default to true, matching TS behavior
	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "Commit your changes with a descriptive message") {
		t.Error("expected prompt to contain commit instruction when AutoCommit is nil (default true)")
	}
}

func TestBuildPrompt_CommitInstruction_Included(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:       "Test task",
		WorkDir:    workDir,
		AutoCommit: BoolPtr(true),
	})

	if !strings.Contains(result, "Commit your changes with a descriptive message") {
		t.Error("expected prompt to contain commit instruction when autoCommit=true")
	}
}

func TestBuildPrompt_CommitInstruction_Excluded(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:       "Test task",
		WorkDir:    workDir,
		AutoCommit: BoolPtr(false),
	})

	if strings.Contains(result, "Commit your changes with a descriptive message") {
		t.Error("expected prompt NOT to contain commit instruction when autoCommit=false")
	}
}

func TestBuildPrompt_ProjectContext(t *testing.T) {
	workDir := setupTestDir(t)
	writeConfig(t, workDir, `
project:
  name: My Project
  description: A test project
`)

	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "## Project Context") {
		t.Error("expected prompt to contain ## Project Context")
	}
	if !strings.Contains(result, "Project: My Project") {
		t.Error("expected prompt to contain project name")
	}
	if !strings.Contains(result, "Description: A test project") {
		t.Error("expected prompt to contain project description")
	}
}

func TestBuildPrompt_Rules_AlwaysIncludesCodeChangeRules(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "## Rules (you MUST follow these)") {
		t.Error("expected prompt to contain rules header")
	}
	if !strings.Contains(result, "Keep changes focused and minimal. Do not refactor unrelated code.") {
		t.Error("expected prompt to contain first code change rule")
	}
}

func TestBuildPrompt_Rules_IncludesConfigRules(t *testing.T) {
	workDir := setupTestDir(t)
	writeConfig(t, workDir, `
project:
  name: test
rules:
  - Always use TypeScript strict mode
  - Write comprehensive tests
`)

	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "## Rules (you MUST follow these)") {
		t.Error("expected prompt to contain rules header")
	}
	if !strings.Contains(result, "Keep changes focused and minimal. Do not refactor unrelated code.") {
		t.Error("expected prompt to contain built-in rule")
	}
	if !strings.Contains(result, "Always use TypeScript strict mode") {
		t.Error("expected prompt to contain config rule")
	}
	if !strings.Contains(result, "Write comprehensive tests") {
		t.Error("expected prompt to contain config rule")
	}
}

func TestBuildPrompt_NoDoNotModifyAfterInstructions(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	instructionsIdx := strings.Index(result, "## Instructions")
	boundariesIdx := strings.Index(result, "## Boundaries")

	// Instructions should come after boundaries
	if instructionsIdx <= boundariesIdx {
		t.Error("## Instructions should appear after ## Boundaries")
	}

	// No "Do NOT modify" after Instructions section
	afterInstructions := result[instructionsIdx:]
	count := strings.Count(afterInstructions, "Do NOT modify")
	if count != 0 {
		t.Errorf("expected 0 'Do NOT modify' after Instructions, got %d", count)
	}
}

// --- BuildParallelPrompt tests ---

func TestBuildParallelPrompt_Rules(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Implement feature",
	})

	if !strings.Contains(result, "Rules (you MUST follow these):") {
		t.Error("expected parallel prompt to contain rules header")
	}
	if !strings.Contains(result, "Keep changes focused and minimal. Do not refactor unrelated code.") {
		t.Error("expected parallel prompt to contain first code change rule")
	}
}

func TestBuildParallelPrompt_Boundaries_SystemFiles(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Implement feature",
	})

	for _, want := range []string{
		"Boundaries - Do NOT modify:",
		"- the task file",
		"- .yara/",
	} {
		if !strings.Contains(result, want) {
			t.Errorf("expected parallel prompt to contain %q", want)
		}
	}
}

func TestBuildParallelPrompt_Boundaries_SpecificPrdFile(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Implement feature",
		TaskFile:      "docs/project.prd.md",
	})

	if !strings.Contains(result, "- docs/project.prd.md") {
		t.Error("expected parallel prompt to contain specific PRD file")
	}
	if strings.Contains(result, "- the task file") {
		t.Error("expected parallel prompt NOT to contain default PRD placeholder")
	}
}

func TestBuildParallelPrompt_DoNotMarkTasksComplete(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Implement feature",
	})

	if !strings.Contains(result, "Do NOT mark tasks complete") {
		t.Error("expected parallel prompt to contain 'Do NOT mark tasks complete'")
	}
}

func TestBuildParallelPrompt_Boundaries_UserBoundariesAfterSystem(t *testing.T) {
	workDir := setupTestDir(t)
	writeConfig(t, workDir, `project:
  name: test
boundaries:
  - src/legacy/**
  - vendor/`)

	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Implement feature",
		WorkDir:      workDir,
	})

	if !strings.Contains(result, "- src/legacy/**") {
		t.Error("expected parallel prompt to contain user boundary")
	}
	if !strings.Contains(result, "- vendor/") {
		t.Error("expected parallel prompt to contain user boundary")
	}

	// System boundaries should appear before user boundaries
	boundariesIdx := strings.Index(result, "Boundaries - Do NOT modify:")
	prdIdx := strings.Index(result, "- the task file")
	legacyIdx := strings.Index(result, "- src/legacy/**")

	if prdIdx <= boundariesIdx {
		t.Error("PRD boundary should appear after boundaries header")
	}
	if legacyIdx <= prdIdx {
		t.Error("user boundary should appear after system boundaries")
	}
}

func TestBuildParallelPrompt_TaskAtTop(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Build the login page",
	})

	if !strings.Contains(result, "TASK: Build the login page") {
		t.Error("expected parallel prompt to contain TASK: line")
	}
}

func TestBuildParallelPrompt_InstructionsSection(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Test task",
	})

	if !strings.Contains(result, "Instructions:") {
		t.Error("expected parallel prompt to contain Instructions:")
	}
	if !strings.Contains(result, "1. Implement this specific task completely") {
		t.Error("expected parallel prompt to contain first instruction")
	}
}

func TestBuildParallelPrompt_CommitDefault(t *testing.T) {
	// AllowCommit not set (nil) should default to true, matching TS behavior
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Test task",
	})

	if !strings.Contains(result, "Commit your changes with a descriptive message") {
		t.Error("expected parallel prompt to contain commit instruction when AllowCommit is nil (default true)")
	}
}

func TestBuildParallelPrompt_CommitAllowed(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Test task",
		AllowCommit:  BoolPtr(true),
	})

	if !strings.Contains(result, "Commit your changes with a descriptive message") {
		t.Error("expected parallel prompt to contain commit instruction")
	}
}

func TestBuildParallelPrompt_CommitNotAllowed(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Test task",
		AllowCommit:  BoolPtr(false),
	})

	if !strings.Contains(result, "Do NOT run git commit") {
		t.Error("expected parallel prompt to contain no-commit instruction")
	}
	if !strings.Contains(result, "changes will be collected automatically") {
		t.Error("expected parallel prompt to contain auto-collect note")
	}
}

func TestBuildParallelPrompt_FocusReminder(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Implement the API",
	})

	if !strings.Contains(result, "Focus only on implementing: Implement the API") {
		t.Error("expected parallel prompt to end with focus reminder")
	}
}

func TestBuildParallelPrompt_SectionOrder(t *testing.T) {
	result := BuildParallelPrompt(ParallelPromptOptions{
		Task:         "Test task",
	})

	rulesIdx := strings.Index(result, "Rules (you MUST follow these):")
	boundariesIdx := strings.Index(result, "Boundaries - Do NOT modify:")
	instructionsIdx := strings.Index(result, "Instructions:")
	taskIdx := strings.Index(result, "TASK:")

	if rulesIdx <= taskIdx {
		t.Error("rules should appear after task")
	}
	if boundariesIdx <= rulesIdx {
		t.Error("boundaries should appear after rules")
	}
	if instructionsIdx <= boundariesIdx {
		t.Error("instructions should appear after boundaries")
	}
}

// --- DetectAgentSkills tests ---

func TestDetectAgentSkills_NoSkills(t *testing.T) {
	workDir := t.TempDir()
	skills := DetectAgentSkills(workDir)

	if len(skills) != 0 {
		t.Errorf("expected 0 skills, got %d", len(skills))
	}
}

func TestDetectAgentSkills_ClaudeSkills(t *testing.T) {
	workDir := t.TempDir()
	skillDir := filepath.Join(workDir, ".claude", "skills")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}

	skills := DetectAgentSkills(workDir)

	if len(skills) != 1 {
		t.Fatalf("expected 1 skill dir, got %d", len(skills))
	}
	if skills[0] != skillDir {
		t.Errorf("expected %q, got %q", skillDir, skills[0])
	}
}

func TestDetectAgentSkills_MultipleSkillDirs(t *testing.T) {
	workDir := t.TempDir()
	for _, dir := range []string{
		filepath.Join(workDir, ".opencode", "skills"),
		filepath.Join(workDir, ".claude", "skills"),
		filepath.Join(workDir, ".skills"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	skills := DetectAgentSkills(workDir)

	if len(skills) != 3 {
		t.Errorf("expected 3 skill dirs, got %d", len(skills))
	}
}

func TestBuildPrompt_AgentSkills_Included(t *testing.T) {
	workDir := setupTestDir(t)
	skillDir := filepath.Join(workDir, ".claude", "skills")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}

	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if !strings.Contains(result, "## Agent Skills") {
		t.Error("expected prompt to contain agent skills section")
	}
	if !strings.Contains(result, skillDir) {
		t.Error("expected prompt to contain skill directory path")
	}
}

func TestBuildPrompt_AgentSkills_NotIncludedWhenNone(t *testing.T) {
	workDir := setupTestDir(t)
	result := BuildPrompt(PromptOptions{
		Task:    "Test task",
		WorkDir: workDir,
	})

	if strings.Contains(result, "## Agent Skills") {
		t.Error("expected prompt NOT to contain agent skills when none exist")
	}
}
