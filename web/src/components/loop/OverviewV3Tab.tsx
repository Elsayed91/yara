import { useEffect, useMemo, useState } from 'react';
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
import { fmtDur, fmtCost, fmtTokens } from './MetricsTab';

/* ── Props ─────────────────────────────────────────────────────── */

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

/* ── State tone map ────────────────────────────────────────────── */

const STATE_META: Record<
  string,
  { label: string; tone: string; dot: string; pulse: boolean }
> = {
  running: { label: 'Running', tone: 'text-primary', dot: 'bg-primary', pulse: true },
  paused: { label: 'Paused', tone: 'text-on-surface-variant', dot: 'bg-on-surface-variant', pulse: false },
  stopped: { label: 'Stopped', tone: 'text-warning', dot: 'bg-warning', pulse: false },
  completed: { label: 'Complete', tone: 'text-success', dot: 'bg-success', pulse: false },
  failed: { label: 'Failed', tone: 'text-error', dot: 'bg-error', pulse: false },
  waiting_human: { label: 'Needs input', tone: 'text-warning', dot: 'bg-warning', pulse: true },
  pending: { label: 'Idle', tone: 'text-on-surface-variant/60', dot: 'bg-outline-variant', pulse: false },
};

/* ── Component ─────────────────────────────────────────────────── */

