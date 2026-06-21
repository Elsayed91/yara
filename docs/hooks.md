# hooks

Shell commands that run at fixed points in the loop. Use them to gate work on your own
build/test/lint — the agent doesn't proceed past a hook that fails.

Define them in the profile (`hooks:`) or in a task file's `config.hooks`. Per-task
overrides go on the task's `hooks:`.

```yaml
hooks:
  pre_loop:
    - "git pull --rebase"
  post_task:
    - "go build ./..."
    - "go test ./..."
  on_failure: ai-fix
  max_fix_attempts: 3
  timeout: 300
```

## When each runs

| Hook | Fires | Failure |
|------|-------|---------|
| `pre_loop` | once, before any task | aborts the loop |
| `pre_task` | before each task | handled per `on_failure` |
| `post_task` | after each task | handled per `on_failure` — gates completion |
| `post_loop` | once, after all tasks | logged, non-fatal |
| `on_merge` | after a branch merges to base (parallel/pipeline/dag only) | aborts |

Commands in a list run in order; the first non-zero exit stops the chain. Each command
gets `timeout` seconds (default 300).

`post_task` is the workhorse: put your `build` + `test` here and the loop won't call a
task done until they pass.

## on_failure

What to do when a task or its hooks fail:

| Value | Behavior |
|-------|----------|
| `abort` | stop the loop (default) |
| `skip` | mark the task done anyway, move on |
| `retry` | re-run the task (bounded by `max_retries`) |
| `ai-fix` | feed the failure back to the agent and let it try to fix, up to `max_fix_attempts` |

`ai-fix` is the interesting one: on a failing `post_task`, it builds a prompt from the
failure output, re-runs the agent, then re-runs the hooks — looping until they pass or
`max_fix_attempts` (default 3) is spent. If it never passes, the loop aborts without
marking the task complete.

## Per-task overrides

```yaml
tasks:
  - title: "Touch the generated protobufs"
    skip_hooks: true                 # this task runs no hooks at all
  - title: "Risky migration"
    hooks:
      post_task:
        - "make verify-migration"
      on_failure: abort              # don't ai-fix this one
```

`skip_hooks: true` turns off hooks for that task entirely. Otherwise per-task `hooks`
replace the loop-level ones for that task.
