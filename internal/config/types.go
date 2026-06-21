package config

// BrowserMode represents the browser automation mode.
type BrowserMode string

const (
	BrowserModeAuto  BrowserMode = "auto"
	BrowserModeTrue  BrowserMode = "true"
	BrowserModeFalse BrowserMode = "false"
)

// Project holds project metadata from config.
type Project struct {
	Name        string `yaml:"name" json:"name"`
	Language    string `yaml:"language" json:"language"`
	Framework   string `yaml:"framework" json:"framework"`
	Description string `yaml:"description" json:"description"`
}

// Notifications holds webhook URLs.
type Notifications struct {
	DiscordWebhook string `yaml:"discord_webhook" json:"discord_webhook"`
	SlackWebhook   string `yaml:"slack_webhook" json:"slack_webhook"`
	CustomWebhook  string `yaml:"custom_webhook" json:"custom_webhook"`
}

// HITL configures human-in-the-loop interaction.
type HITL struct {
	Enabled         bool             `yaml:"enabled" json:"enabled"`
	DefaultTimeout  int              `yaml:"default_timeout" json:"default_timeout"`   // seconds
	CheckinInterval int              `yaml:"checkin_interval" json:"checkin_interval"` // minutes
	Telegram        TelegramConfig   `yaml:"telegram,omitempty" json:"telegram,omitempty"`
	Webhook         WebhookConfig    `yaml:"webhook,omitempty" json:"webhook,omitempty"`
	ApprovalGates   []ApprovalGate   `yaml:"approval_gates,omitempty" json:"approval_gates,omitempty"`
	EscalationChain []EscalationStep `yaml:"escalation_chain,omitempty" json:"escalation_chain,omitempty"`
	AgentQuestions  bool             `yaml:"agent_questions" json:"agent_questions"`
}

// TelegramConfig configures the Telegram bot adapter.
type TelegramConfig struct {
	BotToken        string           `yaml:"bot_token" json:"bot_token"`
	AuthorizedChats []AuthorizedChat `yaml:"authorized_chats" json:"authorized_chats"`
}

// AuthorizedChat maps a Telegram chat ID to a role.
type AuthorizedChat struct {
	ChatID int64  `yaml:"chat_id" json:"chat_id"`
	Role   string `yaml:"role" json:"role"` // operator, observer
}

// WebhookConfig configures the generic webhook adapter.
type WebhookConfig struct {
	URL          string `yaml:"url" json:"url"`
	CallbackPath string `yaml:"callback_path" json:"callback_path"`
	Secret       string `yaml:"secret" json:"secret"` // HMAC signing
}

// ApprovalGate defines a condition that triggers a blocking approval request.
type ApprovalGate struct {
	Pattern string `yaml:"pattern" json:"pattern"` // e.g., "files_changed > 20"
	Require string `yaml:"require" json:"require"` // approval, review
	Timeout int    `yaml:"timeout" json:"timeout"`
	Urgency string `yaml:"urgency" json:"urgency"`
}

// EscalationStep defines a time-based escalation action.
type EscalationStep struct {
	After  int    `yaml:"after" json:"after"`   // seconds
	Action string `yaml:"action" json:"action"` // notify, escalate
	Target string `yaml:"target" json:"target"` // chat_id or "all"
}

// HooksConfig holds validation hook configuration.
type HooksConfig struct {
	PreLoop        []string `yaml:"pre_loop,omitempty" json:"pre_loop,omitempty"`
	PreTask        []string `yaml:"pre_task,omitempty" json:"pre_task,omitempty"`
	PostTask       []string `yaml:"post_task,omitempty" json:"post_task,omitempty"`
	OnMerge        []string `yaml:"on_merge,omitempty" json:"on_merge,omitempty"`
	PostLoop       []string `yaml:"post_loop,omitempty" json:"post_loop,omitempty"`
	OnFailure      string   `yaml:"on_failure,omitempty" json:"on_failure,omitempty"`
	MaxFixAttempts int      `yaml:"max_fix_attempts,omitempty" json:"max_fix_attempts,omitempty"`
	Timeout        int      `yaml:"timeout,omitempty" json:"timeout,omitempty"`
}

