package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExporterExportsToDeepEvalFormat(t *testing.T) {
	tmpDir := t.TempDir()
	exporter := NewExporter(tmpDir)
	writer := NewWriter(tmpDir)

	// Create test data
	session := Session{
		SessionID:       "test-session-1",
		Timestamp:       time.Now().UnixMilli(),
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   1000,
		TotalTokensOut:  500,
		TotalDurationMs: 30000,
		TaskCount:       2,
		SuccessCount:    2,
		FailedCount:     0,
		ToolCalls: []ToolCallSummary{
			{
				ToolName:      "Read",
				CallCount:     3,
				SuccessCount:  3,
				FailedCount:   0,
				AvgDurationMs: 100,
			},
			{
				ToolName:      "Edit",
				CallCount:     2,
				SuccessCount:  2,
				FailedCount:   0,
				AvgDurationMs: 200,
			},
		},
	}

	toolCalls := []ToolCall{
		{
			SessionID:  "test-session-1",
			CallIndex:  1,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Read",
			DurationMs: 100,
			Success:    true,
		},
		{
			SessionID:  "test-session-1",
			CallIndex:  2,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Edit",
			DurationMs: 200,
			Success:    true,
		},
	}

	err := writer.Write(session, toolCalls)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Export to DeepEval
	outputPath, err := exporter.ExportDeepEval("")
	if err != nil {
		t.Fatalf("ExportDeepEval failed: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Errorf("expected export file to exist at %s", outputPath)
	}

	// Read and verify content
	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("failed to read export file: %v", err)
	}

	var data DeepEvalExport
	err = json.Unmarshal(content, &data)
	if err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}

	if len(data.TestCases) != 1 {
		t.Fatalf("expected 1 test case, got %d", len(data.TestCases))
	}

	testCase := data.TestCases[0]
	if testCase.Metadata.SessionID != "test-session-1" {
		t.Errorf("expected session ID 'test-session-1', got %q", testCase.Metadata.SessionID)
	}
	if testCase.Metadata.Engine != "claude" {
		t.Errorf("expected engine 'claude', got %q", testCase.Metadata.Engine)
	}

	// Check tools
	hasRead := false
	hasEdit := false
	for _, tool := range testCase.Tools {
		if tool == "Read" {
			hasRead = true
		}
		if tool == "Edit" {
			hasEdit = true
		}
	}
	if !hasRead || !hasEdit {
		t.Errorf("expected tools to contain 'Read' and 'Edit', got %v", testCase.Tools)
	}
}

