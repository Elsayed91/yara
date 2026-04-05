package cost

import "sync"

// LimitAction determines what happens when a cost limit is reached.
const (
	LimitActionStop   = "stop"   // Hard stop the loop (default)
	LimitActionPause  = "pause"  // Pause and wait for resume
	LimitActionNotify = "notify" // Emit warning event, continue
)

// CostLimits holds budget and token limits for a loop.
type CostLimits struct {
	MaxCostPerTask    *float64 `yaml:"max_cost_per_task,omitempty" json:"maxCostPerTask,omitempty"`
	MaxCostPerSession *float64 `yaml:"max_cost_per_session,omitempty" json:"maxCostPerSession,omitempty"`
	MaxTokensIn       *int     `yaml:"max_tokens_in,omitempty" json:"maxTokensIn,omitempty"`
	MaxTokensOut      *int     `yaml:"max_tokens_out,omitempty" json:"maxTokensOut,omitempty"`
	OnLimitReached    string   `yaml:"on_limit,omitempty" json:"onLimit,omitempty"`
}

// Action returns the effective action, defaulting to "stop".
func (cl CostLimits) Action() string {
	switch cl.OnLimitReached {
	case LimitActionPause, LimitActionNotify:
		return cl.OnLimitReached
	default:
		return LimitActionStop
	}
}

// HasLimits reports whether any limit is configured.
func (cl CostLimits) HasLimits() bool {
	return cl.MaxCostPerTask != nil || cl.MaxCostPerSession != nil ||
		cl.MaxTokensIn != nil || cl.MaxTokensOut != nil
}

// LimitKind identifies which limit was exceeded.
type LimitKind string

const (
	LimitTaskCost    LimitKind = "task_cost"
	LimitSessionCost LimitKind = "session_cost"
	LimitTokensIn    LimitKind = "tokens_in"
	LimitTokensOut   LimitKind = "tokens_out"
)

// LimitResult describes which limit was hit.
type LimitResult struct {
	Kind         LimitKind
	LimitValue   float64
	CurrentValue float64
}

// TaskCostRecord holds cost data for a single task.
type TaskCostRecord struct {
	InputTokens  int
	OutputTokens int
	CostUSD      float64
}

// Tracker accumulates cost and token usage across a session and checks limits.
// Safe for concurrent use.
type Tracker struct {
	mu     sync.Mutex
	limits CostLimits
	model  string

	sessionCost      float64
	sessionTokensIn  int
	sessionTokensOut int
	lastTaskCost     float64
}

// NewTracker creates a cost tracker with the given limits and model for pricing.
// If limits has no limits configured, the tracker still accumulates costs but
// CheckLimits always returns false.
func NewTracker(limits CostLimits, model string) *Tracker {
	return &Tracker{
		limits: limits,
		model:  model,
	}
}

// RecordTask adds a task's token usage to the session totals and returns the
// per-task cost record.
func (t *Tracker) RecordTask(inputTokens, outputTokens int) TaskCostRecord {
	taskCost := CalculateCost(t.model, inputTokens, outputTokens)

	t.mu.Lock()
	t.sessionCost += taskCost
	t.sessionTokensIn += inputTokens
	t.sessionTokensOut += outputTokens
	t.lastTaskCost = taskCost
	t.mu.Unlock()

	return TaskCostRecord{
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
		CostUSD:      taskCost,
	}
}

// CheckLimits checks all configured limits and returns the first one exceeded.
// Returns (result, true) if a limit is exceeded, (zero, false) otherwise.
func (t *Tracker) CheckLimits() (LimitResult, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.limits.MaxCostPerTask != nil && t.lastTaskCost > *t.limits.MaxCostPerTask {
		return LimitResult{
			Kind:         LimitTaskCost,
			LimitValue:   *t.limits.MaxCostPerTask,
			CurrentValue: t.lastTaskCost,
		}, true
	}

	if t.limits.MaxCostPerSession != nil && t.sessionCost > *t.limits.MaxCostPerSession {
		return LimitResult{
			Kind:         LimitSessionCost,
			LimitValue:   *t.limits.MaxCostPerSession,
			CurrentValue: t.sessionCost,
		}, true
	}

	if t.limits.MaxTokensIn != nil && t.sessionTokensIn > *t.limits.MaxTokensIn {
		return LimitResult{
			Kind:         LimitTokensIn,
			LimitValue:   float64(*t.limits.MaxTokensIn),
			CurrentValue: float64(t.sessionTokensIn),
		}, true
	}

	if t.limits.MaxTokensOut != nil && t.sessionTokensOut > *t.limits.MaxTokensOut {
		return LimitResult{
			Kind:         LimitTokensOut,
			LimitValue:   float64(*t.limits.MaxTokensOut),
			CurrentValue: float64(t.sessionTokensOut),
		}, true
	}

	return LimitResult{}, false
}

// SessionCost returns the total accumulated cost in USD.
func (t *Tracker) SessionCost() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sessionCost
}

// SessionTokensIn returns total input tokens consumed.
func (t *Tracker) SessionTokensIn() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sessionTokensIn
}

// SessionTokensOut returns total output tokens consumed.
func (t *Tracker) SessionTokensOut() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sessionTokensOut
}

// Model returns the model name used for pricing.
func (t *Tracker) Model() string {
	return t.model
}

// Limits returns the configured limits.
func (t *Tracker) Limits() CostLimits {
	return t.limits
}
