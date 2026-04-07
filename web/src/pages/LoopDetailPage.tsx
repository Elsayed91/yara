import { useEffect, useRef, useState, useMemo, useCallback } from 'react';
import { useVirtualizer } from '@tanstack/react-virtual';
import { useParams, Link } from 'react-router-dom';
import { useLoopSubscription } from '../api/websocket';
import { useEventStore } from '../stores/eventStore';
import { useLoopStore } from '../stores/loopStore';
import type { YaraEvent } from '../types/events';
import { StatusBadge } from '../components/shared/StatusBadge';
import { ConfirmDialog } from '../components/shared/ConfirmDialog';
import { AgentPanel } from '../components/loop/AgentPanel';
import { MetricsPanel } from '../components/loop/MetricsPanel';
import { FilesModified } from '../components/loop/FilesModified';
import { PipelineView } from '../components/loop/PipelineView';
import { EventRow } from '../components/loop/EventRow';
import { TaskCard, groupEventsByTask, type TaskGroup } from '../components/loop/TaskCard';
import { DiffViewer } from '../components/loop/DiffViewer';
import { ConversationView } from '../components/loop/ConversationView';
import { HumanInteractionPanel } from '../components/loop/HumanInteractionPanel';
import { GuidanceInput } from '../components/loop/GuidanceInput';
import { api } from '../api/rest';

const EMPTY_EVENTS: YaraEvent[] = [];

type Tab = 'tasks' | 'changes' | 'monitor' | 'view' | 'test-view';

const TABS: { value: Tab; label: string }[] = [
  { value: 'tasks', label: 'Tasks' },
  { value: 'changes', label: 'Changes' },
  { value: 'monitor', label: 'Monitor' },
  { value: 'view', label: 'View' },
  { value: 'test-view', label: 'Test View' },
];

const VIRTUAL_THRESHOLD = 30;

