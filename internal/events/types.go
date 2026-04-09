package events

import "time"

// EventType identifies the kind of event flowing through the system.
type EventType string

const (
	// Loop lifecycle
	EventLoopRegistered   EventType = "loop.registered"
	EventLoopDeregistered EventType = "loop.deregistered"
	EventLoopStateChanged EventType = "loop.state_changed"

	// Task lifecycle
	EventTaskStarted   EventType = "task.started"
	EventTaskCompleted EventType = "task.completed"
	EventTaskFailed    EventType = "task.failed"
	EventTaskRetrying  EventType = "task.retrying"

	// Agent lifecycle (parallel mode)
	EventAgentSpawned  EventType = "agent.spawned"
	EventAgentProgress EventType = "agent.progress"
	EventAgentDone     EventType = "agent.done"
	EventAgentFailed   EventType = "agent.failed"

	// Batch lifecycle (parallel mode)
	EventBatchStarted   EventType = "batch.started"
	EventBatchCompleted EventType = "batch.completed"

	// Merge events
	EventMergeStarted       EventType = "merge.started"
	EventMergeCompleted     EventType = "merge.completed"
	EventMergeFailed        EventType = "merge.failed"
	EventConflictDetected   EventType = "merge.conflict_detected"
	EventConflictResolved   EventType = "merge.conflict_resolved"
	EventConflictUnresolved EventType = "merge.conflict_unresolved"

	// AI engine streaming
	EventStreamText     EventType = "stream.text"
	EventStreamThinking EventType = "stream.thinking"
	EventStreamToolUse  EventType = "stream.tool_use"
	EventStreamResult   EventType = "stream.tool_result"
	EventStreamUsage    EventType = "stream.usage"

	// Hook lifecycle
	EventHookStarted  EventType = "hook.started"
	EventHookPassed   EventType = "hook.passed"
	EventHookFailed   EventType = "hook.failed"
	EventHookSkipped  EventType = "hook.skipped"
	EventHookFixCycle EventType = "hook.fix_cycle"

	// Token/cost accumulation
	EventTokenUpdate EventType = "tokens.update"

	// Human-in-the-loop
	EventHumanQuestion EventType = "human.question"
	EventHumanResponse EventType = "human.response"
	EventHumanGuidance EventType = "human.guidance"
	EventHumanTimeout  EventType = "human.timeout"
	EventHumanCheckin  EventType = "human.checkin"

	// Cost limit events
	EventCostLimitReached EventType = "cost.limit_reached"
)

// IsSummaryEvent returns true if this event type should be broadcast to
// dashboard-level clients (as opposed to detail-subscribed clients only).
func (t EventType) IsSummaryEvent() bool {
	switch t {
	case EventLoopRegistered, EventLoopDeregistered, EventLoopStateChanged,
		EventTaskStarted, EventTaskCompleted, EventTaskFailed,
		EventBatchStarted, EventBatchCompleted,
		EventMergeStarted, EventMergeCompleted, EventMergeFailed,
		EventConflictDetected, EventConflictResolved, EventConflictUnresolved,
		EventHookStarted, EventHookPassed, EventHookFailed, EventHookSkipped, EventHookFixCycle,
		EventTokenUpdate,
		EventHumanQuestion, EventHumanResponse, EventHumanGuidance,
		EventCostLimitReached:
		return true
	default:
		return false
	}
}

// Event is the envelope for all events flowing through the system.
type Event struct {
	ID        string      `json:"id"`
	Type      EventType   `json:"type"`
	LoopID    string      `json:"loopId"`
	Timestamp time.Time   `json:"timestamp"`
	Payload   any `json:"payload"`
}

// --- Payload types ---

type LoopRegisteredPayload struct {
	ProjectDir     string `json:"projectDir"`
	ProjectName    string `json:"projectName"`
	Engine         string `json:"engine"`
	Mode           string `json:"mode"` // "sequential" or "parallel"
	MaxParallel    int    `json:"maxParallel,omitempty"`
	TaskCount      int    `json:"taskCount"`
	TaskFile       string `json:"taskFile"`
	ContinueLoopID string `json:"continueLoopId,omitempty"` // set when resuming a stopped loop
}

