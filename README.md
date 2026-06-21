# Yara

Yet Another RAlph loop — an autonomous AI coding loop with a web dashboard.

Inspired by tools like [ralphy](https://github.com/davidsword/ralphy) and [ralph-claude-code](https://github.com/QuantGeekDev/ralph-claude-code), built to go further.

## What it does

- Run multi-task AI coding loops from YAML/JSON/Markdown task files or GitHub issues
- Sequential, parallel (git worktrees or sandboxes), pipeline, and DAG execution modes
- Per-task engine/model overrides — mix Claude, Codex, Cursor, Gemini, Copilot, etc.
- Live web dashboard with pause/stop/resume controls
- Human-in-the-loop messaging (Telegram, webhooks, dashboard)
- Validation hooks with self-healing (`ai-fix`)
- Cost tracking and budget limits
- Task dependencies with DAG execution
- Discord/Slack/webhook notifications
- Conflict detection and resolution for parallel branches

## Supported engines

Claude Code, OpenCode, Codex, Cursor, Qwen-Code, Factory Droid, GitHub Copilot, Gemini, CCS-Claude

## Install

**curl** (Linux/macOS, amd64/arm64):

```bash
curl -fsSL https://raw.githubusercontent.com/Elsayed91/yara/main/install.sh | sh
```

Installs the latest release to `/usr/local/bin`. Override with `YARA_INSTALL_DIR=…` or pin a tag with `YARA_VERSION=v0.2.0`.

**Homebrew** (macOS):

```bash
brew install Elsayed91/tap/yara
```

**Self-update.** Once installed, `yara` checks for newer releases on startup (at most once a day) and prints a one-line hint when one exists. Upgrade in place with:

```bash
yara update
```

Prebuilt binaries for every platform are attached to each [release](https://github.com/Elsayed91/yara/releases).

Or build from source (the dashboard is embedded, so build the web bundle first):

```bash
git clone https://github.com/Elsayed91/yara.git
cd yara
cd web && npm ci && npm run build && cd ..
go build -o yara ./cmd/yara/
```

## Quick start

```bash
# Initialize a project
yara --init

# Run a single task
yara "refactor the auth module"

# Run from a task file
yara --tasks tasks.yaml

# Run in parallel with worktrees
yara --tasks tasks.yaml --parallel

# Start the web dashboard
yara server
```

## Task file example

```yaml
tasks:
  - id: schema
    title: "Add database schema"
  - id: api
    title: "Build API endpoints"
    depends_on: [schema]
    engine: claude
    model: opus
  - id: frontend
    title: "Build UI components"
    depends_on: [api]
    engine: codex
```

## Dashboard

Run `yara server` in one terminal, run tasks in another. The CLI finds the dashboard automatically.

```bash
yara server
yara --tasks tasks.yaml
```

Custom port if you need it:

```bash
yara server --port 8080
YARA_SERVER_ADDR=localhost:8080 yara --tasks tasks.yaml
```

## License

MIT
