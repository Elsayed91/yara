package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// taskCompletedPrefixRe matches the "Task completed successfully." prefix
// that Codex prepends to the last message file content.
var taskCompletedPrefixRe = regexp.MustCompile(`(?i)^Task completed successfully\.\s*`)

// CodexEngine implements the OpenAI Codex CLI AI engine adapter.
//
// Codex writes its final response to a temporary file via --output-last-message.
// Token counts are not exposed by Codex, so they are always zero.
//
// Note: ExecuteStreaming is intentionally not implemented for Codex
// because it does not emit stream-json output.
type CodexEngine struct {
	BaseEngine
}

// NewCodexEngine creates a new OpenAI Codex CLI engine instance.
func NewCodexEngine() *CodexEngine {
	return &CodexEngine{
		BaseEngine: BaseEngine{
			EngineName: "Codex",
			Command:    "codex",
		},
	}
}

// buildArgs constructs the CLI arguments for a Codex CLI invocation.
// Returns the args slice and optional stdin content (used on Windows).
func (c *CodexEngine) buildArgs(prompt string, lastMessageFile string, options *EngineOptions) (args []string, stdinContent string) {
	args = []string{"exec", "--full-auto", "--json", "--output-last-message", lastMessageFile}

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

// readLastMessage reads the Codex last-message file, strips the
// "Task completed successfully." prefix, and removes the file.
func readLastMessage(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	// Clean up the temp file
	os.Remove(path)

	response := taskCompletedPrefixRe.ReplaceAllString(string(data), "")
	return strings.TrimSpace(response)
}

// Execute runs a prompt through the Codex CLI and returns the result.
func (c *CodexEngine) Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error) {
	// Codex uses a separate file for the last message
	lastMessageFile := filepath.Join(workDir, fmt.Sprintf(".codex-last-message-%d-%d.txt", os.Getpid(), uniqueCounter()))

	args, stdinContent := c.buildArgs(prompt, lastMessageFile, options)

	result := ExecCommand(c.Command, args, workDir, nil, stdinContent, monitorID(options))

	// Ensure cleanup of temp file
	defer os.Remove(lastMessageFile)

	output := result.Stdout + result.Stderr

	// Read the last message from the file
	response := readLastMessage(lastMessageFile)

	// Check for errors in output (JSON "type":"error" format)
	if strings.Contains(output, `"type":"error"`) {
		errorMatch := regexp.MustCompile(`"message":"([^"]+)"`).FindStringSubmatch(output)
		errMsg := "Unknown error"
		if len(errorMatch) > 1 {
			errMsg = errorMatch[1]
		}
		return &AIResult{
			Success: false,
			Error:   errMsg,
		}, nil
	}

	// If command failed with non-zero exit code, provide a meaningful error
	if result.ExitCode != 0 {
		if response == "" {
			response = "Task completed"
		}
		return &AIResult{
			Success:  false,
			Response: response,
			Error:    FormatCommandError(result.ExitCode, output),
		}, nil
	}

	if response == "" {
		response = "Task completed"
	}

	return &AIResult{
		Success:  true,
		Response: response,
	}, nil
}

// ExecuteStreaming is not supported by CodexEngine.
// Returns ErrStreamingNotSupported.
func (c *CodexEngine) ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error) {
	return nil, ErrStreamingNotSupported
}

// uniqueCounter returns a monotonically increasing counter value
// to create unique temp file names within the same process.
var uniqueCounter = func() func() int64 {
	var counter int64
	return func() int64 {
		counter++
		return counter
	}
}()
