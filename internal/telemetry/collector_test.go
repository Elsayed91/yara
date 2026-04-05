package telemetry

import (
	"testing"
)

func TestCollectorGeneratesSessionID(t *testing.T) {
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelAnonymous),
	})

	sessionID := collector.GetSessionID()
	if sessionID == nil {
		t.Fatal("expected session ID, got nil")
	}
	if *sessionID == "" {
		t.Error("expected non-empty session ID")
	}
}

func TestCollectorTracksTaskCounts(t *testing.T) {
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelAnonymous),
	})

	collector.RecordTaskStart()
	collector.RecordTaskComplete(true, 100, 50, 0, nil, nil)
	collector.RecordTaskStart()
	collector.RecordTaskComplete(false, 80, 40, 0, nil, nil)

	metrics := collector.GetMetrics()
	if metrics.TaskCount != 2 {
		t.Errorf("expected task count 2, got %d", metrics.TaskCount)
	}
	if metrics.SuccessCount != 1 {
		t.Errorf("expected success count 1, got %d", metrics.SuccessCount)
	}
	if metrics.FailedCount != 1 {
		t.Errorf("expected failed count 1, got %d", metrics.FailedCount)
	}
}

func TestCollectorTracksTokenCounts(t *testing.T) {
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelAnonymous),
	})

	collector.RecordTaskStart()
	collector.RecordTaskComplete(true, 100, 50, 0, nil, nil)
	collector.RecordTaskStart()
	collector.RecordTaskComplete(true, 200, 100, 0, nil, nil)

	metrics := collector.GetMetrics()
	if metrics.TokensIn != 300 {
		t.Errorf("expected tokens in 300, got %d", metrics.TokensIn)
	}
	if metrics.TokensOut != 150 {
		t.Errorf("expected tokens out 150, got %d", metrics.TokensOut)
	}
}

func TestCollectorTracksToolCalls(t *testing.T) {
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelAnonymous),
	})

	collector.RecordToolCall("Read", 100, true, &ToolCallOptions{
		ParameterKeys: []string{"file_path"},
	})
	collector.RecordToolCall("Edit", 200, true, &ToolCallOptions{
		ParameterKeys: []string{"file_path", "old_string", "new_string"},
	})
	collector.RecordToolCall("Bash", 500, false, &ToolCallOptions{
		ErrorType: "exit_code",
	})

	metrics := collector.GetMetrics()
	if metrics.ToolCallCount != 3 {
		t.Errorf("expected tool call count 3, got %d", metrics.ToolCallCount)
	}
}

func TestCollectorGeneratesSessionWithToolCallSummaries(t *testing.T) {
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelAnonymous),
	})

	collector.RecordToolCall("Read", 100, true, nil)
	collector.RecordToolCall("Read", 120, true, nil)
	collector.RecordToolCall("Edit", 200, true, nil)
	collector.RecordToolCall("Bash", 500, false, &ToolCallOptions{ErrorType: "exit_code"})

	sessionData, toolCalls := collector.EndSession()

	// Extract session from either Session or SessionFull
	session := getSession(sessionData)

	if session.SessionID == "" {
		t.Error("expected session ID")
	}
	if session.Engine != "claude" {
		t.Errorf("expected engine 'claude', got %q", session.Engine)
	}
	if session.Mode != "sequential" {
		t.Errorf("expected mode 'sequential', got %q", session.Mode)
	}
	if session.Platform == "" {
		t.Error("expected platform")
	}

	// Check tool call summaries
	var readSummary *ToolCallSummary
	for i := range session.ToolCalls {
		if session.ToolCalls[i].ToolName == "Read" {
			readSummary = &session.ToolCalls[i]
			break
		}
	}
	if readSummary == nil {
		t.Fatal("expected Read summary")
	}
	if readSummary.CallCount != 2 {
		t.Errorf("expected Read call count 2, got %d", readSummary.CallCount)
	}
	if readSummary.SuccessCount != 2 {
		t.Errorf("expected Read success count 2, got %d", readSummary.SuccessCount)
	}
	if readSummary.AvgDurationMs != 110 {
		t.Errorf("expected Read avg duration 110, got %d", readSummary.AvgDurationMs)
	}

	var bashSummary *ToolCallSummary
	for i := range session.ToolCalls {
		if session.ToolCalls[i].ToolName == "Bash" {
			bashSummary = &session.ToolCalls[i]
			break
		}
	}
	if bashSummary == nil {
		t.Fatal("expected Bash summary")
	}
	if bashSummary.FailedCount != 1 {
		t.Errorf("expected Bash failed count 1, got %d", bashSummary.FailedCount)
	}

	// Check individual tool calls
	if len(toolCalls) != 4 {
		t.Errorf("expected 4 tool calls, got %d", len(toolCalls))
	}
}

