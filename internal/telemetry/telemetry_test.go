package telemetry

import (
	"os"
	"path/filepath"
	"testing"
)

// Test helpers
func ptrBool(b bool) *bool {
	return &b
}

func ptrLevel(l TelemetryLevel) *TelemetryLevel {
	return &l
}

func TestInitTelemetry_Disabled(t *testing.T) {
	// When telemetry is disabled
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// Then it should not be enabled
	if IsTelemetryEnabled() {
		t.Error("expected telemetry to be disabled")
	}

	// And session ID should be nil
	if sessionID := GetSessionID(); sessionID != nil {
		t.Errorf("expected nil session ID, got %v", sessionID)
	}
}

func TestInitTelemetry_Enabled(t *testing.T) {
	tmpDir := t.TempDir()

	// When telemetry is enabled
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	defer End()

	// Then it should be enabled
	if !IsTelemetryEnabled() {
		t.Error("expected telemetry to be enabled")
	}

	// And session ID should exist
	if sessionID := GetSessionID(); sessionID == nil {
		t.Error("expected session ID, got nil")
	}
}

func TestGetSessionID_WhenDisabled(t *testing.T) {
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// When disabled, should return nil
	if sessionID := GetSessionID(); sessionID != nil {
		t.Errorf("expected nil session ID when disabled, got %v", sessionID)
	}
}

func TestRecordTaskStart_WhenDisabled(t *testing.T) {
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// Should not panic when disabled
	RecordTaskStart()
}

func TestRecordTaskStart_WhenEnabled(t *testing.T) {
	tmpDir := t.TempDir()
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	defer End()

	// Should not panic when enabled
	RecordTaskStart()

	// Verify metrics show task was recorded
	metrics := GetMetrics()
	if metrics == nil {
		t.Fatal("expected metrics, got nil")
	}
	if metrics.TaskCount != 1 {
		t.Errorf("expected task count 1, got %d", metrics.TaskCount)
	}
}

func TestRecordTaskComplete_WhenDisabled(t *testing.T) {
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// Should not panic when disabled
	RecordTaskComplete(true, 100, 50, 0, nil, nil)
}

func TestRecordTaskComplete_WhenEnabled(t *testing.T) {
	tmpDir := t.TempDir()
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	defer End()

	RecordTaskStart()
	RecordTaskComplete(true, 100, 50, 0, nil, nil)

	// Verify metrics updated
	metrics := GetMetrics()
	if metrics == nil {
		t.Fatal("expected metrics, got nil")
	}
	if metrics.SuccessCount != 1 {
		t.Errorf("expected success count 1, got %d", metrics.SuccessCount)
	}
	if metrics.TokensIn != 100 {
		t.Errorf("expected tokens in 100, got %d", metrics.TokensIn)
	}
	if metrics.TokensOut != 50 {
		t.Errorf("expected tokens out 50, got %d", metrics.TokensOut)
	}
}

func TestStartAndEndToolCall_WhenDisabled(t *testing.T) {
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// Should not panic when disabled
	StartToolCall("Read", map[string]interface{}{"file_path": "test.go"})
	EndToolCall(true, "", nil)
}

func TestStartAndEndToolCall_WhenEnabled(t *testing.T) {
	tmpDir := t.TempDir()
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelFull),
		OutputDir: tmpDir,
	})
	defer End()

	StartToolCall("Read", map[string]interface{}{"file_path": "test.go"})
	EndToolCall(true, "", nil)

	// Verify metrics show tool call
	metrics := GetMetrics()
	if metrics == nil {
		t.Fatal("expected metrics, got nil")
	}
	if metrics.ToolCallCount != 1 {
		t.Errorf("expected tool call count 1, got %d", metrics.ToolCallCount)
	}
}

func TestTrackToolCall_WhenDisabled(t *testing.T) {
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// Should not panic when disabled
	TrackToolCall("Read", 150, true, nil)
}

func TestTrackToolCall_WhenEnabled(t *testing.T) {
	tmpDir := t.TempDir()
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	defer End()

	TrackToolCall("Read", 150, true, &TrackToolCallOptions{
		ParameterKeys: []string{"file_path"},
	})

	// Verify metrics
	metrics := GetMetrics()
	if metrics == nil {
		t.Fatal("expected metrics, got nil")
	}
	if metrics.ToolCallCount != 1 {
		t.Errorf("expected tool call count 1, got %d", metrics.ToolCallCount)
	}
}

func TestAddTags_WhenDisabled(t *testing.T) {
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// Should not panic when disabled
	AddTags([]string{"test", "debug"})
}

func TestAddTags_WhenEnabled(t *testing.T) {
	tmpDir := t.TempDir()
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	defer End()

	// Should not panic when enabled
	AddTags([]string{"test", "debug"})
}

