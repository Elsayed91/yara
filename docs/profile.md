# profile

`.yara/profile.yaml` — per-project config. Created by `yara --init`, gitignored, never
committed. `yara init` only writes the first three sections; everything else you add as
needed. CLI flags and a task file's `config:` block override profile values.

`yara profile` prints the active one; `yara profile-edit` opens it in `$EDITOR`.

## Full reference

Every section is optional except `project`. This shows everything that actually does
something in the alpha.

```yaml
# Project info (auto-detected at init)
project:
  name: "myapp"
  language: "go"
  framework: ""
  description: ""

# Rules — injected into every prompt. The agent must follow these.
rules:
  - "Match the existing code style; don't introduce new dependencies without reason"
  - "Every new package gets table-driven tests"

# Boundaries — paths the agent must not touch.
boundaries:
  - "migrations/**"
  - "*.lock"
  - "vendor/**"

# Default engine + model (overridable per task file / per task / via CLI).
engine: claude            # claude | ccs-claude
model: sonnet

# Watchdogs (see reliability-and-cost.md)
idle_timeout: 900         # kill a task after N seconds of no output (0 = off)
max_task_duration: 0      # hard wall-clock cap per task in seconds (0 = off)

# Lifecycle hooks (see hooks.md)
hooks:
  pre_loop: []
  pre_task: []
  post_task:
    - "go build ./..."
    - "go test ./..."
  post_loop: []
  on_merge: []            # parallel/pipeline/dag only
  on_failure: ai-fix      # retry | skip | abort | ai-fix
  max_fix_attempts: 3
  timeout: 300            # per-command, seconds

# Budgets (see reliability-and-cost.md)
cost_limits:
  max_cost_per_session: 5.00
  max_cost_per_task: 1.00
  max_tokens_in: 500000
  max_tokens_out: 200000
  on_limit: stop          # stop | pause | notify

# End-of-run notifications (see dashboard.md)
notifications:
  discord_webhook: ""
  slack_webhook: ""
  custom_webhook: ""

# Human-in-the-loop (needs the dashboard connected; see dashboard.md)
hitl:
  enabled: false
  agent_questions: false
  default_timeout: 300
  approval_gates: []      # only files_changed patterns work; advisory only
```

## Notes

- `rules` and `boundaries` are the highest-leverage fields — they shape every prompt.
  Keep them short and specific; vague rules waste tokens and get ignored.
- `engine: ccs-claude` routes through CCS for a work profile. Plain `claude` otherwise.
- Anything not listed here (telegram, escalation chains, generic HITL webhooks, check-in
  intervals) is **not wired in the alpha** — don't bother configuring it.
- `add-rule` appends a rule without opening the file: `yara --add-rule "use slog, not log"`.