function VirtualTaskList({ tasks, globalExpanded }: { tasks: TaskGroup[]; globalExpanded: boolean }) {
  const parentRef = useRef<HTMLDivElement>(null);

  const virtualizer = useVirtualizer({
    count: tasks.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => 56, // collapsed card height estimate
    overscan: 5,
  });

  // Below threshold: render normally without virtualization
  if (tasks.length < VIRTUAL_THRESHOLD) {
    return (
      <>
        {tasks.map((task) => (
          <div key={task.id} id={`task-${task.iteration}`}>
            <TaskCard
              task={task}
              defaultOpen={task.status === 'running'}
              globalExpanded={globalExpanded}
            />
          </div>
        ))}
      </>
    );
  }

  return (
    <div
      ref={parentRef}
      className="overflow-y-auto"
      style={{ maxHeight: 'calc(100vh - 18rem)' }}
    >
      <div
        style={{
          height: `${virtualizer.getTotalSize()}px`,
          width: '100%',
          position: 'relative',
        }}
      >
        {virtualizer.getVirtualItems().map((virtualRow) => {
          const task = tasks[virtualRow.index];
          return (
            <div
              key={task.id}
              id={`task-${task.iteration}`}
              data-index={virtualRow.index}
              ref={virtualizer.measureElement}
              style={{
                position: 'absolute',
                top: 0,
                left: 0,
                width: '100%',
                transform: `translateY(${virtualRow.start}px)`,
              }}
            >
              <div className="pb-3">
                <TaskCard
                  task={task}
                  defaultOpen={task.status === 'running'}
                  globalExpanded={globalExpanded}
                />
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}

function formatTime(ts: string): string {
  try {
    const d = new Date(ts);
    return d.toLocaleTimeString('en-US', { hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit' });
  } catch {
    return '';
  }
}

export function LoopDetailPage() {
  const { id } = useParams<{ id: string }>();
  useLoopSubscription(id);
  const events = useEventStore((s) => s.loopEvents[id ?? '']);
  const loop = useLoopStore((s) => (id ? s.loops[id] : undefined));
  const pushEvent = useEventStore((s) => s.pushEvent);
  const eventList = events ?? EMPTY_EVENTS;
  const [confirmStop, setConfirmStop] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [confirmTerminate, setConfirmTerminate] = useState(false);
  const [terminateLoading, setTerminateLoading] = useState(false);
  const [continuing, setContinuing] = useState(false);
  const [globalExpanded, setGlobalExpanded] = useState(false);
  const [activeTab, setActiveTab] = useState<Tab>('tasks');
  const [monitorTaskFilter, setMonitorTaskFilter] = useState<string>('all');
  const [taskSearch, setTaskSearch] = useState('');
  const [taskStatusFilter, setTaskStatusFilter] = useState<'all' | 'running' | 'completed' | 'failed'>('all');
  // View tab state — lifted here so it survives tab switches
  const [vGlobalExpanded, setVGlobalExpanded] = useState(false);
  const [vTaskFilter, setVTaskFilter] = useState<string>('all');
  const [vLocalExpanded, setVLocalExpanded] = useState<Record<string, boolean | null>>({});
  const [vSortAsc, setVSortAsc] = useState<Record<string, boolean>>({});
  const [vScrollPositions, setVScrollPositions] = useState<Record<string, number>>({});
  // Test View tab state — independent copy
  const [tvGlobalExpanded, setTvGlobalExpanded] = useState(false);
  const [tvTaskFilter, setTvTaskFilter] = useState<string>('all');
  const [tvLocalExpanded, setTvLocalExpanded] = useState<Record<string, boolean | null>>({});
  const [tvSortAsc, setTvSortAsc] = useState<Record<string, boolean>>({});
  const [tvScrollPositions, setTvScrollPositions] = useState<Record<string, number>>({});
  const fetchedRef = useRef(false);
  const [fetchDone, setFetchDone] = useState(false);

  // Fetch historical events from REST API on mount (for completed/persisted loops).
  useEffect(() => {
    if (!id || fetchedRef.current) return;
    if (eventList.length > 0) { setFetchDone(true); return; } // Already have live events.
    fetchedRef.current = true;
    api.getLoopEvents(id).then((historical) => {
      for (const evt of historical) {
        pushEvent(evt);
      }
    }).catch(() => {}).finally(() => setFetchDone(true));
  }, [id, eventList.length, pushEvent]);

  // Scroll feed to bottom on new events — only when user is already near bottom.
  const bottomRef = useRef<HTMLDivElement>(null);
  const isNearBottom = useRef(true);
  useEffect(() => {
    const threshold = 150;
    const onScroll = () => {
      const scrollBottom = window.innerHeight + window.scrollY;
      isNearBottom.current = scrollBottom >= document.body.scrollHeight - threshold;
    };
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);
  useEffect(() => {
    if (isNearBottom.current) {
      bottomRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
    }
  }, [eventList.length]);

  // Monitor tab auto-scroll ref.
  const monitorBottomRef = useRef<HTMLDivElement>(null);
  const monitorEvents = useMemo(() => {
    if (monitorTaskFilter === 'all') {
      return eventList.filter((e) => e.type.startsWith('stream.') && e.type !== 'stream.usage');
    }
    // Build agentId → taskId map from task.started events, then filter stream
    // events by matching agentId. This works correctly for both sequential and
    // parallel modes where events from different agents are interleaved.
    const agentToTask = new Map<string, string>();
    for (const e of eventList) {
      if (e.type === 'task.started') {
        const p = e.payload as Record<string, unknown>;
        const taskId = String(p.taskId ?? '');
        const agentId = p.agentId != null ? String(p.agentId) : undefined;
        if (agentId && taskId) {
          agentToTask.set(agentId, taskId);
        }
      }
    }
    const filtered: YaraEvent[] = [];
    for (const e of eventList) {
      if (e.type.startsWith('stream.') && e.type !== 'stream.usage') {
        const p = e.payload as Record<string, unknown>;
        const agentId = p.agentId != null ? String(p.agentId) : undefined;
        const ownerTaskId = agentId ? agentToTask.get(agentId) : undefined;
        if (ownerTaskId === monitorTaskFilter) {
          filtered.push(e);
        }
      }
    }
    return filtered;
  }, [eventList, monitorTaskFilter]);
  useEffect(() => {
    if (activeTab === 'monitor' && isNearBottom.current) {
      monitorBottomRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
    }
  }, [monitorEvents.length, activeTab]);

  if (!id) return null;

  // Show "not found" or loading state when loop doesn't exist in store.
  if (!loop && eventList.length === 0) {
    if (!fetchDone) {
      return (
        <div className="flex flex-col items-center justify-center min-h-[400px] animate-entrance-fade">
          <div className="skeleton h-5 w-32 mb-4" />
          <div className="skeleton h-3 w-48" />
        </div>
      );
    }
    return (
      <div className="flex flex-col items-center justify-center min-h-[400px] text-on-surface-variant animate-entrance">
        <span className="material-symbols-outlined text-5xl opacity-20 mb-4" aria-hidden="true">search_off</span>
        <p className="text-lg font-semibold text-on-surface mb-1">Loop not found</p>
        <p className="text-sm opacity-60 mb-6">The loop <code className="text-xs bg-surface-container-high px-1.5 py-0.5 rounded">{id}</code> doesn't exist or has been removed.</p>
        <a href="/" className="text-sm font-medium text-primary hover:underline">Back to Dashboard</a>
      </div>
    );
  }

  // Derive metrics from events (memoized).
  const { totalInput, totalOutput, estimatedCost } = useMemo(() => {
    let input = 0;
    let output = 0;
    let trackedCost = 0;
    for (const evt of eventList) {
      if (evt.type === 'stream.usage' || evt.type === 'task.completed') {
        const p = evt.payload as { inputTokens: number; outputTokens: number; sessionCostUSD?: number };
        input += p.inputTokens ?? 0;
        output += p.outputTokens ?? 0;
        if (evt.type === 'task.completed' && p.sessionCostUSD) {
          trackedCost = p.sessionCostUSD;
        }
      }
    }
    // Use server-tracked cost when available, otherwise estimate with Sonnet defaults
    let cost: string;
    if (trackedCost > 0) {
      cost = `$${trackedCost < 0.01 ? trackedCost.toFixed(4) : trackedCost.toFixed(2)}`;
    } else {
      const INPUT_COST_PER_M = 3;
      const OUTPUT_COST_PER_M = 15;
      cost = (input + output) > 0 ? `$${((input * INPUT_COST_PER_M + output * OUTPUT_COST_PER_M) / 1_000_000).toFixed(2)}` : '$0.00';
    }
    return { totalInput: input, totalOutput: output, estimatedCost: cost };
  }, [eventList]);

  // Group events into per-task sections.
  const taskGroups = useMemo(() => groupEventsByTask(eventList), [eventList]);

  // Derive pipeline count from events (for pipeline mode sidebar).
  const pipelineCount = useMemo(() => {
    const pipelines = new Set<string>();
    for (const evt of eventList) {
      if (evt.type === 'task.started') {
        const p = (evt.payload ?? {}) as Record<string, unknown>;
        const pipeline = String(p.pipeline ?? '');
        if (pipeline) pipelines.add(pipeline);
      }
    }
    return pipelines.size;
  }, [eventList]);

  // Aggregate diff stats for Changes tab.
  const changeSummary = useMemo(() => {
    let tasksWithDiffs = 0;
    let filesChanged = 0;
    let insertions = 0;
    let deletions = 0;
    for (const task of taskGroups.tasks) {
      if (task.diff) {
        tasksWithDiffs++;
        filesChanged += task.diffStats?.filesChanged ?? 0;
        insertions += task.diffStats?.insertions ?? 0;
        deletions += task.diffStats?.deletions ?? 0;
      }
    }
    return { tasksWithDiffs, filesChanged, insertions, deletions };
  }, [taskGroups.tasks]);

  const handleStop = useCallback(async () => {
    setStopping(true);
    try {
      await api.stopLoop(id);
    } finally {
      setStopping(false);
      setConfirmStop(false);
    }
  }, [id]);

  const handleTerminate = useCallback(async () => {
    setTerminateLoading(true);
    try {
      await api.terminateLoop(id);
    } finally {
      setTerminateLoading(false);
      setConfirmTerminate(false);
    }
  }, [id]);

  const handleContinue = useCallback(async () => {
    setContinuing(true);
    try {
      await api.continueLoop(id);
    } finally {
      setContinuing(false);
    }
  }, [id]);

  return (
    <div className="flex flex-col min-h-[calc(100vh-3.5rem-4rem)]">
      {/* Breadcrumb & Controls */}
      <header className="mb-4 animate-entrance">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div className="flex items-center gap-3 min-w-0">
            <Link to="/" className="text-on-surface-variant hover:text-primary transition-colors">
              <span className="material-symbols-outlined text-sm" aria-hidden="true">arrow_back</span>
            </Link>
            <h1 className="text-base font-semibold text-on-surface truncate">
              {loop?.projectName ?? id.slice(0, 12)}
            </h1>
            {loop && <StatusBadge state={loop.state} />}
            <span className="text-[10px] font-mono text-on-surface-variant/40 hidden sm:inline">{id?.slice(0, 20)}</span>
          </div>
          <div className="flex items-center gap-3">
            {loop?.state === 'running' && (
              <button
                onClick={() => api.pauseLoop(id)}
                aria-label="Pause loop"
                className="px-4 py-2.5 border border-outline-variant text-on-surface text-sm font-medium hover:bg-surface-container-high transition-colors flex items-center gap-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">pause</span>
                Pause
              </button>
            )}
            {loop?.state === 'paused' && (
              <button
                onClick={() => api.resumeLoop(id)}
                aria-label="Resume loop"
                className="px-4 py-2.5 border border-outline-variant text-primary text-sm font-medium hover:bg-surface-container-high transition-colors flex items-center gap-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">play_arrow</span>
                Resume
              </button>
            )}
            {(loop?.state === 'running' || loop?.state === 'paused' || loop?.state === 'waiting_human') && (
              <>
                <button
                  onClick={() => setConfirmStop(true)}
                  aria-label="Stop loop after current task"
                  className="px-4 py-2.5 border border-outline-variant text-on-surface-variant text-sm font-medium hover:bg-surface-container-high transition-colors flex items-center gap-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                >
                  <span className="material-symbols-outlined text-sm" aria-hidden="true">stop</span>
                  Stop
                </button>
                <button
                  onClick={() => setConfirmTerminate(true)}
                  aria-label="Terminate loop immediately"
                  className="px-4 py-2.5 border border-error-dim/40 text-error-dim text-sm font-medium hover:bg-error-container/20 transition-colors flex items-center gap-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                >
                  <span className="material-symbols-outlined text-sm" aria-hidden="true">cancel</span>
                  Terminate
                </button>
              </>
            )}
            {(loop?.state === 'completed' || loop?.state === 'stopped' || loop?.state === 'failed') && loop?.taskFile && loop?.fileState === 'exists' && (
              <button
                onClick={handleContinue}
                disabled={continuing}
                aria-label="Continue loop"
                className="px-4 py-2.5 border border-primary/40 text-primary text-sm font-medium hover:bg-primary/10 transition-colors flex items-center gap-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-50"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">
                  {continuing ? 'hourglass_empty' : 'replay'}
                </span>
                Continue
              </button>
            )}
          </div>
        </div>
      </header>

      {/* Tabs */}
      <div className="flex items-center gap-1 bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-0.5 w-fit mb-6">
        {TABS.map(({ value, label }) => (
          <button
            key={value}
            onClick={() => setActiveTab(value)}
            className={`px-4 py-1.5 text-[10px] font-mono font-bold uppercase tracking-wider rounded-md transition-all ${
              activeTab === value
                ? 'bg-surface-container-high text-on-surface'
                : 'text-on-surface-variant/50 hover:text-on-surface-variant'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {/* Tab Content */}
      {activeTab === 'tasks' && (
        <div className="flex-1 grid grid-cols-1 lg:grid-cols-12 gap-6 lg:gap-8">
          {/* Left: Tasks (8 cols) */}
          <section className="lg:col-span-8 flex flex-col gap-4">
            {/* Search + filter + controls */}
            <div className="flex flex-wrap items-center gap-2">
              <div className="flex items-center bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-2.5 py-1.5 flex-1 min-w-[160px] max-w-xs">
                <span className="material-symbols-outlined text-on-surface-variant/40 text-sm mr-1.5" aria-hidden="true">search</span>
                <input
                  type="text"
                  value={taskSearch}
                  onChange={(e) => setTaskSearch(e.target.value)}
                  placeholder="Filter tasks..."
                  aria-label="Filter tasks"
                  className="bg-transparent border-none focus:outline-none text-xs w-full text-on-surface placeholder:text-on-surface-variant/30"
                />
                {taskSearch && (
                  <button onClick={() => setTaskSearch('')} className="text-on-surface-variant/40 hover:text-on-surface-variant">
                    <span className="material-symbols-outlined text-sm" aria-hidden="true">close</span>
                  </button>
                )}
              </div>
              <div className="flex items-center gap-0.5 bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-0.5">
                {(['all', 'running', 'completed', 'failed'] as const).map((s) => (
                  <button
                    key={s}
                    onClick={() => setTaskStatusFilter(s)}
                    className={`px-2 py-1 text-[10px] font-mono font-bold uppercase tracking-wider rounded-md transition-all ${
                      taskStatusFilter === s ? 'bg-surface-container-high text-on-surface' : 'text-on-surface-variant/50 hover:text-on-surface-variant'
                    }`}
                  >{s}</button>
                ))}
              </div>
              <span className="text-[10px] font-mono text-on-surface-variant/40 ml-auto">
                {taskGroups.tasks.filter((t) => t.status === 'completed').length}/{taskGroups.tasks.length}
              </span>
              {taskGroups.tasks.length > 10 && (
                <div className="flex items-center gap-1 bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-2 py-1">
                  <span className="text-[10px] font-mono text-on-surface-variant/40">#</span>
                  <input
                    type="number"
                    min={1}
                    max={taskGroups.tasks.length}
                    placeholder={String(taskGroups.tasks.length)}
                    aria-label="Jump to task number"
                    className="bg-transparent border-none focus:outline-none text-[10px] font-mono w-8 text-on-surface text-center [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none"
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') {
                        const num = parseInt((e.target as HTMLInputElement).value);
                        if (num >= 1 && num <= taskGroups.tasks.length) {
                          const el = document.getElementById(`task-${num}`);
                          if (el) {
                            el.scrollIntoView({ behavior: 'smooth', block: 'start' });
                            el.click();
                          }
                        }
                      }
                    }}
                  />
                </div>
              )}
              {eventList.length > 0 && (
                <button
                  onClick={() => setGlobalExpanded(!globalExpanded)}
                  className="text-[10px] font-mono text-on-surface-variant hover:text-primary transition-colors"
                >
                  {globalExpanded ? 'collapse' : 'expand'}
                </button>
              )}
              {loop?.state === 'running' && (
                <span className="flex items-center gap-1.5 text-[10px] font-mono text-primary">
                  <span className="w-1.5 h-1.5 rounded-full bg-primary animate-pulse" />
                  LIVE
                </span>
              )}
            </div>

            {/* Status summary strip */}
            {taskGroups.tasks.length > 0 && (() => {
              const completed = taskGroups.tasks.filter((t) => t.status === 'completed').length;
              const running = taskGroups.tasks.filter((t) => t.status === 'running').length;
              const failed = taskGroups.tasks.filter((t) => t.status === 'failed').length;
              const remaining = taskGroups.tasks.length - completed - failed - running;
              return (
                <div className="flex items-center gap-4 text-[10px] font-mono py-1.5 px-3 bg-surface-container-lowest border border-outline-variant/10 rounded-lg">
                  {completed > 0 && <span className="text-on-surface-variant"><span className="text-success">{completed}</span> completed</span>}
                  {running > 0 && <span className="text-primary">{running} running</span>}
                  {failed > 0 && <span className="text-error">{failed} failed</span>}
                  {remaining > 0 && <span className="text-on-surface-variant/40">{remaining} remaining</span>}
                  <span className="ml-auto text-on-surface-variant/30">{Math.round((completed / taskGroups.tasks.length) * 100)}%</span>
                </div>
              );
            })()}

            {/* Pipeline visualization (pipeline mode only) */}
            {loop?.mode === 'pipeline' && eventList.length > 0 && (
              <PipelineView events={eventList} />
            )}

            {/* Task cards */}
            {eventList.length === 0 ? (
              <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-12 text-center" role="log" aria-label="Event stream">
                <div className="text-on-surface-variant/30 font-mono text-xs uppercase tracking-widest">
                  Waiting for tasks...
                </div>
              </div>
            ) : (
              <div className="space-y-3" role="log" aria-label="Event stream" aria-live="polite">
                {/* Preamble events (registered, etc.) — compact */}
                {taskGroups.preamble.length > 0 && taskGroups.preamble.some((e) => e.type !== 'loop.registered' && e.type !== 'loop.deregistered') && (
                  <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-2 font-mono text-[0.8125rem]">
                    {taskGroups.preamble
                      .filter((e) => e.type !== 'loop.registered' && e.type !== 'loop.deregistered')
                      .map((evt) => (
                        <EventRow key={evt.id} event={evt} globalExpanded={globalExpanded} />
                      ))}
                  </div>
                )}

                {/* Individual task cards — newest first, filtered */}
                <VirtualTaskList
                  tasks={[...taskGroups.tasks].reverse()
                    .filter((t) => taskStatusFilter === 'all' || t.status === taskStatusFilter)
                    .filter((t) => !taskSearch || t.title.toLowerCase().includes(taskSearch.toLowerCase()))}
                  globalExpanded={globalExpanded}
                />
              </div>
            )}
            <div ref={bottomRef} aria-hidden="true" />
          </section>

          {/* Right: Side Panels (4 cols on desktop, full width on mobile) */}
          <aside className="lg:col-span-4 flex flex-col gap-6 animate-entrance stagger-2">
            {/* Human-in-the-loop: question panel (shown when waiting) */}
            {loop?.state === 'waiting_human' && (
              <HumanInteractionPanel events={eventList} />
            )}
            {/* Human-in-the-loop: guidance input (shown for active loops) */}
            <GuidanceInput loopId={id} events={eventList} loopState={loop?.state} />
            <AgentPanel
              engine={loop?.engine ?? 'Unknown'}
              mode={loop?.mode ?? 'sequential'}
              maxParallel={(loop?.mode === 'parallel' || loop?.mode === 'pipeline') ? (loop?.maxParallel ?? 3) : undefined}
              pipelineCount={loop?.mode === 'pipeline' ? pipelineCount : undefined}
            />
            <MetricsPanel inputTokens={totalInput} outputTokens={totalOutput} estimatedCost={estimatedCost} />
            <FilesModified events={eventList} />
          </aside>
        </div>
      )}

      {activeTab === 'changes' && (
        <div className="flex-1">
          {changeSummary.tasksWithDiffs === 0 ? (
            <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-12 text-center">
              <div className="text-on-surface-variant/30 font-mono text-xs uppercase tracking-widest">
                No diffs available yet
              </div>
            </div>
          ) : (
            <div className="space-y-6">
              {/* Aggregate summary */}
              <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
                <div className="text-[10px] font-mono text-on-surface-variant">
                  {changeSummary.tasksWithDiffs} task{changeSummary.tasksWithDiffs !== 1 ? 's' : ''},{' '}
                  {changeSummary.filesChanged} file{changeSummary.filesChanged !== 1 ? 's' : ''} changed,{' '}
                  <span className="text-success">{changeSummary.insertions} insertion{changeSummary.insertions !== 1 ? 's' : ''}</span>,{' '}
                  <span className="text-error">{changeSummary.deletions} deletion{changeSummary.deletions !== 1 ? 's' : ''}</span>
                </div>
              </div>

              {/* Per-task diffs */}
              {taskGroups.tasks
                .filter((task) => task.diff)
                .map((task) => (
                  <div key={task.id} className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg overflow-hidden">
                    <div className="flex items-center justify-between px-4 py-3 border-b border-outline-variant/10">
                      <div className="flex items-center gap-3">
                        <span className="text-[10px] font-mono font-bold text-on-surface-variant/50">#{task.iteration}</span>
                        <span className="text-sm text-on-surface font-medium truncate">{task.title}</span>
                      </div>
                      <span className="text-xs font-mono shrink-0">
                        <span className="text-on-surface-variant/40">{task.diffStats?.filesChanged ?? 0} file{(task.diffStats?.filesChanged ?? 0) !== 1 ? 's' : ''}</span>
                        <span className="text-success ml-2">+{task.diffStats?.insertions ?? 0}</span>
                        <span className="text-error ml-1">-{task.diffStats?.deletions ?? 0}</span>
                      </span>
                    </div>
                    <div className="p-3">
                      <DiffViewer diff={task.diff!} />
                    </div>
                  </div>
                ))}
            </div>
          )}
        </div>
      )}

      {activeTab === 'monitor' && (
        <div className="flex-1">
          <div className="bg-surface-dim border border-outline-variant/15 rounded-lg overflow-hidden">
            <div className="flex items-center justify-between px-4 py-2 border-b border-outline-variant/10 bg-surface-container-lowest/50">
              <div className="flex items-center gap-3">
                <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
                  Raw Stream
                </span>
                {taskGroups.tasks.length > 0 && taskGroups.tasks.length <= 20 && (
                  <div className="flex items-center gap-1 bg-surface-dim rounded p-0.5">
                    <button
                      onClick={() => setMonitorTaskFilter('all')}
                      className={`px-2 py-0.5 text-[10px] font-mono rounded transition-all ${
                        monitorTaskFilter === 'all' ? 'bg-surface-container-high text-on-surface' : 'text-on-surface-variant/40 hover:text-on-surface-variant'
                      }`}
                    >All</button>
                    {[...taskGroups.tasks].reverse().map((t) => (
                      <button
                        key={t.id}
                        onClick={() => setMonitorTaskFilter(t.id)}
                        className={`px-2 py-0.5 text-[10px] font-mono rounded transition-all ${
                          monitorTaskFilter === t.id ? 'bg-surface-container-high text-on-surface' : 'text-on-surface-variant/40 hover:text-on-surface-variant'
                        }`}
                      >#{t.iteration}</button>
                    ))}
                  </div>
                )}
                {taskGroups.tasks.length > 20 && (
                  <select
                    value={monitorTaskFilter}
                    onChange={(e) => setMonitorTaskFilter(e.target.value)}
                    className="bg-surface-container-high border border-outline-variant/20 rounded px-2 py-0.5 text-[10px] font-mono text-on-surface focus:outline-none focus:ring-1 focus:ring-primary"
                  >
                    <option value="all">All tasks</option>
                    {[...taskGroups.tasks].reverse().map((t) => (
                      <option key={t.id} value={t.id}>#{t.iteration} — {t.title.slice(0, 50)}</option>
                    ))}
                  </select>
                )}
              </div>
              <span className="text-[10px] font-mono text-on-surface-variant/30">
                {monitorEvents.length} event{monitorEvents.length !== 1 ? 's' : ''}
              </span>
            </div>
            <div className="max-h-[calc(100vh-20rem)] overflow-y-auto p-2 font-mono text-xs">
              {monitorEvents.length === 0 ? (
                <div className="text-on-surface-variant/20 text-center py-12 text-xs uppercase tracking-widest">
                  No stream events yet
                </div>
              ) : (
                <div className="space-y-0.5">
                  {[...monitorEvents].reverse().map((evt) => (
                    <MonitorLine key={evt.id} event={evt} />
                  ))}
                </div>
              )}
              <div ref={monitorBottomRef} aria-hidden="true" />
            </div>
          </div>
        </div>
      )}

      {activeTab === 'view' && (
        <ConversationView
          eventList={eventList}
          taskGroups={taskGroups}
          isLive={loop?.state === 'running'}
          globalExpanded={vGlobalExpanded}
          onGlobalExpandedChange={setVGlobalExpanded}
          taskFilter={vTaskFilter}
          onTaskFilterChange={setVTaskFilter}
          localExpanded={vLocalExpanded}
          onLocalExpandedChange={setVLocalExpanded}
          sortAsc={vSortAsc}
          onSortAscChange={setVSortAsc}
          scrollPositions={vScrollPositions}
          onScrollPositionsChange={setVScrollPositions}
        />
      )}

      {activeTab === 'test-view' && (
        <ConversationView
          eventList={eventList}
          taskGroups={taskGroups}
          isLive={loop?.state === 'running'}
          globalExpanded={tvGlobalExpanded}
          onGlobalExpandedChange={setTvGlobalExpanded}
          taskFilter={tvTaskFilter}
          onTaskFilterChange={setTvTaskFilter}
          localExpanded={tvLocalExpanded}
          onLocalExpandedChange={setTvLocalExpanded}
          rich
          sortAsc={tvSortAsc}
          onSortAscChange={setTvSortAsc}
          scrollPositions={tvScrollPositions}
          onScrollPositionsChange={setTvScrollPositions}
        />
      )}

      <ConfirmDialog
        open={confirmStop}
        title="Stop Loop"
        description="This will gracefully stop the loop after the current task completes. Any in-flight work will finish before shutdown."
        confirmLabel="Stop"
        confirmVariant="danger"
        loading={stopping}
        onConfirm={handleStop}
        onCancel={() => setConfirmStop(false)}
      />
      <ConfirmDialog
        open={confirmTerminate}
        title="Terminate Loop"
        description="This will immediately terminate the loop. The current task will be interrupted."
        confirmLabel="Terminate"
        confirmVariant="danger"
        loading={terminateLoading}
        onConfirm={handleTerminate}
        onCancel={() => setConfirmTerminate(false)}
      />
    </div>
  );
}

function MonitorLine({ event }: { event: YaraEvent }) {
  const p = (event.payload ?? {}) as Record<string, unknown>;
  const ts = formatTime(event.timestamp);

  switch (event.type) {
    case 'stream.text':
      return (
        <div className="flex gap-3 py-0.5 leading-relaxed">
          <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
          <span className="text-on-surface/80 whitespace-pre-wrap break-all">{String(p.text ?? '')}</span>
        </div>
      );
    case 'stream.thinking':
      return (
        <div className="flex gap-3 py-0.5 leading-relaxed">
          <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
          <span className="text-on-surface-variant/40 italic whitespace-pre-wrap break-all">
            <span className="text-on-surface-variant/30 not-italic mr-1">thinking</span>
            {String(p.text ?? '')}
          </span>
        </div>
      );
    case 'stream.tool_use':
      return (
        <div className="flex gap-3 py-0.5 leading-relaxed">
          <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
          <span className="text-primary/80">
            <span className="mr-1" aria-hidden="true">⚡</span>
            Tool: {String(p.tool ?? p.name ?? 'unknown')}
            {p.summary ? ` ${String(p.summary)}` : ''}
          </span>
        </div>
      );
    case 'stream.tool_result':
      return (
        <div className="flex gap-3 py-0.5 leading-relaxed">
          <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
          <span className="text-on-surface-variant/40 whitespace-pre-wrap break-all">{String(p.result ?? p.output ?? p.text ?? '')}</span>
        </div>
      );
    case 'stream.usage':
      return (
        <div className="flex gap-3 py-0.5 leading-relaxed">
          <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
          <span className="text-on-surface-variant/30">
            tokens: in={String(p.inputTokens ?? 0)} out={String(p.outputTokens ?? 0)}
          </span>
        </div>
      );
    default:
      return null;
  }
}
