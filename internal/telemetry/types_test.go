package telemetry

import (
	"encoding/json"
	"testing"
)

func TestTelemetryLevelValues(t *testing.T) {
	if string(TelemetryLevelAnonymous) != "anonymous" {
		t.Errorf("TelemetryLevelAnonymous = %q, want %q", TelemetryLevelAnonymous, "anonymous")
	}
	if string(TelemetryLevelFull) != "full" {
		t.Errorf("TelemetryLevelFull = %q, want %q", TelemetryLevelFull, "full")
	}
}

func TestValidTelemetryLevel(t *testing.T) {
	tests := []struct {
		input string
		valid bool
	}{
		{"anonymous", true},
		{"full", true},
		{"", false},
		{"Anonymous", false},
		{"none", false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := ValidTelemetryLevel(tt.input)
			if got != tt.valid {
				t.Errorf("ValidTelemetryLevel(%q) = %v, want %v", tt.input, got, tt.valid)
			}
		})
	}
}

func TestExportFormatValues(t *testing.T) {
	want := []struct {
		format ExportFormat
		str    string
	}{
		{ExportFormatDeepEval, "deepeval"},
		{ExportFormatOpenAI, "openai"},
		{ExportFormatRaw, "raw"},
	}
	for _, w := range want {
		if string(w.format) != w.str {
			t.Errorf("ExportFormat %q != expected string %q", w.format, w.str)
		}
	}
}

func TestValidExportFormat(t *testing.T) {
	tests := []struct {
		input string
		valid bool
	}{
		{"deepeval", true},
		{"openai", true},
		{"raw", true},
		{"", false},
		{"csv", false},
		{"DeepEval", false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := ValidExportFormat(tt.input)
			if got != tt.valid {
				t.Errorf("ValidExportFormat(%q) = %v, want %v", tt.input, got, tt.valid)
			}
		})
	}
}

func TestRawExportEntryTypeValues(t *testing.T) {
	if string(RawExportEntryTypeSession) != "session" {
		t.Errorf("RawExportEntryTypeSession = %q, want %q", RawExportEntryTypeSession, "session")
	}
	if string(RawExportEntryTypeToolCall) != "tool_call" {
		t.Errorf("RawExportEntryTypeToolCall = %q, want %q", RawExportEntryTypeToolCall, "tool_call")
	}
}

func TestToolCallSummaryZeroValue(t *testing.T) {
	var s ToolCallSummary
	if s.ToolName != "" {
		t.Error("zero-value ToolCallSummary.ToolName should be empty")
	}
	if s.CallCount != 0 || s.SuccessCount != 0 || s.FailedCount != 0 || s.AvgDurationMs != 0 {
		t.Error("zero-value ToolCallSummary counters should be 0")
	}
}

func TestSessionZeroValue(t *testing.T) {
	var s Session
	if s.SessionID != "" || s.Engine != "" || s.Mode != "" || s.CLIVersion != "" || s.Platform != "" {
		t.Error("zero-value Session string fields should be empty")
	}
	if s.Timestamp != 0 {
		t.Error("zero-value Session.Timestamp should be 0")
	}
	if s.TotalTokensIn != 0 || s.TotalTokensOut != 0 || s.TotalDurationMs != 0 {
		t.Error("zero-value Session totals should be 0")
	}
	if s.TaskCount != 0 || s.SuccessCount != 0 || s.FailedCount != 0 {
		t.Error("zero-value Session counts should be 0")
	}
	if s.ToolCalls != nil {
		t.Error("zero-value Session.ToolCalls should be nil")
	}
	if s.Tags != nil {
		t.Error("zero-value Session.Tags should be nil")
	}
}

func TestSessionFullEmbedsSession(t *testing.T) {
	sf := SessionFull{
		Session: Session{
			SessionID: "abc-123",
			Engine:    "claude",
		},
		Prompt:   "fix the bug",
		Response: "done",
	}
	if sf.SessionID != "abc-123" {
		t.Errorf("SessionFull.SessionID = %q, want %q", sf.SessionID, "abc-123")
	}
	if sf.Engine != "claude" {
		t.Errorf("SessionFull.Engine = %q, want %q", sf.Engine, "claude")
	}
	if sf.Prompt != "fix the bug" {
		t.Errorf("SessionFull.Prompt = %q, want %q", sf.Prompt, "fix the bug")
	}
}

