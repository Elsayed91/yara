# Yara

Autonomous AI coding loop for [Claude Code](https://docs.claude.com/en/docs/claude-code), with a web dashboard.

Hand it a list of tasks. It runs them one at a time — or in parallel git worktrees — commits each, and shows the whole thing live in a dashboard you can pause and steer. It waits out rate limits and kills stuck processes, so a long run survives the night.

Inspired by [ralphy](https://github.com/davidsword/ralphy) and [ralph-claude-code](https://github.com/QuantGeekDev/ralph-claude-code).

> **Status: alpha.** The core I use and stand behind is the sequential loop, parallel worktrees, and the dashboard — all on Claude. Everything else is experimental. Other engines (Codex, Cursor, Gemini, …) are in the tree but disabled for now.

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

Or grab a prebuilt binary directly from the [releases page](https://github.com/Elsayed91/yara/releases) — untar and put `yara` on your `PATH`.

Or build from source. The dashboard is embedded in the binary, so the web bundle is built first:

```bash
git clone https://github.com/Elsayed91/yara.git
cd yara/web && npm ci && npm run build && cd ..
go build -o yara ./cmd/yara/
```

Needs Go 1.26+, Node 20+, and the `claude` CLI on your `PATH`. (`go install …@latest` won't work — the embedded web assets aren't committed, so they're absent from the published module. Use a release binary or build from source.)

## Quick start

```bash
cd your-project
yara --init                          # writes .yara/profile.yaml + .yara/tasks/
yara "fix the flaky auth test"       # one-off task
yara --tasks tasks.yaml              # run a task file
yara --tasks tasks.yaml --parallel   # a worktree + branch per task, merged back
```

## Task files

```yaml
tasks:
  - id: schema
    title: "Add the database schema"
  - id: api
    title: "Build the REST endpoints"
    depends_on: [schema]
    model: opus
```

Each task becomes its own branch and commit. `depends_on` orders them; `--parallel` runs independent tasks concurrently in separate worktrees and merges the results. YAML and Markdown task files are supported.

## Dashboard

Run the server in one terminal and your loop in another — the CLI finds the server automatically.

```bash
yara server
yara --tasks tasks.yaml
```

Watch progress, cost, and per-task diffs live; pause, resume, stop, or message the agent mid-run. Custom port:

```bash
yara server --port 8080
YARA_SERVER_ADDR=localhost:8080 yara --tasks tasks.yaml
```

## Surviving long runs

Loops hit walls. Yara waits out Claude usage limits (`--quota-wait`, on by default — pass `--quota-wait=false` to disable), retries transient failures, and runs a watchdog that reaps stuck or runaway processes so one bad task can't hang the run.

## License

MIT — see [LICENSE](LICENSE).