func TestExporterExportsToOpenAIEvalsFormat(t *testing.T) {
	tmpDir := t.TempDir()
	exporter := NewExporter(tmpDir)
	writer := NewWriter(tmpDir)

	// Create test data
	session := Session{
		SessionID:       "test-session-1",
		Timestamp:       time.Now().UnixMilli(),
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   1000,
		TotalTokensOut:  500,
		TotalDurationMs: 30000,
		TaskCount:       2,
		SuccessCount:    2,
		FailedCount:     0,
		ToolCalls: []ToolCallSummary{
			{ToolName: "Read", CallCount: 3, SuccessCount: 3, FailedCount: 0, AvgDurationMs: 100},
			{ToolName: "Edit", CallCount: 2, SuccessCount: 2, FailedCount: 0, AvgDurationMs: 200},
		},
	}

	toolCalls := []ToolCall{
		{
			SessionID:  "test-session-1",
			CallIndex:  1,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Read",
			DurationMs: 100,
			Success:    true,
		},
		{
			SessionID:  "test-session-1",
			CallIndex:  2,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Edit",
			DurationMs: 200,
			Success:    true,
		},
	}

	err := writer.Write(session, toolCalls)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Export to OpenAI
	outputPath, err := exporter.ExportOpenAI("")
	if err != nil {
		t.Fatalf("ExportOpenAI failed: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Errorf("expected export file to exist at %s", outputPath)
	}

	// Read and verify content
	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("failed to read export file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}

	var entry OpenAIEvalsEntry
	err = json.Unmarshal([]byte(lines[0]), &entry)
	if err != nil {
		t.Fatalf("failed to unmarshal JSONL line: %v", err)
	}

	if entry.Metadata.SessionID != "test-session-1" {
		t.Errorf("expected session ID 'test-session-1', got %q", entry.Metadata.SessionID)
	}
	if entry.Metadata.Engine != "claude" {
		t.Errorf("expected engine 'claude', got %q", entry.Metadata.Engine)
	}

	// Check tools
	hasRead := false
	hasEdit := false
	for _, tool := range entry.Metadata.ToolsUsed {
		if tool == "Read" {
			hasRead = true
		}
		if tool == "Edit" {
			hasEdit = true
		}
	}
	if !hasRead || !hasEdit {
		t.Errorf("expected tools to contain 'Read' and 'Edit', got %v", entry.Metadata.ToolsUsed)
	}

	if entry.Metadata.TokensIn != 1000 {
		t.Errorf("expected tokens in 1000, got %d", entry.Metadata.TokensIn)
	}
	if entry.Metadata.TokensOut != 500 {
		t.Errorf("expected tokens out 500, got %d", entry.Metadata.TokensOut)
	}
}

func TestExporterExportsToRawFormat(t *testing.T) {
	tmpDir := t.TempDir()
	exporter := NewExporter(tmpDir)
	writer := NewWriter(tmpDir)

	// Create test data
	session := Session{
		SessionID:       "test-session-1",
		Timestamp:       time.Now().UnixMilli(),
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   1000,
		TotalTokensOut:  500,
		TotalDurationMs: 30000,
		TaskCount:       2,
		SuccessCount:    2,
		FailedCount:     0,
		ToolCalls: []ToolCallSummary{
			{ToolName: "Read", CallCount: 3, SuccessCount: 3, FailedCount: 0, AvgDurationMs: 100},
		},
	}

	toolCalls := []ToolCall{
		{
			SessionID:  "test-session-1",
			CallIndex:  1,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Read",
			DurationMs: 100,
			Success:    true,
		},
		{
			SessionID:  "test-session-1",
			CallIndex:  2,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Edit",
			DurationMs: 200,
			Success:    true,
		},
	}

	err := writer.Write(session, toolCalls)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Export to raw
	outputPath, err := exporter.ExportRaw("")
	if err != nil {
		t.Fatalf("ExportRaw failed: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Errorf("expected export file to exist at %s", outputPath)
	}

	// Read and verify content
	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("failed to read export file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	// Should have 1 session + 2 tool calls
	if len(lines) < 3 {
		t.Fatalf("expected at least 3 lines, got %d", len(lines))
	}

	// Check types
	sessionEntryCount := 0
	toolCallEntryCount := 0

	for _, line := range lines {
		var entry RawExportEntry
		err := json.Unmarshal([]byte(line), &entry)
		if err != nil {
			t.Fatalf("failed to unmarshal JSONL line: %v", err)
		}

		if entry.Type == RawExportEntryTypeSession {
			sessionEntryCount++
		} else if entry.Type == RawExportEntryTypeToolCall {
			toolCallEntryCount++
		}
	}

	if sessionEntryCount != 1 {
		t.Errorf("expected 1 session entry, got %d", sessionEntryCount)
	}
	if toolCallEntryCount != 2 {
		t.Errorf("expected 2 tool call entries, got %d", toolCallEntryCount)
	}
}

func TestExporterExportsAllFormats(t *testing.T) {
	tmpDir := t.TempDir()
	exporter := NewExporter(tmpDir)
	writer := NewWriter(tmpDir)

	// Create test data
	session := Session{
		SessionID:       "test-session-1",
		Timestamp:       time.Now().UnixMilli(),
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   1000,
		TotalTokensOut:  500,
		TotalDurationMs: 30000,
		TaskCount:       2,
		SuccessCount:    2,
		FailedCount:     0,
		ToolCalls:       []ToolCallSummary{},
	}

	toolCalls := []ToolCall{
		{
			SessionID:  "test-session-1",
			CallIndex:  1,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Read",
			DurationMs: 100,
			Success:    true,
		},
	}

	err := writer.Write(session, toolCalls)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Export all
	paths, err := exporter.ExportAll()
	if err != nil {
		t.Fatalf("ExportAll failed: %v", err)
	}

	// Verify all paths exist
	if _, err := os.Stat(paths["deepeval"]); os.IsNotExist(err) {
		t.Errorf("expected deepeval file to exist at %s", paths["deepeval"])
	}
	if _, err := os.Stat(paths["openai"]); os.IsNotExist(err) {
		t.Errorf("expected openai file to exist at %s", paths["openai"])
	}
	if _, err := os.Stat(paths["raw"]); os.IsNotExist(err) {
		t.Errorf("expected raw file to exist at %s", paths["raw"])
	}
}

func TestExporterGetSummary(t *testing.T) {
	tmpDir := t.TempDir()
	exporter := NewExporter(tmpDir)
	writer := NewWriter(tmpDir)

	// Create test data
	session := Session{
		SessionID:       "test-session-1",
		Timestamp:       time.Now().UnixMilli(),
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   1000,
		TotalTokensOut:  500,
		TotalDurationMs: 30000,
		TaskCount:       2,
		SuccessCount:    2,
		FailedCount:     0,
		ToolCalls: []ToolCallSummary{
			{ToolName: "Read", CallCount: 3, SuccessCount: 3, FailedCount: 0, AvgDurationMs: 100},
			{ToolName: "Edit", CallCount: 2, SuccessCount: 2, FailedCount: 0, AvgDurationMs: 200},
		},
	}

	toolCalls := []ToolCall{
		{
			SessionID:  "test-session-1",
			CallIndex:  1,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Read",
			DurationMs: 100,
			Success:    true,
		},
		{
			SessionID:  "test-session-1",
			CallIndex:  2,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Edit",
			DurationMs: 200,
			Success:    true,
		},
	}

	err := writer.Write(session, toolCalls)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Get summary
	summary, err := exporter.GetSummary()
	if err != nil {
		t.Fatalf("GetSummary failed: %v", err)
	}

	if summary.SessionCount != 1 {
		t.Errorf("expected session count 1, got %d", summary.SessionCount)
	}
	if summary.ToolCallCount != 2 {
		t.Errorf("expected tool call count 2, got %d", summary.ToolCallCount)
	}

	// Check engines
	if len(summary.Engines) != 1 || summary.Engines[0] != "claude" {
		t.Errorf("expected engines ['claude'], got %v", summary.Engines)
	}

	// Check modes
	if len(summary.Modes) != 1 || summary.Modes[0] != "sequential" {
		t.Errorf("expected modes ['sequential'], got %v", summary.Modes)
	}

	// Check tools
	hasRead := false
	hasEdit := false
	for _, tool := range summary.ToolsUsed {
		if tool == "Read" {
			hasRead = true
		}
		if tool == "Edit" {
			hasEdit = true
		}
	}
	if !hasRead || !hasEdit {
		t.Errorf("expected tools to contain 'Read' and 'Edit', got %v", summary.ToolsUsed)
	}

	if summary.TotalTokensIn != 1000 {
		t.Errorf("expected total tokens in 1000, got %d", summary.TotalTokensIn)
	}
	if summary.TotalTokensOut != 500 {
		t.Errorf("expected total tokens out 500, got %d", summary.TotalTokensOut)
	}
	if summary.SuccessRate != 100.0 {
		t.Errorf("expected success rate 100.0, got %f", summary.SuccessRate)
	}
}

func TestExporterWithFullModeData(t *testing.T) {
	tmpDir := t.TempDir()
	exporter := NewExporter(tmpDir)
	writer := NewWriter(tmpDir)

	// Create test data with full mode
	sessionFull := SessionFull{
		Session: Session{
			SessionID:       "test-session-full",
			Timestamp:       time.Now().UnixMilli(),
			Engine:          "claude",
			Mode:            "sequential",
			CLIVersion:      "1.0.0",
			Platform:        "darwin",
			TotalTokensIn:   1000,
			TotalTokensOut:  500,
			TotalDurationMs: 30000,
			TaskCount:       1,
			SuccessCount:    1,
			FailedCount:     0,
			ToolCalls:       []ToolCallSummary{},
		},
		Prompt:    "fix the bug",
		Response:  "bug fixed",
		FilePaths: []string{"main.go"},
	}

	toolCalls := []ToolCall{}

	err := writer.Write(sessionFull, toolCalls)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Export to DeepEval and check context
	outputPath, err := exporter.ExportDeepEval("")
	if err != nil {
		t.Fatalf("ExportDeepEval failed: %v", err)
	}

	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("failed to read export file: %v", err)
	}

	var data DeepEvalExport
	err = json.Unmarshal(content, &data)
	if err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}

	if len(data.TestCases) != 1 {
		t.Fatalf("expected 1 test case, got %d", len(data.TestCases))
	}

	testCase := data.TestCases[0]
	if testCase.Input != "fix the bug" {
		t.Errorf("expected input 'fix the bug', got %q", testCase.Input)
	}
	if testCase.ActualOutput != "bug fixed" {
		t.Errorf("expected actual output 'bug fixed', got %q", testCase.ActualOutput)
	}
	if len(testCase.Context) != 1 || testCase.Context[0] != "main.go" {
		t.Errorf("expected context ['main.go'], got %v", testCase.Context)
	}
}

func TestExporterCustomOutputPath(t *testing.T) {
	tmpDir := t.TempDir()
	exporter := NewExporter(tmpDir)
	writer := NewWriter(tmpDir)

	// Create test data
	session := Session{
		SessionID:       "test-session-1",
		Timestamp:       time.Now().UnixMilli(),
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   1000,
		TotalTokensOut:  500,
		TotalDurationMs: 30000,
		TaskCount:       1,
		SuccessCount:    1,
		FailedCount:     0,
		ToolCalls:       []ToolCallSummary{},
	}

	err := writer.WriteSession(session)
	if err != nil {
		t.Fatalf("WriteSession failed: %v", err)
	}

	// Export with custom path
	customPath := filepath.Join(tmpDir, "custom-export.json")
	outputPath, err := exporter.ExportDeepEval(customPath)
	if err != nil {
		t.Fatalf("ExportDeepEval failed: %v", err)
	}

	if outputPath != customPath {
		t.Errorf("expected output path %q, got %q", customPath, outputPath)
	}

	if _, err := os.Stat(customPath); os.IsNotExist(err) {
		t.Errorf("expected file to exist at %s", customPath)
	}
}

func TestExporterExportMethod(t *testing.T) {
	tmpDir := t.TempDir()
	exporter := NewExporter(tmpDir)
	writer := NewWriter(tmpDir)

	// Create test data
	session := Session{
		SessionID:       "test-session-1",
		Timestamp:       time.Now().UnixMilli(),
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   1000,
		TotalTokensOut:  500,
		TotalDurationMs: 30000,
		TaskCount:       1,
		SuccessCount:    1,
		FailedCount:     0,
		ToolCalls:       []ToolCallSummary{},
	}

	err := writer.WriteSession(session)
	if err != nil {
		t.Fatalf("WriteSession failed: %v", err)
	}

	// Test each format
	formats := []ExportFormat{
		ExportFormatDeepEval,
		ExportFormatOpenAI,
		ExportFormatRaw,
	}

	for _, format := range formats {
		outputPath, err := exporter.Export(format, "")
		if err != nil {
			t.Errorf("Export(%s) failed: %v", format, err)
		}
		if _, err := os.Stat(outputPath); os.IsNotExist(err) {
			t.Errorf("expected file to exist at %s", outputPath)
		}
	}

	// Test invalid format
	_, err = exporter.Export("invalid", "")
	if err == nil {
		t.Error("expected error for invalid format")
	}
}
