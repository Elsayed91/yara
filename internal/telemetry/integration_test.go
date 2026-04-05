package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTelemetryJSONLOutput tests that the JSONL output matches the expected format
func TestTelemetryJSONLOutput(t *testing.T) {
	tmpDir := t.TempDir()

	// Initialize telemetry
	enabled := true
	level := TelemetryLevelFull
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   &enabled,
		Level:     &level,
		OutputDir: tmpDir,
		Tags:      []string{"test", "integration"},
	})

	// Simulate a session
	RecordTaskStart()
	RecordTaskComplete(true, 100, 50, 0, ptrString("Test prompt"), ptrString("Test response"))

	// Track tool calls
	StartToolCall("Read", map[string]any{"file_path": "test.go"})
	EndToolCall(true, "", ptrString("file contents"))

	TrackToolCall("Edit", 200, true, &TrackToolCallOptions{
		ParameterKeys: []string{"file_path", "old_string", "new_string"},
		Parameters:    map[string]any{"file_path": "test.go", "old_string": "old", "new_string": "new"},
		Result:        ptrString("success"),
	})

	// End session
	result := End()
	if result == nil {
		t.Fatal("Expected result, got nil")
	}

	// Verify sessions.jsonl exists and has valid JSONL
	sessionsPath := filepath.Join(tmpDir, "sessions.jsonl")
	if _, err := os.Stat(sessionsPath); os.IsNotExist(err) {
		t.Fatalf("Expected sessions.jsonl to exist at %s", sessionsPath)
	}

	// Read and parse sessions.jsonl
	sessionsData, err := os.ReadFile(sessionsPath)
	if err != nil {
		t.Fatalf("Failed to read sessions.jsonl: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(sessionsData)), "\n")
	if len(lines) != 1 {
		t.Errorf("Expected 1 session line, got %d", len(lines))
	}

	// Parse the session
	var session SessionFull
	if err := json.Unmarshal([]byte(lines[0]), &session); err != nil {
		t.Fatalf("Failed to parse session JSON: %v", err)
	}

	// Verify session fields
	if session.SessionID == "" {
		t.Error("Expected sessionId, got empty string")
	}
	if session.Engine != "claude" {
		t.Errorf("Expected engine=claude, got %s", session.Engine)
	}
	if session.Mode != "sequential" {
		t.Errorf("Expected mode=sequential, got %s", session.Mode)
	}
	if session.TaskCount != 1 {
		t.Errorf("Expected taskCount=1, got %d", session.TaskCount)
	}
	if session.SuccessCount != 1 {
		t.Errorf("Expected successCount=1, got %d", session.SuccessCount)
	}
	if session.TotalTokensIn != 100 {
		t.Errorf("Expected totalTokensIn=100, got %d", session.TotalTokensIn)
	}
	if session.TotalTokensOut != 50 {
		t.Errorf("Expected totalTokensOut=50, got %d", session.TotalTokensOut)
	}
	if session.Prompt != "Test prompt" {
		t.Errorf("Expected prompt='Test prompt', got %s", session.Prompt)
	}
	if session.Response != "Test response" {
		t.Errorf("Expected response='Test response', got %s", session.Response)
	}
	if len(session.ToolCalls) == 0 {
		t.Error("Expected toolCalls summary, got empty array")
	}

	// Verify tool_calls.jsonl exists and has valid JSONL
	toolCallsPath := filepath.Join(tmpDir, "tool_calls.jsonl")
	if _, err := os.Stat(toolCallsPath); os.IsNotExist(err) {
		t.Fatalf("Expected tool_calls.jsonl to exist at %s", toolCallsPath)
	}

	// Read and parse tool_calls.jsonl
	toolCallsData, err := os.ReadFile(toolCallsPath)
	if err != nil {
		t.Fatalf("Failed to read tool_calls.jsonl: %v", err)
	}

	toolCallLines := strings.Split(strings.TrimSpace(string(toolCallsData)), "\n")
	if len(toolCallLines) != 2 {
		t.Errorf("Expected 2 tool call lines, got %d", len(toolCallLines))
	}

	// Parse the first tool call
	var toolCall1 ToolCall
	if err := json.Unmarshal([]byte(toolCallLines[0]), &toolCall1); err != nil {
		t.Fatalf("Failed to parse tool call JSON: %v", err)
	}

	if toolCall1.ToolName != "Read" {
		t.Errorf("Expected toolName=Read, got %s", toolCall1.ToolName)
	}
	if !toolCall1.Success {
		t.Error("Expected success=true")
	}
	if toolCall1.Result != "file contents" {
		t.Errorf("Expected result='file contents', got %s", toolCall1.Result)
	}
}

// TestExportFormats tests all export formats
func TestExportFormats(t *testing.T) {
	tmpDir := t.TempDir()

	// Create telemetry data
	enabled := true
	level := TelemetryLevelFull
	Init("claude", "sequential", &TelemetryOptions{
		Enabled:   &enabled,
		Level:     &level,
		OutputDir: tmpDir,
	})

	RecordTaskStart()
	RecordTaskComplete(true, 150, 75, 0, ptrString("Export test"), ptrString("Done"))
	TrackToolCall("Bash", 100, true, nil)
	End()

	// Test DeepEval export
	t.Run("DeepEval", func(t *testing.T) {
		path, err := ExportTelemetry(ExportFormatDeepEval, &ExportOptions{
			OutputDir: tmpDir,
		})
		if err != nil {
			t.Fatalf("DeepEval export failed: %v", err)
		}

		// Verify file exists
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Errorf("Expected export file at %s", path)
		}

		// Verify it's in exports subdirectory
		if !strings.Contains(path, "exports") {
			t.Errorf("Expected path to contain 'exports', got %s", path)
		}

		// Parse and verify structure
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("Failed to read export: %v", err)
		}

		var export DeepEvalExport
		if err := json.Unmarshal(data, &export); err != nil {
			t.Fatalf("Failed to parse DeepEval JSON: %v", err)
		}

		if len(export.TestCases) != 1 {
			t.Errorf("Expected 1 test case, got %d", len(export.TestCases))
		}
	})

	// Test OpenAI export
	t.Run("OpenAI", func(t *testing.T) {
		path, err := ExportTelemetry(ExportFormatOpenAI, &ExportOptions{
			OutputDir: tmpDir,
		})
		if err != nil {
			t.Fatalf("OpenAI export failed: %v", err)
		}

		// Verify it's JSONL
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("Failed to read export: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) != 1 {
			t.Errorf("Expected 1 JSONL line, got %d", len(lines))
		}

		var entry OpenAIEvalsEntry
		if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
			t.Fatalf("Failed to parse OpenAI JSONL: %v", err)
		}
	})

	// Test Raw export
	t.Run("Raw", func(t *testing.T) {
		path, err := ExportTelemetry(ExportFormatRaw, &ExportOptions{
			OutputDir: tmpDir,
		})
		if err != nil {
			t.Fatalf("Raw export failed: %v", err)
		}

		// Verify it's JSONL
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("Failed to read export: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) < 1 {
			t.Error("Expected at least 1 JSONL line")
		}

		// Parse first entry
		var entry RawExportEntry
		if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
			t.Fatalf("Failed to parse Raw JSONL: %v", err)
		}

		if entry.Type != RawExportEntryTypeSession && entry.Type != RawExportEntryTypeToolCall {
			t.Errorf("Expected type session or tool_call, got %s", entry.Type)
		}
	})
}

func ptrString(s string) *string {
	return &s
}