func TestToolCallZeroValue(t *testing.T) {
	var tc ToolCall
	if tc.SessionID != "" || tc.ToolName != "" || tc.ErrorType != "" || tc.Result != "" {
		t.Error("zero-value ToolCall string fields should be empty")
	}
	if tc.CallIndex != 0 || tc.Timestamp != 0 || tc.DurationMs != 0 {
		t.Error("zero-value ToolCall numeric fields should be 0")
	}
	if tc.Success {
		t.Error("zero-value ToolCall.Success should be false")
	}
	if tc.ParameterKeys != nil || tc.Parameters != nil {
		t.Error("zero-value ToolCall slices/maps should be nil")
	}
}

func TestTelemetryConfigZeroValue(t *testing.T) {
	var c TelemetryConfig
	if c.Enabled {
		t.Error("zero-value TelemetryConfig.Enabled should be false")
	}
	if c.Level != "" {
		t.Error("zero-value TelemetryConfig.Level should be empty")
	}
	if c.OutputDir != "" {
		t.Error("zero-value TelemetryConfig.OutputDir should be empty")
	}
}

func TestTelemetryOptionsZeroValue(t *testing.T) {
	var o TelemetryOptions
	if o.Enabled != nil {
		t.Error("zero-value TelemetryOptions.Enabled should be nil")
	}
	if o.Level != nil {
		t.Error("zero-value TelemetryOptions.Level should be nil")
	}
	if o.OutputDir != "" {
		t.Error("zero-value TelemetryOptions.OutputDir should be empty")
	}
	if o.Tags != nil {
		t.Error("zero-value TelemetryOptions.Tags should be nil")
	}
}

func TestSessionJSONRoundTrip(t *testing.T) {
	s := Session{
		SessionID:       "sess-001",
		Timestamp:       1700000000000,
		Engine:          "claude",
		Mode:            "sequential",
		CLIVersion:      "1.0.0",
		Platform:        "darwin",
		TotalTokensIn:   1000,
		TotalTokensOut:  500,
		TotalDurationMs: 30000,
		TaskCount:       3,
		SuccessCount:    2,
		FailedCount:     1,
		ToolCalls: []ToolCallSummary{
			{ToolName: "Read", CallCount: 5, SuccessCount: 5, FailedCount: 0, AvgDurationMs: 10},
		},
		Tags: []string{"eval", "test"},
	}

	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var got Session
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	if got.SessionID != s.SessionID {
		t.Errorf("SessionID = %q, want %q", got.SessionID, s.SessionID)
	}
	if got.Timestamp != s.Timestamp {
		t.Errorf("Timestamp = %d, want %d", got.Timestamp, s.Timestamp)
	}
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].ToolName != "Read" {
		t.Errorf("ToolCalls roundtrip failed")
	}
	if len(got.Tags) != 2 || got.Tags[0] != "eval" {
		t.Errorf("Tags roundtrip failed")
	}
}

func TestSessionFullJSONRoundTrip(t *testing.T) {
	sf := SessionFull{
		Session: Session{
			SessionID: "sess-full",
			Engine:    "claude",
		},
		Prompt:    "add feature X",
		Response:  "implemented X",
		FilePaths: []string{"main.go", "main_test.go"},
	}

	data, err := json.Marshal(sf)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var got SessionFull
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	if got.SessionID != "sess-full" {
		t.Errorf("SessionID = %q, want %q", got.SessionID, "sess-full")
	}
	if got.Prompt != "add feature X" {
		t.Errorf("Prompt = %q, want %q", got.Prompt, "add feature X")
	}
	if len(got.FilePaths) != 2 {
		t.Errorf("FilePaths length = %d, want 2", len(got.FilePaths))
	}
}

