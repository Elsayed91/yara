package engine

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// TestCreateEngine_ReturnsCorrectType verifies that CreateEngine returns the
// correct concrete type for each engine name.
func TestCreateEngine_ReturnsCorrectType(t *testing.T) {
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

			gotType := fmt.Sprintf("%T", eng)
			if gotType != tt.wantType {
				t.Errorf("CreateEngine(%q) returned type %s, want %s", tt.name, gotType, tt.wantType)
			}

			// Verify basic methods work
			if eng.Name() == "" {
				t.Errorf("CreateEngine(%q).Name() is empty", tt.name)
			}
			if eng.CLICommand() == "" {
				t.Errorf("CreateEngine(%q).CLICommand() is empty", tt.name)
			}
		})
	}
}

// TestIsAvailable_MockCommands tests IsAvailable with mock commands.
func TestIsAvailable_MockCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping Unix-specific mock test on Windows")
	}

	tests := []struct {
		name    AIEngineName
		command string
	}{
		{EngineNameClaude, "claude"},
		{EngineNameCCSClaude, "ccs"},
		{EngineNameOpenCode, "opencode-interpreter"},
		{EngineNameCursor, "cursor-chat"},
		{EngineNameCodex, "codex"},
		{EngineNameQwen, "qwen"},
		{EngineNameDroid, "droid"},
		{EngineNameCopilot, "copilot"},
		{EngineNameGemini, "gemini"},
	}

	for _, tt := range tests {
		t.Run(string(tt.name), func(t *testing.T) {
			// Test with existing command (sh should always exist)
			eng, err := CreateEngine(tt.name)
			if err != nil {
				t.Fatalf("CreateEngine(%q) error: %v", tt.name, err)
			}

			// Temporarily replace command with 'sh' which exists
			originalCmd := eng.CLICommand()
			switch e := eng.(type) {
			case *ClaudeEngine:
				e.Command = "sh"
			case *CcsClaudeEngine:
				e.Command = "sh"
			case *OpenCodeEngine:
				e.Command = "sh"
			case *CursorEngine:
				e.Command = "sh"
			case *CodexEngine:
				e.Command = "sh"
			case *QwenEngine:
				e.Command = "sh"
			case *DroidEngine:
				e.Command = "sh"
			case *CopilotEngine:
				e.Command = "sh"
			case *GeminiEngine:
				e.Command = "sh"
			}

			avail, err := eng.IsAvailable()
			if err != nil {
				t.Errorf("IsAvailable() error: %v", err)
			}
			if !avail {
				t.Errorf("IsAvailable() = false for 'sh', want true")
			}

			// Test with nonexistent command
			switch e := eng.(type) {
			case *ClaudeEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			case *CcsClaudeEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			case *OpenCodeEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			case *CursorEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			case *CodexEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			case *QwenEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			case *DroidEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			case *CopilotEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			case *GeminiEngine:
				e.Command = "nonexistent_cmd_xyz_12345"
			}

			avail, err = eng.IsAvailable()
			if err != nil {
				t.Errorf("IsAvailable() error: %v", err)
			}
			if avail {
				t.Errorf("IsAvailable() = true for nonexistent command, want false")
			}

			t.Logf("Engine %q uses command %q", tt.name, originalCmd)
		})
	}
}

