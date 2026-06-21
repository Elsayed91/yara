package engine

import (
	"runtime"
	"strings"
)

// ClaudeEngine implements the Claude Code AI engine adapter.
type ClaudeEngine struct {
	BaseEngine
}

// NewClaudeEngine creates a new Claude Code engine instance.
func NewClaudeEngine() *ClaudeEngine {
	return &ClaudeEngine{
		BaseEngine: BaseEngine{
			EngineName: "Claude Code",
			Command:    "claude",
		},
	}
}

// stdinPromptThreshold is the prompt size above which we switch from CLI
// argument to stdin delivery. macOS ARG_MAX is ~1MB; we use 256KB to be safe.
const stdinPromptThreshold = 256 * 1024

// buildArgs constructs the CLI arguments for a Claude Code invocation.
// Returns the args slice and optional stdin content.
func (c *ClaudeEngine) buildArgs(prompt string, options *EngineOptions) (args []string, stdinContent string) {
	args = []string{"--dangerously-skip-permissions", "--verbose", "--output-format", "stream-json"}

	if options != nil && options.ModelOverride != "" {
		args = append(args, "--model", options.ModelOverride)
	}
	if options != nil && len(options.EngineArgs) > 0 {
		args = append(args, options.EngineArgs...)
	}

	// Pass prompt as CLI argument when possible — stdin mode can cause Claude
	// to hang after completing (process stays alive, blocking pipe readers).
	// Fall back to stdin only on Windows (cmd.exe arg issues) or for very
	// large prompts that would exceed ARG_MAX.
	if runtime.GOOS == "windows" || len(prompt) > stdinPromptThreshold {
		args = append(args, "-p")
		stdinContent = prompt
	} else {
		args = append(args, "-p", prompt)
	}

	return args, stdinContent
}

// Execute runs a prompt through Claude Code and returns the result.
func (c *ClaudeEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
	args, stdinContent := c.buildArgs(prompt, options)

	result := ExecCommand(c.Command, args, workDir, nil, stdinContent, monitorID(options))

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

	// Parse result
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

// ExecuteStreaming runs a prompt through Claude Code with streaming progress updates.
func (c *ClaudeEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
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
			Success:      false,
			Response:     "",
			InputTokens:  0,
			OutputTokens: 0,
			Error:        errMsg,
		}, nil
	}

	// Parse result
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