func TestToolCallJSONRoundTrip(t *testing.T) {
	tc := ToolCall{
		SessionID:     "sess-001",
		CallIndex:     0,
		Timestamp:     1700000000000,
		ToolName:      "Bash",
		DurationMs:    150,
		Success:       true,
		ParameterKeys: []string{"command"},
		Parameters:    map[string]any{"command": "ls -la"},
		Result:        "file1.go\nfile2.go",
	}

	data, err := json.Marshal(tc)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var got ToolCall
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	if got.ToolName != "Bash" {
		t.Errorf("ToolName = %q, want %q", got.ToolName, "Bash")
	}
	if !got.Success {
		t.Error("Success should be true")
	}
	if got.Parameters["command"] != "ls -la" {
		t.Errorf("Parameters[command] = %v, want %q", got.Parameters["command"], "ls -la")
	}
}

func TestDeepEvalExportJSONRoundTrip(t *testing.T) {
	export := DeepEvalExport{
		TestCases: []DeepEvalTestCase{
			{
				Input:        "fix bug",
				ActualOutput: "fixed",
				Context:      []string{"main.go"},
				Tools:        []string{"Read", "Edit"},
				Metadata: DeepEvalMetadata{
					SessionID:  "sess-001",
					Engine:     "claude",
					TokensIn:   100,
					TokensOut:  50,
					Success:    true,
					DurationMs: 5000,
				},
			},
		},
	}

	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var got DeepEvalExport
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	if len(got.TestCases) != 1 {
		t.Fatalf("TestCases length = %d, want 1", len(got.TestCases))
	}
	tc := got.TestCases[0]
	if tc.Input != "fix bug" || tc.ActualOutput != "fixed" {
		t.Error("DeepEvalTestCase input/output roundtrip failed")
	}
	if tc.Metadata.SessionID != "sess-001" || !tc.Metadata.Success {
		t.Error("DeepEvalMetadata roundtrip failed")
	}
}

func TestOpenAIEvalsEntryJSONRoundTrip(t *testing.T) {
	entry := OpenAIEvalsEntry{
		Metadata: OpenAIEvalsMetadata{
			SessionID:  "sess-001",
			Engine:     "claude",
			Mode:       "sequential",
			ToolsUsed:  []string{"Read", "Edit"},
			TokensIn:   100,
			TokensOut:  50,
			Success:    true,
			DurationMs: 5000,
			TaskCount:  1,
			Platform:   "darwin",
		},
		Input: []OpenAIEvalsMessage{
			{Role: "user", Content: "fix the bug"},
		},
		Ideal: "the bug is fixed",
	}

	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var got OpenAIEvalsEntry
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	if got.Metadata.SessionID != "sess-001" || got.Metadata.Platform != "darwin" {
		t.Error("OpenAIEvalsMetadata roundtrip failed")
	}
	if len(got.Input) != 1 || got.Input[0].Role != "user" {
		t.Error("OpenAIEvalsEntry.Input roundtrip failed")
	}
	if got.Ideal != "the bug is fixed" {
		t.Errorf("Ideal = %q, want %q", got.Ideal, "the bug is fixed")
	}
}

func TestRawExportEntryJSONRoundTrip(t *testing.T) {
	entry := RawExportEntry{
		Type: RawExportEntryTypeSession,
		Data: Session{SessionID: "sess-001", Engine: "claude"},
	}

	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var got RawExportEntry
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	if got.Type != RawExportEntryTypeSession {
		t.Errorf("Type = %q, want %q", got.Type, RawExportEntryTypeSession)
	}
}

func TestSessionOmitsEmptyOptionalFields(t *testing.T) {
	s := Session{
		SessionID: "sess-001",
		Engine:    "claude",
		ToolCalls: []ToolCallSummary{},
	}

	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	raw := string(data)
	// Tags should be omitted when nil/empty
	if contains(raw, `"tags"`) {
		t.Error("tags should be omitted from JSON when nil")
	}
}

func TestToolCallOmitsEmptyOptionalFields(t *testing.T) {
	tc := ToolCall{
		SessionID: "sess-001",
		ToolName:  "Read",
		Success:   true,
	}

	data, err := json.Marshal(tc)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	raw := string(data)
	for _, field := range []string{"errorType", "parameterKeys", "parameters", "result"} {
		if contains(raw, `"`+field+`"`) {
			t.Errorf("%s should be omitted from JSON when empty/nil", field)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
