import type { YaraEvent } from '../../types/events';

export interface TaskGroup {
  id: string;
  title: string;
  status: 'running' | 'completed' | 'failed' | 'pending' | 'interrupted';
  events: YaraEvent[];
  inputTokens: number;
  outputTokens: number;
  costUSD: number;
  iteration: number;
  agentNum?: number;
  diff?: string;
  diffStats?: { filesChanged: number; insertions: number; deletions: number };
  failedError?: string;
  failedRetryable?: boolean;
  failedDeferrals?: number;
  /** When true, the task was marked "interrupted" because its owning loop
   *  reached a terminal state without an explicit task.completed/failed
   *  event. Distinguishes a truly live task from a zombie render caused by
   *  a lost completion event or an engine crash.
   */
  interrupted?: boolean;
}

/** Optional context for post-processing task groups. Pass the owning loop's
 *  current state and (optionally) its disconnect timestamp so stale
 *  "running" groups can be reclassified as interrupted. */
export interface GroupingContext {
  loopState?: string;
  loopDisconnectedAt?: string;
  /** Max seconds a task may appear "running" without any event before we
   *  treat it as stale, regardless of loop state. Defaults to 30 minutes. */
  staleThresholdSeconds?: number;
  /** "Now" injection point for tests. Defaults to Date.now(). */
  now?: number;
}

const TERMINAL_LOOP_STATES = new Set(['completed', 'stopped', 'failed']);

/** Group a flat event list into per-task groups.
 *  Supports both sequential mode (one task at a time) and parallel mode
 *  (multiple agents running concurrently with interleaved events).
 *  Uses agentId→taskId mapping to route stream events to the correct group.
 */
export function groupEventsByTask(
  events: YaraEvent[],
  ctx?: GroupingContext,
): { tasks: TaskGroup[]; preamble: YaraEvent[] } {
  const tasks: TaskGroup[] = [];
  const preamble: YaraEvent[] = [];

  // Maps agentId → taskId for routing stream events in parallel mode
  const agentToTask = new Map<string, string>();
  // Maps taskId → TaskGroup for O(1) lookup
  const taskById = new Map<string, TaskGroup>();

  for (const evt of events) {
    const p = (evt.payload ?? {}) as Record<string, unknown>;

    if (evt.type === 'task.started') {
      const taskId = String(p.taskId ?? `task-${tasks.length}`);
      const agentId = p.agentId != null ? String(p.agentId) : undefined;

      // If the same task was previously started (e.g. loop continued after
      // termination), reuse the existing group instead of creating a duplicate.
      const existing = taskById.get(taskId);
      if (existing) {
        existing.status = 'running';
        existing.iteration = Number(p.iteration ?? existing.iteration);
        existing.events.push(evt);
        if (agentId) {
          agentToTask.set(agentId, taskId);
        }
        continue;
      }

      // If a NEW task starts and the previous task was "failed" due to loop
      // termination, infer that the previous task actually completed — the loop
      // moved past it, meaning the engine finished it but the completion event
      // was lost during the disconnect.
      if (tasks.length > 0) {
        const prev = tasks[tasks.length - 1];
        if (prev.status === 'failed' && prev.failedError === 'Loop terminated') {
          prev.status = 'completed';
          prev.failedError = undefined;
        }
      }

      const group: TaskGroup = {
        id: taskId,
        title: String(p.taskTitle ?? 'Unknown task'),
        status: 'running',
        events: [evt],
        inputTokens: 0,
        outputTokens: 0,
        costUSD: 0,
        iteration: Number(p.iteration ?? tasks.length + 1),
        agentNum: p.agentNum ? Number(p.agentNum) : undefined,
      };
      tasks.push(group);
      taskById.set(taskId, group);
      if (agentId) {
        agentToTask.set(agentId, taskId);
      }
      continue;
    }

    if (evt.type === 'task.completed') {
      const taskId = p.taskId != null ? String(p.taskId) : undefined;
      const target = taskId ? taskById.get(taskId) : undefined;
      if (target) {
        target.status = 'completed';
        target.inputTokens = Number(p.inputTokens ?? 0);
        target.outputTokens = Number(p.outputTokens ?? 0);
        target.costUSD = Number(p.costUSD ?? 0);
        target.diff = p.diff ? String(p.diff) : undefined;
        target.diffStats = p.diffStats as TaskGroup['diffStats'];
        target.events.push(evt);
        continue;
      }
    }

    // When the loop deregisters, any still-running task was interrupted.
    if (evt.type === 'loop.deregistered') {
      for (const t of tasks) {
        if (t.status === 'running') {
          t.status = 'failed';
          t.failedError = 'Loop terminated';
          t.events.push(evt);
        }
      }
      preamble.push(evt);
      continue;
    }

    if (evt.type === 'task.failed') {
      const taskId = p.taskId != null ? String(p.taskId) : undefined;
      const target = taskId ? taskById.get(taskId) : undefined;
      if (target) {
        target.status = 'failed';
        target.failedError = p.error != null ? String(p.error) : undefined;
        target.failedRetryable = p.retryable === true;
        target.failedDeferrals = p.deferrals != null ? Number(p.deferrals) : undefined;
        target.events.push(evt);
        continue;
      }
    }

    // Route stream/other events via agentId → taskId mapping
    const agentId = p.agentId != null ? String(p.agentId) : undefined;
    const ownerTaskId = agentId ? agentToTask.get(agentId) : undefined;
    const ownerGroup = ownerTaskId ? taskById.get(ownerTaskId) : undefined;

    if (ownerGroup) {
      ownerGroup.events.push(evt);
    } else if (tasks.length > 0) {
      // Fallback for events without agentId: append to last open task (sequential compat)
      const lastRunning = [...tasks].reverse().find((t) => t.status === 'running');
      if (lastRunning) {
        lastRunning.events.push(evt);
      } else {
        preamble.push(evt);
      }
    } else {
      preamble.push(evt);
    }
  }

  // Stale-running detection: a task that's still "running" at the end of the
  // event stream may have lost its task.completed (bus drop pre-fix, engine
  // crash, network truncation). Use loop context to downgrade it to
  // "interrupted" so the UI doesn't render it as eternally live.
  if (ctx) {
    const loopTerminal = ctx.loopState ? TERMINAL_LOOP_STATES.has(ctx.loopState) : false;
    const now = ctx.now ?? Date.now();
    const stalenessMs = (ctx.staleThresholdSeconds ?? 30 * 60) * 1000;
    for (const t of tasks) {
      if (t.status !== 'running') continue;

      // Case A: loop has reached a terminal state — no more events coming.
      if (loopTerminal) {
        t.status = 'interrupted';
        t.interrupted = true;
        continue;
      }

      // Case B: loop still "running" but this task has been silent far
      // longer than normal. Engine likely hung or the completion event was
      // lost on the wire. Don't render it as actively working.
      const lastEvt = t.events[t.events.length - 1];
      if (lastEvt) {
        const lastTs = Date.parse(lastEvt.timestamp);
        if (!Number.isNaN(lastTs) && now - lastTs > stalenessMs) {
          t.status = 'interrupted';
          t.interrupted = true;
        }
      }
    }
  }

  return { tasks, preamble };
}
