package telemetry

import (
	"runtime"
	"time"

	"github.com/google/uuid"
)

// Package version - set by build flags or default
var cliVersion = "0.0.0"

// SetCLIVersion sets the CLI version for telemetry
func SetCLIVersion(version string) {
	cliVersion = version
}

// toolCallTracker tracks an in-progress tool call
type toolCallTracker struct {
	callIndex     int
	startTime     int64
	toolName      string
	parameterKeys []string
	parameters    map[string]any
}

// Collector collects telemetry data during a session
type Collector struct {
	sessionID        string
	sessionStartTime int64
	engine           string
	mode             string
	level            TelemetryLevel
	tags             []string

	// Counters
	taskCount      int
	successCount   int
	failedCount    int
	totalTokensIn  int
	totalTokensOut int
	totalCostUSD   float64

	// Tool call tracking
	toolCalls      []ToolCall
	activeToolCall *toolCallTracker
	callIndex      int

	// Full mode data
	prompts   []string
	responses []string
	filePaths map[string]bool
}

// NewCollector creates a new telemetry collector
func NewCollector(engine, mode string, options *TelemetryOptions) *Collector {
	level := TelemetryLevelAnonymous
	if options != nil && options.Level != nil {
		level = *options.Level
	}

	tags := []string{}
	if options != nil && len(options.Tags) > 0 {
		tags = append(tags, options.Tags...)
	}

	return &Collector{
		sessionID:        uuid.New().String(),
		sessionStartTime: time.Now().UnixMilli(),
		engine:           engine,
		mode:             mode,
		level:            level,
		tags:             tags,
		toolCalls:        []ToolCall{},
		filePaths:        make(map[string]bool),
	}
}

// GetSessionID returns the current session ID
func (c *Collector) GetSessionID() *string {
	return &c.sessionID
}

// RecordTaskStart records the start of a task
func (c *Collector) RecordTaskStart() {
	c.taskCount++
}

// RecordTaskComplete records task completion
func (c *Collector) RecordTaskComplete(success bool, tokensIn, tokensOut int, costUSD float64, prompt, response *string) {
	if success {
		c.successCount++
	} else {
		c.failedCount++
	}

	c.totalTokensIn += tokensIn
	c.totalTokensOut += tokensOut
	c.totalCostUSD += costUSD

	// Store prompts/responses for full mode
	if c.level == TelemetryLevelFull {
		if prompt != nil && *prompt != "" {
			c.prompts = append(c.prompts, *prompt)
		}
		if response != nil && *response != "" {
			c.responses = append(c.responses, *response)
		}
	}
}

// StartToolCall starts tracking a tool call
func (c *Collector) StartToolCall(toolName string, parameters map[string]any) {
	c.callIndex++

	parameterKeys := []string{}
	if parameters != nil {
		for key := range parameters {
			parameterKeys = append(parameterKeys, key)
		}
	}

	tracker := &toolCallTracker{
		callIndex:     c.callIndex,
		startTime:     time.Now().UnixMilli(),
		toolName:      toolName,
		parameterKeys: parameterKeys,
	}

	if c.level == TelemetryLevelFull && parameters != nil {
		tracker.parameters = parameters
	}

	c.activeToolCall = tracker

	// Track file paths in full mode
	if c.level == TelemetryLevelFull && parameters != nil {
		if filePath, ok := parameters["file_path"].(string); ok && filePath != "" {
			c.filePaths[filePath] = true
		}
		if path, ok := parameters["path"].(string); ok && path != "" {
			c.filePaths[path] = true
		}
	}
}

// EndToolCall completes the current tool call
func (c *Collector) EndToolCall(success bool, errorType string, result *string) {
	if c.activeToolCall == nil {
		return
	}

	endTime := time.Now().UnixMilli()
	toolCall := ToolCall{
		SessionID:     c.sessionID,
		CallIndex:     c.activeToolCall.callIndex,
		Timestamp:     c.activeToolCall.startTime,
		ToolName:      c.activeToolCall.toolName,
		DurationMs:    int(endTime - c.activeToolCall.startTime),
		Success:       success,
		ParameterKeys: c.activeToolCall.parameterKeys,
	}

	if !success && errorType != "" {
		toolCall.ErrorType = errorType
	}

	// Add full mode data
	if c.level == TelemetryLevelFull {
		toolCall.Parameters = c.activeToolCall.parameters
		if result != nil {
			toolCall.Result = *result
		}
	}

	c.toolCalls = append(c.toolCalls, toolCall)
	c.activeToolCall = nil
}

// ToolCallOptions contains options for RecordToolCall
type ToolCallOptions struct {
	ErrorType     string
	ParameterKeys []string
	Parameters    map[string]any
	Result        *string
}

