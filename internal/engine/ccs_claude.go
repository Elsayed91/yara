package engine

import (
	"runtime"
	"strings"
)

// CcsClaudeEngine implements the Claude Code AI engine adapter via the CCS CLI wrapper.
// Spawns: ccs claude --dangerously-skip-permissions --verbose --output-format stream-json -p <prompt>
// CCS startup output (e.g. "[OK] WebSearch: Ready") is non-JSON and silently skipped by parsers.
type CcsClaudeEngine struct {
	BaseEngine
}

// NewCcsClaudeEngine creates a new CCS Claude Code engine instance.
func NewCcsClaudeEngine() *CcsClaudeEngine {
	return &CcsClaudeEngine{
		BaseEngine: BaseEngine{
			EngineName: "Claude Code (CCS)",
			Command:    "ccs",
		},
	}
}

// buildArgs constructs the CLI arguments for a CCS Claude Code invocation.
// Returns the args slice and optional stdin content (used on Windows).
func (c *CcsClaudeEngine) buildArgs(prompt string, options *EngineOptions) (args []string, stdinContent string) {
	args = []string{"claude", "--dangerously-skip-permissions", "--verbose", "--output-format", "stream-json"}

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

// Execute runs a prompt through CCS Claude Code and returns the result.
func (c *CcsClaudeEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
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

// ExecuteStreaming runs a prompt through CCS Claude Code with streaming progress updates.
func (c *CcsClaudeEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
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
