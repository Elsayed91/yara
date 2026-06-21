import { useMemo, useEffect, useState } from 'react';
import type {
  YaraEvent,
  TaskCompletedPayload,
  ToolUsePayload,
  StreamUsagePayload,
  LoopSummary,
} from '../../types/events';
import { eventPayload } from '../../types/events';
import type { TaskGroup } from './TaskCard';
import { HumanInteractionPanel } from './HumanInteractionPanel';
import { GuidanceInput } from './GuidanceInput';
import { api } from '../../api/rest';
import type { ProjectProfile } from '../../api/rest';
import { fmtDur, fmtCost, fmtTokens } from './MetricsTab.utils';

/* ── State badges — matches ProjectsPage ─────────────────── */

const BADGES: Record<string, { label: string; dot: string; cls: string; pulse?: boolean }> = {
  running: {
    label: 'Running',
    dot: 'bg-primary',
    cls: 'bg-primary/10 border-primary/20 text-primary',
    pulse: true,
  },
  paused: {
    label: 'Paused',
    dot: 'bg-on-surface-variant',
    cls: 'bg-surface-container-high border-outline-variant/20 text-on-surface-variant',
  },
  stopped: {
    label: 'Stopped',
    dot: 'bg-warning',
    cls: 'bg-warning/10 border-warning/20 text-warning',
  },
  completed: {
    label: 'Complete',
    dot: 'bg-on-surface-variant/40',
    cls: 'bg-surface-container-high border-outline-variant/20 text-on-surface-variant',
  },
  failed: { label: 'Failed', dot: 'bg-error', cls: 'bg-error/10 border-error/20 text-error' },
  waiting_human: {
    label: 'Input Needed',
    dot: 'bg-warning',
    cls: 'bg-warning/10 border-warning/20 text-warning',
    pulse: true,
  },
  pending: {
    label: 'Pending',
    dot: 'bg-outline-variant',
    cls: 'bg-surface-container-high border-outline-variant/20 text-on-surface-variant',
  },
};

const ICONS: Record<string, { icon: string; cls: string }> = {
  running: { icon: 'sync', cls: 'text-primary motion-safe:animate-spin' },
  completed: { icon: 'check_circle', cls: 'text-on-surface-variant/40' },
  failed: { icon: 'error', cls: 'text-error/60' },
  pending: { icon: 'radio_button_unchecked', cls: 'text-on-surface-variant/25' },
};

/* ── Props ────────────────────────────────────────────────── */

interface Props {
  id: string;
  loop: LoopSummary | undefined;
  events: YaraEvent[];
  taskGroups: { tasks: TaskGroup[]; preamble: YaraEvent[] };
  progressStats: {
    done: number;
    running: number;
    failed: number;
    total: number;
    remaining: number;
    effectiveTotal: number;
    completedPct: number;
    failedPct: number;
  };
  changeSummary: {
    tasksWithDiffs: number;
    filesChanged: number;
    insertions: number;
    deletions: number;
  };
  onNavigateToTasks: (filter?: string) => void;
}

/* ── Component ────────────────────────────────────────────── */

