package engine

import (
	"runtime"
	"strings"
)

// GeminiEngine implements the Gemini CLI AI engine adapter.
type GeminiEngine struct {
	BaseEngine
}

// NewGeminiEngine creates a new Gemini CLI engine instance.
func NewGeminiEngine() *GeminiEngine {
	return &GeminiEngine{
		BaseEngine: BaseEngine{
			EngineName: "Gemini CLI",
			Command:    "gemini",
		},
	}
}

// buildArgs constructs the CLI arguments for a Gemini CLI invocation.
// Returns the args slice and optional stdin content (used on Windows).
func (g *GeminiEngine) buildArgs(prompt string, options *EngineOptions) (args []string, stdinContent string) {
	args = []string{"--output-format", "stream-json", "--yolo"}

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

// Execute runs a prompt through Gemini CLI and returns the result.
func (g *GeminiEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := g.buildArgs(prompt, options)

	result := ExecCommand(g.Command, args, workDir, nil, stdinContent, monitorID(options))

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

	// Parse result (same format as Claude/Qwen)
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

// ExecuteStreaming runs a prompt through Gemini CLI with streaming progress updates.
func (g *GeminiEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := g.buildArgs(prompt, options)

	var outputLines []string

	exitCode := ExecCommandStreaming(
		g.Command, args, workDir,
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

	// Parse result (same format as Claude/Qwen)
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
