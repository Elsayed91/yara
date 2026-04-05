package engine

import (
	"encoding/json"
	"runtime"
	"strings"
)

// OpenCodeEngine implements the OpenCode AI engine adapter.
type OpenCodeEngine struct {
	BaseEngine
}

// NewOpenCodeEngine creates a new OpenCode engine instance.
func NewOpenCodeEngine() *OpenCodeEngine {
	return &OpenCodeEngine{
		BaseEngine: BaseEngine{
			EngineName: "OpenCode",
			Command:    "opencode",
		},
	}
}

// buildArgs constructs the CLI arguments for an OpenCode CLI invocation.
// Returns the args slice and optional stdin content (used on Windows).
func (o *OpenCodeEngine) buildArgs(prompt string, options *EngineOptions) (args []string, stdinContent string) {
	args = []string{"run", "--format", "json"}

	if options != nil && options.ModelOverride != "" {
		args = append(args, "--model", options.ModelOverride)
	}
	if options != nil && len(options.EngineArgs) > 0 {
		args = append(args, options.EngineArgs...)
	}

	// On Windows, pass prompt via stdin to avoid cmd.exe argument parsing
	// issues with multi-line content. On other platforms, pass as argument.
	if runtime.GOOS == "windows" {
		stdinContent = prompt
	} else {
		args = append(args, prompt)
	}

	return args, stdinContent
}

// openCodeResult holds parsed result from OpenCode's JSON output.
type openCodeResult struct {
	Response     string
	InputTokens  int
	OutputTokens int
	Cost         string
}

// parseOpenCodeOutput parses OpenCode's NDJSON output.
// Looks for "step_finish" type lines for token counts/cost and "text" type lines for response.
func parseOpenCodeOutput(output string) openCodeResult {
	lines := splitNonEmpty(output)
	var result openCodeResult
	var textParts []string

	for _, line := range lines {
		var parsed map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue
		}

		var typeStr string
		if raw, ok := parsed["type"]; ok {
			json.Unmarshal(raw, &typeStr)
		}

		switch typeStr {
		case "step_finish":
			// Extract token counts and cost from part
			if raw, ok := parsed["part"]; ok {
				var part struct {
					Tokens struct {
						Input  int `json:"input"`
						Output int `json:"output"`
					} `json:"tokens"`
					Cost json.Number `json:"cost"`
				}
				if json.Unmarshal(raw, &part) == nil {
					result.InputTokens = part.Tokens.Input
					result.OutputTokens = part.Tokens.Output
					if part.Cost.String() != "" && part.Cost.String() != "0" {
						result.Cost = part.Cost.String()
					}
				}
			}
		case "text":
			// Extract text content from part
			if raw, ok := parsed["part"]; ok {
				var part struct {
					Text string `json:"text"`
				}
				if json.Unmarshal(raw, &part) == nil && part.Text != "" {
					textParts = append(textParts, part.Text)
				}
			}
		}
	}

	if len(textParts) > 0 {
		result.Response = strings.Join(textParts, "")
	} else {
		result.Response = "Task completed"
	}

	return result
}

// Execute runs a prompt through the OpenCode CLI and returns the result.
func (o *OpenCodeEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := o.buildArgs(prompt, options)

	env := map[string]string{
		"OPENCODE_PERMISSION": `{"*":"allow"}`,
	}

	result := ExecCommand(o.Command, args, workDir, env, stdinContent, monitorID(options))

	output := result.Stdout + result.Stderr

	// Parse OpenCode output — do NOT call CheckForErrors here.
	// OpenCode's NDJSON format uses "type":"error" for recoverable mid-stream
	// tool errors (e.g. a bash command returning non-zero), not terminal failures.
	// The exit code check below is the authoritative success/failure signal.
	parsed := parseOpenCodeOutput(output)

	// If command failed with non-zero exit code, provide a meaningful error
	if result.ExitCode != 0 {
		return &AIResult{
			Success:      false,
			Response:     parsed.Response,
			InputTokens:  parsed.InputTokens,
			OutputTokens: parsed.OutputTokens,
			Error:        FormatCommandError(result.ExitCode, output),
		}, nil
	}

	return &AIResult{
		Success:      true,
		Response:     parsed.Response,
		InputTokens:  parsed.InputTokens,
		OutputTokens: parsed.OutputTokens,
		Cost:         parsed.Cost,
	}, nil
}

// ExecuteStreaming is not supported by OpenCodeEngine.
// Returns ErrStreamingNotSupported.
func (o *OpenCodeEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
	return nil, ErrStreamingNotSupported
}
