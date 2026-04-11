import { useMemo, useState } from 'react';
import type { YaraEvent, TaskCompletedPayload, TaskFailedPayload, ToolUsePayload, StreamUsagePayload } from '../../types/events';
import { eventPayload } from '../../types/events';

interface TaskMetric {
  id: string;
  title: string;
  iteration: number;
  inputTokens: number;
  outputTokens: number;
  costUSD: number;
  durationMs: number;
}

interface ToolFrequency {
  name: string;
  count: number;
}

function fmtDur(ms: number): string {
  if (ms <= 0) return '—';
  const s = Math.floor(ms / 1000);
  const m = Math.floor(s / 60);
  const h = Math.floor(m / 60);
  if (h > 0) return `${h}h ${m % 60}m`;
  if (m > 0) return `${m}m ${s % 60}s`;
  return `${s}s`;
}

function fmtCost(v: number): string {
  if (v <= 0) return '$0.00';
  if (v < 0.01) return `$${v.toFixed(4)}`;
  return `$${v.toFixed(2)}`;
}

function fmtTokens(v: number): string {
  if (v <= 0) return '0';
  if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(1)}M`;
  if (v >= 1000) return `${(v / 1000).toFixed(1)}k`;
  return String(v);
}

export function MetricsTab({ events, loopCostUSD }: {
  events: YaraEvent[];
  loopCostUSD?: number;
}) {
  const [toolsExpanded, setToolsExpanded] = useState(false);

  const { tasks, failed, tools, totalCost, totalInput, totalOutput, totalDurationMs } = useMemo(() => {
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

    const sortedTools: ToolFrequency[] = [...toolCounts.entries()]
      .map(([name, count]) => ({ name, count }))
      .sort((a, b) => b.count - a.count);

    let bestCost = sessionCost > 0 ? sessionCost : aggCost;
    if (bestCost <= 0 && loopCostUSD && loopCostUSD > 0) bestCost = loopCostUSD;
    if (bestCost <= 0 && (allInput + allOutput) > 0) {
      bestCost = (allInput * 3 + allOutput * 15) / 1_000_000;
    }

    return { tasks: [...taskMap.values()], failed: failedTasks, tools: sortedTools, totalCost: bestCost, totalInput: allInput, totalOutput: allOutput, totalDurationMs: aggDuration };
  }, [events, loopCostUSD]);

  const successCount = tasks.length;
  const failCount = failed.length;
  const totalTasks = successCount + failCount;
  const successRate = totalTasks > 0 ? (successCount / totalTasks) * 100 : 0;
  const tokenRatio = totalInput > 0 ? totalOutput / totalInput : 0;
  const totalTokens = totalInput + totalOutput;
  const inputPct = totalTokens > 0 ? (totalInput / totalTokens) * 100 : 50;
  const totalToolCalls = tools.reduce((s, t) => s + t.count, 0);
  const maxToolCount = tools[0]?.count ?? 0;

  const tasksByCost = useMemo(
    () => [...tasks].sort((a, b) => b.costUSD - a.costUSD),
    [tasks],
  );
  const maxTaskCost = tasksByCost[0]?.costUSD ?? 0;

  const tasksByDuration = useMemo(
    () => [...tasks].filter((t) => t.durationMs > 0).sort((a, b) => a.durationMs - b.durationMs),
    [tasks],
  );
  const fastest = tasksByDuration[0];
  const slowest = tasksByDuration[tasksByDuration.length - 1];
  const avgDuration = tasksByDuration.length > 0
    ? tasksByDuration.reduce((s, t) => s + t.durationMs, 0) / tasksByDuration.length
    : 0;

  if (totalTasks === 0 && tools.length === 0) {
    return (
      <div className="flex-1 animate-entrance flex items-center justify-center min-h-[200px]">
        <span className="text-[0.6875rem] font-mono text-on-surface-variant/20 uppercase tracking-widest">
          Awaiting task data
        </span>
      </div>
    );
  }

  const visibleTools = toolsExpanded ? tools : tools.slice(0, 6);

  return (
    <div className="flex-1 animate-entrance">

      {/* ── Scoreboard: all key metrics on a single dense line ─── */}
      <div className="flex flex-wrap items-end gap-x-10 gap-y-2 pb-5 border-b border-outline-variant/10">
        <Stat label="Cost" value={fmtCost(totalCost)} primary />
        <Stat label="Duration" value={fmtDur(totalDurationMs)} />
        <Stat label="Tasks" value={`${successCount}/${totalTasks}`} />
        <Stat label="Success" value={`${successRate.toFixed(0)}%`}
          color={successRate === 100 ? 'success' : successRate >= 80 ? undefined : 'warning'} />
        <Stat label="Input" value={fmtTokens(totalInput)} />
        <Stat label="Output" value={fmtTokens(totalOutput)} />
        <Stat label="Ratio" value={tokenRatio > 0 ? `${tokenRatio.toFixed(1)}×` : '—'} />
        <Stat label="Tools" value={String(totalToolCalls)} />
      </div>

      {/* ── Token split bar ─────────────────────────────────────── */}
      <div className="mt-4 mb-6">
        <div className="flex h-2 rounded-sm overflow-hidden">
          <div
            className="bg-primary/40 transition-all duration-500"
            style={{ width: `${inputPct}%` }}
            title={`Input: ${fmtTokens(totalInput)}`}
          />
          <div
            className="bg-success/40 transition-all duration-500"
            style={{ width: `${100 - inputPct}%` }}
            title={`Output: ${fmtTokens(totalOutput)}`}
          />
        </div>
        <div className="flex justify-between mt-1 text-[0.5625rem] font-mono text-on-surface-variant/25">
          <span>input {inputPct.toFixed(0)}%</span>
          <span>{fmtTokens(totalTokens)} total</span>
          <span>output {(100 - inputPct).toFixed(0)}%</span>
        </div>
      </div>

      {/* ── Two-column body: Task costs | Tools + Perf ──────────── */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">

        {/* LEFT: Task cost heatmap ─────────────────────────────── */}
        <div className="lg:col-span-7">
          {tasksByCost.length > 0 && maxTaskCost > 0 ? (
            <>
              <SectionHead label="Task Cost" right={`${tasksByCost.length} tasks`} />
              <div className="grid gap-px" style={{ gridTemplateColumns: `repeat(${Math.min(tasksByCost.length, 12)}, 1fr)` }}>
                {tasksByCost.slice(0, 24).map((task) => {
                  const intensity = maxTaskCost > 0 ? task.costUSD / maxTaskCost : 0;
                  const h = Math.max(16, Math.round(intensity * 80));
                  return (
                    <div
                      key={task.id}
                      className="group relative rounded-sm cursor-default"
                      style={{
                        height: h,
                        background: `rgba(16, 116, 247, ${0.1 + intensity * 0.5})`,
                      }}
                      title={`${task.title}\n${fmtCost(task.costUSD)} · ${fmtDur(task.durationMs)}`}
                    >
                      {/* Tooltip on hover */}
                      <div className="absolute bottom-full left-1/2 -translate-x-1/2 mb-2 px-2 py-1 bg-surface-container-highest/95 border border-outline-variant/10 rounded text-[0.5625rem] font-mono text-on-surface whitespace-nowrap opacity-0 group-hover:opacity-100 pointer-events-none transition-opacity z-10">
                        {fmtCost(task.costUSD)}
                      </div>
                    </div>
                  );
                })}
              </div>
              {/* Ledger below heatmap — top 5 */}
              <div className="mt-3 space-y-1">
                {tasksByCost.slice(0, 5).map((task, i) => (
                  <div key={task.id} className="flex items-center gap-2 text-[0.6875rem] font-mono group">
                    <span className="text-on-surface-variant/20 w-3 text-right tabular-nums">{i + 1}</span>
                    <div
                      className="h-2.5 rounded-sm bg-primary/20 shrink-0"
                      style={{ width: `${Math.max((task.costUSD / maxTaskCost) * 100, 4)}%`, maxWidth: '40%' }}
                    />
                    <span className="text-on-surface-variant/40 truncate flex-1 min-w-0">{task.title}</span>
                    <span className="text-on-surface/70 tabular-nums shrink-0">{fmtCost(task.costUSD)}</span>
                    <span className="text-on-surface-variant/20 tabular-nums shrink-0 w-12 text-right">{fmtDur(task.durationMs)}</span>
                  </div>
                ))}
              </div>
            </>
          ) : (
            <>
              <SectionHead label="Task Cost" />
              <div className="text-[0.6875rem] font-mono text-on-surface-variant/20 py-4">
                No per-task cost data available
              </div>
            </>
          )}

          {/* ── Failures inline ─────────────────────────────────── */}
          {failed.length > 0 && (
            <div className="mt-6">
              <SectionHead label={`${failed.length} Failed`} color="error" />
              <div className="space-y-1.5">
                {failed.map((f, i) => (
                  <div key={i} className="flex items-start gap-2 text-[0.6875rem] font-mono">
                    <span className="text-error/50 mt-0.5">×</span>
                    <span className="text-on-surface/60 truncate flex-1">{f.title}</span>
                    <span className="text-on-surface-variant/25 shrink-0 max-w-[40%] truncate text-right">{f.error}</span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>

        {/* RIGHT: Tools + Performance ──────────────────────────── */}
        <div className="lg:col-span-5 space-y-6">

          {/* Tool frequency */}
          {tools.length > 0 && (
            <div>
              <SectionHead label="Tools" right={`${totalToolCalls}`} />
              <div className="space-y-1">
                {visibleTools.map((tool) => {
                  const pct = maxToolCount > 0 ? (tool.count / maxToolCount) * 100 : 0;
                  return (
                    <div key={tool.name} className="flex items-center gap-2 h-5 group">
                      <span className="text-[0.625rem] font-mono text-on-surface-variant/40 w-28 truncate shrink-0" title={tool.name}>
                        {tool.name}
                      </span>
                      <div className="flex-1 h-3 bg-surface-container/40 rounded-sm overflow-hidden">
                        <div
                          className="h-full bg-on-surface-variant/15 group-hover:bg-on-surface-variant/25 transition-colors rounded-sm"
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                      <span className="text-[0.625rem] font-mono text-on-surface-variant/30 w-8 text-right tabular-nums shrink-0">
                        {tool.count}
                      </span>
                    </div>
                  );
                })}
              </div>
              {tools.length > 6 && (
                <button
                  onClick={() => setToolsExpanded(!toolsExpanded)}
                  className="text-[0.5625rem] font-mono text-primary/50 hover:text-primary/80 mt-1 transition-colors"
                >
                  {toolsExpanded ? 'show less' : `+${tools.length - 6} more`}
                </button>
              )}
            </div>
          )}

          {/* Performance stats */}
          {tasksByDuration.length > 0 && (
            <div>
              <SectionHead label="Performance" />
              <div className="grid grid-cols-3 gap-3">
                <MiniStat label="Fastest" value={fmtDur(fastest?.durationMs ?? 0)} />
                <MiniStat label="Average" value={fmtDur(avgDuration)} />
                <MiniStat label="Slowest" value={fmtDur(slowest?.durationMs ?? 0)} />
              </div>
              {fastest && slowest && fastest !== slowest && (
                <div className="mt-2 h-1 bg-surface-container-high rounded-full overflow-hidden relative">
                  <div
                    className="absolute inset-y-0 bg-success/30 rounded-full"
                    style={{ left: 0, width: `${(fastest.durationMs / slowest.durationMs) * 100}%` }}
                  />
                  <div
                    className="absolute inset-y-0 right-0 bg-warning/20 rounded-full"
                    style={{ width: `${Math.max(20, 100 - (fastest.durationMs / slowest.durationMs) * 100)}%` }}
                  />
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

/* ── Primitives ──────────────────────────────────────────────── */

function Stat({ label, value, primary, color }: {
  label: string; value: string; primary?: boolean;
  color?: 'success' | 'warning' | 'error';
}) {
  const colorClass = color === 'success' ? 'text-success'
    : color === 'warning' ? 'text-warning'
    : color === 'error' ? 'text-error'
    : 'text-on-surface';

  return (
    <div className="flex items-baseline gap-2">
      <span className={`font-mono tabular-nums ${primary ? 'text-2xl font-light' : 'text-lg font-light'} ${colorClass}`}>
        {value}
      </span>
      <span className="text-[0.5625rem] font-mono text-on-surface-variant/25 uppercase tracking-widest">
        {label}
      </span>
    </div>
  );
}

function MiniStat({ label, value }: { label: string; value: string }) {
  return (
    <div className="bg-surface-container/30 rounded-sm px-3 py-2">
      <div className="text-[0.5rem] font-mono text-on-surface-variant/25 uppercase tracking-widest mb-0.5">{label}</div>
      <div className="text-sm font-mono text-on-surface tabular-nums">{value}</div>
    </div>
  );
}

function SectionHead({ label, right, color }: { label: string; right?: string; color?: 'error' }) {
  return (
    <div className="flex items-baseline justify-between mb-2.5">
      <span className={`text-[0.5625rem] font-mono uppercase tracking-[0.15em] ${
        color === 'error' ? 'text-error/50' : 'text-on-surface-variant/30'
      }`}>
        {label}
      </span>
      {right && (
        <span className="text-[0.5625rem] font-mono text-on-surface-variant/15 tabular-nums">{right}</span>
      )}
    </div>
  );
}
