// Package telemetry defines data models for collecting coding session metrics
// for eval datasets. Supports two privacy levels:
//   - anonymous: safe for external sharing (no content, just metrics)
//   - full: personal use only (includes prompts, responses, file paths)
package telemetry

// TelemetryLevel controls what data is collected.
type TelemetryLevel string

const (
	TelemetryLevelAnonymous TelemetryLevel = "anonymous"
	TelemetryLevelFull      TelemetryLevel = "full"
)

// ValidTelemetryLevel reports whether level is a supported telemetry level.
func ValidTelemetryLevel(level string) bool {
	return level == string(TelemetryLevelAnonymous) || level == string(TelemetryLevelFull)
}

// ExportFormat identifies a supported export format.
type ExportFormat string

const (
	ExportFormatDeepEval ExportFormat = "deepeval"
	ExportFormatOpenAI   ExportFormat = "openai"
	ExportFormatRaw      ExportFormat = "raw"
)

// ValidExportFormat reports whether format is a supported export format.
func ValidExportFormat(format string) bool {
	return format == string(ExportFormatDeepEval) ||
		format == string(ExportFormatOpenAI) ||
		format == string(ExportFormatRaw)
}

// RawExportEntryType identifies the kind of entry in a raw export.
type RawExportEntryType string

const (
	RawExportEntryTypeSession  RawExportEntryType = "session"
	RawExportEntryTypeToolCall RawExportEntryType = "tool_call"
)

// ToolCallSummary summarizes tool usage within a session.
type ToolCallSummary struct {
	ToolName      string `json:"toolName"`
	CallCount     int    `json:"callCount"`
	SuccessCount  int    `json:"successCount"`
	FailedCount   int    `json:"failedCount"`
	AvgDurationMs int    `json:"avgDurationMs"`
}

// Session is the base session record, always collected.
type Session struct {
	SessionID  string `json:"sessionId"` // UUID
	Timestamp  int64  `json:"timestamp"` // Unix ms
	Engine     string `json:"engine"`    // claude, opencode, cursor, etc.
	Mode       string `json:"mode"`      // sequential, parallel, single
	CLIVersion string `json:"cliVersion"`
	Platform   string `json:"platform"` // darwin, linux, win32

	// Aggregates
	TotalTokensIn   int     `json:"totalTokensIn"`
	TotalTokensOut  int     `json:"totalTokensOut"`
	TotalCostUSD    float64 `json:"totalCostUSD,omitempty"`
	TotalDurationMs int     `json:"totalDurationMs"`
	TaskCount       int     `json:"taskCount"`
	SuccessCount    int     `json:"successCount"`
	FailedCount     int     `json:"failedCount"`

	// Tool usage summary
	ToolCalls []ToolCallSummary `json:"toolCalls"`

	// Optional user-provided tags for evals.
	Tags []string `json:"tags,omitempty"`
}

// SessionFull extends Session with content data (full mode only).
type SessionFull struct {
	Session
	Prompt    string   `json:"prompt,omitempty"`    // User's task prompt
	Response  string   `json:"response,omitempty"`  // Final AI response
	FilePaths []string `json:"filePaths,omitempty"` // Files touched
}

// ToolCall records an individual tool invocation.
type ToolCall struct {
	SessionID  string `json:"sessionId"`
	CallIndex  int    `json:"callIndex"` // Order in session
	Timestamp  int64  `json:"timestamp"`
	ToolName   string `json:"toolName"` // Read, Edit, Bash, Grep, etc.
	DurationMs int    `json:"durationMs"`
	Success    bool   `json:"success"`
	ErrorType  string `json:"errorType,omitempty"` // timeout, permission, exit_code, etc.

	// Anonymous mode: parameter keys only (no values).
	ParameterKeys []string `json:"parameterKeys,omitempty"`

	// Full mode only.
	Parameters map[string]any `json:"parameters,omitempty"` // Actual tool parameters
	Result     string         `json:"result,omitempty"`     // Tool output
}

// TelemetryConfig holds telemetry configuration.
type TelemetryConfig struct {
	Enabled   bool           `json:"enabled"`
	Level     TelemetryLevel `json:"level"`
	OutputDir string         `json:"outputDir"`
}

