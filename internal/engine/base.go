package engine

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"log/slog"

	"github.com/Elsayed91/yara/internal/signals"
)

// ExecResult holds the result of a subprocess execution.
type ExecResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// StreamJsonResult holds parsed result from stream-json NDJSON output.
type StreamJsonResult struct {
	Response     string
	InputTokens  int
	OutputTokens int
}

// LineCallback is called for each non-empty line of streaming output.
type LineCallback func(line string)

// processRegistry tracks running child processes for cleanup on signal
var (
	processRegistryMu sync.Mutex
	runningProcesses  = make(map[*exec.Cmd]struct{})
)

// registerProcess adds a process to the global registry
func registerProcess(cmd *exec.Cmd) {
	processRegistryMu.Lock()
	defer processRegistryMu.Unlock()
	runningProcesses[cmd] = struct{}{}
}

// unregisterProcess removes a process from the global registry
func unregisterProcess(cmd *exec.Cmd) {
	processRegistryMu.Lock()
	defer processRegistryMu.Unlock()
	delete(runningProcesses, cmd)
}

// KillAllProcesses kills all tracked child processes (called on signal)
func KillAllProcesses() {
	processRegistryMu.Lock()
	defer processRegistryMu.Unlock()

	for cmd := range runningProcesses {
		if cmd.Process != nil {
			// Kill the entire process group (negative PID)
			// This ensures child processes spawned by the AI engine are also killed
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
	// Clear the registry
	runningProcesses = make(map[*exec.Cmd]struct{})
}

// BaseEngine provides shared functionality for AI engine implementations.
// Concrete engines embed this struct to get Name(), CLICommand(), and IsAvailable().
type BaseEngine struct {
	EngineName string
	Command    string
}

// Name returns the display name of the engine.
func (b *BaseEngine) Name() string {
	return b.EngineName
}

// CLICommand returns the CLI command to invoke.
func (b *BaseEngine) CLICommand() string {
	return b.Command
}

// IsAvailable checks if the engine CLI binary exists in PATH.
func (b *BaseEngine) IsAvailable() (bool, error) {
	return CommandExists(b.Command), nil
}

// CommandExists checks if a command is available in PATH.
func CommandExists(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

// ExecCommand executes a command and returns stdout, stderr, and exit code.
// Always returns a result; spawn errors are folded into stderr (matches TS reference).
// monitorAgentID, when non-empty, writes combined output to the monitor JSONL file.
func ExecCommand(
	command string,
	args []string,
	workDir string,
	env map[string]string,
	stdinContent string,
	monitorAgentID string,
) *ExecResult {
	// Use global signal context for cancellation
	ctx := signals.Context()

	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Dir = workDir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), mapToEnvSlice(env)...)
	}

	// Set up process group so we can kill child processes too
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 5 * time.Second

	if stdinContent != "" {
		cmd.Stdin = strings.NewReader(stdinContent)
	}

	var stdoutBuf, stderrBuf strings.Builder
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	// Register the process for signal handling
	registerProcess(cmd)
	defer unregisterProcess(cmd)

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		// Check if context was cancelled (signal received)
		if ctx.Err() != nil {
			result := &ExecResult{
				Stdout:   stdoutBuf.String(),
				Stderr:   stderrBuf.String() + "\nProcess interrupted",
				ExitCode: 130, // Standard exit code for SIGINT
			}

			return result
		}

		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			// Spawn error — fold into stderr like the TS reference
			result := &ExecResult{
				Stdout:   stdoutBuf.String(),
				Stderr:   stderrBuf.String() + "\nSpawn error: " + err.Error(),
				ExitCode: 1,
			}

			return result
		}
	}

	result := &ExecResult{
		Stdout:   stdoutBuf.String(),
		Stderr:   stderrBuf.String(),
		ExitCode: exitCode,
	}
	return result
}

// ExecCommandStreaming executes a command and calls onLine for each non-empty
// line of combined stdout/stderr as they arrive. Returns the process exit code.
// Spawn errors are reported via onLine (matches TS reference).
// monitorAgentID, when non-empty, appends each line to the monitor JSONL file.
// IdleTimeout is the duration after which a streaming engine process is killed
// if it produces no output. Set via profile.idle_timeout (seconds).
// Zero means use the default (15 minutes). Negative means no timeout.
var IdleTimeout = 15 * time.Minute

