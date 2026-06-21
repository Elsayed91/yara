# Yara — Autonomous AI Coding Loop

## What This Is

Go CLI for autonomous AI coding loops on Claude Code. Got web dashboard for monitor + control loops cross projects. Adapters for OpenCode, Codex, Cursor, Qwen-Code, Factory Droid, GitHub Copilot, Gemini live in `internal/engine/` but off for now (see `internal/engine/types.go`).

**Module path:** `github.com/Elsayed91/yara`

## Commands

```bash
# Build
go build -o bin/yara ./cmd/yara/

# Run tests
go test ./...

# Build frontend (from web/)
cd web && npm run build

# CLI usage
yara --init                          # Initialize .yara/ in a project
yara "task description"              # Single task (brownfield)
yara --tasks tasks.yaml              # Run loop from task file
yara --tasks tasks.yaml --parallel   # Parallel with worktrees
yara server                          # Start dashboard server (default port 9876)
yara server --port 8080              # Start on custom port
yara track / yara untrack            # Register/remove project from DB
yara profile                         # Show profile
yara profile-edit                    # Edit profile in $EDITOR
yara update                          # Self-update to the latest GitHub release

# Connect CLI to dashboard (auto-connects to localhost:9876 by default)
yara --tasks tasks.yaml
# Or specify a custom server address
YARA_SERVER_ADDR=localhost:8080 yara --tasks tasks.yaml
```

## Project Structure

```
yara/
├── cmd/yara/          # CLI entrypoint
├── internal/
│   ├── bridge/        # WebSocket client connecting CLI to dashboard server
│   ├── cli/           # Cobra CLI arg parsing + commands (init, config, track, run, task, profile, server, clean, emit)
│   ├── config/        # Profile loading, .yara/ paths, DB path
│   ├── cost/          # Token/API cost pricing and tracking
│   ├── daemon/        # Registry, SQLite store (loops, events, projects tables)
│   ├── dag/           # DAG task dependencies
│   ├── diaglog/       # Diagnostic logging
│   ├── engine/        # AI engine adapters (claude, opencode, codex, cursor, etc.)
│   ├── events/        # Event bus + event types (task.started, task.completed, stream.*, etc.)
│   ├── execution/     # Sequential + parallel execution, prompts, diffs, retry
│   ├── git/           # Git operations (branches, worktrees, merges, diffs, conflict resolution)
│   ├── hitl/          # Human-in-the-loop (audit, dashboard bridge, telegram)
│   ├── hooks/         # Pre/post-task hooks, AI fix
│   ├── logging/       # Structured logging
│   ├── notifications/ # Discord/Slack/custom webhook notifications
│   ├── selfupdate/    # Self-update from GitHub releases (yara update)
│   ├── server/        # Dashboard HTTP + WebSocket server, REST API, static frontend
│   ├── signals/       # OS signal handling
│   ├── tasks/         # Task sources (markdown, yaml, json, github issues)
│   ├── ui/            # Terminal output (spinners, colors, logging)
│   └── version/       # Version info
├── web/               # React + Vite + Tailwind dashboard frontend
│   ├── src/
│   │   ├── pages/         # LoopDetailPage, ProjectsPage
│   │   ├── components/    # layout/, loop/, shared/, conflict/
│   │   ├── stores/        # Zustand stores (loopStore, eventStore, discoveredStore, themeStore, toastStore)
│   │   ├── hooks/         # Custom React hooks
│   │   ├── utils/         # Utility functions
│   │   ├── api/           # REST client + WebSocket integration
│   │   └── types/         # TypeScript event/loop types
│   └── dist/              # Built frontend (embedded by Go server)
├── go.mod
└── go.sum
```

## Architecture

**Config system (two-tier):**
- `.yara/profile.yaml` — project config (rules, boundaries, notifications, engine/model defaults). Gitignored.
- `.yara/tasks/` — task files per loop. Mutated in-place (`completed: true`).
- `~/.yara/yara.db` — SQLite with `projects` (tracking pointers), `loops`, `events` tables.
- `yara init` makes profile + tasks dir + .gitignore entry + registers in DB.

**Execution flow:**
- `cmd/yara/main.go` → `cli.ParseArgs()` → routes to `commands.RunLoop()` or `commands.RunTask()`
- Sequential: `execution.RunSequential()` — loops tasks, calls engine, grabs git diff per task
- Parallel: `execution.RunParallel()` — batches by parallel_group, uses worktrees for isolation
- Pause/resume/stop: via WebSocket commands from dashboard → `checkPauseOrStop()` between tasks

**Dashboard:**
- Go server at `internal/server/` serves REST API + WebSocket + embedded React frontend
- CLI connects via `internal/bridge/` WebSocket, emits events, gets commands
- Registry tracks loop state in memory + persists to SQLite
- `POST /api/v1/loops/{id}/continue` spawns new CLI process for stopped loops

## Conventions

- **Go 1.26+**, **Cobra** for CLI, **goroutines + channels** for parallel execution
- `gopkg.in/yaml.v3` for YAML, `gorilla/websocket` for WebSocket, `jmoiron/sqlx` + `modernc.org/sqlite` for DB
- Shell out to `git` for all git ops (via `git.RunGit()`)
- Error handling: return errors, no panic
- No third-party logging — use `log/slog` or `fmt.Fprintf(os.Stderr, ...)`
- Frontend: React + TypeScript + Tailwind CSS v4 + Zustand + Vite

## Using Codebase MCP

Yara project is indexed. Always pass `project="yara"` to scope queries.

```python
# Find functions by pattern
search_graph(label="Function", name_pattern=".*RunParallel.*", project="yara")

# Read source code (use qualified_name from search results, must be Function/Class node)
get_code_snippet(qualified_name="yara.internal.execution.sequential.RunSequential")

# Trace call paths
trace_call_path(function_name="handleTaskSuccess", direction="outbound")

# Search string literals (graph doesn't index text — use search_code)
search_code(pattern="YARA_SERVER_ADDR", project="yara")
```

**Prefer graph tools over grep/Explore for structural code questions** — one tool call vs multi-file digging.

## Testing

- `go test ./...` must pass always
- Test files sit next to source: `foo.go` → `foo_test.go`
- Table-driven tests for edge cases
- Integration tests in `*_integration_test.go` (some need git, may be slow)
- Frontend: `cd web && npm run build` (TypeScript strict mode catches type errors)