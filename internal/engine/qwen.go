package engine

import (
	"runtime"
	"strings"
)

// QwenEngine implements the Qwen-Code AI engine adapter.
type QwenEngine struct {
	BaseEngine
}

// NewQwenEngine creates a new Qwen-Code engine instance.
func NewQwenEngine() *QwenEngine {
	return &QwenEngine{
		BaseEngine: BaseEngine{
			EngineName: "Qwen-Code",
			Command:    "qwen",
		},
	}
}

// buildArgs constructs the CLI arguments for a Qwen-Code invocation.
// Returns the args slice and optional stdin content (used on Windows).
func (q *QwenEngine) buildArgs(prompt string, options *EngineOptions) (args []string, stdinContent string) {
	args = []string{"--output-format", "stream-json", "--approval-mode", "yolo"}

	if options != nil && options.ModelOverride != "" {
		args = append(args, "--model", options.ModelOverride)
	}
	if options != nil && len(options.EngineArgs) > 0 {
		args = append(args, options.EngineArgs...)
	}

	// On Windows, pass prompt via stdin to avoid cmd.exe argument parsing
	// issues with multi-line content. On other platforms, pass as argument.
	if runtime.GOOS == "windows" {
		args = append(args, "-p")
		stdinContent = prompt
	} else {
		args = append(args, "-p", prompt)
	}

	return args, stdinContent
}

// Execute runs a prompt through Qwen-Code and returns the result.
func (q *QwenEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := q.buildArgs(prompt, options)

	result := ExecCommand(q.Command, args, workDir, nil, stdinContent, monitorID(options))

	output := result.Stdout + result.Stderr

	// Check for errors
	if errMsg := CheckForErrors(output); errMsg != "" {
		return &AIResult{
			Success:      false,
			Response:     "",
			InputTokens:  0,
			OutputTokens: 0,
			Error:        errMsg,
		}, nil
	}

	// Parse result (same format as Claude)
	parsed := ParseStreamJsonResult(output)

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
	}, nil
}

// ExecuteStreaming runs a prompt through Qwen-Code with streaming progress updates.
func (q *QwenEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := q.buildArgs(prompt, options)

	var outputLines []string

	exitCode := ExecCommandStreaming(
		q.Command, args, workDir,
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
			Success:      false,
			Response:     "",
			InputTokens:  0,
			OutputTokens: 0,
			Error:        errMsg,
		}, nil
	}

	// Parse result (same format as Claude)
	parsed := ParseStreamJsonResult(output)

	// If command failed with non-zero exit code, provide a meaningful error
	if exitCode != 0 {
		return &AIResult{
			Success:      false,
			Response:     parsed.Response,
			InputTokens:  parsed.InputTokens,
			OutputTokens: parsed.OutputTokens,
			Error:        FormatCommandError(exitCode, output),
		}, nil
	}

	return &AIResult{
		Success:      true,
		Response:     parsed.Response,
		InputTokens:  parsed.InputTokens,
		OutputTokens: parsed.OutputTokens,
	}, nil
}