// TestStreamJsonOutputParsing tests output parsing for engines that use stream-json format.
func TestStreamJsonOutputParsing(t *testing.T) {
	tests := []struct {
		name         string
		output       string
		wantResponse string
		wantInput    int
		wantOutput   int
		wantError    string
	}{
		{
			name:         "Claude success result",
			output:       `{"type":"result","result":"Task completed successfully","usage":{"input_tokens":1500,"output_tokens":750}}`,
			wantResponse: "Task completed successfully",
			wantInput:    1500,
			wantOutput:   750,
		},
		{
			name:         "Qwen success result",
			output:       `{"type":"result","result":"Implementation finished","usage":{"input_tokens":2000,"output_tokens":1000}}`,
			wantResponse: "Implementation finished",
			wantInput:    2000,
			wantOutput:   1000,
		},
		{
			name:      "stream-json error",
			output:    `{"type":"error","error":{"message":"API rate limit exceeded"}}`,
			wantError: "API rate limit exceeded",
		},
		{
			name:      "stream-json auth error",
			output:    `{"type":"error","error":{"message":"Invalid API key · Please run /login"}}`,
			wantError: "Invalid API key · Please run /login",
		},
		{
			name: "multi-line stream with result",
			output: strings.Join([]string{
				`{"type":"content","text":"Processing..."}`,
				`{"type":"tool_use","name":"Read","file_path":"/src/main.go"}`,
				`{"type":"result","result":"Done","usage":{"input_tokens":500,"output_tokens":250}}`,
			}, "\n"),
			wantResponse: "Done",
			wantInput:    500,
			wantOutput:   250,
		},
		{
			name: "empty result defaults",
			output: strings.Join([]string{
				`{"type":"content","text":"Working"}`,
				`{"type":"result","result":"","usage":{"input_tokens":100,"output_tokens":50}}`,
			}, "\n"),
			wantResponse: "Task completed",
			wantInput:    100,
			wantOutput:   50,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test ParseStreamJsonResult
			result := ParseStreamJsonResult(tt.output)
			if tt.wantError == "" {
				if result.Response != tt.wantResponse {
					t.Errorf("ParseStreamJsonResult() response = %q, want %q", result.Response, tt.wantResponse)
				}
				if result.InputTokens != tt.wantInput {
					t.Errorf("ParseStreamJsonResult() inputTokens = %d, want %d", result.InputTokens, tt.wantInput)
				}
				if result.OutputTokens != tt.wantOutput {
					t.Errorf("ParseStreamJsonResult() outputTokens = %d, want %d", result.OutputTokens, tt.wantOutput)
				}
			}

			// Test CheckForErrors
			errMsg := CheckForErrors(tt.output)
			if tt.wantError != "" {
				if errMsg != tt.wantError {
					t.Errorf("CheckForErrors() = %q, want %q", errMsg, tt.wantError)
				}
			} else {
				if errMsg != "" {
					t.Errorf("CheckForErrors() = %q, want empty", errMsg)
				}
			}
		})
	}
}

// TestCopilotTokenExtractionRegex tests Copilot-specific token count extraction.
func TestCopilotTokenExtractionRegex(t *testing.T) {
	tests := []struct {
		name       string
		output     string
		wantInput  int
		wantOutput int
	}{
		{
			name:       "standard format with k suffix",
			output:     "gpt-4o       17.5k in, 73 out, 11.8k cached (Est. 1 Premium request)",
			wantInput:  17500,
			wantOutput: 73,
		},
		{
			name:       "format with m suffix",
			output:     "claude-3-opus 1.5m in, 500k out, 200k cached",
			wantInput:  1500000,
			wantOutput: 500000,
		},
		{
			name:       "plain numbers",
			output:     "model-name 1000 in, 500 out, 200 cached",
			wantInput:  1000,
			wantOutput: 500,
		},
		{
			name:       "mixed k and plain",
			output:     "gpt-4 10k in, 250 out, 5k cached",
			wantInput:  10000,
			wantOutput: 250,
		},
		{
			name:       "decimal k values",
			output:     "model 11.8k in, 2.3k out, 5.5k cached",
			wantInput:  11800,
			wantOutput: 2300,
		},
		{
			name:       "case insensitive",
			output:     "model 17.5K in, 73 out, 11.8K cached",
			wantInput:  17500,
			wantOutput: 73,
		},
		{
			name:       "no token line",
			output:     "Just some regular output without tokens",
			wantInput:  0,
			wantOutput: 0,
		},
		{
			name: "token line in multiline output",
			output: strings.Join([]string{
				"Processing your request...",
				"",
				"gpt-4o       17.5k in, 73 out, 11.8k cached",
				"",
				"Task completed.",
			}, "\n"),
			wantInput:  17500,
			wantOutput: 73,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotIn, gotOut := parseTokenCounts(tt.output)
			if gotIn != tt.wantInput {
				t.Errorf("parseTokenCounts() inputTokens = %d, want %d", gotIn, tt.wantInput)
			}
			if gotOut != tt.wantOutput {
				t.Errorf("parseTokenCounts() outputTokens = %d, want %d", gotOut, tt.wantOutput)
			}
		})
	}
}