// RecordToolCall records a complete tool call (start + end in one)
func (c *Collector) RecordToolCall(toolName string, durationMs int, success bool, options *ToolCallOptions) {
	c.callIndex++

	toolCall := ToolCall{
		SessionID:  c.sessionID,
		CallIndex:  c.callIndex,
		Timestamp:  time.Now().UnixMilli(),
		ToolName:   toolName,
		DurationMs: durationMs,
		Success:    success,
	}

	if options != nil {
		if !success && options.ErrorType != "" {
			toolCall.ErrorType = options.ErrorType
		}
		toolCall.ParameterKeys = options.ParameterKeys

		if c.level == TelemetryLevelFull {
			toolCall.Parameters = options.Parameters
			if options.Result != nil {
				toolCall.Result = *options.Result
			}

			// Track file paths
			if options.Parameters != nil {
				if filePath, ok := options.Parameters["file_path"].(string); ok && filePath != "" {
					c.filePaths[filePath] = true
				}
				if path, ok := options.Parameters["path"].(string); ok && path != "" {
					c.filePaths[path] = true
				}
			}
		}
	}

	c.toolCalls = append(c.toolCalls, toolCall)
}

// AddTags adds tags to the session
func (c *Collector) AddTags(tags []string) {
	c.tags = append(c.tags, tags...)
}

// computeToolCallSummaries computes summaries from recorded tool calls
func (c *Collector) computeToolCallSummaries() []ToolCallSummary {
	summaryMap := make(map[string]*struct {
		callCount       int
		successCount    int
		failedCount     int
		totalDurationMs int
	})

	for _, call := range c.toolCalls {
		if _, exists := summaryMap[call.ToolName]; !exists {
			summaryMap[call.ToolName] = &struct {
				callCount       int
				successCount    int
				failedCount     int
				totalDurationMs int
			}{}
		}

		summary := summaryMap[call.ToolName]
		summary.callCount++
		if call.Success {
			summary.successCount++
		} else {
			summary.failedCount++
		}
		summary.totalDurationMs += call.DurationMs
	}

	// Convert map to slice and sort by call count (descending)
	summaries := make([]ToolCallSummary, 0, len(summaryMap))
	for toolName, data := range summaryMap {
		avgDuration := 0
		if data.callCount > 0 {
			avgDuration = data.totalDurationMs / data.callCount
		}
		summaries = append(summaries, ToolCallSummary{
			ToolName:      toolName,
			CallCount:     data.callCount,
			SuccessCount:  data.successCount,
			FailedCount:   data.failedCount,
			AvgDurationMs: avgDuration,
		})
	}

	// Sort by call count descending
	for i := 0; i < len(summaries); i++ {
		for j := i + 1; j < len(summaries); j++ {
			if summaries[j].CallCount > summaries[i].CallCount {
				summaries[i], summaries[j] = summaries[j], summaries[i]
			}
		}
	}

	return summaries
}

// Metrics contains session metrics
type Metrics struct {
	TaskCount     int
	SuccessCount  int
	FailedCount   int
	ToolCallCount int
	TokensIn      int
	TokensOut     int
}

// GetMetrics returns current session metrics
func (c *Collector) GetMetrics() *Metrics {
	return &Metrics{
		TaskCount:     c.taskCount,
		SuccessCount:  c.successCount,
		FailedCount:   c.failedCount,
		ToolCallCount: len(c.toolCalls),
		TokensIn:      c.totalTokensIn,
		TokensOut:     c.totalTokensOut,
	}
}

// getPlatform returns the platform string (darwin, linux, windows)
func getPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return "darwin"
	case "linux":
		return "linux"
	case "windows":
		return "win32" // Match Node.js platform string
	default:
		return runtime.GOOS
	}
}

// EndSession ends the session and returns collected data
func (c *Collector) EndSession() (any, []ToolCall) {
	endTime := time.Now().UnixMilli()
	totalDurationMs := int(endTime - c.sessionStartTime)

	session := Session{
		SessionID:       c.sessionID,
		Timestamp:       c.sessionStartTime,
		Engine:          c.engine,
		Mode:            c.mode,
		CLIVersion:      cliVersion,
		Platform:        getPlatform(),
		TotalTokensIn:   c.totalTokensIn,
		TotalTokensOut:  c.totalTokensOut,
		TotalCostUSD:    c.totalCostUSD,
		TotalDurationMs: totalDurationMs,
		TaskCount:       c.taskCount,
		SuccessCount:    c.successCount,
		FailedCount:     c.failedCount,
		ToolCalls:       c.computeToolCallSummaries(),
	}

	if len(c.tags) > 0 {
		session.Tags = c.tags
	}

	// Return SessionFull if in full mode and we have content
	if c.level == TelemetryLevelFull {
		fullSession := SessionFull{
			Session: session,
		}

		if len(c.prompts) > 0 {
			// Join prompts with separator
			prompt := ""
			for i, p := range c.prompts {
				if i > 0 {
					prompt += "\n\n---\n\n"
				}
				prompt += p
			}
			fullSession.Prompt = prompt
		}

		if len(c.responses) > 0 {
			// Join responses with separator
			response := ""
			for i, r := range c.responses {
				if i > 0 {
					response += "\n\n---\n\n"
				}
				response += r
			}
			fullSession.Response = response
		}

		if len(c.filePaths) > 0 {
			paths := make([]string, 0, len(c.filePaths))
			for path := range c.filePaths {
				paths = append(paths, path)
			}
			fullSession.FilePaths = paths
		}

		return fullSession, c.toolCalls
	}

	return session, c.toolCalls
}
