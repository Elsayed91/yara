# task files

A task file is the work list. Three formats — pick by extension; behavior is identical.

## Markdown

Checkbox list. Dead simple, no config block, sequential only. The agent flips `[ ]` to
`[x]` as it finishes.

```markdown
# Refactor auth

- [ ] Extract token validation into its own package
- [ ] Add table-driven tests for the validator
- [x] Already done, skipped
```

Point a folder at the loop instead of a single file and it reads every `.md` in it,
alphabetically.

## YAML / JSON

Structured. Required for parallel, pipeline, dag, per-task overrides, and a `config:`
block. YAML shown below; JSON is the same shape with the same field names.

```yaml
config:
  mode: sequential          # sequential | parallel | pipeline | dag
  engine: claude
  model: sonnet
  max_parallel: 3

tasks:
  - id: extract             # optional, but required if other tasks depend on it
    title: "Extract token validation into its own package"
  - title: "Add table-driven tests for the validator"
    completed: false
```

## Task fields

| Field | Type | Notes |
|-------|------|-------|
| `id` | string | Optional. Needed only as a `depends_on` target. |
| `title` | string | The task. This is the prompt. Required. |
| `completed` | bool | Set true to skip. The loop writes this back as it goes. |
| `parallel_group` | int | Group number for parallel mode. Same number → runs together. |
| `pipeline` | string | Lane name for pipeline mode. |
| `depends_on` | [string] | Task IDs that must finish first (dag mode). |
| `model` | string | Override the engine model for this task. |
| `engine` | string | Override the engine for this task. |
| `hooks` | object | Per-task `pre_task` / `post_task` / `on_failure` overrides. |
| `skip_hooks` | bool | Disable all hooks for this task. |

`parallel_group`, `pipeline`, and `depends_on` are **mutually exclusive** — a task uses
at most one. The loader rejects files that mix them.

## The `config:` block

File-level settings. Every field is overridable by a CLI flag.

| Field | Notes |
|-------|-------|
| `mode` | `sequential` (default) / `parallel` / `pipeline` / `dag`. |
| `max_parallel` | Concurrency cap for parallel/pipeline. |
| `engine`, `model` | Defaults for all tasks. |
| `engine_args` | Extra args passed straight to the engine CLI. |
| `worktree` | Run sequential tasks in an isolated worktree. |
| `branch_per_task` | Branch per task (sequential only). |
| `base_branch` | Merge / PR target. |
| `create_pr`, `draft_pr` | Open a PR after a task (sequential only — see execution-modes). |
| `max_retries`, `retry_delay` | Per-task retry behavior. |
| `quota_wait`, `quota_check_interval` | Wait out provider rate limits. |
| `max_iterations` | Hard cap on total iterations (0 = unlimited). |
| `merge.ai_resolve` | AI-assisted conflict resolution on merge (default true). |
| `hooks` | Loop-level hooks. See [hooks.md](hooks.md). |
| `cost_limits` | Budget. See [reliability-and-cost.md](reliability-and-cost.md). |

Top-level `engine`, `model`, `max_parallel`, `engine_args` are also accepted as a
shorthand when there's no `config:` block.

## Picking a format

- **Markdown** — a quick checklist, sequential, no ceremony.
- **YAML** — anything with parallelism, dependencies, overrides, or a budget.
- **JSON** — same as YAML, when something upstream generates it.
