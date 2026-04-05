package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDetectProjectGoProject(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/myapp\n\ngo 1.23\n")

	got := DetectProject(dir)

	if got.Name != filepath.Base(dir) {
		t.Errorf("Name = %q, want %q", got.Name, filepath.Base(dir))
	}
	if got.Language != "Go" {
		t.Errorf("Language = %q, want %q", got.Language, "Go")
	}
	if got.TestCmd != "go test ./..." {
		t.Errorf("TestCmd = %q, want %q", got.TestCmd, "go test ./...")
	}
	if got.LintCmd != "golangci-lint run" {
		t.Errorf("LintCmd = %q, want %q", got.LintCmd, "golangci-lint run")
	}
	if got.BuildCmd != "" {
		t.Errorf("BuildCmd = %q, want empty", got.BuildCmd)
	}
}

func TestDetectProjectRustProject(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Cargo.toml"), "[package]\nname = \"myapp\"\n")

	got := DetectProject(dir)

	if got.Language != "Rust" {
		t.Errorf("Language = %q, want %q", got.Language, "Rust")
	}
	if got.TestCmd != "cargo test" {
		t.Errorf("TestCmd = %q, want %q", got.TestCmd, "cargo test")
	}
	if got.LintCmd != "cargo clippy" {
		t.Errorf("LintCmd = %q, want %q", got.LintCmd, "cargo clippy")
	}
	if got.BuildCmd != "cargo build" {
		t.Errorf("BuildCmd = %q, want %q", got.BuildCmd, "cargo build")
	}
}

func TestDetectProjectNodeJavaScript(t *testing.T) {
	dir := t.TempDir()
	pkg := map[string]any{
		"name": "my-js-app",
		"scripts": map[string]string{
			"test":  "jest",
			"lint":  "eslint .",
			"build": "webpack",
		},
		"dependencies": map[string]string{
			"express": "^4.18.0",
		},
	}
	writePkgJSON(t, dir, pkg)

	got := DetectProject(dir)

	if got.Name != "my-js-app" {
		t.Errorf("Name = %q, want %q", got.Name, "my-js-app")
	}
	if got.Language != "JavaScript" {
		t.Errorf("Language = %q, want %q", got.Language, "JavaScript")
	}
	if got.Framework != "Express" {
		t.Errorf("Framework = %q, want %q", got.Framework, "Express")
	}
	if got.TestCmd != "npm test" {
		t.Errorf("TestCmd = %q, want %q", got.TestCmd, "npm test")
	}
	if got.LintCmd != "npm run lint" {
		t.Errorf("LintCmd = %q, want %q", got.LintCmd, "npm run lint")
	}
	if got.BuildCmd != "npm run build" {
		t.Errorf("BuildCmd = %q, want %q", got.BuildCmd, "npm run build")
	}
}

func TestDetectProjectNodeTypeScript(t *testing.T) {
	dir := t.TempDir()
	pkg := map[string]any{
		"name":    "my-ts-app",
		"scripts": map[string]string{"test": "vitest"},
	}
	writePkgJSON(t, dir, pkg)
	writeFile(t, filepath.Join(dir, "tsconfig.json"), "{}")

	got := DetectProject(dir)

	if got.Language != "TypeScript" {
		t.Errorf("Language = %q, want %q", got.Language, "TypeScript")
	}
}

func TestDetectProjectNodeBunLock(t *testing.T) {
	dir := t.TempDir()
	pkg := map[string]any{
		"name":    "bun-app",
		"scripts": map[string]string{"test": "bun:test"},
	}
	writePkgJSON(t, dir, pkg)
	writeFile(t, filepath.Join(dir, "bun.lockb"), "")

	got := DetectProject(dir)

	if got.TestCmd != "bun test" {
		t.Errorf("TestCmd = %q, want %q", got.TestCmd, "bun test")
	}
}