export function OverviewV3Tab({
  id,
  loop,
  events,
  taskGroups,
  progressStats,
  changeSummary,
  onNavigateToTasks,
}: Props) {
  const loopActive =
    loop?.state === 'running' ||
    loop?.state === 'paused' ||
    loop?.state === 'waiting_human';

  // Live-ticking wall clock.
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    if (!loopActive) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [loopActive]);
  const elapsed = useMemo(() => {
    const start = loop?.registeredAt ? new Date(loop.registeredAt).getTime() : 0;
    if (!start) return 0;
    const end = loopActive
      ? now
      : loop?.disconnectedAt
        ? new Date(loop.disconnectedAt).getTime()
        : now;
    return end - start;
  }, [loop?.registeredAt, loop?.disconnectedAt, loopActive, now]);

  // Resolve the task to headline: the running one, else the last-touched.
  const headlineTask = useMemo<TaskGroup | undefined>(() => {
    const running = taskGroups.tasks.find((t) => t.status === 'running');
    if (running) return running;
    for (let i = taskGroups.tasks.length - 1; i >= 0; i--) {
      if (taskGroups.tasks[i].status !== 'pending') return taskGroups.tasks[i];
    }
    return taskGroups.tasks[0];
  }, [taskGroups.tasks]);

  // Event-derived metrics: tokens, cost, durations, tool log.
  const metrics = useMemo(() => {
    const toolCounts = new Map<string, number>();
    const toolUseLog: { idx: number; id: string; name: string; subject: string }[] = [];
    const durations: number[] = [];
    let sessionCost = 0;
    let aggCost = 0;
    let input = 0;
    let output = 0;

    events.forEach((evt, i) => {
      if (evt.type === 'stream.usage' || evt.type === 'task.completed') {
        const p = eventPayload<StreamUsagePayload>(evt);
        input += p.inputTokens ?? 0;
        output += p.outputTokens ?? 0;
        if (evt.type === 'task.completed' && p.sessionCostUSD) {
          sessionCost = p.sessionCostUSD;
        }
      }
      if (evt.type === 'task.completed') {
        const p = eventPayload<TaskCompletedPayload>(evt);
        aggCost += p.costUSD ?? 0;
        if (p.durationMs && p.durationMs > 0) durations.push(p.durationMs);
      }
      if (evt.type === 'stream.tool_use') {
        const p = eventPayload<ToolUsePayload>(evt);
        const name = p.name ?? p.tool ?? 'tool';
        toolCounts.set(name, (toolCounts.get(name) ?? 0) + 1);
        toolUseLog.push({
          idx: i,
          id: evt.id,
          name,
          subject: formatToolInput(p.input, p.summary),
        });
      }
    });

    let cost = sessionCost > 0 ? sessionCost : aggCost;
    if (cost <= 0 && (loop?.costUSD ?? 0) > 0) cost = loop!.costUSD;
    if (cost <= 0 && input + output > 0) {
      cost = (input * 3 + output * 15) / 1_000_000;
    }

    const tools = [...toolCounts.entries()]
      .map(([name, count]) => ({ name, count }))
      .sort((a, b) => b.count - a.count);

    return {
      cost,
      input,
      output,
      tokens: input + output,
      tools,
      toolCalls: tools.reduce((s, t) => s + t.count, 0),
      fastest: durations.length ? Math.min(...durations) : 0,
      slowest: durations.length ? Math.max(...durations) : 0,
      avgDur: durations.length
        ? durations.reduce((s, d) => s + d, 0) / durations.length
        : 0,
      // Newest first, cap at 12 rows.
      toolUseLog: toolUseLog.slice(-12).reverse(),
    };
  }, [events, loop?.costUSD]);

  const stateKey = (loop?.state ?? 'pending') as keyof typeof STATE_META;
  const stateMeta = STATE_META[stateKey] ?? STATE_META.pending;

  const terminal =
    loop?.state === 'completed' ||
    loop?.state === 'stopped' ||
    loop?.state === 'failed';

  const projectPath = loop?.projectDir ?? loop?.projectName ?? '';
  const projectLabel = loop?.projectName ?? projectPath.split('/').pop() ?? '';
  const shortId = id.slice(0, 8);

  const failedTasks = taskGroups.tasks.filter((t) => t.status === 'failed');

  return (
    <div className="relative animate-entrance">
      {/* Ambient primary glow — pure atmosphere, not a visual element */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-32 left-1/4 w-[52rem] h-[20rem] -z-10 rounded-full"
        style={{
          background:
            'radial-gradient(ellipse at center, var(--color-primary) 0%, transparent 70%)',
          opacity: 0.05,
          filter: 'blur(120px)',
        }}
      />

      {/* ── Meta strip ─────────────────────────────────────────── */}
      <div className="flex items-center justify-between mb-10 text-[0.6875rem] font-mono uppercase tracking-[0.12em] text-on-surface-variant/50 flex-wrap gap-y-2">
        <MetaRow
          items={[
            <span key="n" className="tabular-nums">
              #{String(Math.max(1, progressStats.done + progressStats.running)).padStart(3, '0')}
            </span>,
            loop?.mode ? <span key="m">{loop.mode}</span> : null,
            loop?.engine ? <span key="e">{loop.engine}</span> : null,
            <span key="id" className="tabular-nums">{shortId}</span>,
          ]}
        />
        <MetaRow
          items={[
            <span key="t" className={loopActive ? 'text-on-surface/75 tabular-nums' : 'tabular-nums'}>
              {elapsed > 0 ? fmtDur(elapsed) : '—'}
            </span>,
            <span key="c" className={`tabular-nums ${metrics.cost > 0 ? 'text-on-surface/75' : ''}`}>
              {fmtCost(metrics.cost)}
            </span>,
          ]}
        />
      </div>

      {/* ── Hero ──────────────────────────────────────────────── */}
      <header
        className="relative grid grid-cols-12 gap-6 md:gap-10 mb-14"
        style={
          loopActive
            ? {
                // Living left-edge: a 2px primary bar that marks this as "live".
                paddingLeft: '1.25rem',
              }
            : undefined
        }
      >
        {loopActive && (
          <div
            aria-hidden="true"
            className="absolute left-0 top-1 bottom-1 w-[2px] bg-primary/60"
          />
        )}

        {/* Status + title */}
        <div className="col-span-12 md:col-span-8">
          <div className="flex items-center gap-2.5 mb-6">
            <span className="relative inline-flex w-1.5 h-1.5">
              <span className={`w-1.5 h-1.5 rounded-full ${stateMeta.dot}`} />
              {stateMeta.pulse && (
                <span
                  className={`absolute inset-0 rounded-full ${stateMeta.dot} opacity-60 motion-safe:animate-ping`}
                />
              )}
            </span>
            <span
              className={`text-[0.6875rem] font-mono uppercase tracking-[0.14em] ${stateMeta.tone}`}
            >
              {stateMeta.label}
            </span>
            {headlineTask && !terminal && (
              <>
                <Dot />
                <span className="text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-on-surface-variant/50 tabular-nums">
                  Task {headlineTask.iteration} of {progressStats.effectiveTotal}
                </span>
              </>
            )}
            {terminal && (
              <>
                <Dot />
                <span className="text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-on-surface-variant/50 tabular-nums">
                  {fmtDur(elapsed)} · {progressStats.done}/{progressStats.effectiveTotal} done
                </span>
              </>
            )}
          </div>

          <h1 className="font-light text-[2rem] md:text-[2.75rem] lg:text-[3rem] leading-[1.05] tracking-[-0.02em] text-on-surface max-w-[28ch]">
            {terminal
              ? terminalHeadline(loop, progressStats, elapsed)
              : headlineTask?.title ?? projectLabel ?? 'Ready'}
          </h1>

          {projectLabel && (
            <p className="mt-6 text-xs font-mono text-on-surface-variant/55 truncate max-w-[40ch]">
              <span className="text-on-surface-variant/35">~/</span>
              {projectPath.replace(/^.*\/([^/]+\/[^/]+)$/, '$1')}
              {loop?.taskFile && (
                <>
                  <span className="text-on-surface-variant/25 mx-2">·</span>
                  <span className="text-on-surface-variant/70">
                    {loop.taskFile.split('/').pop()}
                  </span>
                </>
              )}
            </p>
          )}
        </div>

        {/* Swiss page number — done / total */}
        <div className="col-span-12 md:col-span-4 flex md:block items-baseline md:text-right">
          <div className="font-mono font-light tabular-nums leading-none text-5xl md:text-6xl lg:text-7xl">
            <span className="text-on-surface">
              {String(progressStats.done).padStart(2, '0')}
            </span>
            <span className="text-on-surface-variant/25">/</span>
            <span className="text-on-surface-variant/45">
              {String(progressStats.effectiveTotal).padStart(2, '0')}
            </span>
          </div>
          <p className="ml-4 md:ml-0 md:mt-4 text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-on-surface-variant/45">
            tasks complete
          </p>
        </div>
      </header>

      {/* ── Pipeline rail ─────────────────────────────────────── */}
      <PipelineRail
        tasks={taskGroups.tasks}
        total={Math.max(progressStats.effectiveTotal, taskGroups.tasks.length, 1)}
        progressStats={progressStats}
        onNavigateToTasks={onNavigateToTasks}
      />

      {/* ── Telemetry + Vitals split ──────────────────────────── */}
      <div className="grid grid-cols-12 gap-10 mt-16">
        {/* Telemetry + Tool signature */}
        <section className="col-span-12 lg:col-span-7">
          <SectionHeader label="Telemetry" trailing={
            metrics.toolCalls > 0 ? (
              <span className="text-[0.6875rem] font-mono text-on-surface-variant/40 tabular-nums">
                {metrics.toolCalls} calls
              </span>
            ) : null
          } />

          {metrics.toolUseLog.length === 0 ? (
            <div className="mt-5 py-10 text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-on-surface-variant/30">
              awaiting activity
            </div>
          ) : (
            <ol className="mt-5 space-y-[0.6rem]">
              {metrics.toolUseLog.map((t, i) => (
                <li
                  key={t.id}
                  className="grid grid-cols-[8px_6.5rem_1fr] items-baseline gap-3 font-mono text-xs"
                  style={{
                    opacity: 1 - Math.min(0.55, i * 0.06),
                  }}
                >
                  <span
                    className={
                      i === 0
                        ? 'text-primary'
                        : 'text-on-surface-variant/30'
                    }
                  >
                    ▸
                  </span>
                  <span
                    className={`truncate ${
                      i === 0 ? 'text-primary' : 'text-on-surface-variant/70'
                    }`}
                  >
                    {t.name}
                  </span>
                  <span className="truncate text-on-surface-variant/55">
                    {t.subject || <span className="text-on-surface-variant/25">—</span>}
                  </span>
                </li>
              ))}
            </ol>
          )}

          {metrics.tools.length > 0 && (
            <div className="mt-12">
              <SectionHeader label="Tool Signature" />
              <ToolHistogram tools={metrics.tools.slice(0, 7)} />
            </div>
          )}
        </section>

        {/* Vitals ledger */}
        <aside className="col-span-12 lg:col-span-5">
          <SectionHeader label="Vitals" />
          <dl className="mt-5 grid grid-cols-[auto_1fr] gap-x-10 gap-y-[0.7rem] font-mono text-xs items-baseline">
            <Vital label="Input" value={fmtTokens(metrics.input)} dim={metrics.input === 0} />
            <Vital label="Output" value={fmtTokens(metrics.output)} dim={metrics.output === 0} />
            <Vital label="Cost" value={fmtCost(metrics.cost)} dim={metrics.cost === 0} />
            <Vital
              label="Avg"
              value={metrics.avgDur > 0 ? fmtDur(metrics.avgDur) : '—'}
              dim={metrics.avgDur === 0}
            />
            <Vital
              label="Fastest"
              value={metrics.fastest > 0 ? fmtDur(metrics.fastest) : '—'}
              dim={metrics.fastest === 0}
            />
            <Vital
              label="Slowest"
              value={metrics.slowest > 0 ? fmtDur(metrics.slowest) : '—'}
              dim={metrics.slowest === 0}
            />
            <Vital
              label="Files"
              value={
                changeSummary.filesChanged > 0 ? (
                  <>
                    <span className="text-on-surface">{changeSummary.filesChanged}</span>
                    <span className="text-success/75 ml-2">
                      +{changeSummary.insertions}
                    </span>
                    <span className="text-error/75 ml-1.5">
                      −{changeSummary.deletions}
                    </span>
                  </>
                ) : (
                  '—'
                )
              }
              dim={changeSummary.filesChanged === 0}
            />
            <Vital
              label="Events"
              value={events.length.toLocaleString()}
              dim={events.length === 0}
            />
          </dl>
        </aside>
      </div>

      {/* ── Attention ─────────────────────────────────────────── */}
      {(failedTasks.length > 0 || loop?.state === 'waiting_human') && (
        <section className="mt-16">
          <SectionHeader label="Attention" />
          <ul className="mt-5 space-y-3">
            {loop?.state === 'waiting_human' && (
              <li className="flex items-start gap-4 pl-4 border-l-[2px] border-warning/50">
                <div className="flex-1">
                  <div className="text-sm text-on-surface">
                    Loop is waiting for human input
                  </div>
                  <div className="text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-on-surface-variant/45 mt-1">
                    Respond below to continue
                  </div>
                </div>
              </li>
            )}
            {failedTasks.slice(0, 5).map((t) => (
              <li key={t.id}>
                <button
                  type="button"
                  onClick={() => onNavigateToTasks('failed')}
                  className="w-full text-left flex items-start gap-4 pl-4 border-l-[2px] border-error/40 hover:border-error transition-colors group"
                >
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 mb-1">
                      <span className="text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-error/80">
                        Failed
                      </span>
                      <span className="text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-on-surface-variant/40 tabular-nums">
                        #{t.iteration}
                      </span>
                    </div>
                    <div className="text-sm text-on-surface/85 truncate group-hover:text-on-surface transition-colors">
                      {t.title}
                    </div>
                    {t.failedError && (
                      <div
                        className="text-[0.6875rem] font-mono text-error-dim/70 mt-1 truncate"
                        title={t.failedError}
                      >
                        {t.failedError.split('\n')[0]}
                      </div>
                    )}
                  </div>
                  <span className="text-on-surface-variant/30 group-hover:text-primary transition-colors shrink-0 mt-0.5">
                    →
                  </span>
                </button>
              </li>
            ))}
            {failedTasks.length > 5 && (
              <li className="pl-4 text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-on-surface-variant/40">
                +{failedTasks.length - 5} more
              </li>
            )}
          </ul>
        </section>
      )}

      {/* ── Footer: guidance + HITL ───────────────────────────── */}
      <div
        className="mt-16 pt-10"
        style={{
          borderTop:
            '1px solid color-mix(in srgb, var(--color-outline-variant) 12%, transparent)',
        }}
      >
        <GuidanceInput loopId={id} events={events} loopState={loop?.state} />
        {loop?.state === 'waiting_human' && (
          <div className="mt-6">
            <HumanInteractionPanel events={events} />
          </div>
        )}
      </div>
    </div>
  );
}

