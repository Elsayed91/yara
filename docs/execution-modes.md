# execution modes

Four ways to schedule the same task list. Default is sequential; the rest you opt into.

How a mode gets picked:

- `--parallel` on the CLI → parallel.
- any task has `depends_on` → dag, automatically.
- `config.mode` in the task file → that mode.
- otherwise → sequential.

## sequential

One task at a time, in file order, against your working tree. Each task: build the
prompt, run the agent, capture the diff, run hooks, commit, mark complete. A failure
stops the loop (unless a hook says otherwise — see [hooks.md](hooks.md)).

This is the default and the most predictable. Use it unless you have a reason not to.

```bash
yara --tasks work.yaml
```

`--worktree` runs the whole sequential loop inside an isolated git worktree instead of
your checkout, so your working tree stays untouched until you merge.

## parallel

Tasks are batched by `parallel_group`. Same group number → they run concurrently, each
in its own git worktree. Groups run in ascending order; the loop waits for a group to
finish (and merges its branches back) before starting the next.

```yaml
config:
  mode: parallel
  max_parallel: 3
tasks:
  - title: "Add tests for the auth package"
    parallel_group: 1
  - title: "Add tests for the billing package"
    parallel_group: 1
  - title: "Update the README with the new test layout"
    parallel_group: 2
```

Group 1's two tasks run together; group 2 runs after both land. `--max-parallel` caps
how many run at once. Merge conflicts are tracked and, by default, the agent attempts to
resolve them; unresolved ones escalate to the dashboard.

Use when tasks are independent and touch different areas.

## pipeline

Lanes. Tasks in the same `pipeline` run **sequentially in a shared worktree**; different
pipelines run **in parallel**. It's "several independent sequential loops at once."

```yaml
config:
  mode: pipeline
tasks:
  - title: "Backend: add the /export endpoint"
    pipeline: backend
  - title: "Backend: add endpoint tests"
    pipeline: backend
  - title: "Frontend: add the export button"
    pipeline: frontend
  - title: "Frontend: wire it to the endpoint"
    pipeline: frontend
```

`backend` runs its two tasks in order; `frontend` does the same alongside it. Use when
you have a few ordered streams of work that don't depend on each other.

## dag

Explicit dependencies. Give tasks an `id` and list what they `depends_on`. The scheduler
runs everything whose dependencies are done, in waves, until none remain. A failed task
blocks its descendants; unrelated branches keep going.

```yaml
tasks:
  - id: schema
    title: "Design and migrate the DB schema"
  - id: api
    title: "Build the API on top of the schema"
    depends_on: [schema]
  - id: ui
    title: "Build the UI against the API"
    depends_on: [api]
  - id: docs
    title: "Document the schema"
    depends_on: [schema]
```

`api` waits for `schema`; `ui` waits for `api`; `docs` runs as soon as `schema` is done,
in parallel with `api`. Cycles and missing dependency IDs are rejected before anything
runs. Setting `depends_on` is all you need — dag mode turns on by itself.

Use when ordering matters and isn't a simple line.

## branches, PRs, commits — the fine print

- **Commits**: by default the agent is instructed to commit its own work. `--no-commit`
  tells it not to. This is a prompt instruction, not a hard guarantee — a misbehaving
  agent could skip it. Check the diff if it matters.
- **PRs** (`--create-pr` / `--draft-pr`) and **`--branch-per-task`** currently apply to
  **sequential mode only**. Under `--parallel` they're ignored; parallel branches merge
  back into the base branch instead of opening PRs.
- **Merging** parallel/pipeline/dag branches into the base happens automatically unless
  you pass `--no-merge`. `on_merge` hooks fire here (so they never fire in plain
  sequential, which has no merge step).
