package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// DetectedProject holds auto-detected project metadata.
type DetectedProject struct {
	Name      string
	Language  string
	Framework string
	TestCmd   string
	LintCmd   string
	BuildCmd  string
}

// DetectProject auto-detects project settings from the working directory.
func DetectProject(workDir string) DetectedProject {
	wd, err := resolveWorkDir(workDir)
	if err != nil {
		return DetectedProject{}
	}

	result := DetectedProject{
		Name: filepath.Base(wd),
	}

	// Check for package.json (Node.js/JavaScript/TypeScript)
	packageJSONPath := filepath.Join(wd, "package.json")
	if fileExists(packageJSONPath) {
		detectNodeProject(packageJSONPath, &result)
		return result
	}

	// Check for Python projects
	pyprojectPath := filepath.Join(wd, "pyproject.toml")
	requirementsPath := filepath.Join(wd, "requirements.txt")
	setupPyPath := filepath.Join(wd, "setup.py")
	if fileExists(pyprojectPath) || fileExists(requirementsPath) || fileExists(setupPyPath) {
		detectPythonProject(wd, &result)
		return result
	}

	// Check for Go projects
	goModPath := filepath.Join(wd, "go.mod")
	if fileExists(goModPath) {
		detectGoProject(&result)
		return result
	}

	// Check for Rust projects
	cargoPath := filepath.Join(wd, "Cargo.toml")
	if fileExists(cargoPath) {
		detectRustProject(&result)
		return result
	}

	return result
}

func detectNodeProject(packageJSONPath string, result *DetectedProject) {
	data, err := os.ReadFile(packageJSONPath)
	if err != nil {
		return
	}

	var pkg struct {
		Name            string            `json:"name"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
		Scripts         map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return
	}

	if pkg.Name != "" {
		result.Name = pkg.Name
	}

	// Detect TypeScript
	dir := filepath.Dir(packageJSONPath)
	tsconfigPath := filepath.Join(dir, "tsconfig.json")
	if fileExists(tsconfigPath) {
		result.Language = "TypeScript"
	} else {
		result.Language = "JavaScript"
	}

	// Get all dependencies
	deps := make(map[string]bool)
	for k := range pkg.Dependencies {
		deps[k] = true
	}
	for k := range pkg.DevDependencies {
		deps[k] = true
	}

	// Detect frameworks (order matters - meta-frameworks first)
	var frameworks []string
	if deps["next"] {
		frameworks = append(frameworks, "Next.js")
	}
	if deps["nuxt"] {
		frameworks = append(frameworks, "Nuxt")
	}
	if deps["@remix-run/react"] {
		frameworks = append(frameworks, "Remix")
	}
	if deps["svelte"] {
		frameworks = append(frameworks, "Svelte")
	}
	if hasPrefix(deps, "@nestjs/") {
		frameworks = append(frameworks, "NestJS")
	}
	if deps["hono"] {
		frameworks = append(frameworks, "Hono")
	}
	if deps["fastify"] {
		frameworks = append(frameworks, "Fastify")
	}
	if deps["express"] {
		frameworks = append(frameworks, "Express")
	}

	// Only add React/Vue if no meta-framework detected
	if len(frameworks) == 0 {
		if deps["react"] {
			frameworks = append(frameworks, "React")
		}
		if deps["vue"] {
			frameworks = append(frameworks, "Vue")
		}
	}

	result.Framework = strings.Join(frameworks, ", ")

	// Detect commands from scripts
	hasBunLock := fileExists(filepath.Join(dir, "bun.lockb"))

	if pkg.Scripts["test"] != "" {
		if hasBunLock {
			result.TestCmd = "bun test"
		} else {
			result.TestCmd = "npm test"
		}
	}
	if pkg.Scripts["lint"] != "" {
		if hasBunLock {
			result.LintCmd = "bun run lint"
		} else {
			result.LintCmd = "npm run lint"
		}
	}
	if pkg.Scripts["build"] != "" {
		result.BuildCmd = "npm run build"
	}
}

func detectPythonProject(workDir string, result *DetectedProject) {
	result.Language = "Python"

	var deps string
	pyprojectPath := filepath.Join(workDir, "pyproject.toml")
	requirementsPath := filepath.Join(workDir, "requirements.txt")

	if data, err := os.ReadFile(pyprojectPath); err == nil {
		deps += string(data)
	}
	if data, err := os.ReadFile(requirementsPath); err == nil {
		deps += string(data)
	}

	depsLower := strings.ToLower(deps)
	var frameworks []string
	if strings.Contains(depsLower, "fastapi") {
		frameworks = append(frameworks, "FastAPI")
	}
	if strings.Contains(depsLower, "django") {
		frameworks = append(frameworks, "Django")
	}
	if strings.Contains(depsLower, "flask") {
		frameworks = append(frameworks, "Flask")
	}

	result.Framework = strings.Join(frameworks, ", ")
	result.TestCmd = "pytest"
	result.LintCmd = "ruff check ."
}

func detectGoProject(result *DetectedProject) {
	result.Language = "Go"
	result.TestCmd = "go test ./..."
	result.LintCmd = "golangci-lint run"
}

func detectRustProject(result *DetectedProject) {
	result.Language = "Rust"
	result.TestCmd = "cargo test"
	result.LintCmd = "cargo clippy"
	result.BuildCmd = "cargo build"
}

// fileExists returns true if path exists and is not a directory.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

// hasPrefix checks if any key in the map starts with the given prefix.
func hasPrefix(m map[string]bool, prefix string) bool {
	for k := range m {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}
