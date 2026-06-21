# getting started

## Build

The dashboard frontend is embedded in the binary, so `go install` from a clean checkout
won't work (the built `web/dist` is gitignored). Build from source:

```bash
git clone https://github.com/Elsayed91/yara
cd yara
cd web && npm ci && npm run build && cd ..
go build -o bin/yara ./cmd/yara/
```

Or grab a binary from the GitHub releases page if one exists for your platform.

Put it on your PATH. The rest of these docs assume `yara` resolves.

## Init a project

From your project root:

```bash
yara --init
```

This writes `.yara/profile.yaml` (your config), creates `.yara/tasks/`, adds `.yara/`
to `.gitignore`, and registers the project with the dashboard. The whole `.yara/`
directory is local and gitignored — it's not meant to be committed.

Edit the profile to add rules and pick an engine. See [profile.md](profile.md).

## One-off task (brownfield)

No task file, just a thing you want done:

```bash
yara "add a --json flag to the export command and update its tests"
```

It sends one task to the agent against your working tree. Good for small, well-scoped
changes. For anything multi-step, write a task file.

## Run a loop

```bash
yara --tasks .yara/tasks/work.yaml
```

Format is auto-detected from the extension (`.md`, `.yaml`, `.json`). The loop works
through incomplete tasks one at a time, marking each `completed` in the file as it goes.
Re-running picks up where it left off.

```bash
yara --tasks .yara/tasks/work.yaml --parallel   # run groups concurrently
yara --tasks .yara/tasks/work.yaml --dry-run     # print prompts, run nothing
```

## The dashboard

A loop auto-starts a local dashboard server (default `localhost:9876`) and connects to
it, unless you pass `--no-ui`. Open it in a browser to watch streaming output, pause /
resume / stop, answer questions, and resolve merge conflicts.

Run the server on its own:

```bash
yara server                 # localhost:9876
yara server --port 8080
```

See [dashboard.md](dashboard.md).

## Useful commands

```bash
yara --config         # print resolved config
yara profile          # show the active profile
yara profile-edit     # open it in $EDITOR
yara track / untrack  # register / unregister this project with the dashboard
yara clean-worktrees  # remove leftover parallel worktrees
```
