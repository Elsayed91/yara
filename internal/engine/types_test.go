package engine

import "testing"

func TestAIEngineNameValues(t *testing.T) {
	// Constant string values for all engines (enabled + demoted); the constants
	// stay defined even while demoted so re-adding an engine is a one-line move.
	wantStr := map[AIEngineName]string{
		EngineNameClaude:    "claude",
		EngineNameCCSClaude: "ccs-claude",
		EngineNameOpenCode:  "opencode",
		EngineNameCursor:    "cursor",
		EngineNameCodex:     "codex",
		EngineNameQwen:      "qwen",
		EngineNameDroid:     "droid",
		EngineNameCopilot:   "copilot",
		EngineNameGemini:    "gemini",
	}
	for name, str := range wantStr {
		if string(name) != str {
			t.Errorf("engine name %q != expected string %q", name, str)
		}
	}

	// Only Claude is enabled in this build.
	wantEnabled := []AIEngineName{EngineNameClaude}
	if len(AllEngineNames) != len(wantEnabled) {
		t.Fatalf("AllEngineNames has %d entries, want %d", len(AllEngineNames), len(wantEnabled))
	}
	for i, w := range wantEnabled {
		if AllEngineNames[i] != w {
			t.Errorf("AllEngineNames[%d] = %q, want %q", i, AllEngineNames[i], w)
		}
	}

	// Every other engine must be accounted for as demoted (no engine silently dropped).
	if got := len(AllEngineNames) + len(demotedEngineNames); got != len(wantStr) {
		t.Errorf("enabled+demoted = %d engines, want %d (an engine was dropped without a home)", got, len(wantStr))
	}
}

func TestValidEngineName(t *testing.T) {
	tests := []struct {
		input string
		valid bool
	}{
		{"claude", true},
		// Demoted engines are not valid for selection in this build.
		{"ccs-claude", false},
		{"opencode", false},
		{"cursor", false},
		{"codex", false},
		{"qwen", false},
		{"droid", false},
		{"copilot", false},
		{"gemini", false},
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