// TestEngineOutputFormatSpecifics tests engine-specific output format handling.
func TestEngineOutputFormatSpecifics(t *testing.T) {
	t.Run("Copilot filters CLI artifacts", func(t *testing.T) {
		output := strings.Join([]string{
			"? Select an option",
			"❯ Option A",
			"Thinking...",
			"Working on it...",
			"Here is the actual response.",
			"Total usage: 100 tokens",
			"API time: 5.2s",
			"Total session time: 10s",
			"Total code changes: 3 files",
			"Breakdown by model:",
			"gpt-4o       17.5k in, 73 out, 11.8k cached",
		}, "\n")

		response, inputTokens, outputTokens := parseOutput(output)

		if response != "Here is the actual response." {
			t.Errorf("response = %q, want %q", response, "Here is the actual response.")
		}
		if inputTokens != 17500 {
			t.Errorf("inputTokens = %d, want 17500", inputTokens)
		}
		if outputTokens != 73 {
			t.Errorf("outputTokens = %d, want 73", outputTokens)
		}
	})

	t.Run("Copilot handles empty output", func(t *testing.T) {
		output := strings.Join([]string{
			"gpt-4o       1k in, 50 out, 500 cached",
		}, "\n")

		response, inputTokens, outputTokens := parseOutput(output)

		// Should default to "Task completed" when only stats present
		if response != "Task completed" {
			t.Errorf("response = %q, want %q", response, "Task completed")
		}
		if inputTokens != 1000 {
			t.Errorf("inputTokens = %d, want 1000", inputTokens)
		}
		if outputTokens != 50 {
			t.Errorf("outputTokens = %d, want 50", outputTokens)
		}
	})

	t.Run("Claude/Qwen stream-json multiline", func(t *testing.T) {
		output := strings.Join([]string{
			`{"type":"system","subtype":"init","model":"claude-sonnet-4"}`,
			`{"type":"content","text":"Analyzing the code..."}`,
			`{"type":"tool_use","name":"Read","file_path":"/src/main.go"}`,
			`{"type":"tool_result","tool_use_id":"xyz","content":"package main..."}`,
			`{"type":"content","text":"I've reviewed the code."}`,
			`{"type":"result","result":"Analysis complete","usage":{"input_tokens":5000,"output_tokens":1200}}`,
		}, "\n")

		result := ParseStreamJsonResult(output)

		if result.Response != "Analysis complete" {
			t.Errorf("response = %q, want %q", result.Response, "Analysis complete")
		}
		if result.InputTokens != 5000 {
			t.Errorf("inputTokens = %d, want 5000", result.InputTokens)
		}
		if result.OutputTokens != 1200 {
			t.Errorf("outputTokens = %d, want 1200", result.OutputTokens)
		}
	})
}

// TestEngineAuthenticationErrors tests authentication error detection across engines.
func TestEngineAuthenticationErrors(t *testing.T) {
	t.Run("Copilot auth error", func(t *testing.T) {
		output := "Not authenticated. Please run /login first."
		err := checkCopilotErrors(output)
		if err == "" {
			t.Error("checkCopilotErrors() should detect auth error")
		}
		if !strings.Contains(strings.ToLower(err), "not authenticated") {
			t.Errorf("error = %q, want to contain 'not authenticated'", err)
		}
	})

	t.Run("stream-json auth error", func(t *testing.T) {
		output := `{"type":"error","error":{"message":"Invalid API key · Please run /login"}}`
		err := ExtractAuthenticationError(output)
		if err == "" {
			t.Error("ExtractAuthenticationError() should detect auth error")
		}
		if err != "Invalid API key · Please run /login" {
			t.Errorf("error = %q, want %q", err, "Invalid API key · Please run /login")
		}
	})

	t.Run("stream-json is_error flag", func(t *testing.T) {
		output := `{"type":"result","is_error":true,"result":"User is not authenticated"}`
		err := ExtractAuthenticationError(output)
		if err == "" {
			t.Error("ExtractAuthenticationError() should detect auth error with is_error flag")
		}
		if err != "User is not authenticated" {
			t.Errorf("error = %q, want %q", err, "User is not authenticated")
		}
	})

	t.Run("stream-json authentication_failed", func(t *testing.T) {
		output := `{"error":"authentication_failed","message":{"content":[{"type":"text","text":"Unauthorized · Please authenticate"}]}}`
		err := ExtractAuthenticationError(output)
		if err == "" {
			t.Error("ExtractAuthenticationError() should detect authentication_failed error")
		}
		if err != "Unauthorized · Please authenticate" {
			t.Errorf("error = %q, want %q", err, "Unauthorized · Please authenticate")
		}
	})
}
