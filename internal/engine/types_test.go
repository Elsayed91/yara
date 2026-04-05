package engine

import "testing"

func TestAIEngineNameValues(t *testing.T) {
	// All 9 engine names from the TypeScript reference.
	want := []struct {
		name AIEngineName
		str  string
	}{
		{EngineNameClaude, "claude"},
		{EngineNameCCSClaude, "ccs-claude"},
		{EngineNameOpenCode, "opencode"},
		{EngineNameCursor, "cursor"},
		{EngineNameCodex, "codex"},
		{EngineNameQwen, "qwen"},
		{EngineNameDroid, "droid"},
		{EngineNameCopilot, "copilot"},
		{EngineNameGemini, "gemini"},
	}

	if len(AllEngineNames) != len(want) {
		t.Fatalf("AllEngineNames has %d entries, want %d", len(AllEngineNames), len(want))
	}

	for i, w := range want {
		if AllEngineNames[i] != w.name {
			t.Errorf("AllEngineNames[%d] = %q, want %q", i, AllEngineNames[i], w.name)
		}
		if string(w.name) != w.str {
			t.Errorf("engine name %q != expected string %q", w.name, w.str)
		}
	}
}

func TestValidEngineName(t *testing.T) {
	tests := []struct {
		input string
		valid bool
	}{
		{"claude", true},
		{"ccs-claude", true},
		{"opencode", true},
		{"cursor", true},
		{"codex", true},
		{"qwen", true},
		{"droid", true},
		{"copilot", true},
		{"gemini", true},
		{"unknown", false},
		{"", false},
		{"Claude", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := ValidEngineName(tt.input)
			if got != tt.valid {
				t.Errorf("ValidEngineName(%q) = %v, want %v", tt.input, got, tt.valid)
			}
		})
	}
}

func TestAIResultZeroValue(t *testing.T) {
	var r AIResult
	if r.Success {
		t.Error("zero-value AIResult.Success should be false")
	}
	if r.Response != "" {
		t.Error("zero-value AIResult.Response should be empty")
	}
	if r.InputTokens != 0 || r.OutputTokens != 0 {
		t.Error("zero-value token counts should be 0")
	}
}

func TestEngineOptionsZeroValue(t *testing.T) {
	var o EngineOptions
	if o.ModelOverride != "" {
		t.Error("zero-value ModelOverride should be empty")
	}
	if o.EngineArgs != nil {
		t.Error("zero-value EngineArgs should be nil")
	}
	if o.MonitorAgentID != "" {
		t.Error("zero-value MonitorAgentID should be empty")
	}
}

func TestProgressCallbackSignature(t *testing.T) {
	var called bool
	var cb ProgressCallback = func(step string) {
		called = true
		if step != "test" {
			t.Errorf("step = %q, want %q", step, "test")
		}
	}
	cb("test")
	if !called {
		t.Error("ProgressCallback was not invoked")
	}
}