/* ── Primitives ────────────────────────────────────────────────── */

function Dot() {
  return <span className="text-on-surface-variant/25">·</span>;
}

function MetaRow({ items }: { items: (React.ReactNode | null)[] }) {
  const present = items.filter((x): x is React.ReactNode => x !== null && x !== undefined);
  return (
    <div className="flex items-center gap-3">
      {present.map((node, i) => (
        <span key={i} className="contents">
          {node}
          {i < present.length - 1 && <Dot />}
        </span>
      ))}
    </div>
  );
}

function SectionHeader({
  label,
  trailing,
}: {
  label: string;
  trailing?: React.ReactNode;
}) {
  return (
    <div className="flex items-center gap-3">
      <div className="text-[0.6875rem] font-mono uppercase tracking-[0.14em] text-on-surface-variant/45 shrink-0">
        {label}
      </div>
      <div className="flex-1 h-px bg-outline-variant/10" />
      {trailing ? <div className="shrink-0">{trailing}</div> : null}
    </div>
  );
}

function Vital({
  label,
  value,
  dim,
}: {
  label: string;
  value: React.ReactNode;
  dim?: boolean;
}) {
  return (
    <>
      <dt className="text-on-surface-variant/45 uppercase tracking-[0.1em] text-[0.6875rem]">
        {label}
      </dt>
      <dd
        className={`text-right tabular-nums ${
          dim ? 'text-on-surface-variant/25' : 'text-on-surface'
        }`}
      >
        {value}
      </dd>
    </>
  );
}