// MaxTaskDuration is the maximum wall-clock time a single engine invocation may
// run. When exceeded the process is killed regardless of activity. Set via
// profile.max_task_duration (seconds). Zero means no limit (default).
var MaxTaskDuration time.Duration

// ResultGracePeriod is how long to wait after seeing a stream-json result line
// before killing the process. Engines should exit on their own shortly after
// producing the result; this is a safety net for when they don't.
var ResultGracePeriod = 30 * time.Second

func ExecCommandStreaming(
	command string,
	args []string,
	workDir string,
	onLine LineCallback,
	env map[string]string,
	stdinContent string,
	monitorAgentID string,
) int {
	// Use global signal context for cancellation
	ctx := signals.Context()

	// Wrap onLine to forward streaming lines to dashboard callback.
	wrappedOnLine := onLine
	if monitorAgentID != "" {
		wrappedOnLine = func(line string) {
			notifyStreamLine(monitorAgentID, line)
			onLine(line)
		}
	}

	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Dir = workDir

	// Set up process group so we can kill child processes too
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	// Kill the entire process group (not just the direct child) on context cancel.
	// Without this, Claude's child processes (MCP servers, tool subprocesses) survive.
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	// Give pipe readers time to drain after kill before forcibly closing them.
	// Prevents cmd.Wait() from blocking forever on orphaned grandchild stdout.
	cmd.WaitDelay = 5 * time.Second

	if len(env) > 0 {
		cmd.Env = append(os.Environ(), mapToEnvSlice(env)...)
	}

	// Own the output pipes via os.Pipe rather than cmd.StdoutPipe/StderrPipe:
	// cmd.Wait() closes the pipes returned by those helpers as soon as the
	// process exits, which races the scanners below and can drop buffered
	// output (it manifests as empty streams on Linux, where the timing differs
	// from macOS). With pipes we own, Wait never touches them — the child holds
	// the write ends and the readers see EOF once it (and its process group)
	// exit.
	outR, outW, err := os.Pipe()
	if err != nil {
		wrappedOnLine("Spawn error: " + err.Error())
		return 1
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = outR.Close()
		_ = outW.Close()
		wrappedOnLine("Spawn error: " + err.Error())
		return 1
	}
	cmd.Stdout = outW
	cmd.Stderr = errW

	if stdinContent != "" {
		stdinPipe, err := cmd.StdinPipe()
		if err != nil {
			wrappedOnLine("Spawn error: " + err.Error())
			return 1
		}
		go func() {
			defer func() { _ = stdinPipe.Close() }()
			_, _ = io.WriteString(stdinPipe, stdinContent)
		}()
	}

	// Register the process for signal handling
	registerProcess(cmd)
	defer unregisterProcess(cmd)

	if err := cmd.Start(); err != nil {
		_ = outW.Close()
		_ = errW.Close()
		_ = outR.Close()
		_ = errR.Close()
		wrappedOnLine("Spawn error: " + err.Error())
		return 1
	}

	// Close our copies of the write ends; the child (and any descendants in its
	// process group) hold their own. The readers see EOF once those exit.
	_ = outW.Close()
	_ = errW.Close()

	// Serialize onLine calls — Go has real concurrency unlike JS's single-threaded
	// event loop, so we must protect the callback from concurrent goroutine access.
	var mu sync.Mutex
	var lastActivity sync.Mutex
	lastActivityTime := time.Now()
	updateActivity := func() {
		lastActivity.Lock()
		lastActivityTime = time.Now()
		lastActivity.Unlock()
	}

	// resultSeen is set when a stream-json {"type":"result"} line is detected,
	// signaling that the engine has finished its work. If the process doesn't
	// exit within ResultGracePeriod, the process group is killed.
	var resultSeen atomic.Bool
	var resultTime atomic.Int64

	safeOnLine := func(line string) {
		updateActivity()
		mu.Lock()
		defer mu.Unlock()
		wrappedOnLine(line)
		if !resultSeen.Load() && isResultLine(line) {
			resultSeen.Store(true)
			resultTime.Store(time.Now().UnixNano())
		}
	}

	// Read stdout and stderr lines in parallel
	done := make(chan struct{}, 2)
	readLines := func(r io.Reader) {
		defer func() { done <- struct{}{} }()
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.TrimSpace(line) != "" {
				safeOnLine(line)
			}
		}
		// If the scanner stopped due to an error (e.g. a line over the buffer
		// limit), the pipe still has the child's remaining output sitting in
		// it. Keep draining to EOF so the child can finish writing and exit;
		// otherwise it blocks forever on a full pipe and cmd.Wait() hangs
		// until the idle timeout kills it.
		if err := scanner.Err(); err != nil {
			slog.Warn("engine output line exceeded buffer limit or scan failed", "error", err)
			_, _ = io.Copy(io.Discard, r)
		}
	}

	go readLines(outR)
	go readLines(errR)

	// Watchdog: kill the process on idle timeout, max wall-clock duration,
	// or if it lingers after producing a result line.
	var idleKilled atomic.Bool
	var durationKilled atomic.Bool
	var resultKilled atomic.Bool
	stopWatchdog := make(chan struct{})
	startTime := time.Now()
	if IdleTimeout > 0 || MaxTaskDuration > 0 {
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					// Check wall-clock duration first
					if MaxTaskDuration > 0 && time.Since(startTime) > MaxTaskDuration {
						elapsed := time.Since(startTime).Round(time.Second)
						slog.Error("engine max task duration exceeded", "error", fmt.Errorf("running for %s (limit %s)", elapsed, MaxTaskDuration), "command", command, "pid", cmd.Process.Pid)
						safeOnLine(fmt.Sprintf("[yara] engine running for %s — exceeded max_task_duration of %s, killing process", elapsed, MaxTaskDuration))
						durationKilled.Store(true)
						if cmd.Process != nil {
							_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
						}
						return
					}
					// Check if process lingers after result line
					if resultSeen.Load() {
						rt := time.Unix(0, resultTime.Load())
						if time.Since(rt) > ResultGracePeriod {
							slog.Warn("engine still alive after result line", "grace", ResultGracePeriod, "command", command, "pid", cmd.Process.Pid)
							resultKilled.Store(true)
							if cmd.Process != nil {
								_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
							}
							return
						}
					}
					// Check idle timeout
					if IdleTimeout > 0 {
						lastActivity.Lock()
						idle := time.Since(lastActivityTime)
						lastActivity.Unlock()
						if idle > IdleTimeout {
							slog.Error("engine idle watchdog triggered", "error", fmt.Errorf("no output for %s", idle.Round(time.Second)), "command", command, "pid", cmd.Process.Pid)
							safeOnLine(fmt.Sprintf("[yara] engine idle for %s with no output — killing stuck process", idle.Round(time.Second)))
							idleKilled.Store(true)
							if cmd.Process != nil {
								_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
							}
							return
						}
					}
				case <-stopWatchdog:
					return
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	// Wait for the main process, then reap its process group BEFORE draining the
	// readers. Child processes (MCP servers, tool subprocesses) can inherit the
	// pipe write ends and outlive the main process; killing the group makes them
	// release those ends so the readers see EOF instead of blocking forever. For
	// a clean exit the group is already empty and cleanupProcessGroup is a no-op.
	var waitErr error
	waitDone := make(chan struct{})
	go func() {
		waitErr = cmd.Wait()
		close(waitDone)
	}()

	<-waitDone
	cleanupProcessGroup(cmd)
	<-done
	<-done

	close(stopWatchdog)

	if waitErr != nil {
		if ctx.Err() != nil {
			return 130
		}
		if idleKilled.Load() || durationKilled.Load() {
			return 124
		}
		// Process killed after result line — work was completed successfully,
		// the process just didn't exit on its own. Treat as success (exit 0).
		if resultKilled.Load() {
			cleanupProcessGroup(cmd)
			return 0
		}
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		return 1
	}
	return 0
}

