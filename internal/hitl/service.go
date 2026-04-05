package hitl

import (
	"context"
	"time"
)

// InteractionService is the platform-agnostic interface for human-in-the-loop
// interactions. Implementations include Dashboard (WebSocket/REST), Telegram,
// and Webhook adapters.
type InteractionService interface {
	// AskQuestion sends a question to the human and blocks until response or timeout.
	AskQuestion(ctx context.Context, q Question) (Response, error)
	// SendCheckin sends a periodic status update to the human.
	SendCheckin(ctx context.Context, checkin Checkin) error
	// InjectGuidance returns any accumulated guidance messages since the last call.
	InjectGuidance() []Guidance
	// Start begins listening for incoming messages.
	Start(ctx context.Context) error
	// Stop shuts down the service.
	Stop() error
}

// Question represents a blocking question sent to a human operator.
type Question struct {
	ID        string
	LoopID    string
	TaskID    string
	TaskTitle string
	Text      string
	Options   []string
	Urgency   Urgency
	Timeout   time.Duration
	Context   map[string]string // diff summary, cost, files changed, etc.
}

// Response represents a human's answer to a question.
type Response struct {
	QuestionID  string
	Text        string
	Decision    Decision
	RespondedBy string
}

// Guidance represents proactive human input injected into agent context.
type Guidance struct {
	LoopID    string
	Text      string
	Source    string
	Timestamp time.Time
}

// Checkin represents a periodic status update sent to the human.
type Checkin struct {
	LoopID       string
	Iteration    int
	TaskProgress string // e.g., "3/10 completed"
	CurrentTask  string
	CostSoFar    string
	Duration     time.Duration
}

// Urgency indicates how critical a question is.
type Urgency string

const (
	UrgencyCritical Urgency = "critical"
	UrgencyHigh     Urgency = "high"
	UrgencyNormal   Urgency = "normal"
	UrgencyLow      Urgency = "low"
)

// Decision indicates the type of response for approval-style questions.
type Decision string

const (
	DecisionApprove  Decision = "approve"
	DecisionReject   Decision = "reject"
	DecisionEdit     Decision = "edit"
	DecisionFreeform Decision = "freeform"
)