// CostLimits holds budget and token limits for a loop.
type CostLimits struct {
	MaxCostPerTask    *float64 `yaml:"max_cost_per_task,omitempty" json:"maxCostPerTask,omitempty"`
	MaxCostPerSession *float64 `yaml:"max_cost_per_session,omitempty" json:"maxCostPerSession,omitempty"`
	MaxTokensIn       *int     `yaml:"max_tokens_in,omitempty" json:"maxTokensIn,omitempty"`
	MaxTokensOut      *int     `yaml:"max_tokens_out,omitempty" json:"maxTokensOut,omitempty"`
	OnLimitReached    string   `yaml:"on_limit,omitempty" json:"onLimit,omitempty"` // "stop" (default), "pause", "notify"
}

// Profile is the full project configuration stored in .yara/profile.yaml.
type Profile struct {
	Project         Project       `yaml:"project" json:"project"`
	Rules           []string      `yaml:"rules" json:"rules"`
	Boundaries      []string      `yaml:"boundaries" json:"boundaries"`
	Notifications   Notifications `yaml:"notifications" json:"notifications"`
	Engine          string        `yaml:"engine,omitempty" json:"engine,omitempty"`
	Model           string        `yaml:"model,omitempty" json:"model,omitempty"`
	HITL            HITL          `yaml:"hitl,omitempty" json:"hitl,omitempty"`
	Hooks           HooksConfig   `yaml:"hooks,omitempty" json:"hooks,omitempty"`
	CostLimits      CostLimits    `yaml:"cost_limits,omitempty" json:"costLimits,omitempty"`
	IdleTimeout     int           `yaml:"idle_timeout,omitempty" json:"idleTimeout,omitempty"`          // seconds; kill engine if no output for this long (default 900 = 15min)
	MaxTaskDuration int           `yaml:"max_task_duration,omitempty" json:"maxTaskDuration,omitempty"` // seconds; kill engine after this wall-clock time regardless of activity (0 = no limit)
}

// RuntimeOptions holds CLI flags parsed at runtime.
type RuntimeOptions struct {
	AIEngine      string `json:"aiEngine"`
	DryRun        bool   `json:"dryRun"`
	MaxIterations int    `json:"maxIterations"`
	MaxRetries    int    `json:"maxRetries"`
	RetryDelay    int    `json:"retryDelay"`
	// QuotaWait makes WithRetry loop indefinitely on quota/rate-limit errors.
	QuotaWait          bool            `json:"quotaWait"`
	QuotaCheckInterval float64         `json:"quotaCheckInterval"`
	Verbose            bool            `json:"verbose"`
	BranchPerTask      bool            `json:"branchPerTask"`
	BaseBranch         string          `json:"baseBranch"`
	CreatePR           bool            `json:"createPr"`
	DraftPR            bool            `json:"draftPr"`
	Parallel           bool            `json:"parallel"`
	MaxParallel        int             `json:"maxParallel"`
	TaskFile           string          `json:"taskFile"`
	TaskIsFolder       bool            `json:"taskIsFolder"`
	GitHubRepo         string          `json:"githubRepo"`
	GitHubLabel        string          `json:"githubLabel"`
	SyncIssue          *int            `json:"syncIssue,omitempty"`
	AutoCommit         bool            `json:"autoCommit"`
	BrowserEnabled     BrowserMode     `json:"browserEnabled"`
	ModelOverride      *string         `json:"modelOverride,omitempty"`
	Worktree           bool            `json:"worktree"`
	SkipMerge          *bool           `json:"skipMerge,omitempty"`
	EngineArgs         []string        `json:"engineArgs,omitempty"`
	CostLimits         CostLimits      `json:"costLimits,omitempty"`
	ChangedFlags       map[string]bool `json:"-"`
}

// DefaultRuntimeOptions returns the default RuntimeOptions.
func DefaultRuntimeOptions() RuntimeOptions {
	return RuntimeOptions{
		AIEngine:           "claude",
		DryRun:             false,
		MaxIterations:      0,
		MaxRetries:         3,
		RetryDelay:         5,
		QuotaWait:          false,
		QuotaCheckInterval: 1800, // 30 minutes
		Verbose:            false,
		BranchPerTask:      false,
		BaseBranch:         "",
		CreatePR:           false,
		DraftPR:            false,
		Parallel:           false,
		MaxParallel:        3,
		TaskFile:           "",
		TaskIsFolder:       false,
		GitHubRepo:         "",
		GitHubLabel:        "",
		AutoCommit:         true,
		BrowserEnabled:     BrowserModeAuto,
	}
}