// cleanupProcessGroup sends SIGTERM then SIGKILL to any surviving members of
// the process group that was created for the engine subprocess. This catches
// orphaned MCP servers, language servers, and tool processes that Claude spawned
// but didn't clean up on exit.
func cleanupProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	pgid := cmd.Process.Pid
	if err := syscall.Kill(-pgid, syscall.SIGTERM); err != nil {
		return
	}
	slog.Debug("sent SIGTERM to process group", "pgid", pgid)
	time.Sleep(500 * time.Millisecond)
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err == nil {
		slog.Debug("sent SIGKILL to remaining processes", "pgid", pgid)
	}
}

// ParseStreamJsonResult parses stream-json NDJSON output for the result message
// and token usage (Claude/Qwen format). The last "result" type line wins.
func ParseStreamJsonResult(output string) StreamJsonResult {
	lines := splitNonEmpty(output)
	var result StreamJsonResult

	for _, line := range lines {
		var parsed map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue
		}

		var typeStr string
		if raw, ok := parsed["type"]; ok {
			_ = json.Unmarshal(raw, &typeStr)
		}
		if typeStr != "result" {
			continue
		}

		// Always reset tokens on a result line (TS: `inputTokens = parsed.usage?.input_tokens || 0`)
		result.InputTokens = 0
		result.OutputTokens = 0

		// Extract result text
		var resultText string
		if raw, ok := parsed["result"]; ok {
			_ = json.Unmarshal(raw, &resultText)
		}
		if resultText != "" {
			result.Response = resultText
		} else {
			result.Response = "Task completed"
		}

		// Extract usage
		if raw, ok := parsed["usage"]; ok {
			var usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			}
			if json.Unmarshal(raw, &usage) == nil {
				result.InputTokens = usage.InputTokens
				result.OutputTokens = usage.OutputTokens
			}
		}
	}

	if result.Response == "" {
		result.Response = "Task completed"
	}
	return result
}

