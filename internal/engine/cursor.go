package engine

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
)

// CursorEngine implements the Cursor Agent AI engine adapter.
type CursorEngine struct {
	BaseEngine
}

// NewCursorEngine creates a new Cursor Agent engine instance.
func NewCursorEngine() *CursorEngine {
	return &CursorEngine{
		BaseEngine: BaseEngine{
			EngineName: "Cursor Agent",
			Command:    "agent",
		},
	}
}

// buildArgs constructs the CLI arguments for a Cursor Agent invocation.
// Returns the args slice and optional stdin content (used on Windows).
func (c *CursorEngine) buildArgs(prompt string, options *EngineOptions) (args []string, stdinContent string) {
	args = []string{"--print", "--force", "--output-format", "stream-json"}

	if options != nil && options.ModelOverride != "" {
		args = append(args, "--model", options.ModelOverride)
	}
	if options != nil && len(options.EngineArgs) > 0 {
		args = append(args, options.EngineArgs...)
	}

	// On Windows, pass prompt via stdin to avoid cmd.exe argument parsing issues.
	if runtime.GOOS == "windows" {
		stdinContent = prompt
	} else {
		args = append(args, prompt)
	}

	return args, stdinContent
}

// parseCursorOutput parses Cursor's stream-json NDJSON output.
// Looks for "result" type lines (with result text and duration_ms)
// and "assistant" type lines as a fallback for the response.
func parseCursorOutput(output string) (response string, durationMs int) {
	lines := splitNonEmpty(output)

	for _, line := range lines {
		var parsed map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue
		}

		var typeStr string
		if raw, ok := parsed["type"]; ok {
			json.Unmarshal(raw, &typeStr)
		}

		// Check result line
		if typeStr == "result" {
			var resultText string
			if raw, ok := parsed["result"]; ok {
				json.Unmarshal(raw, &resultText)
			}
			if resultText != "" {
				response = resultText
			} else {
				response = "Task completed"
			}

			if raw, ok := parsed["duration_ms"]; ok {
				var dur float64
				if json.Unmarshal(raw, &dur) == nil {
					durationMs = int(dur)
				}
			}
		}

		// Check assistant message as fallback
		if typeStr == "assistant" && response == "" {
			if raw, ok := parsed["message"]; ok {
				var msg struct {
					Content json.RawMessage `json:"content"`
				}
				if json.Unmarshal(raw, &msg) == nil {
					// Try array of content blocks
					var contentArr []struct {
						Text string `json:"text"`
					}
					if json.Unmarshal(msg.Content, &contentArr) == nil && len(contentArr) > 0 && contentArr[0].Text != "" {
						response = contentArr[0].Text
					} else {
						// Try plain string
						var contentStr string
						if json.Unmarshal(msg.Content, &contentStr) == nil && contentStr != "" {
							response = contentStr
						}
					}
				}
			}
		}
	}

	if response == "" {
		response = "Task completed"
	}
	return response, durationMs
}

// Execute runs a prompt through Cursor Agent and returns the result.
func (c *CursorEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := c.buildArgs(prompt, options)

	result := ExecCommand(c.Command, args, workDir, nil, stdinContent, monitorID(options))

	output := result.Stdout + result.Stderr

	// Check for errors
	if errMsg := CheckForErrors(output); errMsg != "" {
		return &AIResult{
			Success: false,
			Error:   errMsg,
		}, nil
	}

	// Parse Cursor output
	response, durationMs := parseCursorOutput(output)

	// If command failed with non-zero exit code, provide a meaningful error
	if result.ExitCode != 0 {
		return &AIResult{
			Success:  false,
			Response: response,
			Error:    FormatCommandError(result.ExitCode, output),
		}, nil
	}

	var cost string
	if durationMs > 0 {
		cost = fmt.Sprintf("duration:%d", durationMs)
	}

	return &AIResult{
		Success:  true,
		Response: response,
		Cost:     cost,
	}, nil
}

// ExecuteStreaming runs a prompt through Cursor Agent with streaming progress updates.
func (c *CursorEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := c.buildArgs(prompt, options)

	var outputLines []string

	exitCode := ExecCommandStreaming(
		c.Command, args, workDir,
		func(line string) {
			outputLines = append(outputLines, line)

			// Detect and report step changes
			if step := DetectStepFromOutput(line); step != "" {
				onProgress(step)
			}
		},
		nil, stdinContent, monitorID(options),
	)

	output := strings.Join(outputLines, "\n")

	// Check for errors
	if errMsg := CheckForErrors(output); errMsg != "" {
		return &AIResult{
			Success: false,
			Error:   errMsg,
		}, nil
	}

	// Parse Cursor output
	response, durationMs := parseCursorOutput(output)

	// If command failed with non-zero exit code, provide a meaningful error
	if exitCode != 0 {
		return &AIResult{
			Success:  false,
			Response: response,
			Error:    FormatCommandError(exitCode, output),
		}, nil
	}

	var cost string
	if durationMs > 0 {
		cost = fmt.Sprintf("duration:%d", durationMs)
	}

	return &AIResult{
		Success:  true,
		Response: response,
		Cost:     cost,
	}, nil
}
