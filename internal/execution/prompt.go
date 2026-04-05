package execution

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Elsayed91/yara/internal/config"
)

// PromptOptions holds the options for building a sequential execution prompt.
type PromptOptions struct {
	Task           string
	AutoCommit     *bool // default: true (matches TS)
	WorkDir        string
	BrowserEnabled config.BrowserMode
	TaskFile        string
	AgentQuestions  bool
}

// ParallelPromptOptions holds the options for building a parallel execution prompt.
type ParallelPromptOptions struct {
	Task           string
	TaskFile        string
	WorkDir        string
	BrowserEnabled config.BrowserMode
	AllowCommit    *bool // default: true (matches TS)
}

// optAutoCommit returns the effective AutoCommit value (default: true).
func optAutoCommit(b *bool) bool {
	if b != nil {
		return *b
	}
	return true
}

// optAllowCommit returns the effective AllowCommit value (default: true).
func optAllowCommit(b *bool) bool {
	if b != nil {
		return *b
	}
	return true
}

// BoolPtr is a helper that returns a pointer to a bool value.
func BoolPtr(b bool) *bool { return &b }

// DetectAgentSkills scans for skill/playbook directories that can guide the agent.
func DetectAgentSkills(workDir string) []string {
	candidates := []string{
		filepath.Join(workDir, ".opencode", "skills"),
		filepath.Join(workDir, ".claude", "skills"),
		filepath.Join(workDir, ".github", "skills"),
		filepath.Join(workDir, ".skills"),
	}

	var found []string
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			found = append(found, p)
		}
	}
	return found
}

// codeChangeRules returns the built-in code change rules.
func codeChangeRules() []string {
	return []string{
		"Keep changes focused and minimal. Do not refactor unrelated code.",
		"One logical change per commit. If a task is too large, break it into subtasks.",
		"Write concise code. Avoid over-engineering.",
		"Don't leave dead code. Delete unused code completely.",
		"Quality over speed. Small steps compound into big progress.",
	}
}

// systemBoundaries returns the system boundaries list.
func systemBoundaries(taskFile string) []string {
	tf := taskFile
	if tf == "" {
		tf = "the task file"
	}
	return []string{
		tf,
		".yara/",
	}
}

// formatBulletList formats a slice of strings as a bullet list.
func formatBulletList(items []string) string {
	lines := make([]string, len(items))
	for i, item := range items {
		lines[i] = "- " + item
	}
	return strings.Join(lines, "\n")
}

// agentQuestionsSection returns the prompt section teaching agents how to use `yara emit`.
func agentQuestionsSection() string {
	return `## Human Communication
You can ask the human operator questions during your work by running:
  yara emit "your question here"

This command BLOCKS until the human responds. The response is printed to stdout.
Use this when you:
- Need clarification on ambiguous requirements
- Face a design decision with multiple valid approaches
- Encounter an unexpected situation not covered in the task description
- Need approval before making a destructive or irreversible change

Do NOT use this for:
- Questions you can answer yourself from the codebase or docs
- Trivial decisions (naming, formatting) — use your best judgment
- Progress updates — the human can see your progress in the dashboard

Example:
  response=$(yara emit "The task says 'add caching' but doesn't specify where. Should I cache at the API layer or service layer?")
  echo "Human said: $response"

Keep questions specific and actionable. Provide context about what you've found so far.
If the command times out (exit code 1), proceed with your best judgment.

The human may also send you guidance at any time. Check .yara/human-guidance.txt periodically
(e.g. before major decisions). If it exists, read it and follow the latest instructions.`
}