type LoopStateChangedPayload struct {
	PreviousState string `json:"previousState"`
	NewState      string `json:"newState"` // "running", "paused", "stopped", "completed"
	Reason        string `json:"reason,omitempty"`
}

type TaskStartedPayload struct {
	TaskID    string `json:"taskId"`
	TaskTitle string `json:"taskTitle"`
	AgentID   string `json:"agentId,omitempty"`
	AgentNum  int    `json:"agentNum,omitempty"`
	Model     string `json:"model,omitempty"`
	Iteration int    `json:"iteration"`
	Remaining int    `json:"remaining"`
}

type TaskCompletedPayload struct {
	TaskID         string  `json:"taskId"`
	TaskTitle      string  `json:"taskTitle"`
	AgentID        string  `json:"agentId,omitempty"`
	InputTokens    int     `json:"inputTokens"`
	OutputTokens   int     `json:"outputTokens"`
	DurationMs     int64   `json:"durationMs"`
	BranchName     string  `json:"branchName,omitempty"`
	CostUSD        float64 `json:"costUSD,omitempty"`
	SessionCostUSD float64 `json:"sessionCostUSD,omitempty"`
}

type TaskFailedPayload struct {
	TaskID    string `json:"taskId"`
	TaskTitle string `json:"taskTitle"`
	AgentID   string `json:"agentId,omitempty"`
	Error     string `json:"error"`
	Retryable bool   `json:"retryable"`
	Deferrals int    `json:"deferrals"`
}

type TaskRetryingPayload struct {
	TaskID    string `json:"taskId"`
	TaskTitle string `json:"taskTitle"`
	AgentID   string `json:"agentId,omitempty"`
	Attempt   int    `json:"attempt"`
	Reason    string `json:"reason"`
}

type AgentSpawnedPayload struct {
	AgentID   string `json:"agentId"`
	AgentNum  int    `json:"agentNum"`
	TaskID    string `json:"taskId"`
	TaskTitle string `json:"taskTitle"`
	Engine    string `json:"engine"`
}

type AgentProgressPayload struct {
	AgentID string `json:"agentId"`
	Step    string `json:"step"`
}