func TestDetectProjectNodeFrameworkDetection(t *testing.T) {
	tests := []struct {
		name     string
		deps     map[string]string
		wantFW   string
		wantNoFW bool // true if framework should be empty
	}{
		{
			name:   "Next.js",
			deps:   map[string]string{"next": "^14.0.0", "react": "^18.0.0"},
			wantFW: "Next.js",
		},
		{
			name:   "Nuxt",
			deps:   map[string]string{"nuxt": "^3.0.0", "vue": "^3.0.0"},
			wantFW: "Nuxt",
		},
		{
			name:   "Remix",
			deps:   map[string]string{"@remix-run/react": "^2.0.0", "react": "^18.0.0"},
			wantFW: "Remix",
		},
		{
			name:   "Svelte",
			deps:   map[string]string{"svelte": "^4.0.0"},
			wantFW: "Svelte",
		},
		{
			name:   "NestJS",
			deps:   map[string]string{"@nestjs/core": "^10.0.0"},
			wantFW: "NestJS",
		},
		{
			name:   "Hono",
			deps:   map[string]string{"hono": "^3.0.0"},
			wantFW: "Hono",
		},
		{
			name:   "Fastify",
			deps:   map[string]string{"fastify": "^4.0.0"},
			wantFW: "Fastify",
		},
		{
			name:   "Express",
			deps:   map[string]string{"express": "^4.0.0"},
			wantFW: "Express",
		},
		{
			name:   "React standalone",
			deps:   map[string]string{"react": "^18.0.0"},
			wantFW: "React",
		},
		{
			name:   "Vue standalone",
			deps:   map[string]string{"vue": "^3.0.0"},
			wantFW: "Vue",
		},
		{
			name:     "no framework",
			deps:     map[string]string{"lodash": "^4.0.0"},
			wantNoFW: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			pkg := map[string]any{
				"name":         "test",
				"dependencies": tc.deps,
			}
			writePkgJSON(t, dir, pkg)

			got := DetectProject(dir)
			if tc.wantNoFW {
				if got.Framework != "" {
					t.Errorf("Framework = %q, want empty", got.Framework)
				}
			} else if got.Framework != tc.wantFW {
				t.Errorf("Framework = %q, want %q", got.Framework, tc.wantFW)
			}
		})
	}
}

func TestDetectProjectNodeMetaFrameworkSuppressesReactVue(t *testing.T) {
	dir := t.TempDir()
	pkg := map[string]any{
		"name": "nextapp",
		"dependencies": map[string]string{
			"next":  "^14.0.0",
			"react": "^18.0.0",
		},
	}
	writePkgJSON(t, dir, pkg)

	got := DetectProject(dir)

	// Should detect Next.js but NOT React
	if got.Framework != "Next.js" {
		t.Errorf("Framework = %q, want %q", got.Framework, "Next.js")
	}
}

func TestDetectProjectNodeMultipleFrameworks(t *testing.T) {
	dir := t.TempDir()
	pkg := map[string]any{
		"name": "multi",
		"dependencies": map[string]string{
			"next":    "^14.0.0",
			"express": "^4.0.0",
			"react":   "^18.0.0",
		},
	}
	writePkgJSON(t, dir, pkg)

	got := DetectProject(dir)

	// Next.js and Express should be detected, but not React (suppressed by Next.js)
	if got.Framework != "Next.js, Express" {
		t.Errorf("Framework = %q, want %q", got.Framework, "Next.js, Express")
	}
}

func TestDetectProjectNodeNoScripts(t *testing.T) {
	dir := t.TempDir()
	pkg := map[string]any{"name": "minimal"}
	writePkgJSON(t, dir, pkg)

	got := DetectProject(dir)

	if got.TestCmd != "" {
		t.Errorf("TestCmd = %q, want empty", got.TestCmd)
	}
	if got.LintCmd != "" {
		t.Errorf("LintCmd = %q, want empty", got.LintCmd)
	}
	if got.BuildCmd != "" {
		t.Errorf("BuildCmd = %q, want empty", got.BuildCmd)
	}
}

func TestDetectProjectNodeInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "package.json"), "not json")

	got := DetectProject(dir)

	// Should still detect as a Node project (package.json exists)
	// but fields remain at defaults since parsing failed
	if got.Name != filepath.Base(dir) {
		t.Errorf("Name = %q, want %q", got.Name, filepath.Base(dir))
	}
	if got.Language != "" {
		t.Errorf("Language = %q, want empty on parse failure", got.Language)
	}
}

func TestDetectProjectNodeNameFromPackageJSON(t *testing.T) {
	dir := t.TempDir()
	pkg := map[string]any{"name": "custom-name"}
	writePkgJSON(t, dir, pkg)

	got := DetectProject(dir)

	if got.Name != "custom-name" {
		t.Errorf("Name = %q, want %q", got.Name, "custom-name")
	}
}

func TestDetectProjectNodeDevDependencies(t *testing.T) {
	dir := t.TempDir()
	pkg := map[string]any{
		"name":            "test",
		"devDependencies": map[string]string{"next": "^14.0.0"},
	}
	writePkgJSON(t, dir, pkg)

	got := DetectProject(dir)

	if got.Framework != "Next.js" {
		t.Errorf("Framework = %q, want %q (from devDependencies)", got.Framework, "Next.js")
	}
}

