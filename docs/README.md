# yara docs

Autonomous coding loops on Claude Code. You hand it a list of tasks, it works through
them — running the agent, capturing diffs, committing, retrying, and reporting — while
you watch from a dashboard or walk away.

This is alpha. What's documented here is what actually runs. If a knob isn't in these
docs, assume it doesn't work yet.

## Read in order

1. [getting-started.md](getting-started.md) — build it, init a project, run your first loop.
2. [task-files.md](task-files.md) — how to describe work (markdown / yaml / json) + full schema.
3. [execution-modes.md](execution-modes.md) — sequential, parallel, pipeline, dag. When to use which.
4. [hooks.md](hooks.md) — run commands around tasks; auto-fix on failure.
5. [reliability-and-cost.md](reliability-and-cost.md) — retries, quota waits, watchdogs, budgets.
6. [dashboard.md](dashboard.md) — the web UI, loop control, human-in-the-loop.
7. [profile.md](profile.md) — the per-project config file.

Runnable examples live in [examples/](examples/).

## The mental model

```
profile (.yara/profile.yaml)   ── per-project rules, engine, budgets, hooks
task file (.yara/tasks/*.yaml) ── the work: a list of tasks + a config block
        │
        ▼
   yara --tasks file            ── runs the loop, connects to the dashboard
        │
        ├─ sequential   one task at a time
        ├─ parallel     groups of tasks across git worktrees
        ├─ pipeline     ordered lanes, lanes run in parallel
        └─ dag          tasks with depends_on, scheduled by readiness
```

Config precedence: **CLI flag > task-file `config:` block > profile > default.**

## Engines

Claude only, for now. `claude` (default) and `ccs-claude` (`--ccs`, for a CCS work
profile). Other adapters exist in the tree but are disabled — selecting one errors out.
