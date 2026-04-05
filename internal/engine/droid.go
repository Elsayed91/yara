package engine

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
)

// DroidEngine implements the Factory Droid AI engine adapter.
type DroidEngine struct {
	BaseEngine
}

// NewDroidEngine creates a new Factory Droid engine instance.
func NewDroidEngine() *DroidEngine {
	return &DroidEngine{
		BaseEngine: BaseEngine{
			EngineName: "Factory Droid",
			Command:    "droid",
		},
	}
}

// buildArgs constructs the CLI arguments for a Droid CLI invocation.
// Returns the args slice and optional stdin content (used on Windows).
func (d *DroidEngine) buildArgs(prompt string, options *EngineOptions) (args []string, stdinContent string) {
	args = []string{"exec", "--output-format", "stream-json", "--auto", "medium"}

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

// parseDroidOutput parses Droid's stream-json NDJSON output.
// Looks for "completion" type lines with finalText and durationMs.
func parseDroidOutput(output string) (response string, durationMs int) {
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

		if typeStr == "completion" {
			var finalText string
			if raw, ok := parsed["finalText"]; ok {
				json.Unmarshal(raw, &finalText)
			}
			if finalText != "" {
				response = finalText
			} else {
				response = "Task completed"
			}

			if raw, ok := parsed["durationMs"]; ok {
				var dur float64
				if json.Unmarshal(raw, &dur) == nil {
					durationMs = int(dur)
				}
			}
		}
	}

	if response == "" {
		response = "Task completed"
	}
	return response, durationMs
}

// Execute runs a prompt through the Droid CLI and returns the result.
func (d *DroidEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := d.buildArgs(prompt, options)

	result := ExecCommand(d.Command, args, workDir, nil, stdinContent, monitorID(options))

	output := result.Stdout + result.Stderr

	// Check for errors
	if errMsg := CheckForErrors(output); errMsg != "" {
		return &AIResult{
			Success: false,
			Error:   errMsg,
		}, nil
	}

	// Parse Droid output
	response, durationMs := parseDroidOutput(output)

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

// ExecuteStreaming runs a prompt through Droid with streaming progress updates.
func (d *DroidEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := d.buildArgs(prompt, options)

	var outputLines []string

	exitCode := ExecCommandStreaming(
		d.Command, args, workDir,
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

	// Parse Droid output
	response, durationMs := parseDroidOutput(output)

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
