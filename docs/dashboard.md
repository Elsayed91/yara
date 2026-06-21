# dashboard

A local web UI for watching and steering loops. The Go server serves a REST API, a
WebSocket stream, and the embedded React app.

## Starting it

A loop auto-starts the server on `localhost:9876` and connects to it. Suppress that with
`--no-ui` (the loop still runs; you just get no UI). Run the server standalone:

```bash
yara server
yara server --port 8080
```

Point a loop at a non-default server with an env var:

```bash
YARA_SERVER_ADDR=localhost:8080 yara --tasks work.yaml
```

Projects you've `yara --init`'d or `yara track`'d show up in the UI; their loops appear
as they run.

## What you can do from it

- **Watch** streaming agent output, per-task diffs, token/cost counters, live.
- **Control** a running loop: pause, resume, stop.
- **Continue** a stopped loop — the server re-spawns the CLI with the prior context
  restored, and it resumes as the same loop.
- **Resolve merge conflicts** from parallel/pipeline/dag runs: accept a side, trigger
  AI resolution, or abort the merge.
- **Answer questions** the agent raises (see below).

Pause/resume/stop reach the loop over the WebSocket; the loop checks for them between
tasks, so a command takes effect at the next task boundary, not mid-task.

## Human-in-the-loop

Two mechanisms, both requiring an active dashboard connection. Enable in the profile:

```yaml
hitl:
  enabled: true
  agent_questions: true
  default_timeout: 300
```

### Agent questions

With `agent_questions: true`, the agent can stop and ask you something mid-task (it runs
`yara emit` internally). The question pops up in the dashboard; your answer is written
back and the agent continues. This is the most complete HITL path — use it when you want
the agent to check in on ambiguous calls instead of guessing.

### Approval gates

Block a task on your approval when a condition matches:

```yaml
hitl:
  enabled: true
  approval_gates:
    - pattern: "files_changed > 20"
      require: approval
      timeout: 300
      urgency: high
```

Alpha caveats, so you're not surprised:

- Only `files_changed > N` / `files_changed >= N` patterns actually match. Anything else
  never fires.
- A gate is **advisory**: rejecting it logs a warning but does **not** revert or block
  the merge — the task proceeds. Treat gates as a checkpoint to look, not a hard stop.
- Gates need the dashboard connected to surface the prompt.

## Notifications

Outbound webhooks fire **once per run**, at completion or failure — a single summary,
not a per-task stream. Configure in the profile:

```yaml
notifications:
  discord_webhook: "https://discord.com/api/webhooks/..."
  slack_webhook: "https://hooks.slack.com/services/..."
  custom_webhook: "https://your.endpoint/yara"     # gets a JSON body
```

Leave blank to disable. Discord and Slack get formatted messages; the custom webhook
gets a structured JSON payload (status, message, tasks completed/failed).

## Browser automation

`--browser` injects the `agent-browser` command reference into the agent's prompt so it
can drive a real browser for verification; `--no-browser` strips it; the default is auto
(on if the `agent-browser` binary is on PATH). It's prompt-injection only — yara doesn't
launch or sandbox a browser itself, and the agent must invoke `agent-browser` on its own.
Install that tool separately if you want this.