func TestCollectorAddsTags(t *testing.T) {
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelAnonymous),
	})

	collector.AddTags([]string{"eval", "test-run"})
	sessionData, _ := collector.EndSession()

	session := getSession(sessionData)
	if len(session.Tags) != 2 {
		t.Fatalf("expected 2 tags, got %d", len(session.Tags))
	}
	if session.Tags[0] != "eval" || session.Tags[1] != "test-run" {
		t.Errorf("expected tags [eval test-run], got %v", session.Tags)
	}
}

func TestCollectorHandlesStartEndToolCallPattern(t *testing.T) {
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelAnonymous),
	})

	collector.StartToolCall("Read", map[string]any{"file_path": "/test/file.ts"})
	// Simulate some time passing
	collector.EndToolCall(true, "", nil)

	_, toolCalls := collector.EndSession()
	if len(toolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(toolCalls))
	}
	if toolCalls[0].ToolName != "Read" {
		t.Errorf("expected tool name 'Read', got %q", toolCalls[0].ToolName)
	}
	if !toolCalls[0].Success {
		t.Error("expected success to be true")
	}
}

func TestCollectorIncludesFullModeData(t *testing.T) {
	collector := NewCollector("claude", "single", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelFull),
	})

	prompt := "Test prompt"
	response := "Test response"
	collector.RecordTaskStart()
	collector.RecordTaskComplete(true, 100, 50, 0, &prompt, &response)

	result := "file contents"
	collector.RecordToolCall("Read", 100, true, &ToolCallOptions{
		Parameters: map[string]any{"file_path": "/test/file.ts"},
		Result:     &result,
	})

	sessionData, toolCalls := collector.EndSession()

	// Check that we got a SessionFull
	fullSession, ok := isFullSession(sessionData)
	if !ok {
		t.Fatal("expected SessionFull")
	}

	// Check session has full mode fields
	if fullSession.Prompt != "Test prompt" {
		t.Errorf("expected prompt 'Test prompt', got %q", fullSession.Prompt)
	}
	if fullSession.Response != "Test response" {
		t.Errorf("expected response 'Test response', got %q", fullSession.Response)
	}

	// Check tool calls have full mode fields
	if len(toolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(toolCalls))
	}
	if toolCalls[0].Parameters == nil {
		t.Error("expected parameters")
	}
	if toolCalls[0].Result != "file contents" {
		t.Errorf("expected result 'file contents', got %q", toolCalls[0].Result)
	}
}

func TestCollectorInitializedWithOptions(t *testing.T) {
	tags := []string{"initial-tag"}
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelAnonymous),
		Tags:  tags,
	})

	sessionData, _ := collector.EndSession()
	session := getSession(sessionData)

	if len(session.Tags) != 1 || session.Tags[0] != "initial-tag" {
		t.Errorf("expected initial tags to be preserved, got %v", session.Tags)
	}
}

func TestCollectorDefaultsToAnonymousLevel(t *testing.T) {
	collector := NewCollector("claude", "sequential", nil)

	prompt := "secret prompt"
	response := "secret response"
	collector.RecordTaskStart()
	collector.RecordTaskComplete(true, 100, 50, 0, &prompt, &response)

	sessionData, _ := collector.EndSession()

	// Should be a regular Session, not SessionFull
	_, isFull := isFullSession(sessionData)
	if isFull {
		t.Error("expected regular Session when no options provided, got SessionFull")
	}
}

func TestCollectorTracksFilePaths(t *testing.T) {
	collector := NewCollector("claude", "sequential", &TelemetryOptions{
		Level: ptrLevel(TelemetryLevelFull),
	})

	collector.StartToolCall("Read", map[string]any{"file_path": "/test/file1.go"})
	collector.EndToolCall(true, "", nil)

	collector.RecordToolCall("Edit", 100, true, &ToolCallOptions{
		Parameters: map[string]any{"file_path": "/test/file2.go"},
	})

	collector.RecordToolCall("Bash", 100, true, &ToolCallOptions{
		Parameters: map[string]any{"command": "ls"},
	})

	sessionData, _ := collector.EndSession()
	fullSession, ok := isFullSession(sessionData)
	if !ok {
		t.Fatal("expected SessionFull")
	}

	if len(fullSession.FilePaths) != 2 {
		t.Fatalf("expected 2 file paths, got %d", len(fullSession.FilePaths))
	}

	// Check both paths are present (order doesn't matter)
	hasFile1 := false
	hasFile2 := false
	for _, path := range fullSession.FilePaths {
		if path == "/test/file1.go" {
			hasFile1 = true
		}
		if path == "/test/file2.go" {
			hasFile2 = true
		}
	}
	if !hasFile1 || !hasFile2 {
		t.Errorf("expected both file paths, got %v", fullSession.FilePaths)
	}
}
