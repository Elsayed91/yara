package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Elsayed91/yara/internal/telemetry"
)

func TestExportTelemetryCommandNoData(t *testing.T) {
	dir := t.TempDir()

	// ExportTelemetryCommand should handle no data gracefully
	// and print a warning message (not return error)
	if err := ExportTelemetryCommand("raw", &ExportTelemetryOptions{
		OutputDir: filepath.Join(dir, ".yara/telemetry"),
	}); err != nil {
		t.Errorf("ExportTelemetryCommand should not error when no data: %v", err)
	}
}

func TestExportTelemetryCommandAllFormats(t *testing.T) {
	dir := t.TempDir()
	telemetryDir := filepath.Join(dir, ".yara/telemetry")

	// Create test telemetry data
	createTestTelemetryData(t, telemetryDir)

	// Export all formats
	if err := ExportTelemetryCommand("", &ExportTelemetryOptions{
		OutputDir: telemetryDir,
		All:       true,
	}); err != nil {
		t.Errorf("ExportTelemetryCommand (all formats): %v", err)
	}

	// Verify all three formats were exported
	formats := map[string]string{
		"deepeval": "exports/deepeval-dataset.json",
		"openai":   "exports/openai-evals.jsonl",
		"raw":      "exports/raw-telemetry.jsonl",
	}
	for name, relPath := range formats {
		path := filepath.Join(telemetryDir, relPath)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Errorf("Expected %s export file %s to exist", name, relPath)
		}
	}
}

func TestExportTelemetryCommandSingleFormat(t *testing.T) {
	dir := t.TempDir()
	telemetryDir := filepath.Join(dir, ".yara/telemetry")

	// Create test telemetry data
	createTestTelemetryData(t, telemetryDir)

	// Export raw format
	if err := ExportTelemetryCommand("raw", &ExportTelemetryOptions{
		OutputDir: telemetryDir,
	}); err != nil {
		t.Errorf("ExportTelemetryCommand (raw): %v", err)
	}

	// Verify raw format was exported
	rawPath := filepath.Join(telemetryDir, "exports/raw-telemetry.jsonl")
	if _, err := os.Stat(rawPath); os.IsNotExist(err) {
		t.Error("Expected exports/raw-telemetry.jsonl to exist")
	}
}

func TestExportTelemetryCommandInvalidFormat(t *testing.T) {
	dir := t.TempDir()
	telemetryDir := filepath.Join(dir, ".yara/telemetry")

	// Create test telemetry data
	createTestTelemetryData(t, telemetryDir)

	// Export with invalid format - should handle gracefully (not error)
	if err := ExportTelemetryCommand("invalid", &ExportTelemetryOptions{
		OutputDir: telemetryDir,
	}); err != nil {
		t.Errorf("ExportTelemetryCommand should not error on invalid format: %v", err)
	}
}

func TestExportTelemetryCommandDefaultFormat(t *testing.T) {
	dir := t.TempDir()
	telemetryDir := filepath.Join(dir, ".yara/telemetry")

	// Create test telemetry data
	createTestTelemetryData(t, telemetryDir)

	// Export with no format specified (should default to "raw")
	if err := ExportTelemetryCommand("", &ExportTelemetryOptions{
		OutputDir: telemetryDir,
	}); err != nil {
		t.Errorf("ExportTelemetryCommand (default): %v", err)
	}

	// Verify raw format was exported
	rawPath := filepath.Join(telemetryDir, "exports/raw-telemetry.jsonl")
	if _, err := os.Stat(rawPath); os.IsNotExist(err) {
		t.Error("Expected exports/raw-telemetry.jsonl to exist for default format")
	}
}

func TestExportTelemetryCommandDeepEvalFormat(t *testing.T) {
	dir := t.TempDir()
	telemetryDir := filepath.Join(dir, ".yara/telemetry")

	// Create test telemetry data
	createTestTelemetryData(t, telemetryDir)

	// Export deepeval format
	if err := ExportTelemetryCommand("deepeval", &ExportTelemetryOptions{
		OutputDir: telemetryDir,
	}); err != nil {
		t.Errorf("ExportTelemetryCommand (deepeval): %v", err)
	}

	// Verify deepeval format was exported
	deepevalPath := filepath.Join(telemetryDir, "exports/deepeval-dataset.json")
	if _, err := os.Stat(deepevalPath); os.IsNotExist(err) {
		t.Error("Expected exports/deepeval-dataset.json to exist")
	}
}

func TestExportTelemetryCommandOpenAIFormat(t *testing.T) {
	dir := t.TempDir()
	telemetryDir := filepath.Join(dir, ".yara/telemetry")

	// Create test telemetry data
	createTestTelemetryData(t, telemetryDir)

	// Export openai format
	if err := ExportTelemetryCommand("openai", &ExportTelemetryOptions{
		OutputDir: telemetryDir,
	}); err != nil {
		t.Errorf("ExportTelemetryCommand (openai): %v", err)
	}

	// Verify openai format was exported
	openaiPath := filepath.Join(telemetryDir, "exports/openai-evals.jsonl")
	if _, err := os.Stat(openaiPath); os.IsNotExist(err) {
		t.Error("Expected exports/openai-evals.jsonl to exist")
	}
}

func TestShowTelemetryStatsNoData(t *testing.T) {
	dir := t.TempDir()

	// ShowTelemetryStats should handle no data gracefully
	// and print a warning message (not return error)
	if err := ShowTelemetryStats(filepath.Join(dir, ".yara/telemetry")); err != nil {
		t.Errorf("ShowTelemetryStats should not error when no data: %v", err)
	}
}

func TestShowTelemetryStatsWithData(t *testing.T) {
	dir := t.TempDir()
	telemetryDir := filepath.Join(dir, ".yara/telemetry")

	// Create test telemetry data
	createTestTelemetryData(t, telemetryDir)

	// ShowTelemetryStats should succeed
	if err := ShowTelemetryStats(telemetryDir); err != nil {
		t.Errorf("ShowTelemetryStats: %v", err)
	}
}

func TestShowTelemetryStatsDefaultOutputDir(t *testing.T) {
	// Save current directory
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(originalDir) }()

	// Create temp dir and cd into it
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	telemetryDir := filepath.Join(dir, ".yara/telemetry")

	// Create test telemetry data
	createTestTelemetryData(t, telemetryDir)

	// ShowTelemetryStats with empty outputDir should use default ".yara/telemetry"
	if err := ShowTelemetryStats(""); err != nil {
		t.Errorf("ShowTelemetryStats (default dir): %v", err)
	}
}

// Helper function to create test telemetry data
func createTestTelemetryData(t *testing.T, telemetryDir string) {
	t.Helper()

	// Create telemetry directory
	if err := os.MkdirAll(telemetryDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Initialize telemetry with test data
	enabled := true
	telemetry.Init("claude", "sequential", &telemetry.TelemetryOptions{
		Enabled:   &enabled,
		OutputDir: telemetryDir,
	})

	// Record a task
	telemetry.RecordTaskStart()
	telemetry.TrackToolCall("Read", 100, true, nil)
	telemetry.RecordTaskComplete(true, 50, 100, 0, nil, nil)

	// End telemetry to write data
	telemetry.End()
}