// CheckForErrors checks stream-json output for error events.
// Returns the error message if found, or empty string if no errors.
func CheckForErrors(output string) string {
	lines := splitNonEmpty(output)

	for _, line := range lines {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue
		}

		typeStr, _ := parsed["type"].(string)

		// Provider failures arrive either as a dedicated "error" event or as a
		// "result" line flagged is_error:true (e.g. "Claude AI usage limit
		// reached"). The result variant carries its message in the "result"
		// field; surfacing it lets the quota/retry classifiers match instead of
		// the message being lost behind a generic exit-code error.
		switch typeStr {
		case "error":
			// Try parsed.error.message
			if errObj, ok := parsed["error"].(map[string]any); ok {
				if msg, ok := errObj["message"].(string); ok && msg != "" {
					return msg
				}
			}
			// Try parsed.message
			if msg, ok := parsed["message"].(string); ok && msg != "" {
				return msg
			}
			return "Unknown error"
		case "result":
			if isErr, _ := parsed["is_error"].(bool); !isErr {
				continue
			}
			if msg, ok := parsed["result"].(string); ok && msg != "" {
				return msg
			}
			if sub, ok := parsed["subtype"].(string); ok && sub != "" {
				return sub
			}
			return "Unknown error"
		}
	}

	return ""
}

// ExtractAuthenticationError extracts auth error messages from stream-json output.
// Looks for error-type messages with authentication-related keywords.
// Returns the clean error message if found, or empty string otherwise.
func ExtractAuthenticationError(output string) string {
	lines := splitNonEmpty(output)

	for _, line := range lines {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue
		}

		// Check if this is any kind of error response
		isError := false
		if typeStr, ok := parsed["type"].(string); ok && typeStr == "error" {
			isError = true
		}
		if isErr, ok := parsed["is_error"].(bool); ok && isErr {
			isError = true
		}
		if errStr, ok := parsed["error"].(string); ok && errStr == "authentication_failed" {
			isError = true
		}

		if !isError {
			continue
		}

		// Extract message from content array (assistant type) or standard fields
		var message string

		// Try parsed.message.content array
		if msgObj, ok := parsed["message"].(map[string]any); ok {
			if content, ok := msgObj["content"].([]any); ok {
				for _, item := range content {
					if itemMap, ok := item.(map[string]any); ok {
						itemType, _ := itemMap["type"].(string)
						text, _ := itemMap["text"].(string)
						if itemType == "text" && text != "" {
							message = text
							break
						}
					}
				}
			}
		}

		if message == "" {
			if s, ok := parsed["result"].(string); ok && s != "" {
				message = s
			}
		}
		if message == "" {
			if errObj, ok := parsed["error"].(map[string]any); ok {
				if s, ok := errObj["message"].(string); ok && s != "" {
					message = s
				}
			}
		}
		if message == "" {
			if s, ok := parsed["message"].(string); ok && s != "" {
				message = s
			}
		}

		if message != "" && isAuthenticationMessage(strings.ToLower(message)) {
			return message
		}
	}

	return ""
}