// TelemetryOptions holds runtime telemetry options (from CLI flags).
type TelemetryOptions struct {
	Enabled   *bool           `json:"enabled,omitempty"`
	Level     *TelemetryLevel `json:"level,omitempty"`
	OutputDir string          `json:"outputDir,omitempty"`
	Tags      []string        `json:"tags,omitempty"`
}

// DeepEvalMetadata holds metadata within a DeepEval test case.
type DeepEvalMetadata struct {
	SessionID  string `json:"session_id"`
	Engine     string `json:"engine"`
	TokensIn   int    `json:"tokens_in"`
	TokensOut  int    `json:"tokens_out"`
	Success    bool   `json:"success"`
	DurationMs int    `json:"duration_ms"`
}

// DeepEvalTestCase represents a single test case in DeepEval format.
type DeepEvalTestCase struct {
	Input        string           `json:"input"`
	ActualOutput string           `json:"actual_output"`
	Context      []string         `json:"context"`
	Tools        []string         `json:"tools"`
	Metadata     DeepEvalMetadata `json:"metadata"`
}

// DeepEvalExport holds a collection of DeepEval test cases.
type DeepEvalExport struct {
	TestCases []DeepEvalTestCase `json:"test_cases"`
}

// OpenAIEvalsMessage represents a single message in OpenAI Evals format.
type OpenAIEvalsMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// OpenAIEvalsMetadata holds metadata for an OpenAI Evals entry.
type OpenAIEvalsMetadata struct {
	SessionID  string   `json:"session_id"`
	Engine     string   `json:"engine"`
	Mode       string   `json:"mode"`
	ToolsUsed  []string `json:"tools_used"`
	TokensIn   int      `json:"tokens_in"`
	TokensOut  int      `json:"tokens_out"`
	Success    bool     `json:"success"`
	DurationMs int      `json:"duration_ms"`
	TaskCount  int      `json:"task_count"`
	Platform   string   `json:"platform"`
}

// OpenAIEvalsEntry represents a single JSONL entry in OpenAI Evals format.
type OpenAIEvalsEntry struct {
	Metadata OpenAIEvalsMetadata  `json:"metadata"`
	Input    []OpenAIEvalsMessage `json:"input,omitempty"` // Full mode only
	Ideal    string               `json:"ideal,omitempty"` // Full mode only
}

// RawExportEntry wraps a session or tool call for raw export.
type RawExportEntry struct {
	Type RawExportEntryType `json:"type"` // "session" or "tool_call"
	Data any                `json:"data"` // Session, SessionFull, or ToolCall
}

// TelemetryWebhookSessionData holds session data in webhook payload
type TelemetryWebhookSessionData struct {
	SessionID       string            `json:"sessionId"`
	Engine          string            `json:"engine"`
	Mode            string            `json:"mode"`
	CLIVersion      string            `json:"cliVersion"`
	Platform        string            `json:"platform"`
	TotalTokensIn   int               `json:"totalTokensIn"`
	TotalTokensOut  int               `json:"totalTokensOut"`
	TotalDurationMs int               `json:"totalDurationMs"`
	TaskCount       int               `json:"taskCount"`
	SuccessCount    int               `json:"successCount"`
	FailedCount     int               `json:"failedCount"`
	ToolCalls       []ToolCallSummary `json:"toolCalls"`
	Tags            []string          `json:"tags,omitempty"`
}

// TelemetryWebhookDetails holds full mode data in webhook payload
type TelemetryWebhookDetails struct {
	Prompt    string   `json:"prompt,omitempty"`
	Response  string   `json:"response,omitempty"`
	FilePaths []string `json:"filePaths,omitempty"`
}

// TelemetryWebhookPayload is the payload sent to telemetry webhooks
type TelemetryWebhookPayload struct {
	Event     string                      `json:"event"`
	Version   string                      `json:"version"`
	Timestamp string                      `json:"timestamp"`
	Session   TelemetryWebhookSessionData `json:"session"`
	Details   *TelemetryWebhookDetails    `json:"details,omitempty"`
}