func TestDetectProjectPythonPyproject(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pyproject.toml"), `[project]
dependencies = ["fastapi>=0.100.0", "uvicorn"]
`)

	got := DetectProject(dir)

	if got.Language != "Python" {
		t.Errorf("Language = %q, want %q", got.Language, "Python")
	}
	if got.Framework != "FastAPI" {
		t.Errorf("Framework = %q, want %q", got.Framework, "FastAPI")
	}
	if got.TestCmd != "pytest" {
		t.Errorf("TestCmd = %q, want %q", got.TestCmd, "pytest")
	}
	if got.LintCmd != "ruff check ." {
		t.Errorf("LintCmd = %q, want %q", got.LintCmd, "ruff check .")
	}
}

func TestDetectProjectPythonRequirements(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "requirements.txt"), "django>=4.0\ncelery\n")

	got := DetectProject(dir)

	if got.Language != "Python" {
		t.Errorf("Language = %q, want %q", got.Language, "Python")
	}
	if got.Framework != "Django" {
		t.Errorf("Framework = %q, want %q", got.Framework, "Django")
	}
}

func TestDetectProjectPythonSetupPy(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "setup.py"), "from setuptools import setup\n")

	got := DetectProject(dir)

	if got.Language != "Python" {
		t.Errorf("Language = %q, want %q", got.Language, "Python")
	}
	if got.TestCmd != "pytest" {
		t.Errorf("TestCmd = %q, want %q", got.TestCmd, "pytest")
	}
}

func TestDetectProjectPythonFlask(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "requirements.txt"), "Flask>=2.0\n")

	got := DetectProject(dir)

	if got.Framework != "Flask" {
		t.Errorf("Framework = %q, want %q", got.Framework, "Flask")
	}
}

func TestDetectProjectPythonMultipleFrameworks(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pyproject.toml"), `[project]
dependencies = ["fastapi", "django"]
`)

	got := DetectProject(dir)

	if got.Framework != "FastAPI, Django" {
		t.Errorf("Framework = %q, want %q", got.Framework, "FastAPI, Django")
	}
}

func TestDetectProjectPythonBothFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pyproject.toml"), "[project]\n")
	writeFile(t, filepath.Join(dir, "requirements.txt"), "flask\n")

	got := DetectProject(dir)

	if got.Framework != "Flask" {
		t.Errorf("Framework = %q, want %q", got.Framework, "Flask")
	}
}

func TestDetectProjectUnknown(t *testing.T) {
	dir := t.TempDir()

	got := DetectProject(dir)

	if got.Name != filepath.Base(dir) {
		t.Errorf("Name = %q, want %q", got.Name, filepath.Base(dir))
	}
	if got.Language != "" {
		t.Errorf("Language = %q, want empty", got.Language)
	}
	if got.Framework != "" {
		t.Errorf("Framework = %q, want empty", got.Framework)
	}
	if got.TestCmd != "" {
		t.Errorf("TestCmd = %q, want empty", got.TestCmd)
	}
	if got.LintCmd != "" {
		t.Errorf("LintCmd = %q, want empty", got.LintCmd)
	}
	if got.BuildCmd != "" {
		t.Errorf("BuildCmd = %q, want empty", got.BuildCmd)
	}
}

func TestDetectProjectPriorityOrder(t *testing.T) {
	// When multiple project files exist, package.json should win (checked first)
	dir := t.TempDir()
	pkg := map[string]any{"name": "node-wins"}
	writePkgJSON(t, dir, pkg)
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com\n")
	writeFile(t, filepath.Join(dir, "requirements.txt"), "flask\n")

	got := DetectProject(dir)

	if got.Language != "JavaScript" {
		t.Errorf("Language = %q, want JavaScript (package.json should take priority)", got.Language)
	}
}

func TestDetectProjectDefaultWorkDir(t *testing.T) {
	// Passing empty workDir should use cwd without error
	got := DetectProject("")
	// Just verify it doesn't panic and returns a name
	if got.Name == "" {
		t.Error("Name should not be empty when using default workDir")
	}
}

func TestFileExists(t *testing.T) {
	dir := t.TempDir()

	// Non-existent file
	if fileExists(filepath.Join(dir, "nope")) {
		t.Error("fileExists should return false for non-existent file")
	}

	// Existing file
	f := filepath.Join(dir, "exists.txt")
	writeFile(t, f, "hi")
	if !fileExists(f) {
		t.Error("fileExists should return true for existing file")
	}

	// Directory should return false
	if fileExists(dir) {
		t.Error("fileExists should return false for directories")
	}
}

// writePkgJSON marshals v to package.json in dir.
func writePkgJSON(t *testing.T, dir string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "package.json"), string(data))
}

// writeFile creates a file with the given content.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
