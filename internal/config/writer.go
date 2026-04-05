package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// createProfileContent generates the default profile YAML content.
func createProfileContent(detected DetectedProject) string {
	return fmt.Sprintf(`# Yara Profile
# https://github.com/Elsayed91/yara

# Project info (auto-detected, edit if needed)
project:
  name: "%s"
  language: "%s"
  framework: "%s"
  description: ""  # Add a brief description

# Rules - instructions the AI MUST follow
# These are injected into every prompt
rules:
  # Examples:
  # - "Always use TypeScript strict mode"
  # - "Follow the error handling pattern in src/utils/errors.ts"
  # - "All API endpoints must have input validation with Zod"
  # - "Use server actions instead of API routes in Next.js"

# Boundaries - files/folders the AI should not modify
boundaries:
  # Examples:
  # - "src/legacy/**"
  # - "migrations/**"
  # - "*.lock"
`,
		escapeYaml(detected.Name),
		escapeYaml(orDefault(detected.Language, "Unknown")),
		escapeYaml(detected.Framework),
	)
}

// escapeYaml escapes double quotes for safe YAML strings.
func escapeYaml(value string) string {
	return strings.ReplaceAll(value, `"`, `\"`)
}

// orDefault returns value if non-empty, otherwise def.
func orDefault(value, def string) string {
	if value == "" {
		return def
	}
	return value
}

// InitConfig initializes the .yara directory with profile and tasks.
// Returns the auto-detected project metadata.
func InitConfig(workDir string) (DetectedProject, error) {
	yarDir, err := GetYarDir(workDir)
	if err != nil {
		return DetectedProject{}, err
	}
	profilePath, err := GetProfilePath(workDir)
	if err != nil {
		return DetectedProject{}, err
	}
	tasksDir, err := GetTasksDir(workDir)
	if err != nil {
		return DetectedProject{}, err
	}

	detected := DetectProject(workDir)

	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		return DetectedProject{}, fmt.Errorf("failed to create .yara directory: %w", err)
	}

	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		return DetectedProject{}, fmt.Errorf("failed to create tasks directory: %w", err)
	}

	profileContent := createProfileContent(detected)
	if err := os.WriteFile(profilePath, []byte(profileContent), 0o644); err != nil {
		return DetectedProject{}, fmt.Errorf("failed to write profile: %w", err)
	}

	// Add .yara to .gitignore if not already present
	if err := addToGitignore(workDir); err != nil {
		return DetectedProject{}, fmt.Errorf("failed to update .gitignore: %w", err)
	}

	return detected, nil
}

// addToGitignore adds .yara to .gitignore if not already present.
func addToGitignore(workDir string) error {
	gitignorePath := filepath.Join(workDir, ".gitignore")
	data, err := os.ReadFile(gitignorePath)
	if err != nil {
		// No .gitignore — create one
		if err := os.WriteFile(gitignorePath, []byte(".yara/\n"), 0o644); err != nil {
			return fmt.Errorf("failed to update .gitignore: %w", err)
		}
		return nil
	}
	content := string(data)
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == ".yara" || strings.TrimSpace(line) == ".yara/" {
			return nil // already present
		}
	}
	// Append
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += ".yara/\n"
	if err := os.WriteFile(gitignorePath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("failed to update .gitignore: %w", err)
	}
	return nil
}

// AddRule adds a rule to the profile file.
func AddRule(rule string, workDir string) error {
	profilePath, err := GetProfilePath(workDir)
	if err != nil {
		return err
	}

	if !fileExists(profilePath) {
		return fmt.Errorf("no profile found. Run 'yara --init' first")
	}

	data, err := os.ReadFile(profilePath)
	if err != nil {
		return fmt.Errorf("failed to read profile: %w", err)
	}

	var p Profile
	if err := yaml.Unmarshal(data, &p); err != nil {
		return fmt.Errorf("failed to parse profile: %w", err)
	}

	if p.Rules == nil {
		p.Rules = []string{}
	}
	p.Rules = append(p.Rules, rule)

	out, err := yaml.Marshal(&p)
	if err != nil {
		return fmt.Errorf("failed to marshal profile: %w", err)
	}

	if err := os.WriteFile(profilePath, out, 0o644); err != nil {
		return fmt.Errorf("failed to write profile: %w", err)
	}

	return nil
}
