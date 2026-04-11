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
    let allInput = 0;
    let allOutput = 0;

    for (const evt of events) {
      if (evt.type === 'task.started') {
        iterationCounter++;
      }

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
  const tokenRatio = totalInput > 0 ? totalOutput / totalInput : 0;

  const tasksByCost = useMemo(
    () => [...tasks].sort((a, b) => b.costUSD - a.costUSD).slice(0, 10),
    [tasks],
  );
  const maxTaskCost = tasksByCost[0]?.costUSD ?? 0;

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
        <div className="flex flex-col items-center justify-center min-h-[200px]">
          <span className="text-[0.6875rem] font-mono text-on-surface-variant/25 uppercase tracking-widest">
            No metrics yet
          </span>
          <p className="text-[0.6875rem] font-mono text-on-surface-variant/20 mt-2">Metrics appear as tasks complete</p>
        </div>
      </div>
    );
  }

  return (
    <div className="flex-1 animate-entrance space-y-6">
      {/* ── Headline figures ────────────────────────────────────────── */}
      <div className="flex items-baseline gap-8 flex-wrap border-b border-outline-variant/10 pb-5">
        <div>
          <span className={`text-2xl font-light tabular-nums ${successRate === 100 ? 'text-success' : successRate >= 90 ? 'text-on-surface' : 'text-warning'}`}>
            {successRate.toFixed(0)}%
          </span>
          <span className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest ml-2">success</span>
        </div>
        <div>
          <span className="text-2xl font-light text-on-surface tabular-nums">{formatDuration(totalDurationMs)}</span>
          <span className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest ml-2">duration</span>
        </div>
        <div>
          <span className="text-2xl font-light text-on-surface tabular-nums">{formatCost(totalCost)}</span>
          <span className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest ml-2">cost</span>
        </div>
        <div>
          <span className="text-2xl font-light text-on-surface tabular-nums">{tokenRatio > 0 ? `${tokenRatio.toFixed(1)}×` : '—'}</span>
          <span className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest ml-2">out/in</span>
        </div>
        <div>
          <span className="text-2xl font-light text-on-surface tabular-nums">{formatCost(avgCost)}</span>
          <span className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest ml-2">avg/task</span>
        </div>
      </div>

      {/* ── Success / fail bar ──────────────────────────────────────── */}
      {totalTasks > 0 && (
        <div>
          <div className="flex h-2 rounded-sm overflow-hidden bg-surface-container-high">
            {successCount > 0 && (
              <div className="bg-success transition-all duration-500" style={{ width: `${(successCount / totalTasks) * 100}%` }} />
            )}
            {failCount > 0 && (
              <div className="bg-error transition-all duration-500" style={{ width: `${(failCount / totalTasks) * 100}%` }} />
            )}
          </div>
          <div className="flex items-center gap-4 mt-2 text-[0.6875rem] font-mono text-on-surface-variant/40">
            <span className="flex items-center gap-1.5">
              <span className="w-1.5 h-1.5 rounded-full bg-success" />{successCount} passed
            </span>
            {failCount > 0 && (
              <span className="flex items-center gap-1.5">
                <span className="w-1.5 h-1.5 rounded-full bg-error" />{failCount} failed
              </span>
            )}
            <span className="ml-auto tabular-nums">{totalTasks} total</span>
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">
        {/* ── Left: Task ledger ────────────────────────────────────── */}
        <div className="lg:col-span-8 space-y-6">
          {/* Cost per task — table */}
          {tasksByCost.length > 0 && maxTaskCost > 0 && (
            <div>
              <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">
                Cost per Task
                {tasksByCost.length < tasks.length && (
                  <span className="text-on-surface-variant/20 ml-2 normal-case tracking-normal">top {tasksByCost.length}</span>
                )}
              </div>
              <div className="border border-outline-variant/10 rounded-sm overflow-hidden">
                <table className="w-full">
                  <thead>
                    <tr className="border-b border-outline-variant/5">
                      <th className="text-left px-3 py-2 text-[0.6875rem] font-mono font-normal uppercase tracking-widest text-on-surface-variant/20">#</th>
                      <th className="text-left px-3 py-2 text-[0.6875rem] font-mono font-normal uppercase tracking-widest text-on-surface-variant/20">Task</th>
                      <th className="text-right px-3 py-2 text-[0.6875rem] font-mono font-normal uppercase tracking-widest text-on-surface-variant/20">Cost</th>
                      <th className="text-right px-3 py-2 text-[0.6875rem] font-mono font-normal uppercase tracking-widest text-on-surface-variant/20">Time</th>
                      <th className="text-right px-3 py-2 text-[0.6875rem] font-mono font-normal uppercase tracking-widest text-on-surface-variant/20">Tokens</th>
                    </tr>
                  </thead>
                  <tbody>
                    {tasksByCost.map((task) => (
                      <tr key={task.id} className="hover:bg-surface-container/50 transition-colors">
                        <td className="px-3 py-2 text-[0.6875rem] font-mono text-on-surface-variant/30 tabular-nums">{task.iteration}</td>
                        <td className="px-3 py-2 text-xs font-mono text-on-surface-variant/60 truncate max-w-[300px]">{task.title}</td>
                        <td className="px-3 py-2 text-xs font-mono text-on-surface text-right tabular-nums">{formatCost(task.costUSD)}</td>
                        <td className="px-3 py-2 text-xs font-mono text-on-surface-variant/40 text-right tabular-nums">{formatDuration(task.durationMs)}</td>
                        <td className="px-3 py-2 text-xs font-mono text-on-surface-variant/40 text-right tabular-nums">{formatTokens(task.inputTokens + task.outputTokens)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {/* Performance spread */}
          {tasksByDuration.length > 0 && (
            <div>
              <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">Performance Spread</div>
              <div className="grid grid-cols-3 gap-px bg-outline-variant/10 rounded-sm overflow-hidden">
                {fastest && (
                  <div className="bg-background p-3">
                    <div className="text-[0.6875rem] font-mono text-on-surface-variant/25 uppercase tracking-widest mb-1">Fastest</div>
                    <div className="text-sm font-mono text-on-surface tabular-nums">{formatDuration(fastest.durationMs)}</div>
                    <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 truncate mt-0.5">{fastest.title}</div>
                  </div>
                )}
                {medianTask && tasksByDuration.length >= 3 ? (
                  <div className="bg-background p-3">
                    <div className="text-[0.6875rem] font-mono text-on-surface-variant/25 uppercase tracking-widest mb-1">Median</div>
                    <div className="text-sm font-mono text-on-surface tabular-nums">{formatDuration(medianTask.durationMs)}</div>
                    <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 truncate mt-0.5">{medianTask.title}</div>
                  </div>
                ) : <div className="bg-background" />}
                {slowest && slowest !== fastest ? (
                  <div className="bg-background p-3">
                    <div className="text-[0.6875rem] font-mono text-on-surface-variant/25 uppercase tracking-widest mb-1">Slowest</div>
                    <div className="text-sm font-mono text-on-surface tabular-nums">{formatDuration(slowest.durationMs)}</div>
                    <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 truncate mt-0.5">{slowest.title}</div>
                  </div>
                ) : <div className="bg-background" />}
              </div>
            </div>
          )}
        </div>

        {/* ── Right: Resources ─────────────────────────────────────── */}
        <div className="lg:col-span-4 space-y-6">
          {/* Token flow */}
          <div>
            <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">Token Flow</div>
            <div className="space-y-3">
              <div>
                <div className="flex justify-between text-xs font-mono mb-1">
                  <span className="text-on-surface-variant/40">Input</span>
                  <span className="text-on-surface tabular-nums">{formatTokens(totalInput)}</span>
                </div>
                <div className="h-1.5 bg-surface-container-high rounded-full overflow-hidden">
                  <div
                    className="h-full rounded-full bg-on-surface-variant/20 transition-all duration-500"
                    style={{ width: totalInput + totalOutput > 0 ? `${(totalInput / (totalInput + totalOutput)) * 100}%` : '0%' }}
                  />
                </div>
              </div>
              <div>
                <div className="flex justify-between text-xs font-mono mb-1">
                  <span className="text-on-surface-variant/40">Output</span>
                  <span className="text-on-surface tabular-nums">{formatTokens(totalOutput)}</span>
                </div>
                <div className="h-1.5 bg-surface-container-high rounded-full overflow-hidden">
                  <div
                    className="h-full rounded-full bg-primary/50 transition-all duration-500"
                    style={{ width: totalInput + totalOutput > 0 ? `${(totalOutput / (totalInput + totalOutput)) * 100}%` : '0%' }}
                  />
                </div>
              </div>
              <div className="pt-2 border-t border-outline-variant/5 space-y-1.5">
                <div className="flex justify-between text-xs font-mono">
                  <span className="text-on-surface-variant/40">Total</span>
                  <span className="text-on-surface tabular-nums">{formatTokens(totalInput + totalOutput)}</span>
                </div>
                {totalTasks > 0 && (
                  <div className="flex justify-between text-xs font-mono">
                    <span className="text-on-surface-variant/40">Avg/Task</span>
                    <span className="text-on-surface tabular-nums">{formatTokens(Math.round((totalInput + totalOutput) / totalTasks))}</span>
                  </div>
                )}
                <div className="flex justify-between text-xs font-mono">
                  <span className="text-on-surface-variant/40">Total Cost</span>
                  <span className="text-on-surface tabular-nums">{formatCost(totalCost)}</span>
                </div>
              </div>
            </div>
          </div>

          {/* Tool frequency */}
          {tools.length > 0 && (
            <div>
              <div className="flex items-center justify-between mb-3">
                <span className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest">Tool Calls</span>
                <span className="text-[0.6875rem] font-mono text-on-surface-variant/20 tabular-nums">{tools.reduce((s, t) => s + t.count, 0)}</span>
              </div>
              <div className="space-y-1.5">
                {tools.slice(0, 12).map((tool) => (
                  <div key={tool.name} className="flex items-center gap-2">
                    <span className="text-[0.6875rem] font-mono text-on-surface-variant/40 truncate flex-1">{tool.name}</span>
                    <div className="w-20 h-1 bg-surface-container-high rounded-full overflow-hidden shrink-0">
                      <div className="h-full bg-primary/30 rounded-full" style={{ width: `${(tool.count / maxToolCount) * 100}%` }} />
                    </div>
                    <span className="text-[0.6875rem] font-mono text-on-surface-variant/25 w-7 text-right tabular-nums shrink-0">{tool.count}</span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>

      {/* ── Failures ───────────────────────────────────────────────── */}
      {failed.length > 0 && (
        <div className="border-t border-error/10 pt-4">
          <div className="text-[0.6875rem] font-mono text-error/40 uppercase tracking-widest mb-2">
            {failed.length} Failed Task{failed.length !== 1 ? 's' : ''}
          </div>
          <div className="space-y-1.5">
            {failed.map((f, i) => (
              <div key={i} className="flex items-center gap-2">
                <span className="w-1 h-1 rounded-full bg-error/50 shrink-0" />
                <span className="text-xs font-mono text-on-surface/50 truncate">{f.title}</span>
                <span className="text-[0.6875rem] font-mono text-on-surface-variant/25 truncate ml-auto shrink-0 max-w-[40%]">{f.error}</span>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