func TestGetMetrics_WhenDisabled(t *testing.T) {
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// Should return nil when disabled
	if metrics := GetMetrics(); metrics != nil {
		t.Errorf("expected nil metrics when disabled, got %v", metrics)
	}
}

func TestEndTelemetry_WhenDisabled(t *testing.T) {
	Init("claude", "sequential", &TelemetryOptions{Enabled: ptrBool(false)})

	// Should return nil when disabled
	result := End()
	if result != nil {
		t.Errorf("expected nil result when disabled, got %v", result)
	}
}

func TestEndTelemetry_WhenEnabled(t *testing.T) {
	tmpDir := t.TempDir()
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})

	RecordTaskStart()
	RecordTaskComplete(true, 100, 50, 0, nil, nil)

	// End session
	result := End()
	if result == nil {
		t.Fatal("expected result, got nil")
	}

	// Verify result structure
	if result.Session == nil {
		t.Error("expected session in result")
	}
	if result.ToolCalls == nil {
		t.Error("expected tool calls in result")
	}
	if result.OutputDir == "" {
		t.Error("expected output dir in result")
	}

	// Verify state reset
	if IsTelemetryEnabled() {
		t.Error("expected telemetry to be disabled after End")
	}

	// Verify files were written
	sessionsFile := filepath.Join(tmpDir, "sessions.jsonl")
	if _, err := os.Stat(sessionsFile); os.IsNotExist(err) {
		t.Errorf("expected sessions.jsonl to exist at %s", sessionsFile)
	}
}

func TestExportTelemetry(t *testing.T) {
	tmpDir := t.TempDir()

	// Create some telemetry data first
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	RecordTaskStart()
	RecordTaskComplete(true, 100, 50, 0, nil, nil)
	End()

	// Export to DeepEval format
	outputPath, err := ExportTelemetry(ExportFormatDeepEval, &ExportOptions{
		OutputDir: tmpDir,
	})
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}

	if outputPath == "" {
		t.Error("expected output path, got empty string")
	}

	// Verify file exists
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Errorf("expected export file to exist at %s", outputPath)
	}
}

func TestExportAllFormats(t *testing.T) {
	tmpDir := t.TempDir()

	// Create some telemetry data first
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	RecordTaskStart()
	RecordTaskComplete(true, 100, 50, 0, nil, nil)
	End()

	// Export to all formats
	result, err := ExportAllFormats(&ExportOptions{
		OutputDir: tmpDir,
	})
	if err != nil {
		t.Fatalf("export all failed: %v", err)
	}

	if result.DeepEval == "" {
		t.Error("expected DeepEval path")
	}
	if result.OpenAI == "" {
		t.Error("expected OpenAI path")
	}
	if result.Raw == "" {
		t.Error("expected Raw path")
	}

	// Verify files exist
	for _, path := range []string{result.DeepEval, result.OpenAI, result.Raw} {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Errorf("expected export file to exist at %s", path)
		}
	}
}

func TestGetTelemetrySummary(t *testing.T) {
	tmpDir := t.TempDir()

	// Create some telemetry data first
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	RecordTaskStart()
	RecordTaskComplete(true, 100, 50, 0, nil, nil)
	TrackToolCall("Read", 150, true, nil)
	End()

	// Get summary
	summary, err := GetTelemetrySummary(&ExportOptions{
		OutputDir: tmpDir,
	})
	if err != nil {
		t.Fatalf("get summary failed: %v", err)
	}

	if summary.SessionCount != 1 {
		t.Errorf("expected session count 1, got %d", summary.SessionCount)
	}
	if summary.ToolCallCount != 1 {
		t.Errorf("expected tool call count 1, got %d", summary.ToolCallCount)
	}
	if summary.TotalTokensIn != 100 {
		t.Errorf("expected total tokens in 100, got %d", summary.TotalTokensIn)
	}
	if summary.TotalTokensOut != 50 {
		t.Errorf("expected total tokens out 50, got %d", summary.TotalTokensOut)
	}
}

func TestHasTelemetryData_NoData(t *testing.T) {
	tmpDir := t.TempDir()

	hasData, err := HasTelemetryData(&ExportOptions{
		OutputDir: tmpDir,
	})
	if err != nil {
		t.Fatalf("has data check failed: %v", err)
	}

	if hasData {
		t.Error("expected no data in empty directory")
	}
}

func TestHasTelemetryData_WithData(t *testing.T) {
	tmpDir := t.TempDir()

	// Create some telemetry data
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   ptrBool(true),
		Level:     ptrLevel(TelemetryLevelAnonymous),
		OutputDir: tmpDir,
	})
	RecordTaskStart()
	RecordTaskComplete(true, 100, 50, 0, nil, nil)
	End()

	// Check for data
	hasData, err := HasTelemetryData(&ExportOptions{
		OutputDir: tmpDir,
	})
	if err != nil {
		t.Fatalf("has data check failed: %v", err)
	}

	if !hasData {
		t.Error("expected data to exist")
	}
}
