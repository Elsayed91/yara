package telemetry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriterWritesSessionToJSONL(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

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
		},
	}

	err := writer.WriteSession(session)
	if err != nil {
		t.Fatalf("WriteSession failed: %v", err)
	}

	// Read the file and verify content
	content, err := os.ReadFile(filepath.Join(tmpDir, sessionsFile))
	if err != nil {
		t.Fatalf("failed to read sessions file: %v", err)
	}

	if !strings.Contains(string(content), "test-session-1") {
		t.Error("expected session ID in file")
	}
	if !strings.Contains(string(content), "claude") {
		t.Error("expected engine in file")
	}
}

func TestWriterWritesToolCallsToJSONL(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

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

	err := writer.WriteToolCalls(toolCalls)
	if err != nil {
		t.Fatalf("WriteToolCalls failed: %v", err)
	}

	// Read the file and verify content
	content, err := os.ReadFile(filepath.Join(tmpDir, toolCallsFile))
	if err != nil {
		t.Fatalf("failed to read tool calls file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) != 2 {
		t.Errorf("expected 2 lines, got %d", len(lines))
	}

	if !strings.Contains(lines[0], "Read") {
		t.Error("expected first line to contain 'Read'")
	}
}

func TestWriterReadsSessionsBack(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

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

	err := writer.WriteSession(session)
	if err != nil {
		t.Fatalf("WriteSession failed: %v", err)
	}

	sessions, err := writer.ReadSessions()
	if err != nil {
		t.Fatalf("ReadSessions failed: %v", err)
	}

	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}

	readSession := getSession(sessions[0])
	if readSession.SessionID != "test-session-1" {
		t.Errorf("expected session ID 'test-session-1', got %q", readSession.SessionID)
	}
}

func TestWriterChecksIfDataExists(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

	// Initially no data
	hasData, err := writer.HasData()
	if err != nil {
		t.Fatalf("HasData failed: %v", err)
	}
	if hasData {
		t.Error("expected no data initially")
	}

	// Write a session
	session := Session{
		SessionID:       "test-session-1",
		Timestamp:       time.Now().UnixMilli(),
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   0,
		TotalTokensOut:  0,
		TotalDurationMs: 0,
		TaskCount:       0,
		SuccessCount:    0,
		FailedCount:     0,
		ToolCalls:       []ToolCallSummary{},
	}

	err = writer.WriteSession(session)
	if err != nil {
		t.Fatalf("WriteSession failed: %v", err)
	}

	// Now should have data
	hasData, err = writer.HasData()
	if err != nil {
		t.Fatalf("HasData failed: %v", err)
	}
	if !hasData {
		t.Error("expected data to exist")
	}
}

func TestWriterGetStatistics(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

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
		},
	}

	err := writer.WriteSession(session)
	if err != nil {
		t.Fatalf("WriteSession failed: %v", err)
	}

	stats, err := writer.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}

	if stats.SessionCount != 1 {
		t.Errorf("expected session count 1, got %d", stats.SessionCount)
	}
	if stats.TotalTokensIn != 1000 {
		t.Errorf("expected total tokens in 1000, got %d", stats.TotalTokensIn)
	}
	if stats.TotalTokensOut != 500 {
		t.Errorf("expected total tokens out 500, got %d", stats.TotalTokensOut)
	}
	if stats.ToolCallCount != 3 {
		t.Errorf("expected tool call count 3, got %d", stats.ToolCallCount)
	}
}

func TestWriterWritesCombinedSessionAndToolCalls(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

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

	// Verify both files exist
	if _, err := os.Stat(filepath.Join(tmpDir, sessionsFile)); os.IsNotExist(err) {
		t.Error("expected sessions.jsonl to exist")
	}
	if _, err := os.Stat(filepath.Join(tmpDir, toolCallsFile)); os.IsNotExist(err) {
		t.Error("expected tool_calls.jsonl to exist")
	}
}

func TestWriterReadsToolCallsBack(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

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

	err := writer.WriteToolCalls(toolCalls)
	if err != nil {
		t.Fatalf("WriteToolCalls failed: %v", err)
	}

	readCalls, err := writer.ReadToolCalls()
	if err != nil {
		t.Fatalf("ReadToolCalls failed: %v", err)
	}

	if len(readCalls) != 2 {
		t.Fatalf("expected 2 tool calls, got %d", len(readCalls))
	}
	if readCalls[0].ToolName != "Read" {
		t.Errorf("expected first tool call to be 'Read', got %q", readCalls[0].ToolName)
	}
}

func TestWriterReadsSessionToolCalls(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

	toolCalls := []ToolCall{
		{
			SessionID:  "session-1",
			CallIndex:  1,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Read",
			DurationMs: 100,
			Success:    true,
		},
		{
			SessionID:  "session-2",
			CallIndex:  1,
			Timestamp:  time.Now().UnixMilli(),
			ToolName:   "Edit",
			DurationMs: 200,
			Success:    true,
		},
	}

	err := writer.WriteToolCalls(toolCalls)
	if err != nil {
		t.Fatalf("WriteToolCalls failed: %v", err)
	}

	session1Calls, err := writer.ReadSessionToolCalls("session-1")
	if err != nil {
		t.Fatalf("ReadSessionToolCalls failed: %v", err)
	}

	if len(session1Calls) != 1 {
		t.Fatalf("expected 1 tool call for session-1, got %d", len(session1Calls))
	}
	if session1Calls[0].ToolName != "Read" {
		t.Errorf("expected tool name 'Read', got %q", session1Calls[0].ToolName)
	}
}

func TestWriterHandlesEmptyDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

	sessions, err := writer.ReadSessions()
	if err != nil {
		t.Fatalf("ReadSessions failed: %v", err)
	}
	if len(sessions) != 0 {
		t.Errorf("expected 0 sessions, got %d", len(sessions))
	}

	toolCalls, err := writer.ReadToolCalls()
	if err != nil {
		t.Fatalf("ReadToolCalls failed: %v", err)
	}
	if len(toolCalls) != 0 {
		t.Errorf("expected 0 tool calls, got %d", len(toolCalls))
	}
}

func TestWriterWritesSessionFull(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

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
		FilePaths: []string{"main.go", "main_test.go"},
	}

	err := writer.WriteSession(sessionFull)
	if err != nil {
		t.Fatalf("WriteSession failed: %v", err)
	}

	sessions, err := writer.ReadSessions()
	if err != nil {
		t.Fatalf("ReadSessions failed: %v", err)
	}

	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}

	fullSession, ok := isFullSession(sessions[0])
	if !ok {
		t.Fatal("expected SessionFull")
	}

	if fullSession.Prompt != "fix the bug" {
		t.Errorf("expected prompt 'fix the bug', got %q", fullSession.Prompt)
	}
	if fullSession.Response != "bug fixed" {
		t.Errorf("expected response 'bug fixed', got %q", fullSession.Response)
	}
	if len(fullSession.FilePaths) != 2 {
		t.Errorf("expected 2 file paths, got %d", len(fullSession.FilePaths))
	}
}

func TestWriterGetOutputDir(t *testing.T) {
	tmpDir := t.TempDir()
	writer := NewWriter(tmpDir)

	if writer.GetOutputDir() != tmpDir {
		t.Errorf("expected output dir %q, got %q", tmpDir, writer.GetOutputDir())
	}
}

func TestWriterUsesDefaultOutputDir(t *testing.T) {
	writer := NewWriter("")

	if writer.GetOutputDir() != defaultOutputDir {
		t.Errorf("expected default output dir %q, got %q", defaultOutputDir, writer.GetOutputDir())
	}
}