/* ── Pipeline Rail ─────────────────────────────────────────────── */

function PipelineRail({
  tasks,
  total,
  progressStats,
  onNavigateToTasks,
}: {
  tasks: TaskGroup[];
  total: number;
  progressStats: {
    done: number;
    running: number;
    failed: number;
    effectiveTotal: number;
  };
  onNavigateToTasks: (f?: string) => void;
}) {
  const [hovered, setHovered] = useState<{ i: number; task: TaskGroup | null } | null>(null);

  // Build slot array. When authoritative `done` exceeds the event-derived
  // completed tasks (e.g. loop joined mid-flight), backfill the missing
  // leading slots with synthetic "completed" markers so the rail matches
  // the authoritative counts in the footer.
  const slots: ({ status: TaskGroup['status']; task: TaskGroup | null })[] = useMemo(() => {
    const byIter = new Map<number, TaskGroup>();
    for (const t of tasks) byIter.set(t.iteration, t);
    const eventDone = tasks.filter((t) => t.status === 'completed').length;
    const eventFailed = tasks.filter((t) => t.status === 'failed').length;
    const synthDone = Math.max(0, progressStats.done - eventDone);
    const synthFailed = Math.max(0, progressStats.failed - eventFailed);

    const out: { status: TaskGroup['status']; task: TaskGroup | null }[] = [];
    let synthDoneLeft = synthDone;
    let synthFailedLeft = synthFailed;
    for (let i = 1; i <= total; i++) {
      const t = byIter.get(i);
      if (t) {
        out.push({ status: t.status, task: t });
      } else if (synthDoneLeft > 0) {
        synthDoneLeft--;
        out.push({ status: 'completed', task: null });
      } else if (synthFailedLeft > 0) {
        synthFailedLeft--;
        out.push({ status: 'failed', task: null });
      } else {
        out.push({ status: 'pending', task: null });
      }
    }
    return out;
  }, [tasks, total, progressStats.done, progressStats.failed]);

  // Authoritative counts (server-truth), not filtered from event-derived tasks.
  const doneCount = progressStats.done;
  const runningCount = progressStats.running;
  const failedCount = progressStats.failed;
  const pendingCount = Math.max(0, progressStats.effectiveTotal - doneCount - runningCount - failedCount);

  return (
    <div>
      <SectionHeader label="Pipeline" />
      <div
        className="mt-5 flex items-end gap-[3px] h-11 w-full"
        role="list"
        aria-label="Task pipeline"
        onMouseLeave={() => setHovered(null)}
      >
        {slots.map((slot, i) => {
          const { status, task } = slot;
          const isHovered = hovered?.i === i;
          let cls = '';
          if (status === 'completed') cls = 'bg-on-surface/75 h-5';
          else if (status === 'running') cls = 'bg-primary h-7 motion-safe:animate-pulse';
          else if (status === 'failed') cls = 'bg-error/90 h-5';
          else cls = 'bg-outline-variant/30 h-2';
          return (
            <button
              key={i}
              type="button"
              onMouseEnter={() => setHovered({ i, task })}
              onFocus={() => setHovered({ i, task })}
              onClick={() => onNavigateToTasks()}
              className={`flex-1 min-w-[2px] max-w-[10px] rounded-[1px] transition-[height,opacity] duration-200 ease-out ${cls} ${
                isHovered ? 'opacity-100' : ''
              } cursor-pointer hover:opacity-80`}
              aria-label={
                task ? `Task ${task.iteration}: ${task.title} — ${status}` : `Task ${i + 1}: ${status}`
              }
              title={task ? `#${task.iteration} · ${task.title}` : `Task ${i + 1} · ${status}`}
            />
          );
        })}
      </div>

      {/* Rail footer: legend OR hovered title */}
      <div className="mt-4 flex items-center gap-5 text-[0.6875rem] font-mono tabular-nums text-on-surface-variant/55 min-h-[1.2em]">
        {hovered?.task ? (
          <span className="truncate">
            <span className="text-on-surface-variant/35 mr-2">#{hovered.task.iteration}</span>
            <span className="text-on-surface-variant/85">{hovered.task.title}</span>
          </span>
        ) : (
          <>
            <span>
              <span className="text-on-surface">{doneCount}</span>{' '}
              <span className="text-on-surface-variant/45 uppercase tracking-[0.1em]">complete</span>
            </span>
            {runningCount > 0 && (
              <span>
                <span className="text-primary">{runningCount}</span>{' '}
                <span className="text-on-surface-variant/45 uppercase tracking-[0.1em]">running</span>
              </span>
            )}
            {failedCount > 0 && (
              <span>
                <span className="text-error">{failedCount}</span>{' '}
                <span className="text-on-surface-variant/45 uppercase tracking-[0.1em]">failed</span>
              </span>
            )}
            <span>
              <span className="text-on-surface-variant/60">{pendingCount}</span>{' '}
              <span className="text-on-surface-variant/35 uppercase tracking-[0.1em]">pending</span>
            </span>
          </>
        )}
      </div>
    </div>
  );
}

