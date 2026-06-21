package engine

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrStreamingNotSupported is returned by engines that do not support streaming execution.
var ErrStreamingNotSupported = errors.New("streaming not supported by this engine")

// copilotTempDir is the directory for temporary prompt files.
var copilotTempDir = filepath.Join(os.TempDir(), "yar-copilot")

// tokenCountRe matches token count lines in Copilot CLI output.
// Format: "model-name       17.5k in, 73 out, 11.8k cached (Est. 1 Premium request)"
var tokenCountRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?[km]?)\s+in,\s+(\d+(?:\.\d+)?[km]?)\s+out`)

// tokenLineRe matches the model stats lines to filter them from response output.
var tokenLineRe = regexp.MustCompile(`^\s*\S+\s+\d+(?:\.\d+)?[km]?\s+in,\s+\d+(?:\.\d+)?[km]?\s+out,\s+\d+(?:\.\d+)?[km]?\s+cached`)

// CopilotEngine implements the GitHub Copilot CLI AI engine adapter.
//
// Note: ExecuteStreaming is intentionally not implemented for Copilot
// because the streaming function can hang on Windows due to how
// Bun handles cmd.exe stream completion. The non-streaming Execute()
// method works reliably.
//
// Note: All engine output is captured internally for parsing and not displayed
// to the end user. This is by design - the spinner shows step progress while
// the actual CLI output is processed silently.
//
// Note: Prompts are passed via temporary files to preserve markdown formatting.
// The -p parameter accepts a file path, which avoids shell escaping issues and
// maintains the full structure of markdown (newlines, code blocks, etc.) that
// would be lost if passed as a command line string.
type CopilotEngine struct {
	BaseEngine
}

// NewCopilotEngine creates a new GitHub Copilot CLI engine instance.
func NewCopilotEngine() *CopilotEngine {
	return &CopilotEngine{
		BaseEngine: BaseEngine{
			EngineName: "GitHub Copilot",
			Command:    "copilot",
		},
	}
}

// createPromptFile creates a temporary file containing the prompt.
// Uses a unique filename to support parallel execution.
func (c *CopilotEngine) createPromptFile(prompt string) (string, error) {
	// Ensure temp directory exists
	if err := os.MkdirAll(copilotTempDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create temp dir: %w", err)
	}

	// Create a unique temp file
	f, err := os.CreateTemp(copilotTempDir, "prompt-*.md")
	if err != nil {
		return "", fmt.Errorf("failed to create prompt file: %w", err)
	}

	if _, err := f.WriteString(prompt); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("failed to write prompt file: %w", err)
	}
	_ = f.Close()

	return f.Name(), nil
}

// cleanupPromptFile removes a temporary prompt file.
func (c *CopilotEngine) cleanupPromptFile(filepath string) {
	// Ignore cleanup errors — file may already be deleted
	_ = os.Remove(filepath)
}

// buildArgs constructs the CLI arguments for a Copilot CLI invocation.
func (c *CopilotEngine) buildArgs(promptFilePath string, options *EngineOptions) []string {
	var args []string

	// Use --yolo for non-interactive mode (allows all tools and paths)
	args = append(args, "--yolo")

	// Pass prompt file path (Copilot CLI accepts file paths for -p)
	args = append(args, "-p", promptFilePath)

	if options != nil && options.ModelOverride != "" {
		args = append(args, "--model", options.ModelOverride)
	}
	if options != nil && len(options.EngineArgs) > 0 {
		args = append(args, options.EngineArgs...)
	}

	return args
}

// Execute runs a prompt through GitHub Copilot CLI and returns the result.
func (c *CopilotEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
	// Create temporary prompt file to preserve markdown formatting
	promptFilePath, err := c.createPromptFile(prompt)
	if err != nil {
		return &AIResult{
			Success: false,
			Error:   fmt.Sprintf("failed to create prompt file: %v", err),
		}, nil
	}
	defer c.cleanupPromptFile(promptFilePath)

	args := c.buildArgs(promptFilePath, options)

	startTime := time.Now()
	result := ExecCommand(c.Command, args, workDir, nil, "", monitorID(options))
	durationMs := time.Since(startTime).Milliseconds()

	output := result.Stdout + result.Stderr

	// Check for JSON errors (from base)
	if errMsg := CheckForErrors(output); errMsg != "" {
		return &AIResult{
			Success:      false,
			Response:     "",
			InputTokens:  0,
			OutputTokens: 0,
			Error:        errMsg,
		}, nil
	}

	// Check for Copilot-specific errors (plain text)
	if copilotErr := checkCopilotErrors(output); copilotErr != "" {
		return &AIResult{
			Success:      false,
			Response:     "",
			InputTokens:  0,
			OutputTokens: 0,
			Error:        copilotErr,
		}, nil
	}

	// Parse Copilot output — extract response and token counts
	response, inputTokens, outputTokens := parseOutput(output)

	// If command failed with non-zero exit code, provide a meaningful error
	if result.ExitCode != 0 {
		return &AIResult{
			Success:      false,
			Response:     response,
			InputTokens:  inputTokens,
			OutputTokens: outputTokens,
			Error:        FormatCommandError(result.ExitCode, output),
		}, nil
	}

	// Always report the measured wall-clock duration. The previous `> 0` guard
	// dropped it for sub-millisecond runs — which never happens for real engine
	// calls, only for fast mocks (e.g. on the Linux CI runner).
	cost := fmt.Sprintf("duration:%d", durationMs)

	return &AIResult{
		Success:      true,
		Response:     response,
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
		Cost:         cost,
	}, nil
}

// ExecuteStreaming is not supported by CopilotEngine.
// Returns ErrStreamingNotSupported.
func (c *CopilotEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
	return nil, ErrStreamingNotSupported
}

// checkCopilotErrors checks for Copilot-specific errors in output.
//
// We are intentionally very conservative with error detection here.
// We don't have documentation on Copilot CLI's error response formats, exit codes,
// or error messages. The response content might contain strings like "network error",
// "error:", "rate limit", etc. as part of valid output (e.g., test results, error
// handling discussions, feedback about code). We only detect errors that we have
// actually observed in practice.
//
// Currently known error: Authentication errors (observed when not logged in)
func checkCopilotErrors(output string) string {
	trimmedLower := strings.ToLower(strings.TrimSpace(output))

	// Authentication errors — the only error format we've actually observed.
	// When not authenticated, Copilot CLI outputs a message starting with these phrases.
	if strings.HasPrefix(trimmedLower, "no authentication") ||
		strings.HasPrefix(trimmedLower, "not authenticated") ||
		strings.HasPrefix(trimmedLower, "authentication required") ||
		strings.HasPrefix(trimmedLower, "please authenticate") {
		return "GitHub Copilot CLI is not authenticated. Run 'copilot' and use '/login' to authenticate, or set COPILOT_GITHUB_TOKEN environment variable."
	}

	return ""
}

// parseTokenCount parses a token count string like "17.5k" or "73" into a number.
func parseTokenCount(s string) int {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return 0
	}

	if strings.HasSuffix(trimmed, "k") {
		val, err := strconv.ParseFloat(trimmed[:len(trimmed)-1], 64)
		if err != nil {
			return 0
		}
		return int(math.Round(val * 1000))
	}
	if strings.HasSuffix(trimmed, "m") {
		val, err := strconv.ParseFloat(trimmed[:len(trimmed)-1], 64)
		if err != nil {
			return 0
		}
		return int(math.Round(val * 1000000))
	}

	val, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0
	}
	return int(math.Round(val))
}

// parseTokenCounts extracts token counts from Copilot CLI output.
// Format: "model-name       17.5k in, 73 out, 11.8k cached (Est. 1 Premium request)"
func parseTokenCounts(output string) (inputTokens, outputTokens int) {
	match := tokenCountRe.FindStringSubmatch(output)
	if match != nil {
		inputTokens = parseTokenCount(match[1])
		outputTokens = parseTokenCount(match[2])
	}
	return inputTokens, outputTokens
}

// parseOutput extracts the meaningful response and token counts from Copilot CLI output.
func parseOutput(output string) (response string, inputTokens, outputTokens int) {
	// Extract token counts first
	inputTokens, outputTokens = parseTokenCounts(output)

	// Copilot CLI may output text responses.
	// Extract the meaningful response, filtering out control characters and prompts.
	lines := splitNonEmpty(output)

	// Filter out empty lines, CLI artifacts, and stats section
	var meaningfulLines []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// Interactive prompts
		if strings.HasPrefix(trimmed, "?") {
			continue
		}
		// Command prompts
		if strings.HasPrefix(trimmed, "❯") {
			continue
		}
		// Status messages
		if strings.Contains(trimmed, "Thinking...") || strings.Contains(trimmed, "Working on it...") {
			continue
		}
		// Stats section
		if strings.HasPrefix(trimmed, "Total usage") ||
			strings.HasPrefix(trimmed, "API time") ||
			strings.HasPrefix(trimmed, "Total session") ||
			strings.HasPrefix(trimmed, "Total code") ||
			strings.HasPrefix(trimmed, "Breakdown by") {
			continue
		}
		// Token count lines (model stats)
		if tokenLineRe.MatchString(trimmed) {
			continue
		}

		meaningfulLines = append(meaningfulLines, line)
	}

	response = strings.TrimSpace(strings.Join(meaningfulLines, "\n"))
	if response == "" {
		response = "Task completed"
	}

	return response, inputTokens, outputTokens
}
