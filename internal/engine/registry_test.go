package engine

import (
	"strings"
	"testing"
)

func TestCreateEngine_AllNames(t *testing.T) {
	tests := []struct {
		name     AIEngineName
		wantType string
	}{
		{EngineNameClaude, "*engine.ClaudeEngine"},
		{EngineNameCCSClaude, "*engine.CcsClaudeEngine"},
		{EngineNameOpenCode, "*engine.OpenCodeEngine"},
		{EngineNameCursor, "*engine.CursorEngine"},
		{EngineNameCodex, "*engine.CodexEngine"},
		{EngineNameQwen, "*engine.QwenEngine"},
		{EngineNameDroid, "*engine.DroidEngine"},
		{EngineNameCopilot, "*engine.CopilotEngine"},
		{EngineNameGemini, "*engine.GeminiEngine"},
	}

	for _, tt := range tests {
		t.Run(string(tt.name), func(t *testing.T) {
			eng, err := CreateEngine(tt.name)
			if err != nil {
				t.Fatalf("CreateEngine(%q) returned error: %v", tt.name, err)
			}
			if eng == nil {
				t.Fatalf("CreateEngine(%q) returned nil", tt.name)
			}
			if eng.Name() == "" {
				t.Errorf("CreateEngine(%q).Name() is empty", tt.name)
			}
		})
	}
}

func TestCreateEngine_UnknownName(t *testing.T) {
	_, err := CreateEngine(AIEngineName("unknown-engine"))
	if err == nil {
		t.Fatal("CreateEngine(\"unknown-engine\") should return error")
	}
	if !strings.Contains(err.Error(), "unknown AI engine: unknown-engine") {
		t.Errorf("error message = %q, want it to contain %q", err.Error(), "unknown AI engine: unknown-engine")
	}
}

func TestCreateEngine_CoversAllEngineNames(t *testing.T) {
	for _, name := range AllEngineNames {
		eng, err := CreateEngine(name)
		if err != nil {
			t.Errorf("CreateEngine(%q) returned error: %v", name, err)
			continue
		}
		if eng == nil {
			t.Errorf("CreateEngine(%q) returned nil", name)
		}
	}
}

func TestGetEngineName(t *testing.T) {
	name, err := GetEngineName(EngineNameClaude)
	if err != nil {
		t.Fatalf("GetEngineName(claude) returned error: %v", err)
	}
	if name == "" {
		t.Error("GetEngineName(claude) returned empty string")
	}
}

func TestGetEngineName_Unknown(t *testing.T) {
	_, err := GetEngineName(AIEngineName("nope"))
	if err == nil {
		t.Fatal("GetEngineName(\"nope\") should return error")
	}
}

func TestIsEngineAvailable_Unknown(t *testing.T) {
	_, err := IsEngineAvailable(AIEngineName("nope"))
	if err == nil {
		t.Fatal("IsEngineAvailable(\"nope\") should return error")
	}
}