// FormatCommandError formats a command failure with useful output context.
// If the output contains an authentication error, returns just that error message.
func FormatCommandError(exitCode int, output string) string {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return fmt.Sprintf("Command failed with exit code %d", exitCode)
	}

	// Check for authentication errors first
	if authError := ExtractAuthenticationError(output); authError != "" {
		return authError
	}

	// For stream-json output, extract a concise summary
	lines := splitNonEmpty(trimmed)
	hasStreamJson := false
	for _, l := range lines {
		if strings.HasPrefix(l, "{") && strings.Contains(l, `"type"`) {
			hasStreamJson = true
			break
		}
	}

	if hasStreamJson {
		// Try to find the last error or result message
		for i := len(lines) - 1; i >= 0; i-- {
			var parsed map[string]any
			if err := json.Unmarshal([]byte(lines[i]), &parsed); err != nil {
				continue
			}
			typeStr, _ := parsed["type"].(string)
			if typeStr == "error" {
				msg := ""
				if errObj, ok := parsed["error"].(map[string]any); ok {
					msg, _ = errObj["message"].(string)
				}
				if msg == "" {
					msg, _ = parsed["message"].(string)
				}
				if msg == "" {
					msg = "Unknown error"
				}
				return fmt.Sprintf("Command failed with exit code %d: %s", exitCode, msg)
			}
			if typeStr == "result" {
				if s, ok := parsed["result"].(string); ok && s != "" {
					// Preserve the result text — provider messages like
					// "Claude AI usage limit reached" live here and the
					// quota/retry classifiers depend on seeing them.
					return fmt.Sprintf("Command failed with exit code %d: %s", exitCode, s)
				}
			}
		}
		// No structured error/result found — fall through to plain-text handling
		// so provider messages printed outside the stream-json envelope
		// (e.g. "You've hit your limit") survive into the error, which the
		// quota/retryable classifiers depend on.
		var plain []string
		for _, l := range lines {
			if strings.HasPrefix(strings.TrimSpace(l), "{") {
				continue
			}
			plain = append(plain, l)
		}
		if len(plain) == 0 {
			return fmt.Sprintf("Command failed with exit code %d", exitCode)
		}
		if len(plain) > 5 {
			plain = plain[len(plain)-5:]
		}
		return fmt.Sprintf("Command failed with exit code %d. Output:\n%s", exitCode, strings.Join(plain, "\n"))
	}

	// Plain text — show last 5 lines
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	snippet := strings.Join(lines, "\n")
	return fmt.Sprintf("Command failed with exit code %d. Output:\n%s", exitCode, snippet)
}

// DetectStepFromOutput detects the current step from a JSON output line.
// Returns a step name like "Reading code", "Implementing", etc., or empty string.
func DetectStepFromOutput(line string) string {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "{") {
		return ""
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return ""
	}

	// Extract specific fields for pattern matching
	toolName := strings.ToLower(firstString(parsed, "tool", "name", "tool_name"))
	command := strings.ToLower(stringVal(parsed, "command"))
	filePath := strings.ToLower(firstString(parsed, "file_path", "filePath", "path"))
	description := strings.ToLower(stringVal(parsed, "description"))

	isReadOp := toolName == "read" || toolName == "glob" || toolName == "grep"
	isWriteOp := toolName == "write" || toolName == "edit"

	if isReadOp {
		return "Reading code"
	}

	if strings.Contains(command, "git commit") || strings.Contains(description, "git commit") {
		return "Committing"
	}
	if strings.Contains(command, "git add") || strings.Contains(description, "git add") {
		return "Staging"
	}

	if strings.Contains(command, "lint") || strings.Contains(command, "eslint") ||
		strings.Contains(command, "biome") || strings.Contains(command, "prettier") {
		return "Linting"
	}

	if strings.Contains(command, "vitest") || strings.Contains(command, "jest") ||
		strings.Contains(command, "bun test") || strings.Contains(command, "npm test") ||
		strings.Contains(command, "pytest") || strings.Contains(command, "go test") {
		return "Testing"
	}

	if isWriteOp && isTestFile(filePath) {
		return "Writing tests"
	}

	if isWriteOp {
		return "Implementing"
	}

	return ""
}

// isResultLine checks if a stream-json line is a result event, signaling that
// the engine has finished its work.
func isResultLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	return strings.Contains(trimmed, `"type":"result"`) ||
		strings.Contains(trimmed, `"type": "result"`)
}

// --- Error classification ---

