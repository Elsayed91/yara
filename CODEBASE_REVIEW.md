# Codebase Review: Yara


## 1. Package-Level Global Mutable State

**Severity: High | Confidence: 98%**

The codebase uses package-level mutable state instead of dependency injection in several critical paths:

### `internal/execution/sequential.go` (most severe)
```go
var eventSink EventSink = noopSink{}    // line ~126
var eventLoopID string                   // line ~127
var commandCh <-chan string              // line ~128
var globalHITLService hitl.InteractionService // line ~130
var guidanceCh <-chan GuidanceMessage    // line ~145
```
All set via exported setter functions (`SetEventSink`, `SetCommandChan`, etc.) called from `cmd/yara/main.go`. This makes the package:
- **Not concurrent-safe**: Multiple goroutines could race on these globals
- **Not testable in isolation**: Tests must set/reset global state
- **Not composable**: Can't run two sequential loops in the same process

### `internal/engine/base.go`
```go
var IdleTimeout = 15 * time.Minute  // set from RunLoop
```

### `internal/execution/conflict_resolution.go`
```go
var getConflictedFilesFunc = git.GetConflictedFiles  // line 13
var completeMergeFunc = git.CompleteMerge            // line 14
```

### `internal/execution/browser.go`
```go
var checkBrowserInstalled = sync.OnceValue(func() bool { ... })  // line 13
```

**Recommendation:** Replace global state with struct-based dependency injection. `RunSequential`, `RunParallel`, etc. should accept a `*Runner` struct (or similar) that holds the event sink, command channel, HITL service, etc. as fields. The setters in `main.go` become struct field assignments at construction time.

---

## 2. Massive Struct Field Copying

**Severity: Medium | Confidence: 96%**

`RuntimeOptions` (27 fields, `config/types.go:109-135`) and `ExecutionOptions` (30+ fields, `execution/sequential.go:33-88`) overlap heavily. `RunLoop` manually copies fields between them over ~40 lines:

```go
execOpts := execution.ExecutionOptions{
    Engine:         eng,
    TaskSource:     taskSource,
    WorkDir:        workDir,
    DryRun:         options.DryRun,
    MaxIterations:  options.MaxIterations,
    MaxRetries:     options.MaxRetries,
    RetryDelay:     float64(options.RetryDelay),
    BranchPerTask:  options.BranchPerTask,
    // ... 20+ more fields
}
```

Additionally, cost limit merging is repeated 5 times:
```go
if profile != nil && profile.CostLimits.MaxCostPerSession != nil && options.CostLimits.MaxCostPerSession == nil {
    options.CostLimits.MaxCostPerSession = profile.CostLimits.MaxCostPerSession
}
// ...repeated for MaxCostPerTask, MaxTokensIn, MaxTokensOut, OnLimitReached
```

**Recommendation:**
1. Have `ExecutionOptions` embed or reference `RuntimeOptions` directly instead of duplicating fields
2. Extract a `mergeCostLimits(dst, src *CostLimits)` helper for the 5-way merge
3. Extract config merging logic from `RunLoop` into a dedicated function

---

## 3. Copy-Pasted Error Handling in RunParallel

**Severity: High | Confidence: 98%**

Within `RunParallel` (468 lines), the retry/defer/mark-complete pattern is copy-pasted three times for three different result paths:

1. **Path 1** (lines ~246-280): `failureReason != ""` — records deferred task, checks max retries, marks complete, clears deferred
2. **Path 2** (lines ~280-340): `aiResult.Success` — handles success, still has error sub-paths
3. **Path 3** (lines ~340-380): `!aiResult.Success` — identical retry/defer logic as Path 1

The identical retry block appears twice verbatim (~30 lines each):
```go
retryableFailure = engine.IsRetryableError(errMsg)
if retryableFailure {
    deferrals, deferErr := RecordDeferredTask(...)
    if deferErr != nil { ... }
    if deferrals >= opts.MaxRetries {
        // log, increment failed, notify, mark complete, clear deferred
    } else {
        // log warning, increment failed
    }
} else {
    // log, increment failed, notify, mark complete, clear deferred
}
```

**Recommendation:** Extract a `handleAgentResult(task, agentResult, opts) (branchMeta, retryable bool)` function that encapsulates the result-processing logic. The three paths collapse into one call site.

---

## 4. Test Mock Duplication

**Severity: Low | Confidence: 95%**

Five separate mock `AIEngine` implementations exist across test files:

| Mock | File |
|---|---|
| `mockEngine` | `internal/execution/conflict_resolution_test.go` |
| `parallelMockEngine` | `internal/execution/parallel_test.go` |
| `pipelineMockEngine` | `internal/execution/pipeline_test.go` |
| `parMockEngine` | `internal/execution/run_parallel_test.go` |
| `seqMockEngine` | `internal/execution/sequential_test.go` |

Each implements the same `AIEngine` interface with minor behavioral variations (success/failure toggling, capturing args, etc.).

**Recommendation:** Create `internal/testutil/mock_engine.go` with a configurable mock that all tests share. Use function fields for `Execute`/`ExecuteStreaming` to customize behavior per test.

---

## 5. Frontend Inconsistencies

**Severity: Low-Medium | Confidence: 95%**

### 5a. Minimal Frontend
Only 2 pages exist: `ProjectsPage.tsx` and `LoopDetailPage.tsx`. CLAUDE.md references 4 pages (`DashboardPage`, `LoopDetailPage`, `ProjectsPage`, `ConflictsPage`). `DashboardPage` and `ConflictsPage` do not exist.

### 5b. Frontend REST API Has No Error Retry
`web/src/api/rest.ts:38-48` — the `request()` helper throws on any non-OK response but has no retry logic, no request cancellation via `AbortController`, and no request deduplication.

### 5c. `DiscoveredStore` vs `LoopStore`
Two stores deal with loops:
- `loopStore.ts` — the main store with loop sessions, projects, events
- `discoveredStore.ts` — discovered loops from scanning

The relationship between "discovered" loops and "registered" loops is not immediately clear from the store interfaces. These could potentially be unified.

---

## 6. No Context Propagation

**Severity: Medium | Confidence: 96%**

`context.Background()` is used 26+ times across the codebase instead of propagating a cancellable context through the call chain:

- `RunSequential` creates `ctx := context.Background()` at line 280
- `RunLoop` creates separate `context.Background()` for pre/post-loop hooks
- `RunServer` creates `context.Background()` for shutdown
- Hook execution creates its own context per invocation

No function in the execution layer accepts a `context.Context` parameter. This means:
- **No graceful cancellation**: There's no way to cancel a running loop from outside except via the dashboard's `commandCh` (which is polled between tasks, not during)
- **No timeout propagation**: Each layer creates its own timeout independently
- **Signal handler workaround**: `internal/signals/handler.go` uses its own mechanism instead of context cancellation

**Recommendation:** Thread `context.Context` through `RunLoop` -> `RunSequential`/`RunParallel`/`RunDAG` -> engine execution. Use `context.WithCancel` in `main.go` connected to signal handling.

