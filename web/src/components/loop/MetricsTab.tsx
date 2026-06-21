import { useMemo } from 'react';
import type {
  YaraEvent,
  TaskCompletedPayload,
  TaskFailedPayload,
  ToolUsePayload,
  StreamUsagePayload,
} from '../../types/events';
import { eventPayload } from '../../types/events';
import { fmtDur, fmtCost, fmtTokens } from './MetricsTab.utils';

/* ── Types ─────────────────────────────────────────────────────── */

interface TaskMetric {
  id: string;
  title: string;
  iteration: number;
  inputTokens: number;
  outputTokens: number;
  costUSD: number;
  durationMs: number;
}

/* ── Component ─────────────────────────────────────────────────── */

export function MetricsTab({ events, loopCostUSD }: { events: YaraEvent[]; loopCostUSD?: number }) {
  const metrics = useMemo(() => {
    const taskMap = new Map<string, TaskMetric>();
    const failedTasks: { title: string; error: string }[] = [];
    const toolCounts = new Map<string, number>();
    let aggCost = 0;
    let sessionCost = 0;
    let aggDuration = 0;
    let allInput = 0;
    let allOutput = 0;

    for (const evt of events) {
      if (evt.type === 'stream.usage' || evt.type === 'task.completed') {
        const p = eventPayload<StreamUsagePayload>(evt);
        allInput += p.inputTokens ?? 0;
        allOutput += p.outputTokens ?? 0;
        if (evt.type === 'task.completed' && p.sessionCostUSD) {
          sessionCost = p.sessionCostUSD;
        }
      }

      if (evt.type === 'task.completed') {
        const p = eventPayload<TaskCompletedPayload>(evt);
        const key = p.taskId ?? p.taskTitle;
        taskMap.set(key, {
          id: key,
          title: p.taskTitle,
          iteration: taskMap.size + 1,
          inputTokens: p.inputTokens ?? 0,
          outputTokens: p.outputTokens ?? 0,
          costUSD: p.costUSD ?? 0,
          durationMs: p.durationMs ?? 0,
        });
        aggCost += p.costUSD ?? 0;
        aggDuration += p.durationMs ?? 0;
      }

      if (evt.type === 'task.failed') {
        const p = eventPayload<TaskFailedPayload>(evt);
        failedTasks.push({ title: p.taskTitle, error: p.error ?? 'Unknown error' });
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

    let bestCost = sessionCost > 0 ? sessionCost : aggCost;
    if (bestCost <= 0 && loopCostUSD && loopCostUSD > 0) bestCost = loopCostUSD;
    if (bestCost <= 0 && allInput + allOutput > 0) {
      bestCost = (allInput * 3 + allOutput * 15) / 1_000_000;
    }

    const sc = taskMap.size;
    const fc = failedTasks.length;
    const tt = sc + fc;
    const sr = tt > 0 ? (sc / tt) * 100 : 0;
    const ttc = tools.reduce((s, t) => s + t.count, 0);

    return {
      tasks: [...taskMap.values()],
      failed: failedTasks,
      tools,
      totalCost: bestCost,
      totalInput: allInput,
      totalOutput: allOutput,
      totalDurationMs: aggDuration,
      successCount: sc,
      failCount: fc,
      totalTasks: tt,
      successRate: sr,
      totalToolCalls: ttc,
    };
  }, [events, loopCostUSD]);

  /* ── Empty state ─────────────────────────────────────────────── */
  if (metrics.totalTasks === 0 && metrics.tools.length === 0) {
    return (
      <div className="flex-1 animate-entrance flex items-center justify-center min-h-[200px]">
        <span className="text-[0.6875rem] font-mono text-on-surface-variant/50 uppercase tracking-widest">
          Awaiting task data
        </span>
      </div>
    );
  }

  const {
    tasks,
    failed,
    tools,
    totalCost,
    totalInput,
    totalOutput,
    totalDurationMs,
    successCount,
    failCount,
    totalTasks,
    successRate,
    totalToolCalls,
  } = metrics;
  const totalTokens = totalInput + totalOutput;
  const tokenRatio = totalInput > 0 ? totalOutput / totalInput : 0;
  const maxTaskCost = tasks.length > 0 ? Math.max(...tasks.map((t) => t.costUSD)) : 0;
  const tasksWithDur = tasks.filter((t) => t.durationMs > 0);
  const avgDur =
    tasksWithDur.length > 0
      ? tasksWithDur.reduce((s, t) => s + t.durationMs, 0) / tasksWithDur.length
      : 0;

  /* ── Layout: KPI strip → Two-panel body ─────────────────────── */
  return (
    <div className="flex-1 animate-entrance flex flex-col gap-4">
      {/* ══ KPI Strip — 6 metrics, tight grid ════════════════════ */}
      <div className="grid grid-cols-3 sm:grid-cols-6 gap-px bg-outline-variant/10 ghost-border rounded-sm overflow-hidden">
        <KpiCell value={fmtCost(totalCost)} label="Cost" />
        <KpiCell value={fmtDur(totalDurationMs)} label="Duration" />
        <KpiCell value={`${successCount}/${totalTasks}`} label="Tasks" />
        <KpiCell
          value={`${successRate.toFixed(0)}%`}
          label="Success"
          accent={
            successRate === 100 ? 'text-success' : successRate >= 80 ? undefined : 'text-warning'
          }
        />
        <KpiCell value={fmtTokens(totalTokens)} label="Tokens" />
        <KpiCell value={String(totalToolCalls)} label="Tool calls" />
      </div>

      {/* ══ Secondary stats — single compact line ════════════════ */}
      <div className="flex flex-wrap items-center gap-x-5 gap-y-0.5 text-[0.6875rem] font-mono text-on-surface-variant/50">
        <span>
          <span className="text-on-surface-variant/70 tabular-nums">{fmtTokens(totalInput)}</span>{' '}
          in
        </span>
        <span>
          <span className="text-on-surface-variant/70 tabular-nums">{fmtTokens(totalOutput)}</span>{' '}
          out
        </span>
        <span>
          I/O{' '}
          <span className="text-on-surface-variant/70 tabular-nums">
            {tokenRatio > 0 ? tokenRatio.toFixed(2) : '—'}
          </span>
        </span>
        <span className="ml-auto text-[0.5625rem] text-on-surface-variant/30">
          {tasks.length} completed{failCount > 0 ? ` · ${failCount} failed` : ''}
        </span>
      </div>

      {/* ══ Body: Tasks | Right panel ════════════════════════════ */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 min-h-0">
        {/* ── Task Table ──────────────────────────────────────── */}
        <div className="lg:col-span-8 ghost-border rounded-sm bg-surface-container-lowest/50">
          <SectionHead label="Tasks" right={`${tasks.length}`} />
          <div className="px-4 pb-3">
            {/* Headers */}
            <div className="flex items-center gap-2 text-[0.5625rem] font-mono text-on-surface-variant/35 uppercase tracking-wider pb-1.5 px-1">
              <span className="w-5 text-right">#</span>
              <span className="flex-1 min-w-0">Task</span>
              <span className="w-4 text-center" title="Status">
                ·
              </span>
              <span className="w-16 text-right">Cost</span>
              <span className="w-14 text-right">Time</span>
              <span className="w-12 text-right hidden xl:inline">In</span>
              <span className="w-12 text-right hidden xl:inline">Out</span>
            </div>
            {/* Rows */}
            <div className="space-y-px max-h-[280px] overflow-y-auto pr-1 scrollbar-thin">
              {tasks.length > 0 ? (
                [...tasks].reverse().map((task) => {
                  const costRatio = maxTaskCost > 0 ? task.costUSD / maxTaskCost : 0;
                  return (
                    <div
                      key={task.id}
                      className="flex items-center gap-2 text-[0.6875rem] font-mono py-1.5 px-1 rounded-sm hover:bg-surface-container/60 transition-colors group"
                    >
                      <span className="w-5 text-right text-on-surface-variant/30 tabular-nums">
                        {task.iteration}
                      </span>
                      <span
                        className="flex-1 min-w-0 text-on-surface-variant/80 truncate"
                        title={task.title}
                      >
                        {task.title}
                      </span>
                      <StatusDot costRatio={costRatio} failed={false} />
                      <span className="w-16 text-right tabular-nums text-on-surface-variant/70">
                        {fmtCost(task.costUSD)}
                      </span>
                      <span className="w-14 text-right text-on-surface-variant/40 tabular-nums">
                        {fmtDur(task.durationMs)}
                      </span>
                      <span className="w-12 text-right text-on-surface-variant/30 tabular-nums hidden xl:inline">
                        {fmtTokens(task.inputTokens)}
                      </span>
                      <span className="w-12 text-right text-on-surface-variant/30 tabular-nums hidden xl:inline">
                        {fmtTokens(task.outputTokens)}
                      </span>
                    </div>
                  );
                })
              ) : (
                <div className="py-8 text-center text-[0.6875rem] font-mono text-on-surface-variant/30">
                  No task cost data
                </div>
              )}
            </div>
          </div>
        </div>

        {/* ── Right Panel: Tools + Failures + Perf ────────────── */}
        <div className="lg:col-span-4 flex flex-col gap-4 min-h-0">
          {/* Tools */}
          {tools.length > 0 && (
            <div className="ghost-border rounded-sm bg-surface-container-lowest/50">
              <SectionHead label="Tools" right={String(totalToolCalls)} />
              <div className="px-4 pb-3 space-y-1">
                {tools.slice(0, 10).map((tool) => {
                  const maxCount = tools[0]?.count ?? 1;
                  const pct = Math.max((tool.count / maxCount) * 100, 4);
                  return (
                    <div
                      key={tool.name}
                      className="flex items-center gap-2 h-5 text-[0.6875rem] font-mono"
                    >
                      <span
                        className="w-24 truncate text-on-surface-variant/50 shrink-0"
                        title={tool.name}
                      >
                        {tool.name}
                      </span>
                      <div className="flex-1 h-2 bg-surface-container-high rounded-sm overflow-hidden">
                        <div
                          className="h-full bg-primary/25 rounded-sm"
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                      <span className="w-6 text-right text-on-surface-variant/40 tabular-nums shrink-0">
                        {tool.count}
                      </span>
                    </div>
                  );
                })}
                {tools.length > 10 && (
                  <span className="text-[0.5625rem] font-mono text-on-surface-variant/30 block">
                    +{tools.length - 10} more
                  </span>
                )}
              </div>
            </div>
          )}

          {/* Failures */}
          {failed.length > 0 && (
            <div className="ghost-border rounded-sm bg-surface-container-lowest/50">
              <SectionHead label="Failed" right={String(failed.length)} />
              <div className="px-4 pb-3 space-y-1">
                {failed.map((f, i) => (
                  <div key={i} className="flex items-start gap-2 text-[0.6875rem] font-mono py-1">
                    <span className="text-error/50 mt-0.5 shrink-0">×</span>
                    <div className="min-w-0 flex-1">
                      <div className="text-on-surface-variant/70 truncate" title={f.title}>
                        {f.title}
                      </div>
                      <div
                        className="text-[0.625rem] text-on-surface-variant/30 truncate"
                        title={f.error}
                      >
                        {f.error}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Performance summary */}
          {tasksWithDur.length > 0 && (
            <div className="ghost-border rounded-sm bg-surface-container-lowest/50">
              <SectionHead label="Performance" />
              <div className="px-4 pb-3 grid grid-cols-3 gap-3 text-[0.6875rem] font-mono">
                <PerfCell
                  label="Fast"
                  value={fmtDur(Math.min(...tasksWithDur.map((t) => t.durationMs)))}
                />
                <PerfCell label="Avg" value={fmtDur(avgDur)} />
                <PerfCell
                  label="Slow"
                  value={fmtDur(Math.max(...tasksWithDur.map((t) => t.durationMs)))}
                />
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

/* ── Primitives ──────────────────────────────────────────────── */

function KpiCell({ value, label, accent }: { value: string; label: string; accent?: string }) {
  return (
    <div className="bg-surface px-4 py-3 flex flex-col justify-center">
      <span
        className={`text-lg font-light tabular-nums leading-none ${accent ?? 'text-on-surface'}`}
      >
        {value}
      </span>
      <span className="text-[0.5625rem] font-mono text-on-surface-variant/50 uppercase tracking-widest mt-1.5">
        {label}
      </span>
    </div>
  );
}

function SectionHead({ label, right }: { label: string; right?: string }) {
  return (
    <div className="flex items-baseline justify-between px-4 pt-3 pb-1.5 border-b border-outline-variant/10">
      <span className="text-[0.625rem] font-mono uppercase tracking-[0.12em] text-on-surface-variant/60">
        {label}
      </span>
      {right && (
        <span className="text-[0.5625rem] font-mono text-on-surface-variant/30 tabular-nums">
          {right}
        </span>
      )}
    </div>
  );
}

function StatusDot({ costRatio, failed }: { costRatio: number; failed: boolean }) {
  if (failed) return <span className="w-1.5 h-1.5 rounded-full bg-error/50" />;
  if (costRatio > 0.7) return <span className="w-1.5 h-1.5 rounded-full bg-primary/50" />;
  if (costRatio > 0.3)
    return <span className="w-1.5 h-1.5 rounded-full bg-on-surface-variant/30" />;
  return <span className="w-1.5 h-1.5 rounded-full bg-on-surface-variant/15" />;
}

function PerfCell({ label, value }: { label: string; value: string }) {
  return (
    <div className="text-center">
      <div className="text-on-surface tabular-nums">{value}</div>
      <div className="text-[0.5625rem] text-on-surface-variant/35 uppercase tracking-wider mt-0.5">
        {label}
      </div>
    </div>
  );
}