// quotaPatterns match provider-side quota/rate-limit conditions that clear on
// their own once the provider's reset window elapses. Kept as a strict subset
// of retryablePatterns so transient errors (network, timeout, overloaded) keep
// their bounded retry behavior.
var quotaPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)rate limit`),
	regexp.MustCompile(`(?i)rate_limit`),
	regexp.MustCompile(`(?i)hit your limit`),
	regexp.MustCompile(`(?i)usage limit`),
	regexp.MustCompile(`(?i)quota`),
	regexp.MustCompile(`(?i)too many requests`),
	regexp.MustCompile(`429`),
}

var retryablePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)rate limit`),
	regexp.MustCompile(`(?i)rate_limit`),
	regexp.MustCompile(`(?i)hit your limit`),
	regexp.MustCompile(`(?i)usage limit`),
	regexp.MustCompile(`(?i)quota`),
	regexp.MustCompile(`(?i)too many requests`),
	regexp.MustCompile(`429`),
	regexp.MustCompile(`(?i)timeout`),
	regexp.MustCompile(`(?i)network`),
	regexp.MustCompile(`(?i)connection`),
	regexp.MustCompile(`ECONNRESET`),
	regexp.MustCompile(`ETIMEDOUT`),
	regexp.MustCompile(`ENOTFOUND`),
	regexp.MustCompile(`(?i)overloaded`),
	regexp.MustCompile(`(?i)idle.*killing stuck process`),
	regexp.MustCompile(`(?i)exceeded max_task_duration`),
	regexp.MustCompile(`exit code 124`),
}

var fatalPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)not authenticated`),
	regexp.MustCompile(`(?i)no authentication`),
	regexp.MustCompile(`(?i)authentication failed`),
	regexp.MustCompile(`(?i)invalid.*token`),
	regexp.MustCompile(`(?i)invalid.*api.?key`),
	regexp.MustCompile(`(?i)unauthorized`),
	regexp.MustCompile(`(?i)\b401\b`),
	regexp.MustCompile(`(?i)\b403\b`),
	regexp.MustCompile(`(?i)command not found`),
	regexp.MustCompile(`(?i)not installed`),
	regexp.MustCompile(`(?i)is not recognized`),
}

// IsRetryableError checks if an error message indicates a retryable condition
// (rate limit, network error, timeout, etc.).
func IsRetryableError(errMsg string) bool {
	for _, p := range retryablePatterns {
		if p.MatchString(errMsg) {
			return true
		}
	}
	return false
}

// IsQuotaError checks if an error message indicates a provider quota or
// rate-limit condition that will clear once the reset window elapses.
// Strict subset of IsRetryableError — excludes transient network/timeout
// errors so callers can apply unbounded waits only to quota exhaustion.
func IsQuotaError(errMsg string) bool {
	for _, p := range quotaPatterns {
		if p.MatchString(errMsg) {
			return true
		}
	}
	return false
}

// IsFatalError checks if an error message indicates a fatal condition that should
// abort all remaining tasks (authentication failure, missing CLI, etc.).
func IsFatalError(errMsg string) bool {
	for _, p := range fatalPatterns {
		if p.MatchString(errMsg) {
			return true
		}
	}
	return false
}

// --- Internal helpers ---

// isAuthenticationMessage checks if a lowercased message contains auth-related keywords.
func isAuthenticationMessage(messageLower string) bool {
	return strings.Contains(messageLower, "invalid api key") ||
		strings.Contains(messageLower, "authentication") ||
		strings.Contains(messageLower, "not authenticated") ||
		strings.Contains(messageLower, "unauthorized") ||
		strings.Contains(messageLower, "/login")
}

// isTestFile checks if a file path looks like a test file.
func isTestFile(filePath string) bool {
	lower := strings.ToLower(filePath)
	return strings.Contains(lower, ".test.") ||
		strings.Contains(lower, ".spec.") ||
		strings.Contains(lower, "__tests__") ||
		strings.Contains(lower, "_test.go")
}

// splitNonEmpty splits a string by newlines and removes empty entries.
func splitNonEmpty(s string) []string {
	var result []string
	for _, line := range strings.Split(s, "\n") {
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}

// mapToEnvSlice converts a map to a slice of KEY=VALUE strings.
func mapToEnvSlice(env map[string]string) []string {
	result := make([]string, 0, len(env))
	for k, v := range env {
		result = append(result, k+"="+v)
	}
	return result
}

// firstString returns the first non-empty string value from the map for the given keys.
func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// stringVal returns the string value for a key, or empty string if not found.
func stringVal(m map[string]any, key string) string {
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

// monitorID safely extracts MonitorAgentID from options, returning "" for nil options.
func monitorID(options *EngineOptions) string {
	if options != nil {
		return options.MonitorAgentID
	}
	return ""
}
