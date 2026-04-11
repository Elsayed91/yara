import { useMemo } from 'react';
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

function formatDuration(ms: number): string {
  if (ms <= 0) return '—';
  const s = Math.floor(ms / 1000);
  const m = Math.floor(s / 60);
  const h = Math.floor(m / 60);
  if (h > 0) return `${h}h ${m % 60}m`;
  if (m > 0) return `${m}m ${s % 60}s`;
  return `${s}s`;
}

function formatCost(v: number): string {
  if (v <= 0) return '$0.00';
  if (v < 0.01) return `$${v.toFixed(4)}`;
  return `$${v.toFixed(2)}`;
}

function formatTokens(v: number): string {
  if (v <= 0) return '0';
  if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(1)}M`;
  if (v >= 1000) return `${(v / 1000).toFixed(1)}k`;
  return String(v);
}

export function MetricsTab({ events, loopCostUSD }: {
  events: YaraEvent[];
  loopCostUSD?: number;
}) {
  const { tasks, failed, tools, totalCost, totalInput, totalOutput, totalDurationMs } = useMemo(() => {
    const taskMap = new Map<string, TaskMetric>();
    const failedTasks: { title: string; error: string }[] = [];
    const toolCounts = new Map<string, number>();
    let iterationCounter = 0;
    let aggCost = 0;
    let sessionCost = 0;
    let aggDuration = 0;
    // Compute token totals from stream.usage + task.completed — same as Overview
    let allInput = 0;
    let allOutput = 0;

    for (const evt of events) {
      if (evt.type === 'task.started') {
        iterationCounter++;
      }

      // Accumulate tokens from all usage events (mirrors Overview logic exactly)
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
        const cost = p.costUSD ?? 0;
        const dur = p.durationMs ?? 0;
        taskMap.set(key, {
          id: key,
          title: p.taskTitle,
          iteration: taskMap.size + 1,
          inputTokens: p.inputTokens ?? 0,
          outputTokens: p.outputTokens ?? 0,
          costUSD: cost,
          durationMs: dur,
        });
        aggCost += cost;
        aggDuration += dur;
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

    const taskList = [...taskMap.values()];

    // Cost: sessionCostUSD > per-task sum > loop snapshot > token estimate
    let bestCost = sessionCost > 0 ? sessionCost : aggCost;
    if (bestCost <= 0 && loopCostUSD && loopCostUSD > 0) bestCost = loopCostUSD;
    if (bestCost <= 0 && (allInput + allOutput) > 0) {
      bestCost = (allInput * 3 + allOutput * 15) / 1_000_000;
    }

    return {
      tasks: taskList,
      failed: failedTasks,
      tools: sortedTools,
      totalCost: bestCost,
      totalInput: allInput,
      totalOutput: allOutput,
      totalDurationMs: aggDuration,
    };
  }, [events, loopCostUSD]);

  const successCount = tasks.length;
  const failCount = failed.length;
  const totalTasks = successCount + failCount;
  const successRate = totalTasks > 0 ? (successCount / totalTasks) * 100 : 0;
  const avgCost = totalTasks > 0 ? totalCost / totalTasks : 0;
  const avgDuration = totalTasks > 0 ? totalDurationMs / totalTasks : 0;
  const tokenRatio = totalInput > 0 ? totalOutput / totalInput : 0;

  // Sort tasks by cost descending for the cost distribution
  const tasksByCost = useMemo(
    () => [...tasks].sort((a, b) => b.costUSD - a.costUSD).slice(0, 10),
    [tasks],
  );
  const maxTaskCost = tasksByCost[0]?.costUSD ?? 0;

  // Sort tasks by duration for performance extremes
  const tasksByDuration = useMemo(
    () => [...tasks].filter((t) => t.durationMs > 0).sort((a, b) => a.durationMs - b.durationMs),
    [tasks],
  );
  const fastest = tasksByDuration[0];
  const slowest = tasksByDuration[tasksByDuration.length - 1];
  const medianTask = tasksByDuration[Math.floor(tasksByDuration.length / 2)];

  const maxToolCount = tools[0]?.count ?? 0;

  if (totalTasks === 0 && tools.length === 0) {
    return (
      <div className="flex-1 animate-entrance">
        <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-12 text-center">
          <span className="material-symbols-outlined text-3xl text-on-surface-variant/15 mb-3 block" aria-hidden="true">analytics</span>
          <div className="text-on-surface-variant/50 font-mono text-xs uppercase tracking-widest">
            No metrics yet
          </div>
          <p className="text-on-surface-variant/50 text-xs mt-2">Metrics will appear as tasks complete</p>
        </div>
      </div>
    );
  }

  return (
    <div className="flex-1 animate-entrance space-y-4">
      {/* ── Summary cards ────────────────────────────────────────────── */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
          <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">Success Rate</div>
          <div className="text-sm font-mono text-on-surface">
            {totalTasks > 0 ? (
              <>
                <span className={successRate === 100 ? 'text-success' : successRate >= 90 ? 'text-on-surface' : 'text-warning'}>
                  {successRate.toFixed(1)}%
                </span>
                <span className="text-on-surface-variant/40 text-[10px] ml-1.5">{successCount}/{totalTasks}</span>
              </>
            ) : '—'}
          </div>
        </div>
        <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
          <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">Avg Duration</div>
          <div className="text-sm font-mono text-on-surface">{formatDuration(avgDuration)}</div>
        </div>
        <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
          <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">Avg Cost/Task</div>
          <div className="text-sm font-mono text-on-surface">{formatCost(avgCost)}</div>
        </div>
        <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
          <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">Token Ratio</div>
          <div className="text-sm font-mono text-on-surface">
            {tokenRatio > 0 ? (
              <>
                <span className="text-primary">{tokenRatio.toFixed(1)}x</span>
                <span className="text-on-surface-variant/40 text-[10px] ml-1.5">out/in</span>
              </>
            ) : '—'}
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        {/* ── Left column ──────────────────────────────────────────── */}
        <div className="lg:col-span-8 space-y-4">

          {/* Task Performance */}
          <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-5 py-4">
            <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-4">Task Performance</div>

            {/* Stacked bar */}
            {totalTasks > 0 && (
              <div className="mb-4">
                <div className="flex h-2 rounded-full overflow-hidden bg-surface-container-high">
                  {successCount > 0 && (
                    <div
                      className="bg-success transition-all duration-500"
                      style={{ width: `${(successCount / totalTasks) * 100}%` }}
                    />
                  )}
                  {failCount > 0 && (
                    <div
                      className="bg-error transition-all duration-500"
                      style={{ width: `${(failCount / totalTasks) * 100}%` }}
                    />
                  )}
                </div>
                <div className="flex items-center gap-4 mt-2 text-[10px] font-mono">
                  <span className="text-on-surface-variant flex items-center gap-1.5">
                    <span className="w-1.5 h-1.5 rounded-full bg-success" />
                    {successCount} passed
                  </span>
                  {failCount > 0 && (
                    <span className="text-on-surface-variant flex items-center gap-1.5">
                      <span className="w-1.5 h-1.5 rounded-full bg-error" />
                      {failCount} failed
                    </span>
                  )}
                </div>
              </div>
            )}

            {/* Duration extremes */}
            {tasksByDuration.length > 0 && (
              <div className="space-y-2">
                {fastest && (
                  <div className="flex items-center gap-3 text-xs">
                    <span className="text-on-surface-variant/50 font-mono w-16 shrink-0">Fastest</span>
                    <span className="text-on-surface font-mono w-16 shrink-0 text-right">{formatDuration(fastest.durationMs)}</span>
                    <span className="text-on-surface-variant/40 font-mono text-[10px] truncate">{fastest.title}</span>
                  </div>
                )}
                {medianTask && tasksByDuration.length >= 3 && (
                  <div className="flex items-center gap-3 text-xs">
                    <span className="text-on-surface-variant/50 font-mono w-16 shrink-0">Median</span>
                    <span className="text-on-surface font-mono w-16 shrink-0 text-right">{formatDuration(medianTask.durationMs)}</span>
                    <span className="text-on-surface-variant/40 font-mono text-[10px] truncate">{medianTask.title}</span>
                  </div>
                )}
                {slowest && slowest !== fastest && (
                  <div className="flex items-center gap-3 text-xs">
                    <span className="text-on-surface-variant/50 font-mono w-16 shrink-0">Slowest</span>
                    <span className="text-on-surface font-mono w-16 shrink-0 text-right">{formatDuration(slowest.durationMs)}</span>
                    <span className="text-on-surface-variant/40 font-mono text-[10px] truncate">{slowest.title}</span>
                  </div>
                )}
              </div>
            )}
          </div>

          {/* Cost Distribution */}
          {tasksByCost.length > 0 && maxTaskCost > 0 && (
            <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-5 py-4">
              <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-4">
                Cost per Task
                {tasksByCost.length < tasks.length && (
                  <span className="text-on-surface-variant/30 ml-2 normal-case tracking-normal">top {tasksByCost.length}</span>
                )}
              </div>
              <div className="space-y-2.5">
                {tasksByCost.map((task) => (
                  <div key={task.id} className="group">
                    <div className="flex items-center gap-3 mb-1">
                      <span className="text-[10px] font-mono text-on-surface-variant/50 w-6 text-right shrink-0">#{task.iteration}</span>
                      <span className="text-xs font-mono text-on-surface-variant/70 truncate flex-1">{task.title}</span>
                      <span className="text-xs font-mono text-on-surface shrink-0">{formatCost(task.costUSD)}</span>
                    </div>
                    <div className="ml-9 h-1 bg-surface-container-high rounded-full overflow-hidden">
                      <div
                        className="h-full rounded-full bg-primary/60 transition-all duration-500"
                        style={{ width: `${(task.costUSD / maxTaskCost) * 100}%` }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Failed Tasks */}
          {failed.length > 0 && (
            <div className="bg-surface-container-lowest border border-error/10 rounded-lg px-5 py-4">
              <div className="text-[10px] font-mono text-error/70 uppercase tracking-widest mb-3">Failed Tasks</div>
              <div className="space-y-2">
                {failed.map((f, i) => (
                  <div key={i} className="flex items-start gap-3">
                    <span className="w-1.5 h-1.5 rounded-full bg-error/60 mt-1.5 shrink-0" />
                    <div className="min-w-0">
                      <span className="text-xs font-mono text-on-surface/70 block truncate">{f.title}</span>
                      <span className="text-[10px] font-mono text-error/50 block truncate">{f.error}</span>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>

        {/* ── Right column ─────────────────────────────────────────── */}
        <div className="lg:col-span-4 space-y-4">

          {/* Token Analysis */}
          <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-5 py-4">
            <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-4">Token Usage</div>
            <div className="space-y-3">
              <div>
                <div className="flex justify-between text-xs font-mono mb-1">
                  <span className="text-on-surface-variant/50">Input</span>
                  <span className="text-on-surface">{formatTokens(totalInput)}</span>
                </div>
                <div className="h-1.5 bg-surface-container-high rounded-full overflow-hidden">
                  <div
                    className="h-full rounded-full bg-on-surface-variant/30 transition-all duration-500"
                    style={{ width: totalInput + totalOutput > 0 ? `${(totalInput / (totalInput + totalOutput)) * 100}%` : '0%' }}
                  />
                </div>
              </div>
              <div>
                <div className="flex justify-between text-xs font-mono mb-1">
                  <span className="text-on-surface-variant/50">Output</span>
                  <span className="text-on-surface">{formatTokens(totalOutput)}</span>
                </div>
                <div className="h-1.5 bg-surface-container-high rounded-full overflow-hidden">
                  <div
                    className="h-full rounded-full bg-primary/60 transition-all duration-500"
                    style={{ width: totalInput + totalOutput > 0 ? `${(totalOutput / (totalInput + totalOutput)) * 100}%` : '0%' }}
                  />
                </div>
              </div>
              <div className="pt-2 border-t border-outline-variant/10 space-y-2">
                <div className="flex justify-between text-xs font-mono">
                  <span className="text-on-surface-variant/50">Total</span>
                  <span className="text-on-surface">{formatTokens(totalInput + totalOutput)}</span>
                </div>
                {totalTasks > 0 && (
                  <div className="flex justify-between text-xs font-mono">
                    <span className="text-on-surface-variant/50">Avg/Task</span>
                    <span className="text-on-surface">{formatTokens(Math.round((totalInput + totalOutput) / totalTasks))}</span>
                  </div>
                )}
                <div className="flex justify-between text-xs font-mono">
                  <span className="text-on-surface-variant/50">Total Cost</span>
                  <span className="text-on-surface">{formatCost(totalCost)}</span>
                </div>
              </div>
            </div>
          </div>

          {/* Tool Usage */}
          {tools.length > 0 && (
            <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-5 py-4">
              <div className="flex items-center justify-between mb-4">
                <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">Tool Usage</div>
                <span className="text-[10px] font-mono text-on-surface-variant/30">{tools.reduce((s, t) => s + t.count, 0)} calls</span>
              </div>
              <div className="space-y-2.5">
                {tools.slice(0, 12).map((tool) => (
                  <div key={tool.name}>
                    <div className="flex items-center justify-between text-xs font-mono mb-1">
                      <span className="text-on-surface-variant/70 truncate">{tool.name}</span>
                      <span className="text-on-surface-variant/50 shrink-0 ml-2">{tool.count}</span>
                    </div>
                    <div className="h-1 bg-surface-container-high rounded-full overflow-hidden">
                      <div
                        className="h-full rounded-full bg-primary/40 transition-all duration-500"
                        style={{ width: `${(tool.count / maxToolCount) * 100}%` }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
