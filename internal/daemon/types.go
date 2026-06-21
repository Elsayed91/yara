package daemon

import "time"

// LoopState represents the lifecycle state of a loop.
type LoopState string

// Loop lifecycle states.
const (
	LoopStateRunning      LoopState = "running"
	LoopStatePaused       LoopState = "paused"
	LoopStateStopped      LoopState = "stopped"
	LoopStateCompleted    LoopState = "completed"
	LoopStateFailed       LoopState = "failed"
	LoopStateWaitingHuman LoopState = "waiting_human"
	LoopStatePending      LoopState = "pending" // discovered from file, never started
)

// LoopCommand is a control command sent to a running loop.
type LoopCommand string

const (
	CmdPause  LoopCommand = "pause"
	CmdResume LoopCommand = "resume"
	CmdStop   LoopCommand = "stop"
)

// LoopSession represents a registered yara loop in the daemon.
type LoopSession struct {
	ID             string         `json:"id"`
	ProjectDir     string         `json:"projectDir"`
	ProjectName    string         `json:"projectName"`
	Engine         string         `json:"engine"`
	Mode           string         `json:"mode"` // "sequential", "parallel", or "pipeline"
	MaxParallel    int            `json:"maxParallel,omitempty"`
	State          LoopState      `json:"state"`
	RegisteredAt   time.Time      `json:"registeredAt"`
	TasksTotal     int            `json:"tasksTotal"`
	TasksDone      int            `json:"tasksDone"`
	TasksFailed    int            `json:"tasksFailed"`
	InputTokens    int            `json:"inputTokens"`
	OutputTokens   int            `json:"outputTokens"`
	CostUSD        float64        `json:"costUSD"`
	TaskFile       string         `json:"taskFile,omitempty"`
	FileState      LoopFileState  `json:"fileState,omitempty"`
	ActiveAgents   []AgentInfo    `json:"activeAgents,omitempty"`
	Conflicts      []ConflictInfo `json:"conflicts,omitempty"`
	DisconnectedAt time.Time      `json:"disconnectedAt,omitempty"`
	DeletedAt      time.Time      `json:"deletedAt,omitempty"`
}

// TrackedProject is a pointer to a project tracked in dashboard.db.
type TrackedProject struct {
	Name      string    `json:"name"`
	RepoPath  string    `json:"repoPath"`
	TrackedAt time.Time `json:"trackedAt"`
}

// AgentInfo describes an active agent within a parallel loop.
type AgentInfo struct {
	ID        string `json:"id"`
	Num       int    `json:"num"`
	TaskTitle string `json:"taskTitle"`
	Status    string `json:"status"` // "running", "done", "failed"
	Step      string `json:"step"`
}

// ConflictInfo describes a pending merge conflict.
type ConflictInfo struct {
	ConflictID      string   `json:"conflictId"`
	Branch          string   `json:"branch"`
	TargetBranch    string   `json:"targetBranch"`
	ConflictedFiles []string `json:"conflictedFiles"`
	Status          string   `json:"status"` // "pending", "resolving", "resolved", "failed", "aborted"

	// Task context — what produced this conflict.
	TaskTitle string `json:"taskTitle,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
	Pipeline  string `json:"pipeline,omitempty"`

	// AI resolution attempt details.
	AIAttempted bool   `json:"aiAttempted,omitempty"`
	AIError     string `json:"aiError,omitempty"`

	// Tasks blocked by this unresolved conflict.
	BlockedTasks []BlockedTaskInfo `json:"blockedTasks,omitempty"`

	// Preserved worktree path for manual inspection.
	WorktreeDir string `json:"worktreeDir,omitempty"`

	// File-level conflict data for the diff viewer.
	Files []ConflictFileInfo `json:"files,omitempty"`
}

// ConflictFileInfo holds the content of a conflicted file for diff display.
type ConflictFileInfo struct {
	Path            string `json:"path"`
	OursContent     string `json:"oursContent,omitempty"`
	TheirsContent   string `json:"theirsContent,omitempty"`
	ConflictMarkers string `json:"conflictMarkers,omitempty"`
}

// BlockedTaskInfo identifies a task blocked by a conflict (for web UI display).
type BlockedTaskInfo struct {
	TaskID   string `json:"taskId"`
	Title    string `json:"title"`
	Pipeline string `json:"pipeline,omitempty"`
	Reason   string `json:"reason"`
}

// HumanResponse is sent back to unblock a waiting question goroutine.
type HumanResponse struct {
	QuestionID  string `json:"questionId"`
	Response    string `json:"response"`
	Decision    string `json:"decision,omitempty"` // approve, reject, edit, freeform
	RespondedBy string `json:"respondedBy,omitempty"`
}

// PendingQuestion describes an unanswered human question.
type PendingQuestion struct {
	QuestionID string    `json:"questionId"`
	LoopID     string    `json:"loopId"`
	TaskID     string    `json:"taskId,omitempty"`
	TaskTitle  string    `json:"taskTitle,omitempty"`
	Question   string    `json:"question"`
	Urgency    string    `json:"urgency,omitempty"`
	AskedAt    time.Time `json:"askedAt"`
}

// DiscoveredLoop represents a task file found on disk that can be started as a loop.
type DiscoveredLoop struct {
	// ProjectName is the tracked project's display name.
	ProjectName string `json:"projectName"`
	// ProjectDir is the absolute path to the project root.
	ProjectDir string `json:"projectDir"`
	// TaskFile is the relative path to the task file within the project (e.g. ".yara/tasks/backend.yaml").
	TaskFile string `json:"taskFile"`
	// TasksTotal is the total number of tasks in the file.
	TasksTotal int `json:"tasksTotal"`
	// TasksDone is the number of completed tasks in the file.
	TasksDone int `json:"tasksDone"`
	// TasksRemaining is the number of incomplete tasks.
	TasksRemaining int `json:"tasksRemaining"`
	// FileModTime is the last modification time of the task file.
	FileModTime time.Time `json:"fileModTime"`
	// ActiveLoopID is the ID of a currently running/paused loop for this file, if any.
	ActiveLoopID string `json:"activeLoopID,omitempty"`
	// LastLoopID is the ID of the most recent completed/stopped loop for this file.
	LastLoopID string `json:"lastLoopID,omitempty"`
	// LastLoopState is the state of the last loop (completed, stopped, failed).
	LastLoopState string `json:"lastLoopState,omitempty"`
	// HasNewTasks is true when a completed loop's file now has new incomplete tasks.
	HasNewTasks bool `json:"hasNewTasks,omitempty"`
}

// LoopFileState tracks whether a loop's task file still exists on disk.
type LoopFileState string

const (
	FileStateExists  LoopFileState = "exists"
	FileStateDeleted LoopFileState = "deleted"
	FileStateUnknown LoopFileState = ""
)

// ConflictResolution is sent back to unblock a waiting merge goroutine.
type ConflictResolution struct {
	ConflictID string `json:"conflictId"`
	Method     string `json:"method"` // "ai_auto", "manual", "keep_ours", "keep_theirs", "abort"
	Success    bool   `json:"success"`
	Error      string `json:"error,omitempty"`
}
