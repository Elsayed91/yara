# Yara: Complete User Workflows, Execution Modes, and Critical Path Analysis

> **Purpose**: Exhaustive catalog of every user-facing workflow, execution mode combination,
> edge case, and failure scenario. This document serves as the test plan foundation before release.

---

## Table of Contents

1. [Execution Modes Overview](#1-execution-modes-overview)
2. [Workflow 1: Single Task (Brownfield)](#2-workflow-1-single-task-brownfield)
3. [Workflow 2: Sequential Loop](#3-workflow-2-sequential-loop)
4. [Workflow 3: Parallel Execution](#4-workflow-3-parallel-execution)
5. [Workflow 4: Pipeline Execution](#5-workflow-4-pipeline-execution)
6. [Workflow 5: DAG Execution](#6-workflow-5-dag-execution)
7. [Workflow 6: Dashboard Server + Live Control](#7-workflow-6-dashboard-server--live-control)
8. [Workflow 7: Continue / Restart Stopped Loop](#8-workflow-7-continue--restart-stopped-loop)
9. [Workflow 8: Human-in-the-Loop (HITL)](#9-workflow-8-human-in-the-loop-hitl)
10. [Workflow 9: Hooks Lifecycle](#10-workflow-9-hooks-lifecycle)
11. [Workflow 10: Cost Limits and Budget Control](#11-workflow-10-cost-limits-and-budget-control)
12. [Workflow 11: Merge and Conflict Resolution](#12-workflow-11-merge-and-conflict-resolution)
13. [Workflow 12: Multi-Engine Support](#13-workflow-12-multi-engine-support)
14. [Task File Formats and Validation](#14-task-file-formats-and-validation)
15. [Configuration Precedence](#15-configuration-precedence)
16. [Git Operations Matrix](#16-git-operations-matrix)
17. [Critical Edge Cases Catalog](#17-critical-edge-cases-catalog)
18. [Failure Modes and Recovery](#18-failure-modes-and-recovery)
19. [Cross-Cutting Concerns](#19-cross-cutting-concerns)
20. [Test Scenarios Matrix](#20-test-scenarios-matrix)

---

## 1. Execution Modes Overview

Yara supports four execution modes, plus a single-task mode:

| Mode | Config Value | Trigger | Isolation | Merge Phase | Task Dependencies |
|------|-------------|---------|-----------|-------------|-------------------|
| Single Task | N/A | `yara "do X"` | None | No | No |
| Sequential | `sequential` | Default | Shared worktree | No (unless `branch_per_task`) | No |
| Parallel | `parallel` | `--parallel` or `mode: parallel` | Worktree per agent (sandbox fallback) | Yes, after each batch | Via `parallel_group` |
| Pipeline | `pipeline` | `mode: pipeline` | Worktree per pipeline | Yes, after all pipelines | Sequential within pipeline |
| DAG | `dag` | `mode: dag` or auto-detected from `depends_on` | Worktree per task (sandbox fallback) | Yes, after each wave | Explicit `depends_on` |

### Mode Resolution Logic (run.go)

```
1. Start with file config mode (default: sequential)
2. If --parallel CLI flag set → force parallel
3. If still sequential AND any task has depends_on → auto-switch to DAG
4. If --max-parallel 0 → fallback to sequential regardless
```

---

## 2. Workflow 1: Single Task (Brownfield)

### Command
```bash
yara "Add error handling to the login endpoint"
yara --claude "Fix the broken test in auth_test.go"
yara --sonnet "Refactor the database layer"
```

### Flow
1. Load profile from `.yara/profile.yaml` (optional)
2. Check engine availability (`which claude`)
3. Build prompt with task text + profile rules + boundaries
4. Execute engine with retry (up to 3 attempts, exponential backoff)
5. Try streaming first; fall back to non-streaming if unsupported
6. On success: emit `task.completed`, show token summary
7. On failure: emit `task.failed`, show error

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| S1 | No `.yara/` directory exists | Works fine - profile is optional |
| S2 | Engine binary not in PATH | Error: "engine X not available" before execution |
| S3 | Rate limit hit on first attempt | Retry with backoff, up to 3 attempts |
| S4 | Fatal auth error | Immediate abort, no retry |
| S5 | Engine idle for >15 min | SIGKILL process, exit code 124, retry as retryable |
| S6 | Prompt contains shell metacharacters | Claude: passed via stdin on Windows; direct arg on Unix |
| S7 | Very long prompt (>ARG_MAX) | Risk: exec fails. Only Claude/Copilot handle via stdin/file |
| S8 | User Ctrl+C during execution | Signal handler runs cleanup, exits 130 |
| S9 | `--dry-run` flag | Shows what would run without executing |
| S10 | `--model sonnet` override | Passed to engine via `--model` flag |
| S11 | Profile has `boundaries` set | Boundaries injected into prompt as system instructions |
| S12 | Profile has `rules` set | Rules injected into prompt as system instructions |
| S13 | `-- --custom-flag` engine args | Passed through to engine CLI verbatim |
| S14 | Dashboard server running | Events emitted via WebSocket (Noop sink if not) |
| S15 | `--no-commit` flag | Auto-commit disabled |

---

## 3. Workflow 2: Sequential Loop

### Commands
```bash
yara --tasks tasks.yaml
yara --tasks tasks.md
yara --tasks ./my-tasks/           # Markdown folder
yara --github owner/repo           # GitHub issues
yara --github owner/repo --github-label bug
```

### Flow
1. Load profile + detect task source type (YAML/JSON/MD/GitHub)
2. Apply config hierarchy: Profile -> Task File Config -> CLI Flags
3. Validate config (mode, on_failure values, etc.)
4. Create `CachedTaskSource` wrapper (batches writes, 1s debounce)
5. Check engine availability
6. Run `pre_loop` hooks
7. **Loop**: For each incomplete task:
   a. `checkPauseOrStop()` — poll command channel
   b. `GetNextTask()` from source
   c. Check iteration limit
   d. Create branch if `branch_per_task: true`
   e. Drain human guidance messages
   f. Run `pre_task` hooks
   g. Build prompt (task body + rules + boundaries + skills)
   h. Execute with retry via `WithRetry()`
   i. Handle result:
      - **Success**: Run `post_task` hooks -> `finalizeTaskSuccess()` -> `MarkComplete()`
      - **Retryable error**: Record deferred, abort loop (retry on next run)
      - **Fatal error**: Abort all remaining tasks
      - **Non-fatal error**: Mark complete, continue
   j. Check cost limits
   k. Return to base branch (if branching)
8. Run `post_loop` hooks
9. Flush cached task source
10. Emit summary with token counts

### Task Mutation

| Source | How Completion is Recorded |
|--------|---------------------------|
| YAML | `completed: true` written back to file (full file rewrite) |
| JSON | `completed: true` written back to file (full file rewrite) |
| Markdown | `- [ ] task` -> `- [x] task` (line replacement) |
| Markdown Folder | Same as markdown, per-file |
| GitHub | `gh issue close <number>` |

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| SQ1 | All tasks already completed | Loop exits immediately (0 remaining) |
| SQ2 | Task file modified externally mid-loop | CachedTaskSource detects via mtime; reloads |
| SQ3 | Empty task file | 0 tasks, loop exits cleanly |
| SQ4 | Task file deleted mid-loop | Next `GetNextTask()` returns error |
| SQ5 | `max_iterations: 5` with 10 tasks | Stops after 5 tasks, remaining left incomplete |
| SQ6 | `branch_per_task: true` | Creates `yara/<slugified-title>` branch per task, returns to base after |
| SQ7 | Branch already exists for task | Falls back to `git checkout` (no `-b`) |
| SQ8 | Dirty working directory + branching | Stashes changes, switches branch, pops stash after |
| SQ9 | Stash pop fails | Silently ignored (changes may be lost) |
| SQ10 | `create_pr: true` after task | Pushes branch, runs `gh pr create` |
| SQ11 | `gh` not installed + `create_pr` | PR creation silently fails, task still marked complete |
| SQ12 | GitHub source + rate limit | 30s cache TTL; `gh issue list` may fail |
| SQ13 | Markdown with Windows line endings | Normalized to Unix (`\r\n` -> `\n`) |
| SQ14 | Deferred task from previous run | Checks deferred count; if >= MaxRetries, permanent fail |
| SQ15 | CachedTaskSource flush fails | Retries up to 3 times; data may be lost on crash |
| SQ16 | Task body is empty (title only) | Title used as prompt |
| SQ17 | Multiple tasks with same title (YAML) | Allowed but confusing; ID resolves to explicit `id` or title |
| SQ18 | `--no-merge` flag | No effect in sequential mode (no merge phase) |
| SQ19 | Loop paused via dashboard | `checkPauseOrStop()` blocks until resume/stop |
| SQ20 | Loop stopped via dashboard | `checkPauseOrStop()` returns true, loop exits |

---

## 4. Workflow 3: Parallel Execution

### Commands
```bash
yara --tasks tasks.yaml --parallel
yara --tasks tasks.yaml --parallel --max-parallel 5
yara --tasks tasks.yaml --parallel --sandbox
```

### Task File (parallel_group)
```yaml
config:
  mode: parallel
  max_parallel: 3

tasks:
  - title: "Add user auth"
    parallel_group: 1
  - title: "Add logging"
    parallel_group: 1
  - title: "Fix CSS layout"
    parallel_group: 1
  - title: "Write API docs"
    parallel_group: 2
  - title: "Add rate limiting"
    parallel_group: 2
```

### Flow
1. Determine isolation: worktrees (default) or sandboxes (`--sandbox`)
2. Save starting branch for post-merge restoration
3. **Batch loop**: Process tasks in batches (capped by `max_parallel`):
   a. Get next batch via `GetTasksInGroup()` (same `parallel_group`)
   b. Pre-assign agent numbers (global counter across batches)
   c. Spawn goroutines per task:
      - **Worktree path**: `git worktree add` -> execute in worktree -> collect result
      - **Sandbox path**: Copy repo -> symlink read-only dirs -> execute -> commit changes
      - **Fallback**: If worktree fails (`.git/worktrees` error), retry in sandbox
   d. Wait for all goroutines (WaitGroup)
   e. Process results:
      - Success: compute diff, emit `task.completed`, mark complete
      - Retryable error: defer task, stop batch
      - Fatal error: count failure
   f. Cleanup: sandboxes inline, worktrees in parallel goroutines
   g. **Merge phase**: `MergeWithConflictTracking()` for completed branches
   h. Run `on_merge` hooks
4. Repeat for next batch (next `parallel_group`)

### Worktree Isolation Details

| Aspect | Detail |
|--------|--------|
| Branch naming | `yara/agent-{N}-{uniqueID}-{slug}` |
| Worktree dir | `.yara/worktrees/agent-{N}-{uniqueID}` |
| Unique ID | millisecond timestamp + 6 random alphanumeric chars |
| Base branch | Checked out in worktree |
| Task file | Copied to worktree if needed |
| `.yara/` changes | Ignored during cleanup (infrastructure files) |
| Uncommitted user changes | Worktree left in place (not cleaned up) |

### Sandbox Isolation Details

| Aspect | Detail |
|--------|--------|
| Sandbox dir | `.yara/sandbox-{timestamp}-{suffix}` |
| Symlinked dirs | `node_modules`, `.git`, `.yara`, `vendor`, `venv`, `__pycache__`, `.yarn`, `.cache` |
| Copied dirs | `src`, `lib`, `app`, `pages`, `components`, config files |
| Git operations | Serialized via `GitMutex` (shared `.git`) |
| Branch creation | After execution, from original repo |
| Cleanup | `os.RemoveAll` with retry (5 attempts, exponential backoff) |

### Merge Phase Details (per batch)

```
1. Parallel: Pre-merge analysis (git diff for each branch)
2. Sort branches by conflict likelihood (clean first)
3. Sequential: Merge each branch (git merge --no-ff)
   - On conflict: try AI resolution if ai_resolve: true
   - On AI failure: abort merge, persist conflict state
4. Parallel: Delete successfully merged branches
```

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| P1 | All tasks in same `parallel_group` | Single batch, all run concurrently |
| P2 | Tasks in different groups | Group 1 runs and merges, then group 2 |
| P3 | `parallel_group: 0` (default) | Treated as sequential (not grouped) |
| P4 | `--max-parallel 1` with parallel mode | One agent at a time (serial with isolation overhead) |
| P5 | `--max-parallel 0` | Fallback to sequential mode entirely |
| P6 | Two agents modify same file | Merge conflict at merge phase |
| P7 | Worktree creation fails (nested worktree) | `CanUseWorktrees()` returns false -> sandbox |
| P8 | Worktree creation fails (`.git/worktrees` error) | Fallback to sandbox for that agent |
| P9 | Agent leaves uncommitted changes | Worktree left in place, branch preserved |
| P10 | Dirty working directory before merge | Stashed before merge, restored after |
| P11 | Merge conflict + `ai_resolve: true` | AI engine attempts resolution with conflict markers |
| P12 | Merge conflict + `ai_resolve: false` | Conflict persisted to `.yara/conflicts.json`, event emitted |
| P13 | AI resolution fails | Merge aborted, conflict state saved, blocked tasks computed |
| P14 | Multiple merge conflicts in batch | Each processed sequentially; clean merges first |
| P15 | Agent times out (idle 15 min) | Process killed, retryable error, task deferred |
| P16 | All agents fail in batch | All tasks deferred or failed; next batch proceeds |
| P17 | `--sandbox` flag on non-Unix system | Symlinks may fail (Windows admin required) |
| P18 | Sandbox cleanup fails (EBUSY) | Retries 5 times with backoff; logs warning |
| P19 | Git mutex contention in sandbox mode | Sequential commits (bottleneck with many agents) |
| P20 | Branch name collision | Near-impossible (ms timestamp + 6 random chars) but no explicit check |
| P21 | `--no-merge` flag | Skip merge phase entirely (branches left unmerged) |
| P22 | Worktree cleanup fails | Logged but doesn't fail batch; `git worktree prune` at end |
| P23 | Mixed parallel_groups with different engines | Per-task engine override applied |
| P24 | One task in group fails, others succeed | Failed task deferred; successful tasks merged |
| P25 | `on_merge` hooks fail + `on_failure: abort` | Merge phase aborted, execution halts |

---

## 5. Workflow 4: Pipeline Execution

### Task File
```yaml
config:
  mode: pipeline
  max_parallel: 3

tasks:
  - title: "Set up database schema"
    pipeline: backend
  - title: "Implement user model"
    pipeline: backend
  - title: "Add API endpoints"
    pipeline: backend
  - title: "Create login page"
    pipeline: frontend
  - title: "Add form validation"
    pipeline: frontend
  - title: "Write Terraform config"
    pipeline: infra
```

### Flow
1. Get all pipeline names via `GetPipelineNames()` (unique, declaration order)
2. **Requires worktrees** (no sandbox fallback for pipeline mode)
3. Build pipeline work items
4. Semaphore pattern: up to `max_parallel` pipelines run concurrently
5. **Per-pipeline (goroutine)**:
   a. Create worktree: `yara/pipeline-{N}-{pipelineName}`
   b. Run tasks **sequentially** within the pipeline (pipelineRunner)
   c. Each task sees previous task's changes (shared worktree within pipeline)
   d. Accumulate results (branch name, token counts)
6. Collect all pipeline results
7. **Merge phase**: Merge all pipeline branches back to base branch
8. Run `on_merge` hooks

### Key Semantics
- Tasks **within** a pipeline: sequential (they build on each other)
- Tasks **across** pipelines: parallel (isolated in separate worktrees)
- Pipeline order determined by declaration order of first task in each pipeline

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| PL1 | Single pipeline with all tasks | Functionally sequential in a worktree |
| PL2 | Pipeline with single task | Worktree created for one task |
| PL3 | More pipelines than `max_parallel` | Excess pipelines wait for semaphore slot |
| PL4 | Task without `pipeline` field | **Validation error** (pipeline mode requires all tasks have pipeline) |
| PL5 | Mix of `pipeline` and `parallel_group` | **Validation error** (mutually exclusive) |
| PL6 | Pipeline task fails mid-sequence | Remaining tasks in that pipeline skipped |
| PL7 | Two pipelines modify same file | Merge conflict at merge phase |
| PL8 | `--sandbox` flag in pipeline mode | **Ignored** - pipeline requires worktrees |
| PL9 | Worktrees unavailable (nested worktree) | **Fatal**: Pipeline mode cannot fall back to sandbox |
| PL10 | Pipeline names with special characters | Slugified in branch name |
| PL11 | Empty pipeline (no tasks) | Pipeline skipped |
| PL12 | Pipeline A depends on Pipeline B output | **Not supported** - pipelines are isolated. Use DAG mode instead. |
| PL13 | `depends_on` + `pipeline` on same task | **Validation error** (mutually exclusive) |
| PL14 | Per-task engine/model override in pipeline | Applied per task within pipeline runner |
| PL15 | Pipeline task has `skip_hooks: true` | Hooks skipped for that task only |

---

## 6. Workflow 5: DAG Execution

### Task File
```yaml
config:
  mode: dag
  max_parallel: 4

tasks:
  - title: "Set up project structure"
    id: setup
  - title: "Create database schema"
    id: db-schema
    depends_on: [setup]
  - title: "Implement user model"
    id: user-model
    depends_on: [db-schema]
  - title: "Implement auth service"
    id: auth
    depends_on: [db-schema]
  - title: "Build API endpoints"
    id: api
    depends_on: [user-model, auth]
  - title: "Add frontend pages"
    id: frontend
    depends_on: [setup]
  - title: "Integration tests"
    id: integration
    depends_on: [api, frontend]
```

### DAG for above:
```
setup ──┬── db-schema ──┬── user-model ──┬── api ──┬── integration
        │               └── auth ────────┘         │
        └── frontend ──────────────────────────────┘
```

### Flow
1. Get all tasks including completed via `GetAllTasksIncludingCompleted()`
2. Build DAG graph: `dag.Build(nodes)`
3. Validate: cycle detection, missing dependencies, self-loops
4. Initialize `completed` set from already-completed tasks
5. Determine isolation (worktree/sandbox)
6. **Wave loop**:
   a. `checkPauseOrStop()`
   b. `graph.ReadySet(completed, inFlight)` — tasks with all deps satisfied
   c. Filter out blocked/failed tasks
   d. Cap to available slots (`max_parallel - inFlight`)
   e. Launch ready tasks in goroutines (worktree or sandbox)
   f. Collect results:
      - **Success**: Add to `completed`, compute diff, emit event, merge branch
      - **Failure**: Add to `failed`, compute `graph.Descendants(id)`, mark all as `blocked`
   g. Merge completed branches after wave
   h. Repeat until no more ready tasks
7. Log final summary (blocked tasks count)

### Auto-Detection
If `mode` is not set (defaults to sequential) but any task has `depends_on`, mode is **auto-switched to DAG**. This does NOT happen if `--parallel` CLI flag is set.

### Failure Propagation
When task X fails:
1. X marked as `failed`
2. All transitive descendants of X computed via `graph.Descendants(X)`
3. Each descendant marked as `blocked` with `blockedBy` = X
4. `task.blocked` events emitted for each
5. Blocked tasks never execute

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| D1 | Circular dependency (A->B->C->A) | `dag.Validate()` detects cycle, returns error before execution |
| D2 | Self-dependency (A depends on A) | `dag.Validate()` detects, returns error |
| D3 | Missing dependency (depends on non-existent ID) | `dag.Validate()` detects, returns error |
| D4 | Duplicate task IDs | `dag.Build()` returns error |
| D5 | Diamond dependency (A->B,C; B,C->D) | D runs after both B and C complete |
| D6 | Task with no dependencies | Runs in first wave |
| D7 | All tasks independent (no depends_on) | All run in parallel (limited by max_parallel) |
| D8 | Long chain (A->B->C->D->E) | One task per wave, sequential execution |
| D9 | Wide fan-out (A -> B,C,D,E,F) | B,C,D,E,F all run in next wave (capped by max_parallel) |
| D10 | Task fails early in chain | All downstream tasks blocked |
| D11 | Leaf task fails | Only that task fails; no cascading |
| D12 | Previously completed tasks (resumed DAG) | Completed set initialized from task source; skipped |
| D13 | All tasks already completed | Wave loop exits immediately |
| D14 | `depends_on` + `parallel_group` | **Validation error** (mutually exclusive) |
| D15 | `depends_on` + `pipeline` | **Validation error** (mutually exclusive) |
| D16 | Merge conflict between wave branches | Handled same as parallel: AI resolve or persist |
| D17 | Blocked task count in summary | Logged at end with blocked-by attribution |
| D18 | Auto-detect DAG + `--parallel` flag | `--parallel` takes priority, DAG not auto-detected |
| D19 | 100+ tasks in DAG | Should work but may be slow (wave-by-wave, sequential merges) |
| D20 | Mixed: some tasks have depends_on, some don't | Auto-detects DAG; tasks without deps run in wave 1 |

---

## 7. Workflow 6: Dashboard Server + Live Control

### Commands
```bash
# Terminal 1: Start server
yara server
yara server --port 8080

# Terminal 2: Run loop (auto-connects)
yara --tasks tasks.yaml --parallel

# Or specify server explicitly
YARA_SERVER_ADDR=localhost:8080 yara --tasks tasks.yaml
```

### Server Initialization
1. Create event bus, SQLite store (`~/.yara/dashboard.db`), registry, WebSocket hub
2. Load persisted loops from database
3. Wire event bus to registry materializer + WebSocket hub
4. Start hub goroutine
5. Start auto-prune (every 5 min: max 50 completed, 7-day TTL)
6. Start task file scanner (polls tracked projects every 5 sec)
7. Serve REST API + WebSocket + embedded React frontend

### CLI-to-Dashboard Connection
1. CLI reads `YARA_SERVER_ADDR` (default: `localhost:9876`)
2. Connects to `/internal/ws` WebSocket
3. Sends registration payload (project, engine, mode, task count)
4. Server assigns/reuses loop ID
5. Events flow: CLI -> bridge -> server -> event bus -> hub -> dashboard clients

### Dashboard Real-Time Updates
- Dashboard connects to `/ws` WebSocket
- Receives snapshot on connect (all loops, uptime)
- Subscribes to specific loop IDs for detail view
- Receives events filtered by subscription (summary vs detail)

### Pause/Resume/Stop Flow
```
Dashboard UI -> POST /api/v1/loops/{id}/pause
            -> Registry.SendCommand(id, "pause")
            -> Command channel
            -> /internal/ws handler reads and forwards
            -> JSON: {"type":"command","command":"pause"}
            -> CLI bridge receives
            -> execution.checkPauseOrStop() blocks
            -> Emits EventLoopStateChanged(paused)
```

### REST API Endpoints

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/loops` | List all loops |
| GET | `/api/v1/loops/{id}` | Get loop detail |
| GET | `/api/v1/loops/{id}/events` | Get loop events |
| POST | `/api/v1/loops/{id}/pause` | Pause loop |
| POST | `/api/v1/loops/{id}/resume` | Resume loop |
| POST | `/api/v1/loops/{id}/stop` | Stop loop |
| POST | `/api/v1/loops/{id}/continue` | Restart stopped loop |
| POST | `/api/v1/loops/{id}/terminate` | Force-kill via WebSocket close |
| DELETE | `/api/v1/loops/{id}` | Delete loop from registry |
| POST | `/api/v1/loops/start` | Start new loop via server |
| GET | `/api/v1/projects` | List tracked projects |
| GET | `/api/v1/discovered` | Discovered task files in projects |
| GET | `/api/v1/server/status` | Server uptime, loop counts |
| GET | `/api/v1/conflicts` | All pending merge conflicts |
| GET | `/api/v1/conflicts/{id}` | Get specific conflict |
| POST | `/api/v1/conflicts/{id}/resolve` | Manual conflict resolution |
| POST | `/api/v1/conflicts/{id}/resolve-ai` | AI conflict resolution |
| POST | `/api/v1/conflicts/{id}/abort` | Abort conflict resolution |
| POST | `/api/v1/questions/{id}/answer` | Answer HITL question |
| GET | `/api/v1/questions/pending` | List pending questions |
| GET | `/api/v1/loops/{id}/questions` | Questions for loop |
| POST | `/api/v1/loops/{id}/message` | Send guidance to loop |

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| SV1 | Server not running when CLI starts | Noop sink used; CLI works without dashboard |
| SV2 | Server crashes mid-loop | Bridge reconnects (5 attempts, exponential backoff) |
| SV3 | All reconnect attempts fail | Bridge marked "dead"; events dropped silently |
| SV4 | SQLite database locked | Server falls back to in-memory ring buffer |
| SV5 | Multiple loops connected simultaneously | Each tracked independently in registry |
| SV6 | Dashboard client slow (full channel) | Events dropped for that client; warning logged |
| SV7 | Lifecycle event dropped | Dashboard state becomes stale (no recovery) |
| SV8 | Terminate request before connection tracked | Small race window; stop command sent as fallback |
| SV9 | Loop disconnects unexpectedly | Registry marks as completed; events preserved |
| SV10 | `YARA_SERVER_ADDR` incorrect/unreachable | Noop sink; CLI continues without server |
| SV11 | Port already in use | Server fails to start with address-in-use error |
| SV12 | Multiple dashboard tabs open | Each gets its own WebSocket, independent subscriptions |
| SV13 | Scanner finds deleted task file | Updates FileState to "deleted" |
| SV14 | Task file has new tasks after loop completed | Scanner flags `HasNewTasks: true` |

---

## 8. Workflow 7: Continue / Restart Stopped Loop

### Flow
1. Dashboard shows stopped/completed loop with task file
2. User clicks "Continue"
3. `POST /api/v1/loops/{id}/continue`
4. Server validates:
   - Loop state is `stopped` or `completed`
   - Loop has `TaskFile` (single-task loops cannot continue)
   - Project directory still exists
   - Task file still exists
5. Server spawns new CLI process:
   ```
   yara --tasks <taskFile> [--parallel] [--max-parallel N]
   Env: YARA_SERVER_ADDR=localhost:9876
   Env: YARA_CONTINUE_LOOP_ID=<original-id>
   ```
6. New process registers with `ContinueLoopID` set
7. Server reuses existing `LoopSession` (same ID, state -> running)
8. Events continue under original loop ID
9. Task source picks up where it left off (completed tasks already marked)

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| C1 | Continue loop that was never connected | Validation: loop exists but may not have task file |
| C2 | Task file path changed/moved | 404 error: "task file not found" |
| C3 | Project directory deleted | Error: "project directory not found" |
| C4 | All tasks already complete in file | Loop starts but exits immediately (0 remaining) |
| C5 | Continue a `running` loop | Validation error: can only continue stopped/completed |
| C6 | Continue a single-task loop | Error: "single-task loops cannot continue" |
| C7 | `YARA_CONTINUE_LOOP_ID` not set | New loop ID created (not a continuation) |
| C8 | Original loop ID not in registry | New session created with that ID |
| C9 | Continued loop fails immediately | State transitions: stopped -> running -> failed |
| C10 | Multiple continue requests for same loop | Race: second process may get new ID or error |

---

## 9. Workflow 8: Human-in-the-Loop (HITL)

### Configuration (profile.yaml)
```yaml
hitl:
  enabled: true
  default_timeout: 300
  checkin_interval: 5
  approval_gates:
    - pattern: "files_changed > 20"
      require: approval
      timeout: 300
      urgency: high
  agent_questions: true
```

### Approval Gates Flow
1. After task completion, `CheckApprovalGates()` evaluates patterns
2. Pattern: `"files_changed > N"` — checks git diff file count
3. If triggered: emits `EventHumanQuestion`, state -> `waiting_human`
4. Blocks execution until response received
5. On approve: continue
6. On reject: stop loop
7. On timeout: configurable (default: stop)

### Agent Questions Flow (emit watcher)
1. AI agent writes question to `.yara/emit-{loopId}-question.json`
2. EmitWatcher polls directory (100ms interval)
3. Reads question, forwards to HITL service
4. Service routes to appropriate channel (dashboard, Telegram, webhook)
5. Human responds
6. Response written to `.yara/emit-{loopId}-response.json`
7. AI agent reads response and continues

### Human Guidance Flow (non-blocking)
1. Dashboard user sends message via `POST /api/v1/loops/{id}/message`
2. Event bus publishes `EventHumanGuidance`
3. Bridge forwards to CLI via WebSocket
4. Execution layer drains guidance channel
5. Guidance appended to next task's prompt

### HITL Channels

| Channel | Blocking? | Implementation |
|---------|-----------|----------------|
| Dashboard (Web) | Yes (questions), No (guidance) | Registry blocking channels + events |
| Telegram | Yes (questions) | Bot API polling |
| Webhook | Yes (questions) | HTTP POST + callback |
| Agent Emit | Yes (questions) | File-based polling |

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| H1 | HITL disabled (default) | No approval gates, no questions, no guidance |
| H2 | Question timeout | State -> stopped (configurable) |
| H3 | Guidance sent before task starts | Queued in channel, drained at next task |
| H4 | Multiple questions pending | Each tracked independently by question ID |
| H5 | Question goroutine blocked + cleanup | Channel may not be drained; potential hang |
| H6 | Dashboard disconnects while question pending | Question remains in registry; times out |
| H7 | Telegram bot token invalid | HITL service Start() returns error |
| H8 | Webhook callback fails | Question times out |
| H9 | Approval gate on single-task mode | Still evaluated if HITL enabled |
| H10 | Escalation chain: no response after 60s | Action taken (notify, escalate) per chain config |

---

## 10. Workflow 9: Hooks Lifecycle

### Configuration
```yaml
# In profile.yaml or task file config:
hooks:
  pre_loop:
    - "npm install"
    - "go mod tidy"
  pre_task:
    - "echo Starting task $YARA_TASK_TITLE"
  post_task:
    - "npm run lint"
    - "npm run test"
  on_merge:
    - "npm run build"
  post_loop:
    - "echo All done!"
  on_failure: ai-fix    # retry | skip | abort | ai-fix
  max_fix_attempts: 3
  timeout: 300           # seconds per hook command
```

### Per-Task Hook Override
```yaml
tasks:
  - title: "Dangerous task"
    hooks:
      post_task:
        - "npm run test -- --coverage"
      on_failure: abort
  - title: "Trivial task"
    skip_hooks: true
```

### Hook Execution Details
- Commands run via `sh -c <command>` in `workDir`
- Sequential execution within a hook type (stops on first failure)
- Process group isolation for timeout killing
- Individual command timeout (default 300s)

### Environment Variables

| Variable | Available In | Description |
|----------|-------------|-------------|
| `YARA_TASK_ID` | pre_task, post_task | Current task ID |
| `YARA_TASK_TITLE` | pre_task, post_task | Current task title |
| `YARA_WORK_DIR` | All hooks | Working directory |
| `YARA_ATTEMPT` | pre_task, post_task | Current iteration number |
| `YARA_FIX_ATTEMPT` | post_task (ai-fix) | Current fix attempt number |
| `YARA_ENGINE` | All hooks | Engine name |
| `YARA_MODEL` | All hooks | Model name |
| `YARA_LOOP_ID` | All hooks | Loop identifier |
| `YARA_DIFF_FILE` | post_task | Path to diff file (if available) |
| `YARA_FILES_CHANGED` | post_task | Comma-separated changed files |

### on_failure Strategies (post_task)

| Strategy | Behavior |
|----------|----------|
| `skip` | Hook failure ignored; task marked successful |
| `abort` | Execution halts immediately; task NOT marked complete |
| `retry` | Loop aborted; task NOT marked complete (retried next run) |
| `ai-fix` | AI re-executes task to fix issue; re-runs hooks; up to `max_fix_attempts` |

### AI-Fix Loop Detail
```
1. Post-task hook fails
2. Build fix prompt: "The following hook failed: <cmd>\nError: <stderr>\nFix the code."
3. Re-execute task with AI engine
4. Re-run post_task hooks
5. If pass: finalize task
6. If fail: repeat (up to max_fix_attempts)
7. If all attempts exhausted: task NOT marked complete
```

### Hook Resolution Priority
```
1. Per-task hooks (task.Hooks) — highest
2. Loop-level hooks (task file config.hooks)
3. Profile-level hooks (profile.yaml hooks)
```

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| HK1 | Hook command not found | Non-zero exit; treated as hook failure |
| HK2 | Hook timeout exceeded | Process group killed with SIGKILL |
| HK3 | Hook writes to stdout | Captured but not shown (unless verbose) |
| HK4 | Hook modifies task file | May confuse task source (file reloaded on next read) |
| HK5 | `skip_hooks: true` on task | All hooks (pre_task + post_task) skipped for that task |
| HK6 | `on_failure: ai-fix` + `max_fix_attempts: 0` | Default 3 attempts used |
| HK7 | AI fix changes unrelated files | Hook re-runs on full state; may still fail |
| HK8 | Pre-task hook fails | Task skipped, marked complete (not retried) |
| HK9 | Multiple post_task commands, second fails | First command's effects persist |
| HK10 | Hook in parallel mode | Runs in agent's worktree/sandbox |
| HK11 | on_merge hook fails + `on_failure: skip` | Warning logged, execution continues |
| HK12 | on_merge hook fails + `on_failure: abort` | Execution halted |
| HK13 | No hooks configured | Hooks phase silently skipped |
| HK14 | Hook runs in sandbox | `YARA_WORK_DIR` is sandbox path |
| HK15 | `pre_loop` hook fails | Loop does not start |
| HK16 | `post_loop` hook fails | Loop results preserved; hook failure reported |

---

## 11. Workflow 10: Cost Limits and Budget Control

### Configuration
```yaml
# In task file or profile:
cost_limits:
  max_cost_per_task: 0.50      # USD per task
  max_cost_per_session: 5.00   # USD total
  max_tokens_in: 100000        # Input tokens total
  max_tokens_out: 50000        # Output tokens total
  on_limit: stop               # stop | pause | notify
```

### CLI Flags
```bash
yara --tasks tasks.yaml --max-cost 5.00 --max-cost-task 0.50
yara --tasks tasks.yaml --max-tokens-in 100000 --max-tokens-out 50000
```

### Flow
1. After each task completes, `CostTracker.CheckLimits()` called
2. Compares cumulative tokens/cost against limits
3. Actions:
   - `stop`: Emit `EventCostLimitReached`, break loop
   - `pause`: Emit event, wait for resume from dashboard
   - `notify`: Emit event, continue execution

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| CL1 | Cost exceeded mid-task | Task completes; limit checked after |
| CL2 | Engine doesn't report tokens (Codex) | Tokens = 0; cost limit ineffective |
| CL3 | Pause on limit + dashboard not connected | Loop hangs indefinitely |
| CL4 | Token limit + cost limit both set | First limit reached triggers action |
| CL5 | `on_limit: stop` in parallel mode | Current batch completes; loop stops after |
| CL6 | Resume after cost-pause | Execution continues from next task |
| CL7 | Cost limit = 0 | Triggers after first task |

---

## 12. Workflow 11: Merge and Conflict Resolution

### Merge Orchestration (parallel/pipeline/DAG modes)

```
Stage 1: Parallel pre-merge analysis (git diff per branch — no locks)
Stage 2: Sort branches by conflict likelihood (fewest overlapping files first)
Stage 3: Sequential merges (git merge --no-ff)
         On conflict:
           If ai_resolve: true → AI attempts resolution
           If AI fails → abort merge, save conflict state
           If ai_resolve: false → save conflict state immediately
Stage 4: Parallel branch deletion (successfully merged only)
```

### Conflict State Persistence (`.yara/conflicts.json`)
```json
{
  "conflicts": [{
    "id": "uuid",
    "branch": "yara/agent-3-...",
    "targetBranch": "main",
    "conflictedFiles": ["src/api.go", "src/handler.go"],
    "status": "pending",
    "taskTitle": "Add auth middleware",
    "taskId": "auth-task",
    "pipeline": "backend",
    "aiAttempted": true,
    "aiError": "AI failed to resolve all markers",
    "blockedTasks": [{"taskId": "api-tests", "title": "Write API tests"}],
    "createdAt": "2026-04-09T12:00:00Z",
    "resolvedAt": null
  }]
}
```

### Dashboard Conflict Resolution

| Method | Endpoint | Behavior |
|--------|----------|----------|
| Manual (keep ours) | `POST /conflicts/{id}/resolve` | Use target branch version |
| Manual (keep theirs) | `POST /conflicts/{id}/resolve` | Use source branch version |
| AI resolve | `POST /conflicts/{id}/resolve-ai` | AI engine resolves markers |
| Abort | `POST /conflicts/{id}/abort` | Leave conflict unresolved |

### AI Conflict Resolution Detail
1. Build prompt with conflict markers and file list
2. Instruct AI: read files, understand both versions, resolve, `git add`, `git commit --no-edit`
3. Execute engine in conflicted worktree
4. Check for remaining conflicts via `git status`
5. Return success/failure

### Blocked Tasks Computation
When conflict detected:
1. Identify task that produced the conflict
2. Find all remaining tasks dependent on that task's output
3. Mark as blocked with attribution
4. Emit `task.blocked` events

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| MG1 | No merge conflicts | All branches merged cleanly |
| MG2 | Conflict in binary file | AI resolution likely fails; manual resolution needed |
| MG3 | AI resolves but introduces bugs | No validation beyond conflict markers gone |
| MG4 | `git merge-base` fails (unrelated histories) | Pre-merge analysis returns nil; merge attempted anyway |
| MG5 | Merge in progress when starting new merge | Should not happen (sequential merges) |
| MG6 | Branch deleted before merge | Merge fails; branch not found error |
| MG7 | Multiple conflicts in same file | All must be resolved for merge to succeed |
| MG8 | Conflict state file corrupted | Load returns empty state; previous conflicts lost |
| MG9 | Process crashes during conflict state save | File partially written; JSON parse fails on reload |
| MG10 | Resolved conflict + new conflict in same batch | Each handled independently |
| MG11 | `on_merge` hook checks build | If build fails, configurable: skip/abort |
| MG12 | Three-way conflict (A modifies, B deletes) | Git marks as conflict; AI may struggle |

---

## 13. Workflow 12: Multi-Engine Support

### Supported Engines

| Engine | CLI Binary | Streaming | Token Reporting | Cost Reporting |
|--------|-----------|-----------|-----------------|----------------|
| Claude Code | `claude` | Yes | Yes (stream-json) | No |
| Claude via CCS | `ccs` | Yes | Yes | No |
| OpenCode | `opencode` | No | Yes (custom JSON) | Yes (JSON) |
| Codex | `codex` | No | No (always 0) | No |
| Cursor Agent | `agent` | Yes | No | Duration (ms) |
| Qwen-Code | `qwen` | Yes | Yes (stream-json) | No |
| Factory Droid | `droid` | Yes | No | Duration (ms) |
| GitHub Copilot | `copilot` | No | Yes (regex parsed) | Duration |
| Gemini CLI | `gemini` | Yes | Yes (stream-json) | No |

### Engine Selection
```bash
yara --claude "task"      # Explicit
yara --opencode "task"    # Explicit
yara --sonnet "task"      # Claude + model=sonnet shortcut
yara "task"               # Default: claude
```

### Per-Task Engine Override (YAML/JSON only)
```yaml
tasks:
  - title: "Write tests"
    engine: opencode
    model: gpt-4
  - title: "Fix CSS"
    engine: claude
    model: sonnet
```

### Engine Fallback
```
1. Try ExecuteStreaming() (real-time progress)
2. If ErrStreamingNotSupported → fall back to Execute()
3. No cross-engine fallback (if engine binary missing → error)
```

### Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| E1 | Engine binary not installed | Error before execution starts |
| E2 | Engine auth expired | Fatal error (no retry) |
| E3 | Mixed engines in parallel tasks | Each agent uses its own engine |
| E4 | Engine produces non-JSON output | FormatCommandError shows last 5 lines |
| E5 | Copilot on Windows (Bun issues) | Streaming explicitly disabled; Execute() only |
| E6 | CCS startup noise ("Ready" messages) | Non-JSON lines silently skipped |
| E7 | `-- --custom-flag` with wrong engine | Flag passed through; engine handles error |
| E8 | Model override not supported by engine | Engine ignores or errors (engine-dependent) |
| E9 | Idle timeout (15 min no output) | SIGKILL, exit 124, classified as retryable |
| E10 | Engine produces partial JSON | Parse fails; response may be empty |

---

## 14. Task File Formats and Validation

### Format Detection

| Extension | Source Type | Advanced Features |
|-----------|-----------|-------------------|
| `.yaml` / `.yml` | YAML | Config block, parallel_group, pipeline, depends_on, per-task hooks |
| `.json` | JSON | Same as YAML |
| `.md` | Markdown | Checkbox only (no config, no groups, no deps) |
| Directory of `.md` | Markdown Folder | Same as single markdown |
| `owner/repo` | GitHub Issues | Issues as tasks; close on complete |

### Interface Support by Format

| Interface | YAML | JSON | Markdown | GitHub |
|-----------|------|------|----------|--------|
| `TaskSource` | Yes | Yes | Yes | Yes |
| `GroupableTaskSource` | Yes | Yes | No | No |
| `ConfigurableTaskSource` | Yes | Yes | No | No |
| `PipelineTaskSource` | Yes | Yes | No | No |
| `DAGTaskSource` | Yes | Yes | No | No |
| `ValidatableTaskSource` | Yes | Yes | No | No |

**Implication**: Parallel, Pipeline, and DAG modes **only work with YAML or JSON task files**.

### Validation Rules

| Rule | Scope | Error |
|------|-------|-------|
| `pipeline` + `parallel_group` on same task | Per-task | Mutually exclusive |
| `depends_on` + `parallel_group` on same task | Per-task | Mutually exclusive |
| `depends_on` + `pipeline` on same task | Per-task | Mutually exclusive |
| Pipeline mode + task without `pipeline` field | Global | All tasks must have pipeline |
| Parallel mode + task with `pipeline` field | Global | Cannot use pipeline in parallel mode |
| Invalid `on_failure` value | Config | Must be: retry, skip, abort, ai-fix, or empty |
| `max_parallel < 0` | Config | Must be >= 0 |
| `max_retries < 0` | Config | Must be >= 0 |
| Cycle in `depends_on` | DAG | Detected by 3-color DFS |
| Missing dependency ID | DAG | ID not found in task list |
| Self-dependency | DAG | Task depends on itself |
| Duplicate task IDs | DAG/all | Duplicate ID error |

---

## 15. Configuration Precedence

### Three-Level Hierarchy (lowest to highest)

```
Level 1: Profile (.yara/profile.yaml)
  ├── engine, model
  ├── rules, boundaries
  ├── hooks (global)
  ├── cost_limits
  ├── hitl config
  └── notifications

Level 2: Task File Config (tasks.yaml config: block)
  ├── mode, max_parallel
  ├── engine, model (overrides profile)
  ├── engine_args
  ├── merge config
  ├── branch_per_task, base_branch
  ├── create_pr, draft_pr
  ├── max_retries, retry_delay, max_iterations
  ├── hooks (overrides profile)
  └── cost_limits (overrides profile)

Level 3: CLI Flags (highest priority)
  ├── --claude/--opencode/etc (engine)
  ├── --model (model override)
  ├── --parallel (force parallel mode)
  ├── --max-parallel, --max-retries, etc
  ├── --sandbox, --branch-per-task, --create-pr
  └── --max-cost, --max-tokens-*
```

### Important: `ChangedFlags` Map
CLI flags only override file config if they were **explicitly set by the user**. Default values do NOT override. This is tracked via `ChangedFlags` map.

```
Example: --max-parallel default is 3
  - User runs: yara --tasks t.yaml --parallel
    → max_parallel = file config value (flag not in ChangedFlags)
  - User runs: yara --tasks t.yaml --parallel --max-parallel 5
    → max_parallel = 5 (flag in ChangedFlags)
```

### Per-Task Overrides (YAML/JSON only)
```yaml
tasks:
  - title: "Task A"
    engine: opencode          # Overrides all levels for this task
    model: gpt-4              # Overrides all levels for this task
    hooks:
      post_task: ["npm test"] # Overrides all levels for this task
    skip_hooks: true          # Disables all hooks for this task
```

---

## 16. Git Operations Matrix

### Operations by Execution Mode

| Operation | Sequential | Sequential+Branch | Parallel | Pipeline | DAG |
|-----------|-----------|-------------------|----------|----------|-----|
| Create branch per task | No | Yes | Yes (worktree) | Yes (per pipeline) | Yes (worktree) |
| Worktree creation | No | No | Yes | Yes (required) | Yes |
| Sandbox creation | No | No | Yes (if --sandbox) | No | Yes (if --sandbox) |
| Merge phase | No | No | Yes (per batch) | Yes (at end) | Yes (per wave) |
| Conflict detection | No | No | Yes | Yes | Yes |
| AI conflict resolution | No | No | If configured | If configured | If configured |
| Branch deletion | No | No | After merge | After merge | After merge |
| Stash/unstash | No | Yes (branch switch) | Yes (before merge) | No | Yes (before merge) |
| PR creation | No | If configured | If configured | If configured | If configured |

### Branch Naming

| Context | Pattern | Example |
|---------|---------|---------|
| Task branch (sequential) | `yara/<slug>` | `yara/add-user-auth` |
| Agent branch (parallel/DAG) | `yara/agent-{N}-{uniqueID}-{slug}` | `yara/agent-3-1712678400123-abc123-add-auth` |
| Pipeline branch | `yara/pipeline-{N}-{name}` | `yara/pipeline-1-backend` |
| Integration branch | `yara/integration-group-{N}` | `yara/integration-group-1` |
| Sandbox commit branch | `yara/agent-{N}-{uniqueID}-{slug}` | Same as agent branch |

---

## 17. Critical Edge Cases Catalog

### Category: Concurrency and Race Conditions

| ID | Scenario | Risk | Current Handling |
|----|----------|------|-----------------|
| RC1 | Two sandbox agents commit simultaneously | Git corruption | GitMutex serializes commits |
| RC2 | Worktree cleanup races with merge | Merge fails (branch deleted) | Cleanup after merge |
| RC3 | Dashboard sends pause during merge | Merge not interruptible | Pause checked between tasks only |
| RC4 | Multiple processes write deferred.json | File corruption | No locking (risk) |
| RC5 | Conflict state save interrupted by crash | Partial JSON write | No atomic write (risk) |
| RC6 | Two dashboard clients send conflicting commands | Last write wins | No command queuing |
| RC7 | Continue loop while original still running | Two processes, one loop ID | Validation checks state, but race window exists |

### Category: File System

| ID | Scenario | Risk | Current Handling |
|----|----------|------|-----------------|
| FS1 | Disk full during task file mutation | Half-written file | No atomic write |
| FS2 | Task file locked by editor | Write fails | Error returned to caller |
| FS3 | `.yara/worktrees/` permission denied | Worktree creation fails | Fallback to sandbox |
| FS4 | Very long file paths (>260 chars on Windows) | OS errors | No path length validation |
| FS5 | Symlink loop in sandbox | Infinite traversal | Symlinks only for known dirs |
| FS6 | `.yara/` inside gitignored directory | Git operations may exclude | `.yara/` always gitignored |

### Category: Git State

| ID | Scenario | Risk | Current Handling |
|----|----------|------|-----------------|
| GS1 | Detached HEAD state | Branch operations fail | No pre-check for detached HEAD |
| GS2 | Bare repository | Worktrees/checkouts fail | No validation |
| GS3 | Shallow clone | Merge-base may not exist | Silent failure in diff |
| GS4 | Submodules present | Worktrees don't init submodules | Not handled |
| GS5 | Large binary files in repo | Slow worktree creation/sandbox copy | No optimization |
| GS6 | Uncommitted changes at loop start | Stashed for branching; risk of loss | Stash pop errors ignored |
| GS7 | No commits in repository | `git rev-parse HEAD` fails | `HasCommits()` check exists |
| GS8 | `main` and `master` both exist | `GetDefaultBaseBranch()` prefers main | Correct |
| GS9 | Neither `main` nor `master` exists | Falls back to current branch | Could be wrong |
| GS10 | Merge in progress at start | Git operations may fail | No pre-check |

### Category: Network and External Services

| ID | Scenario | Risk | Current Handling |
|----|----------|------|-----------------|
| NW1 | GitHub API rate limit (issues source) | Cannot fetch tasks | 30s cache TTL reduces calls |
| NW2 | `gh` CLI not authenticated | GitHub operations fail | `IsGhAvailable()` checks auth |
| NW3 | Webhook notification target down | Notification lost | Error logged, continues |
| NW4 | Telegram bot blocked | HITL questions time out | Timeout handling |
| NW5 | Engine API down for extended period | All retries exhausted | Task deferred |

### Category: Process Lifecycle

| ID | Scenario | Risk | Current Handling |
|----|----------|------|-----------------|
| PL1 | SIGKILL (OOM killer) | No cleanup | Stale worktrees, locks |
| PL2 | Parent shell closed | SIGHUP propagation | May or may not reach handler |
| PL3 | Machine sleep/resume mid-execution | Timer inaccuracies | No handling |
| PL4 | Multiple yara instances in same project | Shared `.yara/` state | No file locking |

---

## 18. Failure Modes and Recovery

### Error Classification

| Error Type | Examples | Behavior |
|-----------|----------|----------|
| **Retryable** | Rate limit (429), timeout, network, ECONNRESET, idle timeout (124) | Retry with backoff; defer task if all retries fail |
| **Fatal** | Auth failure, invalid API key, 401/403, command not found | Abort all remaining tasks immediately |
| **Non-fatal** | Task produces wrong output, non-zero exit (non-retryable) | Mark complete, continue to next task |

### Recovery Mechanisms

| Mechanism | Scope | Persistence |
|-----------|-------|-------------|
| Retry with backoff | Per-task execution | In-memory |
| Deferred task state | Cross-run retry tracking | `.yara/deferred.json` |
| Task completion marking | Resume after restart | Task file mutation |
| Conflict state | Unresolved merge conflicts | `.yara/conflicts.json` |
| Loop continuation | Dashboard restart | SQLite + env var |
| Worktree preservation | Uncommitted agent changes | `.yara/worktrees/` |

### Retry Logic Detail
```
Attempt 1: Execute immediately
Attempt 2: Wait baseDelay * 2^0 + jitter (0-25%)
Attempt 3: Wait baseDelay * 2^1 + jitter
...
Max delay capped at 60 seconds
Default: 3 retries, 5s base delay
```

### Deferred State
- File: `.yara/deferred.json`
- Key: `{sourceType}:{taskFile}:{taskID}`
- Tracks: count of failures, last failure timestamp, task title
- On success: entry cleared
- On retry: count incremented; if >= MaxRetries → permanent failure
- **Risk**: No file locking, potential race with concurrent processes

---

## 19. Cross-Cutting Concerns

### Telemetry
- Two privacy levels: anonymous (keys only) vs full (prompts, responses)
- Session data: tokens, cost, duration, task counts
- Tool call tracking: name, duration, success, error type
- Export formats: DeepEval JSON, OpenAI JSONL, Raw JSONL
- Webhook: session end payload with aggregated metrics
- Storage: `.yara/telemetry/`

### Notifications
- Discord: Colored embeds (green/red), timestamps, task counts
- Slack: Plain text message
- Custom webhook: Structured JSON (event, status, counts)
- All run concurrently; failures don't block execution

### Signal Handling
- Listens for: SIGINT, SIGTERM
- LIFO cleanup function execution
- Context cancellation for goroutines
- Exit code 130 after cleanup
- Engine subprocesses killed via process group

### Desktop Notifications
- `beeep` library for OS-level notifications
- Task complete, all complete, task failed events

### Monitor (Legacy)
- `.yara/monitor/` directory
- Per-agent JSONL output streaming
- Session metadata (`session.json`)
- WebSocket server on port 6500

---

## 20. Test Scenarios Matrix

Below are the **critical test scenarios** that must pass before release, organized by priority.

### P0: Must Not Ship Without

| ID | Scenario | Mode | What to Verify |
|----|----------|------|----------------|
| T001 | 3 tasks, parallel_group 1 | Parallel | All execute, all merge, correct final state |
| T002 | 3 tasks, parallel_group 1, two modify same file | Parallel | Merge conflict detected, AI resolution attempted |
| T003 | Pipeline: 2 pipelines x 2 tasks each | Pipeline | Pipelines run in parallel, tasks sequential within |
| T004 | Pipeline: task fails mid-pipeline | Pipeline | Remaining pipeline tasks skipped, other pipelines unaffected |
| T005 | DAG: diamond dependency (A->B,C->D) | DAG | Correct execution order, D waits for B and C |
| T006 | DAG: task failure blocks descendants | DAG | Failed task's descendants all marked blocked |
| T007 | DAG: cycle detected | DAG | Validation error before execution |
| T008 | Parallel: worktree fallback to sandbox | Parallel | Execution succeeds in sandbox after worktree failure |
| T009 | Parallel: `--max-parallel 0` | Parallel | Falls back to sequential |
| T010 | Continue stopped loop | Server | Same loop ID, picks up remaining tasks |
| T011 | Pause/resume via dashboard | Server | Loop pauses between tasks, resumes on command |
| T012 | Stop via dashboard | Server | Loop exits cleanly, tasks marked appropriately |
| T013 | Post-task hook failure + on_failure: abort | Hooks | Execution stops, task NOT marked complete |
| T014 | Post-task hook failure + on_failure: ai-fix | Hooks | AI retries, re-runs hook, max attempts respected |
| T015 | Cost limit reached + on_limit: stop | Cost | Loop stops after current task |
| T016 | Merge conflict + ai_resolve: false | Conflict | Conflict persisted, event emitted, task not lost |
| T017 | Task with depends_on auto-detects DAG mode | DAG | Mode switches from sequential to DAG automatically |
| T018 | YAML config overrides profile | Config | File config engine/model used over profile |
| T019 | CLI flags override file config | Config | `--max-parallel 5` beats `config.max_parallel: 3` |
| T020 | CLI flag NOT set → file config used | Config | Default `--max-parallel` does NOT override file |

### P1: Very High Priority

| ID | Scenario | Mode | What to Verify |
|----|----------|------|----------------|
| T021 | 10 parallel tasks, max_parallel 3 | Parallel | 4 batches: 3+3+3+1, all merge |
| T022 | Pipeline mode + sandbox flag | Pipeline | Sandbox ignored, worktrees used (pipeline requires worktrees) |
| T023 | DAG: wide fan-out (1 root -> 10 children) | DAG | Children capped by max_parallel per wave |
| T024 | DAG: long chain (10 sequential deps) | DAG | One task per wave, correct order |
| T025 | Parallel: retryable error in one agent | Parallel | Task deferred, other successful tasks merged |
| T026 | Pipeline: merge conflict between pipelines | Pipeline | Conflict handling same as parallel |
| T027 | Agent idle timeout (15 min) | All | Process killed, exit 124, retryable error |
| T028 | Multiple parallel_groups (group 1, group 2) | Parallel | Group 1 runs and merges, then group 2 |
| T029 | Per-task engine override in parallel | Parallel | Each agent uses its own engine |
| T030 | Per-task hook override | Hooks | Task-level hooks used instead of global |
| T031 | skip_hooks on specific task | Hooks | That task's hooks skipped, others run |
| T032 | Worktree cleanup with uncommitted changes | Git | Worktree preserved, not deleted |
| T033 | Sandbox cleanup fails (EBUSY) | Sandbox | Retries with backoff, eventual cleanup |
| T034 | Git mutex serialization in sandbox mode | Sandbox | No concurrent git operations |
| T035 | Pre-merge analysis sorts by conflict likelihood | Merge | Low-conflict branches merged first |

### P2: High Priority

| ID | Scenario | Mode | What to Verify |
|----|----------|------|----------------|
| T036 | GitHub issues as task source | Sequential | Issues fetched, closed on complete |
| T037 | Markdown folder as task source | Sequential | All files read, per-file mutation |
| T038 | JSON task file with config block | All | Config parsed and applied correctly |
| T039 | HITL approval gate triggered | HITL | Execution blocks, question emitted |
| T040 | HITL question timeout | HITL | Configurable action taken |
| T041 | Human guidance injected mid-loop | HITL | Guidance added to next task prompt |
| T042 | on_merge hook runs after parallel merge | Hooks | Hook executed in correct directory |
| T043 | pre_loop hook fails | Hooks | Loop does not start |
| T044 | post_loop hook runs even on partial failure | Hooks | Hook executes after loop ends |
| T045 | Notification sent on completion | Notifications | Discord/Slack/Custom all receive |
| T046 | Dry-run mode | All modes | No execution, no mutations, tasks shown |
| T047 | Telemetry in anonymous mode | Telemetry | No prompts/responses in output |
| T048 | Create PR after parallel task | Git | Branch pushed, PR created via gh |
| T049 | Server handles concurrent loop connections | Server | Each loop tracked independently |
| T050 | Conflict resolution via dashboard | Server | Conflict resolved, merge completed |

### P3: Normal Priority

| ID | Scenario | Mode | What to Verify |
|----|----------|------|----------------|
| T051 | Very long task title (>100 chars) | All | Slugified, truncated to 50 chars |
| T052 | Task title with special characters | All | Properly slugified |
| T053 | Empty task body, title only | All | Title used as prompt |
| T054 | CachedTaskSource flush on shutdown | Sequential | All completions persisted |
| T055 | Multiple engines in same YAML file | Parallel | Each task uses correct engine |
| T056 | Engine args via `--` separator | Single task | Args passed to engine correctly |
| T057 | `--verbose` flag output | All | Debug logging visible |
| T058 | Progress spinner with step detection | All | Steps shown: Reading, Implementing, Testing |
| T059 | Token summary at end | All | Correct input/output/cost totals |
| T060 | Worktree left from previous run | Parallel | Cleaned up or reused correctly |

---

## Appendix A: State Machine Diagrams

### Loop State Machine
```
                  ┌──── pause ────┐
                  v               │
    ┌─────────> running ─────────►│
    │             │  │            │
    │             │  └── stop ──► stopped ──── continue ──► (new process)
    │             │               
    │             └── complete ──► completed ── continue ──► (new process)
    │             │
    │             └── fail ──────► failed
    │             │
    │             └── question ──► waiting_human
    │                               │
    │                               ├── answer ──► running
    │                               └── timeout ──► stopped
    │
    └──── resume ──── paused
```

### Conflict State Machine
```
    pending ──► resolving ──┬──► resolved
                            └──► failed
    pending ──► aborted
```

### Task State Machine (DAG)
```
    pending ──► in_flight ──┬──► completed
                            └──► failed ──► (descendants) ──► blocked
```

---

## Appendix B: File Artifacts

| File | Created By | Purpose |
|------|-----------|---------|
| `.yara/profile.yaml` | `yara --init` | Project configuration |
| `.yara/tasks/` | `yara --init` | Task file storage |
| `.yara/deferred.json` | Execution engine | Retry tracking across runs |
| `.yara/conflicts.json` | Merge phase | Unresolved merge conflicts |
| `.yara/worktrees/` | Parallel/DAG/Pipeline | Git worktree storage |
| `.yara/sandbox-*/` | Sandbox mode | Temporary sandbox copies |
| `.yara/emit-*-question.json` | Agent (HITL) | Question from AI agent |
| `.yara/emit-*-response.json` | HITL service | Response to agent question |
| `.yara/emit-*-guidance.json` | Dashboard | Human guidance |
| `.yara/monitor/` | Monitor | Legacy session tracking |
| `.yara/telemetry/` | Telemetry | Usage analytics |
| `~/.yara/yara.db` | CLI | SQLite: projects table |
| `~/.yara/dashboard.db` | Server | SQLite: loops, events, projects |

---

## Appendix C: Environment Variables

| Variable | Default | Purpose |
|----------|---------|---------|
| `YARA_SERVER_ADDR` | `localhost:9876` | Dashboard server address |
| `YARA_SERVER_PORT` | `9876` | Server listen port |
| `YARA_CONTINUE_LOOP_ID` | (none) | Reuse loop ID on continue |
| `GITHUB_TOKEN` | (none) | GitHub API authentication |
| `OPENCODE_PERMISSION` | (none) | OpenCode auto-approve |

---

*Document generated 2026-04-09 from codebase analysis of Yara v0.x (pre-release).*
*All findings based on source code review of `internal/` and `cmd/` packages.*