// resolveWorkDir returns workDir if non-empty, otherwise the current working directory.
func resolveWorkDir(workDir string) string {
	if workDir != "" {
		return workDir
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

// BuildPrompt assembles the full prompt with rules, boundaries, and task.
func BuildPrompt(options PromptOptions) string {
	workDir := resolveWorkDir(options.WorkDir)
	autoCommit := optAutoCommit(options.AutoCommit)

	var parts []string

	// Add project context if available
	context := config.LoadProjectContext(workDir)
	if context != "" {
		parts = append(parts, "## Project Context\n"+context)
	}

	// Add rules
	rules := config.LoadRules(workDir)
	allRules := append(codeChangeRules(), rules...)
	parts = append(parts, "## Rules (you MUST follow these)\n"+formatBulletList(allRules))

	// Add boundaries — system boundaries first, then user-defined
	userBoundaries := config.LoadBoundaries(workDir)
	sysBoundaries := systemBoundaries(options.TaskFile)
	allBoundaries := append(sysBoundaries, userBoundaries...)
	parts = append(parts, "## Boundaries\nDo NOT modify these files/directories:\n"+formatBulletList(allBoundaries))

	// Agent skills/playbooks (optional)
	skillRoots := DetectAgentSkills(workDir)
	if len(skillRoots) > 0 {
		skillLines := []string{
			"## Agent Skills",
			"This repo includes skill/playbook docs that describe preferred patterns, workflows, or tooling:",
		}
		for _, p := range skillRoots {
			skillLines = append(skillLines, "- "+p)
		}
		skillLines = append(skillLines,
			"",
			"Before you start coding:",
			"- Read and follow any relevant skill docs from the paths above.",
			"- If your engine supports a `skill` tool (e.g. OpenCode), use it to load the relevant skills before implementing.",
			"- If none apply, continue normally.",
		)
		parts = append(parts, strings.Join(skillLines, "\n"))
	}

	// Add browser instructions if available
	if IsBrowserAvailable(options.BrowserEnabled) {
		parts = append(parts, GetBrowserInstructions())
	}

	// Add human communication instructions if agent questions are enabled.
	if options.AgentQuestions {
		parts = append(parts, agentQuestionsSection())
	}

	// Add the task
	parts = append(parts, "## Task\n"+options.Task)

	// Add instructions
	instructions := []string{"1. Implement the task described above"}
	step := 2

	instructions = append(instructions, fmt.Sprintf("%d. Ensure the code works correctly", step))
	step++

	if autoCommit {
		instructions = append(instructions, fmt.Sprintf("%d. Commit your changes with a descriptive message", step))
	}

	parts = append(parts, "## Instructions\n"+strings.Join(instructions, "\n"))

	return strings.Join(parts, "\n\n")
}

// BuildParallelPrompt builds a prompt for parallel agent execution.
func BuildParallelPrompt(options ParallelPromptOptions) string {
	workDir := resolveWorkDir(options.WorkDir)
	allowCommit := optAllowCommit(options.AllowCommit)

	// Agent skills section
	skillRoots := DetectAgentSkills(workDir)
	skillsSection := ""
	if len(skillRoots) > 0 {
		skillLines := []string{
			"\n\nAgent Skills:",
			"This repo includes skill/playbook docs:",
		}
		for _, p := range skillRoots {
			skillLines = append(skillLines, "- "+p)
		}
		skillLines = append(skillLines,
			"Before coding, read relevant skills. If your engine supports a `skill` tool, load them before implementing.",
		)
		skillsSection = strings.Join(skillLines, "\n")
	}

	// Browser section
	browserSection := ""
	if IsBrowserAvailable(options.BrowserEnabled) {
		browserSection = "\n\n" + GetBrowserInstructions()
	}

	// Project context section
	projectSection := ""
	context := config.LoadProjectContext(workDir)
	if context != "" {
		projectSection = "\n\n" + context
	}

	// Rules section
	rules := config.LoadRules(workDir)
	allRules := append(codeChangeRules(), rules...)
	rulesSection := "\n\nRules (you MUST follow these):\n" + formatBulletList(allRules)

	// Boundaries section — system boundaries first, then user-defined
	userBoundaries := config.LoadBoundaries(workDir)
	sysBoundaries := systemBoundaries(options.TaskFile)
	allBoundaries := append(sysBoundaries, userBoundaries...)
	boundariesSection := "\n\nBoundaries - Do NOT modify:\n" + formatBulletList(allBoundaries) +
		"\n\nDo NOT mark tasks complete - that will be handled separately."

	// Instructions
	instructions := []string{"1. Implement this specific task completely"}
	step := 2

	if allowCommit {
		instructions = append(instructions, fmt.Sprintf("%d. Commit your changes with a descriptive message", step))
	} else {
		instructions = append(instructions, fmt.Sprintf("%d. Do NOT run git commit; changes will be collected automatically", step))
	}

	return fmt.Sprintf("You are working on a specific task. Focus ONLY on this task:%s\n\nTASK: %s%s%s%s%s\n\nInstructions:\n%s\n\nFocus only on implementing: %s",
		projectSection,
		options.Task,
		rulesSection,
		boundariesSection,
		browserSection,
		skillsSection,
		strings.Join(instructions, "\n"),
		options.Task,
	)
}