/* ── Tool Histogram ────────────────────────────────────────────── */

function ToolHistogram({ tools }: { tools: { name: string; count: number }[] }) {
  const max = tools[0]?.count ?? 1;
  return (
    <div className="mt-5 space-y-[0.55rem]">
      {tools.map((t) => {
        const pct = (t.count / max) * 100;
        return (
          <div
            key={t.name}
            className="grid grid-cols-[6.5rem_1fr_3ch] items-center gap-3 font-mono text-xs"
          >
            <span className="truncate text-on-surface-variant/75">{t.name}</span>
            <div className="relative h-[3px] bg-outline-variant/15 rounded-[1px] overflow-hidden">
              <div
                className="absolute inset-y-0 left-0 bg-on-surface/55 rounded-[1px] transition-[width] duration-500 ease-out"
                style={{ width: `${pct}%` }}
              />
            </div>
            <span className="text-right tabular-nums text-on-surface-variant/60">
              {t.count}
            </span>
          </div>
        );
      })}
    </div>
  );
}

/* ── Helpers ───────────────────────────────────────────────────── */

function terminalHeadline(
  loop: LoopSummary | undefined,
  stats: { done: number; failed: number; effectiveTotal: number },
  elapsedMs: number,
): string {
  const elapsed = elapsedMs > 0 ? fmtDur(elapsedMs) : null;
  if (loop?.state === 'completed') {
    return elapsed
      ? `${stats.done} tasks complete in ${elapsed}.`
      : `${stats.done} tasks complete.`;
  }
  if (loop?.state === 'failed') {
    return stats.failed > 0
      ? `Loop failed — ${stats.failed} task${stats.failed === 1 ? '' : 's'} did not complete.`
      : 'Loop failed.';
  }
  if (loop?.state === 'stopped') {
    const remaining = Math.max(0, stats.effectiveTotal - stats.done);
    return remaining > 0
      ? `Stopped with ${remaining} task${remaining === 1 ? '' : 's'} remaining.`
      : 'Stopped.';
  }
  return loop?.projectName ?? 'Ready';
}

function formatToolInput(input: unknown, summary?: string): string {
  if (summary && summary.trim()) return summary.length > 90 ? `${summary.slice(0, 87)}…` : summary;
  if (typeof input === 'string') return input.length > 90 ? `${input.slice(0, 87)}…` : input;
  if (input && typeof input === 'object') {
    const obj = input as Record<string, unknown>;
    const preferredKeys = ['file_path', 'path', 'command', 'pattern', 'query', 'url', 'cmd'];
    for (const k of preferredKeys) {
      const v = obj[k];
      if (typeof v === 'string' && v.trim()) {
        return v.length > 90 ? `${v.slice(0, 87)}…` : v;
      }
    }
    for (const v of Object.values(obj)) {
      if (typeof v === 'string' && v.trim() && v.length < 200) {
        return v.length > 90 ? `${v.slice(0, 87)}…` : v;
      }
    }
  }
  return '';
}