export function OverviewV2Tab({
  id,
  loop,
  events,
  taskGroups,
  progressStats,
  changeSummary,
  onNavigateToTasks,
}: Props) {
  const metrics = useMemo(() => {
    const toolCounts = new Map<string, number>();
    let sessionCost = 0,
      aggCost = 0,
      aggDuration = 0,
      allInput = 0,
      allOutput = 0;
    const durations: number[] = [];
    const taskDurMap = new Map<string, number>();

    for (const evt of events) {
      if (evt.type === 'stream.usage' || evt.type === 'task.completed') {
        const p = eventPayload<StreamUsagePayload>(evt);
        allInput += p.inputTokens ?? 0;
        allOutput += p.outputTokens ?? 0;
        if (evt.type === 'task.completed' && p.sessionCostUSD) sessionCost = p.sessionCostUSD;
      }
      if (evt.type === 'task.completed') {
        const p = eventPayload<TaskCompletedPayload>(evt);
        aggCost += p.costUSD ?? 0;
        const dur = p.durationMs ?? 0;
        aggDuration += dur;
        if (dur > 0) durations.push(dur);
        taskDurMap.set(p.taskId ?? p.taskTitle, dur);
      }
      if (evt.type === 'stream.tool_use') {
        const p = eventPayload<ToolUsePayload>(evt);
        const name = p.name ?? p.tool ?? 'unknown';
        toolCounts.set(name, (toolCounts.get(name) ?? 0) + 1);
      }
    }

    const tools = [...toolCounts.entries()]
      .map(([name, count]) => ({ name, count }))
      .sort((a, b) => b.count - a.count);
    let cost = sessionCost > 0 ? sessionCost : aggCost;
    if (cost <= 0 && loop?.costUSD && loop.costUSD > 0) cost = loop.costUSD;
    if (cost <= 0 && allInput + allOutput > 0) cost = (allInput * 3 + allOutput * 15) / 1_000_000;

    return {
      cost,
      durationMs: aggDuration,
      tokens: allInput + allOutput,
      input: allInput,
      output: allOutput,
      tools,
      toolCalls: tools.reduce((s, t) => s + t.count, 0),
      fastest: durations.length > 0 ? Math.min(...durations) : 0,
      slowest: durations.length > 0 ? Math.max(...durations) : 0,
      avgDur: durations.length > 0 ? durations.reduce((s, d) => s + d, 0) / durations.length : 0,
      taskDurMap,
    };
  }, [events, loop]);

  const [profile, setProfile] = useState<ProjectProfile | null>(null);
  useEffect(() => {
    if (!loop?.projectDir) return;
    api
      .getProjectProfile(loop.projectDir)
      .then(setProfile)
      .catch(() => {});
  }, [loop?.projectDir]);

  const { runningTasks, completedTasks, failedTasks, pendingTasks } = useMemo(() => {
    const r: TaskGroup[] = [],
      c: TaskGroup[] = [],
      f: TaskGroup[] = [],
      p: TaskGroup[] = [];
    for (const t of taskGroups.tasks) {
      if (t.status === 'running') r.push(t);
      else if (t.status === 'completed') c.push(t);
      else if (t.status === 'failed') f.push(t);
      else p.push(t);
    }
    return { runningTasks: r, completedTasks: [...c].reverse(), failedTasks: f, pendingTasks: p };
  }, [taskGroups.tasks]);

  const [showAllCompleted, setShowAllCompleted] = useState(false);
  const visibleCompleted = showAllCompleted ? completedTasks : completedTasks.slice(0, 5);

  const config = useMemo(() => {
    if (!profile) return null;
    const hooks = profile.hooks
      ? Object.entries(profile.hooks)
          .filter(([, v]) => v)
          .map(([k]) => k.replace('_', ' '))
      : [];
    const conns: string[] = [];
    if (profile.notifications?.discord_webhook) conns.push('Discord');
    if (profile.notifications?.slack_webhook) conns.push('Slack');
    if (profile.notifications?.custom_webhook) conns.push('Webhook');
    return {
      engine: profile.engine ?? loop?.engine ?? '—',
      model: profile.model ?? '—',
      mode: loop?.mode ?? '—',
      maxParallel: loop?.maxParallel,
      budget: profile.costLimits?.maxCostPerSession,
      taskBudget: profile.costLimits?.maxCostPerTask,
      idleTimeout: profile.idleTimeout,
      hooks,
      conns,
      hitl: profile.hitl?.enabled ?? false,
      hitlTimeout: profile.hitl?.default_timeout,
      rules: profile.rules?.length ?? 0,
      boundaries: profile.boundaries?.length ?? 0,
    };
  }, [profile, loop?.engine, loop?.mode, loop?.maxParallel]);

  const state = loop?.state ?? 'pending';
  const b = BADGES[state] ?? BADGES.pending;
  const isActive = state === 'running' || state === 'paused' || state === 'waiting_human';
  const getDur = (t: TaskGroup) =>
    metrics.taskDurMap.get(t.id) ?? metrics.taskDurMap.get(t.title) ?? 0;

  // Wall-clock elapsed duration (live-ticking for active loops).
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!isActive) return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [isActive]);
  const elapsedMs = useMemo(() => {
    const start = loop?.registeredAt ? new Date(loop.registeredAt).getTime() : 0;
    if (!start) return metrics.durationMs; // fallback to aggregated task durations
    const end = isActive
      ? now
      : loop?.disconnectedAt
        ? new Date(loop.disconnectedAt).getTime()
        : now;
    return end - start;
  }, [loop, isActive, now, metrics.durationMs]);

  if (!loop && taskGroups.tasks.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center min-h-[300px] text-on-surface-variant animate-entrance">
        <span className="material-symbols-outlined text-5xl opacity-20 mb-6" aria-hidden="true">
          pending
        </span>
        <p className="text-sm font-mono uppercase tracking-widest opacity-40">Awaiting data</p>
      </div>
    );
  }

  return (
    <div className="animate-entrance space-y-4">
      {/* ═══ HEADER ══════════════════════════════════════════ */}
      <div className="flex items-center justify-between flex-wrap gap-3">
        <div className="flex items-center gap-3 flex-wrap">
          <span
            className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full border text-[10px] font-bold uppercase tracking-tight shrink-0 ${b.cls}`}
          >
            <span
              className={`w-1.5 h-1.5 rounded-full ${b.dot} ${b.pulse ? 'motion-safe:animate-pulse' : ''}`}
            />
            {b.label}
          </span>
          <span className="text-sm font-semibold text-on-surface">
            {config?.engine ?? loop?.engine ?? '—'}
          </span>
          {config?.model && config.model !== '—' && (
            <span className="text-xs font-mono text-on-surface-variant/50">{config.model}</span>
          )}
          <span className="text-xs font-mono text-on-surface-variant/50">
            {config?.mode ?? loop?.mode ?? '—'}
            {(config?.maxParallel ?? loop?.maxParallel)
              ? ` (${config?.maxParallel ?? loop?.maxParallel})`
              : ''}
          </span>
        </div>
        <div className="text-right">
          <span className="text-[10px] font-mono text-on-surface-variant/50">
            {progressStats.done + progressStats.failed}/{progressStats.effectiveTotal} tasks
          </span>
          {progressStats.total > 0 && (
            <div className="flex items-center justify-end gap-4 text-[10px] font-mono mt-0.5">
              {progressStats.done > 0 && (
                <span className="text-on-surface-variant">
                  <span className="text-success">{progressStats.done}</span> completed
                </span>
              )}
              {progressStats.running > 0 && (
                <span className="text-primary">{progressStats.running} running</span>
              )}
              {progressStats.failed > 0 && (
                <span className="text-error">{progressStats.failed} failed</span>
              )}
              {progressStats.remaining > 0 && (
                <span className="text-on-surface-variant/50">
                  {progressStats.remaining} remaining
                </span>
              )}
            </div>
          )}
        </div>
      </div>

      {/* ═══ METRICS — matches original overview tiles ═══════ */}
      <div className="flex flex-wrap gap-3">
        <Tile label="Cost" value={fmtCost(metrics.cost)} />
        <Tile label="Elapsed" value={elapsedMs > 0 ? fmtDur(elapsedMs) : '—'} />
        <Tile label="Input" value={metrics.input > 0 ? fmtTokens(metrics.input) : '—'} />
        <Tile label="Output" value={metrics.output > 0 ? fmtTokens(metrics.output) : '—'} />
        {metrics.toolCalls > 0 && <Tile label="Tools" value={String(metrics.toolCalls)} />}
        {changeSummary.filesChanged > 0 && (
          <div className="flex-1 min-w-[120px] bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
            <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">
              Files
            </div>
            <div className="text-sm font-mono text-on-surface">
              {changeSummary.filesChanged}
              <span className="text-[10px] ml-2 text-on-surface-variant/50">
                <span className="text-success">+{changeSummary.insertions}</span>{' '}
                <span className="text-error">
                  {'\u2212'}
                  {changeSummary.deletions}
                </span>
              </span>
            </div>
          </div>
        )}
      </div>

      {/* ═══ GUIDANCE ════════════════════════════════════════ */}
      {isActive && <GuidanceInput loopId={id} events={events} loopState={loop?.state} />}

      {/* ═══ HITL ════════════════════════════════════════════ */}
      {state === 'waiting_human' && <HumanInteractionPanel events={events} />}

      {/* ═══ MAIN PANEL ══════════════════════════════════════ */}
      <div className="bg-surface-container-lowest rounded-xl border border-outline-variant/10 overflow-hidden flex flex-col">
        <div className="border-b border-outline-variant/10" />

        <div className="grid grid-cols-1 lg:grid-cols-12 flex-1 min-h-0">
          {/* Tasks */}
          <div className="lg:col-span-7 flex flex-col min-h-0">
            <div className="hidden lg:flex items-baseline justify-between px-6 py-2.5 border-b border-outline-variant/5 shrink-0">
              <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
                Tasks
              </span>
              {taskGroups.tasks.length > 0 && (
                <span className="text-[10px] font-mono text-on-surface-variant/50 tabular-nums">
                  {taskGroups.tasks.length}
                </span>
              )}
            </div>

            <div className="flex-1 overflow-y-auto py-1">
              {runningTasks.length > 0 && (
                <TaskSection label="Current">
                  {runningTasks.map((t) => (
                    <TaskRow key={t.id} task={t} dur={getDur(t)} />
                  ))}
                </TaskSection>
              )}

              {failedTasks.length > 0 && (
                <TaskSection label="Failed">
                  {failedTasks.map((t) => (
                    <TaskRow key={t.id} task={t} dur={getDur(t)} />
                  ))}
                </TaskSection>
              )}

              {completedTasks.length > 0 && (
                <TaskSection label="Completed">
                  {visibleCompleted.map((t) => (
                    <TaskRow key={t.id} task={t} dur={getDur(t)} />
                  ))}
                  {completedTasks.length > 5 && !showAllCompleted && (
                    <button
                      onClick={() => setShowAllCompleted(true)}
                      className="text-[10px] font-mono text-on-surface-variant/50 hover:text-primary transition-colors px-6 py-1"
                    >
                      Show all {completedTasks.length} →
                    </button>
                  )}
                </TaskSection>
              )}

              {pendingTasks.length > 0 && (
                <TaskSection label={`Queued \u00b7 ${pendingTasks.length}`}>
                  {pendingTasks.slice(0, 5).map((t) => (
                    <TaskRow key={t.id} task={t} dur={0} />
                  ))}
                  {pendingTasks.length > 5 && (
                    <div className="px-6 py-1 text-[10px] font-mono text-on-surface-variant/40">
                      +{pendingTasks.length - 5} more
                    </div>
                  )}
                </TaskSection>
              )}

              {taskGroups.tasks.length === 0 && (
                <div className="flex flex-col items-center justify-center py-16 text-on-surface-variant">
                  <span
                    className="material-symbols-outlined text-3xl opacity-15 mb-3"
                    aria-hidden="true"
                  >
                    task_alt
                  </span>
                  <span className="text-xs font-mono uppercase tracking-widest opacity-30">
                    No tasks yet
                  </span>
                </div>
              )}
            </div>

            {taskGroups.tasks.length > 0 && (
              <div className="px-6 py-2.5 border-t border-outline-variant/10 shrink-0">
                <button
                  onClick={() => onNavigateToTasks()}
                  className="text-[10px] font-mono text-on-surface-variant/50 hover:text-primary transition-colors"
                >
                  View all {taskGroups.tasks.length} tasks →
                </button>
              </div>
            )}
          </div>

          {/* Configuration */}
          <div className="lg:col-span-5 lg:border-l border-outline-variant/10 flex flex-col min-h-0 border-t lg:border-t-0 border-outline-variant/10">
            <div className="hidden lg:flex items-baseline px-6 py-2.5 border-b border-outline-variant/5 shrink-0">
              <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
                Configuration
              </span>
            </div>

            <div className="flex-1 overflow-y-auto px-6 py-4 space-y-5">
              <CfgGroup>
                <CfgRow label="Engine" value={config?.engine ?? loop?.engine ?? '—'} />
                <CfgRow label="Model" value={config?.model ?? '—'} />
                <CfgRow
                  label="Mode"
                  value={`${config?.mode ?? loop?.mode ?? '—'}${(config?.maxParallel ?? loop?.maxParallel) ? ` (${config?.maxParallel ?? loop?.maxParallel})` : ''}`}
                />
                {config?.idleTimeout != null && (
                  <CfgRow label="Timeout" value={`${config.idleTimeout}s`} />
                )}
              </CfgGroup>

              {config?.budget != null && (
                <CfgGroup title="Budget">
                  <CfgRow
                    label="Session"
                    value={`${fmtCost(metrics.cost)} / ${fmtCost(config.budget)}`}
                    accent={metrics.cost / config.budget >= 0.9 ? 'text-warning' : undefined}
                  />
                  {config.taskBudget != null && (
                    <CfgRow label="Per task" value={fmtCost(config.taskBudget)} />
                  )}
                  <div className="mt-2 h-1 bg-surface-container-high rounded-full overflow-hidden">
                    <div
                      className="h-full rounded-full transition-all duration-700"
                      style={{
                        width: `${Math.min((metrics.cost / config.budget) * 100, 100)}%`,
                        backgroundColor:
                          metrics.cost / config.budget >= 0.9
                            ? 'var(--t-warning)'
                            : 'var(--t-primary)',
                        opacity: metrics.cost / config.budget >= 0.9 ? 0.5 : 0.25,
                      }}
                    />
                  </div>
                </CfgGroup>
              )}

              {config && (
                <CfgGroup title="Operational">
                  <CfgRow
                    label="Hooks"
                    value={config.hooks.length > 0 ? config.hooks.join(' \u00b7 ') : 'none'}
                    dim={config.hooks.length === 0}
                  />
                  <CfgRow
                    label="Connections"
                    value={config.conns.length > 0 ? config.conns.join(' \u00b7 ') : 'none'}
                    dim={config.conns.length === 0}
                  />
                  <CfgRow
                    label="HITL"
                    value={
                      config.hitl
                        ? `active${config.hitlTimeout ? ` \u00b7 ${config.hitlTimeout}s` : ''}`
                        : 'off'
                    }
                    accent={config.hitl ? 'text-warning/70' : undefined}
                  />
                  {config.rules > 0 && <CfgRow label="Rules" value={`${config.rules}`} />}
                  {config.boundaries > 0 && (
                    <CfgRow label="Boundaries" value={`${config.boundaries}`} />
                  )}
                </CfgGroup>
              )}

              {metrics.tokens > 0 && (
                <CfgGroup title="Tokens">
                  <CfgRow label="Input" value={fmtTokens(metrics.input)} />
                  <CfgRow label="Output" value={fmtTokens(metrics.output)} />
                  {metrics.input > 0 && (
                    <CfgRow label="I/O ratio" value={(metrics.output / metrics.input).toFixed(2)} />
                  )}
                </CfgGroup>
              )}

              {metrics.tools.length > 0 && (
                <CfgGroup title="Top Tools">
                  {metrics.tools.slice(0, 5).map((t) => (
                    <CfgRow key={t.name} label={t.name} value={String(t.count)} />
                  ))}
                </CfgGroup>
              )}

              {metrics.fastest > 0 && (
                <CfgGroup title="Timing">
                  <CfgRow label="Fastest" value={fmtDur(metrics.fastest)} />
                  <CfgRow label="Average" value={fmtDur(metrics.avgDur)} />
                  <CfgRow label="Slowest" value={fmtDur(metrics.slowest)} />
                </CfgGroup>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

/* ── Primitives ───────────────────────────────────────────── */

function Tile({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex-1 min-w-[120px] bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
      <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">
        {label}
      </div>
      <div className="text-sm font-mono text-on-surface">{value}</div>
    </div>
  );
}

function TaskSection({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="mt-1 first:mt-0">
      <div className="px-5 py-1.5">
        <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
          {label}
        </span>
      </div>
      {children}
    </div>
  );
}

function TaskRow({ task, dur }: { task: TaskGroup; dur: number }) {
  const ti = ICONS[task.status] ?? ICONS.pending;
  const isFailed = task.status === 'failed';
  const isPending = task.status === 'pending';

  return (
    <div
      className={`px-3 mx-2 py-2.5 rounded-sm transition-colors ${isPending ? '' : 'hover:bg-surface-container-low/50'}`}
    >
      <div className="flex items-center gap-3">
        <span
          className={`material-symbols-outlined text-sm shrink-0 ${ti.cls}`}
          aria-label={task.status}
        >
          {ti.icon}
        </span>
        <span className="text-[10px] font-mono text-on-surface-variant/50 shrink-0">
          #{task.iteration}
        </span>
        <span
          className={`text-xs truncate flex-1 ${
            task.status === 'running'
              ? 'text-on-surface/80'
              : isFailed
                ? 'text-on-surface/70'
                : isPending
                  ? 'text-on-surface-variant/40'
                  : 'text-on-surface/70'
          }`}
          title={task.title}
        >
          {task.title}
        </span>
        {task.costUSD > 0 && (
          <span className="text-[10px] font-mono text-on-surface-variant/50 tabular-nums shrink-0">
            {fmtCost(task.costUSD)}
          </span>
        )}
        {dur > 0 && (
          <span className="text-[10px] font-mono text-on-surface-variant/40 tabular-nums shrink-0">
            {fmtDur(dur)}
          </span>
        )}
      </div>
      {isFailed && task.failedError && (
        <div className="mt-1 pl-[3.25rem]">
          <p className="text-[10px] font-mono text-error-dim/70 truncate" title={task.failedError}>
            {task.failedError.split('\n')[0]}
          </p>
        </div>
      )}
    </div>
  );
}

function CfgGroup({ title, children }: { title?: string; children: React.ReactNode }) {
  return (
    <div>
      {title && (
        <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-2">
          {title}
        </div>
      )}
      <div className="space-y-1.5">{children}</div>
    </div>
  );
}

function CfgRow({
  label,
  value,
  dim,
  accent,
}: {
  label: string;
  value: string;
  dim?: boolean;
  accent?: string;
}) {
  return (
    <div className="flex items-baseline justify-between gap-4">
      <span className="text-xs text-on-surface-variant/50 shrink-0">{label}</span>
      <span
        className={`text-sm font-mono text-right truncate ${accent ?? (dim ? 'text-on-surface-variant/30' : 'text-on-surface-variant')}`}
      >
        {value}
      </span>
    </div>
  );
}