type AgentDonePayload struct {
	AgentID      string `json:"agentId"`
	AgentNum     int    `json:"agentNum"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
	DurationMs   int64  `json:"durationMs"`
	BranchName   string `json:"branchName,omitempty"`
}

type AgentFailedPayload struct {
	AgentID  string `json:"agentId"`
	AgentNum int    `json:"agentNum"`
	Error    string `json:"error"`
}

type BatchStartedPayload struct {
	BatchNum  int      `json:"batchNum"`
	TaskCount int      `json:"taskCount"`
	AgentIDs  []string `json:"agentIds"`
}

type BatchCompletedPayload struct {
	BatchNum  int `json:"batchNum"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

type MergeStartedPayload struct {
	Branches     []string `json:"branches"`
	TargetBranch string   `json:"targetBranch"`
}

type MergeCompletedPayload struct {
	MergedCount int `json:"mergedCount"`
}

type MergeFailedPayload struct {
	Error string `json:"error"`
}

type ConflictDetectedPayload struct {
	ConflictID      string   `json:"conflictId"`
	Branch          string   `json:"branch"`
	TargetBranch    string   `json:"targetBranch"`
	ConflictedFiles []string `json:"conflictedFiles"`

	// Enriched context for the web UI.
	TaskTitle    string              `json:"taskTitle,omitempty"`
	TaskID       string              `json:"taskId,omitempty"`
	Pipeline     string              `json:"pipeline,omitempty"`
	AIAttempted  bool                `json:"aiAttempted,omitempty"`
	AIError      string              `json:"aiError,omitempty"`
	BlockedTasks []BlockedTaskDetail `json:"blockedTasks,omitempty"`
	WorktreeDir  string              `json:"worktreeDir,omitempty"`
}

// BlockedTaskDetail mirrors daemon.BlockedTaskInfo for event payloads.
type BlockedTaskDetail struct {
	TaskID   string `json:"taskId"`
	Title    string `json:"title"`
	Pipeline string `json:"pipeline,omitempty"`
	Reason   string `json:"reason"`
}

type ConflictResolvedPayload struct {
	ConflictID string `json:"conflictId"`
	Branch     string `json:"branch"`
	Method     string `json:"method"` // "ai_auto", "manual", "keep_ours", "keep_theirs"
}

type StreamTextPayload struct {
	AgentID string `json:"agentId"`
	Text    string `json:"text"`
}

type StreamThinkingPayload struct {
	AgentID string `json:"agentId"`
	Text    string `json:"text"`
}

type StreamToolUsePayload struct {
	AgentID string      `json:"agentId"`
	Tool    string      `json:"tool"`
	ToolID  string      `json:"toolId"`
	Input   any `json:"input"`
}

type StreamResultPayload struct {
	AgentID string `json:"agentId"`
	ToolID  string `json:"toolId"`
	Result  string `json:"result"`
}

type StreamUsagePayload struct {
	AgentID      string `json:"agentId"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
	CacheRead    int    `json:"cacheRead"`
}

type TokenUpdatePayload struct {
	TotalInputTokens  int     `json:"totalInputTokens"`
	TotalOutputTokens int     `json:"totalOutputTokens"`
	TasksCompleted    int     `json:"tasksCompleted"`
	TasksFailed       int     `json:"tasksFailed"`
	SessionCostUSD    float64 `json:"sessionCostUSD,omitempty"`
}

type CostLimitPayload struct {
	LimitType    string  `json:"limitType"`    // "session_cost", "task_cost", "tokens_in", "tokens_out"
	LimitValue   float64 `json:"limitValue"`
	CurrentValue float64 `json:"currentValue"`
	Action       string  `json:"action"`       // "stop", "pause", "notify"
}

// --- Human-in-the-loop payload types ---

type HumanQuestionPayload struct {
	QuestionID string            `json:"questionId"`
	LoopID     string            `json:"loopId"`
	TaskID     string            `json:"taskId,omitempty"`
	TaskTitle  string            `json:"taskTitle,omitempty"`
	Question   string            `json:"question"`
	Options    []string          `json:"options,omitempty"`
	Urgency    string            `json:"urgency,omitempty"` // critical, high, normal, low
	Timeout    int               `json:"timeout,omitempty"` // seconds
	Context    map[string]string `json:"context,omitempty"`
}

type HumanResponsePayload struct {
	QuestionID  string `json:"questionId"`
	Response    string `json:"response"`
	Decision    string `json:"decision,omitempty"` // approve, reject, edit, freeform
	RespondedBy string `json:"respondedBy,omitempty"`
}

type HumanGuidancePayload struct {
	LoopID string `json:"loopId"`
	Text   string `json:"text"`
	Source string `json:"source"`
}

type HumanTimeoutPayload struct {
	QuestionID string `json:"questionId"`
	LoopID     string `json:"loopId"`
	Question   string `json:"question"`
}

type HumanCheckinPayload struct {
	LoopID       string `json:"loopId"`
	Iteration    int    `json:"iteration"`
	TaskProgress string `json:"taskProgress"`
	CurrentTask  string `json:"currentTask"`
	CostSoFar    string `json:"costSoFar"`
	DurationSecs int64  `json:"durationSecs"`
}

type HookEventPayload struct {
	HookType   string `json:"hookType"`
	Command    string `json:"command,omitempty"`
	ExitCode   int    `json:"exitCode,omitempty"`
	Output     string `json:"output,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	TaskID     string `json:"taskId,omitempty"`
	FixAttempt int    `json:"fixAttempt,omitempty"`
	Reason     string `json:"reason,omitempty"`
}
