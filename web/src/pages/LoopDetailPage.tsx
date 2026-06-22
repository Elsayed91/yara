import { useEffect, useRef, useState, useMemo, useCallback } from 'react';
import { fmtDur } from '../components/loop/MetricsTab.utils';
import { useHotkeys } from '../hooks/useHotkeys';
// SPA: loopId and onBack passed as props instead of router
import { useLoopSubscription } from '../api/websocket';
import { useEventStore } from '../stores/eventStore';
import { useLoopStore } from '../stores/loopStore';
import type {
  YaraEvent,
  ConflictInfo,
  StreamUsagePayload,
  TaskStartedPayload,
} from '../types/events';
import { eventPayload } from '../types/events';
import { StatusBadge } from '../components/shared/StatusBadge';
import { ConfirmDialog } from '../components/shared/ConfirmDialog';
import { groupEventsByTask, type TaskGroup } from '../components/loop/TaskCard.utils';
import { DiffViewer } from '../components/loop/DiffViewer';
import { ConversationView } from '../components/loop/ConversationView';
import { HumanInteractionPanel } from '../components/loop/HumanInteractionPanel';
import { GuidanceInput } from '../components/loop/GuidanceInput';
import { api } from '../api/rest';
import { toast } from '../stores/toastStore';
import { ResolutionPanel } from '../components/conflict/ResolutionPanel';
import { MetricsTab } from '../components/loop/MetricsTab';
import { ConfigTab } from '../components/loop/ConfigTab';
import { OverviewV2Tab } from '../components/loop/OverviewV2Tab';
import { OverviewV3Tab } from '../components/loop/OverviewV3Tab';

const EMPTY_EVENTS: YaraEvent[] = [];

type Tab =
  | 'overview'
  | 'tasks-view'
  | 'conflicts'
  | 'changes'
  | 'metrics'
  | 'config'
  | 'overview-v2'
  | 'overview-v3';

const TABS: { value: Tab; label: string }[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'tasks-view', label: 'Tasks View' },
  { value: 'conflicts', label: 'Conflicts' },
  { value: 'changes', label: 'Changes' },
  { value: 'metrics', label: 'Metrics' },
  { value: 'config', label: 'Config' },
  { value: 'overview-v2', label: 'Overview v2' },
  { value: 'overview-v3', label: 'Overview v3' },
];

export function LoopDetailPage({ loopId: id, onBack }: { loopId: string; onBack: () => void }) {
  useLoopSubscription(id);
  const events = useEventStore((s) => s.loopEvents[id ?? '']);
  const loop = useLoopStore((s) => (id ? s.loops[id] : undefined));
  const pushEvent = useEventStore((s) => s.pushEvent);
  const eventList = events ?? EMPTY_EVENTS;
  const [confirmTerminate, setConfirmTerminate] = useState(false);
  const [terminateLoading, setTerminateLoading] = useState(false);
  const [continuing, setContinuing] = useState(false);
  const [activeTab, setActiveTab] = useState<Tab>('overview');
  // Tasks View tab state — lifted here so it survives tab switches
  const [tvGlobalExpanded, setTvGlobalExpanded] = useState(false);
  const [tvTaskFilter, setTvTaskFilter] = useState<string>('all');
  const [tvLocalExpanded, setTvLocalExpanded] = useState<Record<string, boolean | null>>({});
  const [tvSortAsc, setTvSortAsc] = useState<Record<string, boolean>>({});
  const [tvScrollPositions, setTvScrollPositions] = useState<Record<string, number>>({});
  // Conflicts tab state
  const [conflicts, setConflicts] = useState<ConflictInfo[]>([]);
  const [conflictsLoading, setConflictsLoading] = useState(false);
  const [selectedConflict, setSelectedConflict] = useState<ConflictInfo | null>(null);
  const fetchedRef = useRef(false);
  const [fetchDone, setFetchDone] = useState(false);

  // Fetch events from REST API on mount to backfill any events missed by WebSocket
  // (e.g. lifecycle events lost to buffer overflow or reconnection gaps).
  useEffect(() => {
    if (!id || fetchedRef.current) return;
    fetchedRef.current = true;
    api
      .getLoopEvents(id)
      .then((historical) => {
        for (const evt of historical) {
          pushEvent(evt); // deduplicates by event ID
        }
      })
      .catch(() => {
        /* ignore — live events may still work */
      })
      .finally(() => setFetchDone(true));
  }, [id, pushEvent]);

  // Fetch file tasks (source of truth) for merging with event-derived tasks.
  const [fileTasks, setFileTasks] = useState<{ id: string; title: string; completed: boolean }[]>(
    [],
  );
  useEffect(() => {
    if (!id) return;
    api
      .getFileTasksForLoop(id)
      .then(setFileTasks)
      .catch(() => {});
  }, [id]);

  // Fetch conflicts when conflicts tab is selected
  useEffect(() => {
    if (activeTab !== 'conflicts') return;
    // Loading flag is set on entry to the conflicts tab, before the async fetch.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setConflictsLoading(true);
    api
      .getConflicts()
      .then((all) => {
        // Filter to conflicts belonging to this loop's tasks
        const loopConflicts = all.filter(
          (c) =>
            c.taskId &&
            eventList.some(
              (e) =>
                e.type === 'task.started' &&
                eventPayload<TaskStartedPayload>(e).taskId === c.taskId,
            ),
        );
        // If no task-level match, show conflicts matching the loop's project
        setConflicts(
          loopConflicts.length > 0
            ? loopConflicts
            : all.filter((c) => {
                const loopProject = loop?.projectDir || loop?.projectName;
                return loopProject && c.worktreeDir?.includes(loopProject.split('/').pop() ?? '');
              }),
        );
      })
      .catch(() => setConflicts([]))
      .finally(() => setConflictsLoading(false));
  }, [activeTab, id, eventList, loop?.projectDir, loop?.projectName]);

  // Derive metrics from events (memoized).
  const { totalInput, totalOutput, estimatedCost } = useMemo(() => {
    let input = 0;
    let output = 0;
    let trackedCost = 0;
    for (const evt of eventList) {
      if (evt.type === 'stream.usage' || evt.type === 'task.completed') {
        const p = eventPayload<StreamUsagePayload>(evt);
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
      cost =
        input + output > 0
          ? `$${((input * INPUT_COST_PER_M + output * OUTPUT_COST_PER_M) / 1_000_000).toFixed(2)}`
          : '$0.00';
    }
    return { totalInput: input, totalOutput: output, estimatedCost: cost };
  }, [eventList]);

  // Group events into per-task sections. Pass loop context so stale
  // "running" tasks (lost task.completed, engine hang) are reclassified as
  // "interrupted" rather than rendered as eternally live.
  const eventTaskGroups = useMemo(
    () =>
      groupEventsByTask(eventList, {
        loopState: loop?.state,
        loopDisconnectedAt: loop?.disconnectedAt,
      }),
    [eventList, loop?.state, loop?.disconnectedAt],
  );

  // Merge file tasks (source of truth) with event-derived task groups.
  // File order determines iteration numbers; pre-completed tasks get synthetic entries.
  const taskGroups = useMemo(() => {
    if (fileTasks.length === 0) return eventTaskGroups;

    const eventById = new Map<string, TaskGroup>();
    const eventByTitle = new Map<string, TaskGroup>();
    for (const t of eventTaskGroups.tasks) {
      eventById.set(t.id, t);
      eventByTitle.set(t.title, t);
    }

    const merged: TaskGroup[] = fileTasks.map((ft, idx) => {
      const match = eventById.get(ft.id) ?? eventByTitle.get(ft.title);
      if (match) {
        return { ...match, iteration: idx + 1 };
      }
      return {
        id: ft.id,
        title: ft.title,
        status: ft.completed ? ('completed' as const) : ('pending' as const),
        events: [],
        inputTokens: 0,
        outputTokens: 0,
        costUSD: 0,
        iteration: idx + 1,
      };
    });

    return { tasks: merged, preamble: eventTaskGroups.preamble };
  }, [fileTasks, eventTaskGroups]);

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

  // Memoized progress stats (extracted from inline IIFE).
  const progressStats = useMemo(() => {
    const eventDone = taskGroups.tasks.filter((t) => t.status === 'completed').length;
    const running = taskGroups.tasks.filter((t) => t.status === 'running').length;
    const failed = taskGroups.tasks.filter((t) => t.status === 'failed').length;
    const total = Math.max(loop?.tasksTotal ?? 0, taskGroups.tasks.length);
    const done = Math.max(loop?.tasksDone ?? 0, eventDone);
    const remaining = total - done - failed - running;
    const effectiveTotal = Math.max(total, done + failed + running);
    const completedPct = effectiveTotal > 0 ? (done / effectiveTotal) * 100 : 0;
    const failedPct = effectiveTotal > 0 ? (failed / effectiveTotal) * 100 : 0;
    return { done, running, failed, total, remaining, effectiveTotal, completedPct, failedPct };
  }, [taskGroups.tasks, loop?.tasksTotal, loop?.tasksDone]);

  const failedTasks = useMemo(
    () => taskGroups.tasks.filter((t) => t.status === 'failed'),
    [taskGroups.tasks],
  );

  const recentTasks = useMemo(
    () => [...taskGroups.tasks].reverse().slice(0, 5),
    [taskGroups.tasks],
  );

  const handleTerminate = useCallback(async () => {
    setTerminateLoading(true);
    try {
      await api.terminateLoop(id);
      toast.success('Loop terminated');
    } catch {
      toast.error('Failed to terminate loop');
    } finally {
      setTerminateLoading(false);
      setConfirmTerminate(false);
    }
  }, [id]);

  const handleContinue = useCallback(async () => {
    setContinuing(true);
    try {
      await api.continueLoop(id);
      toast.success('Loop continued');
    } catch {
      toast.error('Failed to continue loop');
    } finally {
      setContinuing(false);
    }
  }, [id]);

  const handleNavigateToTasks = useCallback((filter?: string) => {
    if (filter) setTvTaskFilter(filter);
    setActiveTab('tasks-view');
  }, []);

  // Wall-clock elapsed duration (live-ticking for active loops).
  const loopIsActive =
    loop?.state === 'running' || loop?.state === 'paused' || loop?.state === 'waiting_human';
  const [nowTick, setNowTick] = useState(() => Date.now());
  useEffect(() => {
    if (!loopIsActive) return;
    const id = setInterval(() => setNowTick(Date.now()), 1000);
    return () => clearInterval(id);
  }, [loopIsActive]);
  const elapsedMs = useMemo(() => {
    const start = loop?.registeredAt ? new Date(loop.registeredAt).getTime() : 0;
    if (!start) return 0;
    const end = loopIsActive
      ? nowTick
      : loop?.disconnectedAt
        ? new Date(loop.disconnectedAt).getTime()
        : nowTick;
    return end - start;
  }, [loop, loopIsActive, nowTick]);

  // Keyboard shortcuts for tab switching and loop controls
  const loopState = loop?.state;
  useHotkeys(
    useMemo(
      () => ({
        '1': () => setActiveTab('overview'),
        '2': () => setActiveTab('tasks-view'),
        '3': () => setActiveTab('conflicts'),
        '4': () => setActiveTab('changes'),
        '5': () => setActiveTab('metrics'),
        '6': () => setActiveTab('config'),
        '7': () => setActiveTab('overview-v2'),
        '8': () => setActiveTab('overview-v3'),
        p: () => {
          if (loopState === 'running')
            api
              .pauseLoop(id)
              .then(() => toast.success('Loop paused'))
              .catch(() => toast.error('Failed to pause loop'));
          else if (loopState === 'paused')
            api
              .resumeLoop(id)
              .then(() => toast.success('Loop resumed'))
              .catch(() => toast.error('Failed to resume loop'));
        },
      }),
      [id, loopState],
    ),
  );

  // Show "not found" or loading state when loop doesn't exist in store.
  // Placed after all hooks so hook order stays stable across renders
  // (React's rules-of-hooks): an early return above the hooks would change
  // the hook count once the loop loads and crash the component.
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
        <span className="material-symbols-outlined text-5xl opacity-20 mb-4" aria-hidden="true">
          search_off
        </span>
        <p className="text-lg font-semibold text-on-surface mb-1">Loop not found</p>
        <p className="text-sm opacity-60 mb-6">
          The loop{' '}
          <code className="text-xs bg-surface-container-high px-1.5 py-0.5 rounded">{id}</code>{' '}
          doesn't exist or has been removed.
        </p>
        <button onClick={onBack} className="text-sm font-medium text-primary hover:underline">
          Back to Projects
        </button>
      </div>
    );
  }

  return (
    <div className="flex flex-col min-h-[calc(100vh-3.5rem-4rem)]">
      {/* Tabs + inline controls */}
      <div className="flex items-center gap-3 mb-6 flex-wrap">
        <div
          className="flex items-center gap-1 bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-0.5"
          role="tablist"
          aria-label="Loop details"
        >
          {TABS.map(({ value, label }, idx) => (
            <button
              key={value}
              onClick={() => setActiveTab(value)}
              title={`${label} (${idx + 1})`}
              role="tab"
              id={`tab-${value}`}
              aria-selected={activeTab === value}
              aria-controls={`tabpanel-${value}`}
              className={`px-4 py-1.5 text-[10px] font-mono font-bold uppercase tracking-wider rounded-md transition-all ${
                activeTab === value
                  ? 'bg-surface-container-high text-on-surface'
                  : 'text-on-surface-variant/70 hover:text-on-surface-variant'
              }`}
            >
              {label}
            </button>
          ))}
        </div>
        <div className="flex-1" />
        {/* Loop controls — compact */}
        <div className="flex items-center gap-1.5">
          {loop?.state === 'running' && (
            <button
              onClick={() =>
                api
                  .pauseLoop(id)
                  .then(() => toast.success('Loop paused'))
                  .catch(() => toast.error('Failed to pause loop'))
              }
              aria-label="Pause"
              title="Pause loop (p)"
              className="px-2.5 py-1 text-[10px] font-mono uppercase tracking-wider border border-outline-variant/20 text-on-surface-variant hover:text-on-surface hover:bg-surface-container-high transition-colors rounded-md flex items-center gap-1.5"
            >
              <span className="material-symbols-outlined text-xs" aria-hidden="true">
                pause
              </span>
              Pause
            </button>
          )}
          {loop?.state === 'paused' && (
            <button
              onClick={() =>
                api
                  .resumeLoop(id)
                  .then(() => toast.success('Loop resumed'))
                  .catch(() => toast.error('Failed to resume loop'))
              }
              aria-label="Resume"
              title="Resume loop (p)"
              className="px-2.5 py-1 text-[10px] font-mono uppercase tracking-wider border border-primary/20 text-primary hover:bg-primary/10 transition-colors rounded-md flex items-center gap-1.5"
            >
              <span className="material-symbols-outlined text-xs" aria-hidden="true">
                play_arrow
              </span>
              Resume
            </button>
          )}
          {(loop?.state === 'running' ||
            loop?.state === 'paused' ||
            loop?.state === 'waiting_human') && (
            <button
              onClick={() => setConfirmTerminate(true)}
              aria-label="Kill"
              title="Immediately terminate the loop"
              className="px-2.5 py-1 text-[10px] font-mono uppercase tracking-wider border border-error-dim/20 text-error-dim hover:bg-error-container/20 transition-colors rounded-md flex items-center gap-1.5"
            >
              <span className="material-symbols-outlined text-xs" aria-hidden="true">
                cancel
              </span>
              Kill
            </button>
          )}
          {(loop?.state === 'completed' || loop?.state === 'stopped' || loop?.state === 'failed') &&
            loop?.taskFile &&
            loop?.fileState !== 'deleted' && (
              <button
                onClick={handleContinue}
                disabled={continuing}
                aria-label="Continue"
                className="px-2.5 py-1 text-[0.625rem] font-mono uppercase tracking-widest border border-outline-variant/20 text-on-surface-variant/60 hover:text-on-surface-variant hover:border-outline-variant/30 hover:bg-surface-bright/10 transition-colors rounded-sm flex items-center gap-1.5 disabled:opacity-50"
              >
                <span className="material-symbols-outlined text-[0.75rem]" aria-hidden="true">
                  {continuing ? 'hourglass_empty' : 'play_arrow'}
                </span>
                Continue
                <kbd className="ml-1 text-[0.5625rem] font-mono border border-outline-variant/30 text-on-surface-variant/40 px-1 rounded-sm">
                  ⏎
                </kbd>
              </button>
            )}
        </div>
      </div>

      {/* Tab Content */}
      {activeTab === 'overview' && (
        <div
          className="flex-1 animate-entrance"
          role="tabpanel"
          id="tabpanel-overview"
          aria-labelledby="tab-overview"
        >
          <div className="space-y-4">
            {/* Progress */}
            <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-5 py-4">
              <div className="flex items-center justify-between mb-3">
                <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
                  Progress
                </span>
                <div className="flex items-center gap-3">
                  <span className="text-[10px] font-mono text-on-surface-variant/50">
                    {progressStats.done + progressStats.failed}/{progressStats.effectiveTotal} tasks
                  </span>
                  {(loop?.state === 'completed' ||
                    loop?.state === 'stopped' ||
                    loop?.state === 'failed' ||
                    loop?.state === 'pending') &&
                    !!loop?.taskFile &&
                    loop?.fileState !== 'deleted' && (
                      <button
                        onClick={
                          loop?.state === 'pending'
                            ? () => {
                                api
                                  .startLoop(loop.projectDir ?? '', loop.taskFile ?? '')
                                  .then(() => toast.success('Loop started'))
                                  .catch((e) => toast.error(e.message));
                              }
                            : handleContinue
                        }
                        disabled={continuing}
                        title={loop?.state === 'pending' ? 'Start loop' : 'Continue loop'}
                        className="text-on-surface-variant/60 hover:text-primary transition-colors disabled:opacity-50"
                      >
                        <span className="material-symbols-outlined text-base">
                          {continuing ? 'hourglass_empty' : 'play_arrow'}
                        </span>
                      </button>
                    )}
                </div>
              </div>
              <div
                className="w-full h-1.5 bg-surface-container-high rounded-full overflow-hidden mb-3 flex"
                role="progressbar"
                aria-valuenow={Math.round(progressStats.completedPct + progressStats.failedPct)}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-label={`Task progress: ${progressStats.done + progressStats.failed} of ${progressStats.effectiveTotal} tasks`}
              >
                {progressStats.done > 0 && (
                  <div
                    className={`h-full transition-all duration-500 ${loop?.state === 'running' && progressStats.failed === 0 ? 'gradient-progress' : 'bg-success'}`}
                    style={{ width: `${progressStats.completedPct}%` }}
                  />
                )}
                {progressStats.failed > 0 && (
                  <div
                    className="h-full bg-error transition-all duration-500"
                    style={{ width: `${progressStats.failedPct}%` }}
                  />
                )}
              </div>
              {progressStats.total > 0 && (
                <div className="flex items-center gap-4 text-[10px] font-mono">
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

            {/* Failed tasks — integrated into progress stats */}
            {failedTasks.length > 0 && (
              <div className="flex items-center gap-2 text-[10px] font-mono text-on-surface-variant/40">
                <span className="w-1.5 h-1.5 rounded-full bg-error/50 shrink-0" />
                <span className="text-error/50 truncate">
                  {failedTasks[0].failedError?.split('\n')[0] ?? 'Task failed'}
                </span>
                {failedTasks.length > 1 && (
                  <span className="text-on-surface-variant/25 shrink-0">
                    +{failedTasks.length - 1}
                  </span>
                )}
                <button
                  onClick={() => {
                    setTvTaskFilter('failed');
                    setActiveTab('tasks-view');
                  }}
                  className="text-on-surface-variant/30 hover:text-primary transition-colors shrink-0"
                >
                  →
                </button>
              </div>
            )}

            {/* Metrics */}
            <div className="flex flex-wrap gap-3">
              {elapsedMs > 0 && (
                <div
                  className="flex-1 min-w-[120px] bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3"
                  title="Wall-clock elapsed time"
                >
                  <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">
                    Elapsed
                  </div>
                  <div className="text-sm font-mono text-on-surface">{fmtDur(elapsedMs)}</div>
                </div>
              )}
              <div
                className="flex-1 min-w-[120px] bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3"
                title="Total input tokens sent to the AI engine"
              >
                <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">
                  Input
                </div>
                <div className="text-sm font-mono text-on-surface">
                  {totalInput > 0
                    ? totalInput >= 1000
                      ? `${(totalInput / 1000).toFixed(1)}k`
                      : totalInput
                    : '—'}
                </div>
              </div>
              <div
                className="flex-1 min-w-[120px] bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3"
                title="Total output tokens generated by the AI engine"
              >
                <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">
                  Output
                </div>
                <div className="text-sm font-mono text-on-surface">
                  {totalOutput > 0
                    ? totalOutput >= 1000
                      ? `${(totalOutput / 1000).toFixed(1)}k`
                      : totalOutput
                    : '—'}
                </div>
              </div>
              <div
                className="flex-1 min-w-[120px] bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3"
                title="Estimated API cost based on token usage"
              >
                <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">
                  Cost
                </div>
                <div className="text-sm font-mono text-on-surface">{estimatedCost}</div>
              </div>
              <div
                className="flex-1 min-w-[120px] bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3"
                title="Total WebSocket events received for this loop"
              >
                <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">
                  Events
                </div>
                <div className="text-sm font-mono text-on-surface">{eventList.length}</div>
              </div>
              {changeSummary.filesChanged > 0 && (
                <div
                  className="flex-1 min-w-[120px] bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3"
                  title="Files changed across all tasks"
                >
                  <div className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest mb-1">
                    Files
                  </div>
                  <div className="text-sm font-mono text-on-surface">
                    {changeSummary.filesChanged}
                    <span className="text-[10px] ml-2 text-on-surface-variant/50">
                      <span className="text-success">+{changeSummary.insertions}</span>{' '}
                      <span className="text-error">-{changeSummary.deletions}</span>
                    </span>
                  </div>
                </div>
              )}
            </div>

            {/* Guidance + HITL */}
            <GuidanceInput loopId={id} events={eventList} loopState={loop?.state} />
            {loop?.state === 'waiting_human' && <HumanInteractionPanel events={eventList} />}

            {/* Recent tasks — last 5 */}
            {taskGroups.tasks.length > 0 && (
              <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg overflow-hidden">
                <div className="px-5 py-3 border-b border-outline-variant/10">
                  <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
                    Recent Tasks
                  </span>
                </div>
                <ul className="divide-y divide-outline-variant/5">
                  {recentTasks.map((task) => (
                    <li key={task.id}>
                      <div className="px-5 py-2.5 flex items-center gap-3">
                        <span className="text-[10px] font-mono text-on-surface-variant/50">
                          #{task.iteration}
                        </span>
                        <span className="text-xs text-on-surface/70 truncate flex-1">
                          {task.title}
                        </span>
                        <StatusBadge state={task.status} />
                      </div>
                      {task.status === 'failed' && task.failedError && (
                        <div className="px-5 pb-2 -mt-1">
                          <p
                            className="text-[10px] font-mono text-error-dim/70 truncate pl-7"
                            title={task.failedError}
                          >
                            {task.failedError}
                          </p>
                        </div>
                      )}
                    </li>
                  ))}
                </ul>
                {taskGroups.tasks.length > 5 && (
                  <div className="px-5 py-2 border-t border-outline-variant/10">
                    <button
                      onClick={() => setActiveTab('tasks-view')}
                      className="text-[10px] font-mono text-on-surface-variant/50 hover:text-primary transition-colors"
                    >
                      View all {progressStats.effectiveTotal || taskGroups.tasks.length} tasks →
                    </button>
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      )}

      {activeTab === 'tasks-view' && (
        <div
          role="tabpanel"
          id="tabpanel-tasks-view"
          aria-labelledby="tab-tasks-view"
          className="flex-1"
        >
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
            loopId={id}
            loopState={loop?.state}
            taskFile={loop?.taskFile}
            fileState={loop?.fileState}
          />
        </div>
      )}

      {activeTab === 'changes' && (
        <div className="flex-1" role="tabpanel" id="tabpanel-changes" aria-labelledby="tab-changes">
          {changeSummary.tasksWithDiffs === 0 ? (
            <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-12 text-center">
              <div className="text-on-surface-variant/50 font-mono text-xs uppercase tracking-widest">
                No diffs available yet
              </div>
            </div>
          ) : (
            <div className="space-y-6">
              {/* Aggregate summary */}
              <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
                <div className="text-[10px] font-mono text-on-surface-variant">
                  {changeSummary.tasksWithDiffs} task{changeSummary.tasksWithDiffs !== 1 ? 's' : ''}
                  , {changeSummary.filesChanged} file{changeSummary.filesChanged !== 1 ? 's' : ''}{' '}
                  changed,{' '}
                  <span className="text-success">
                    {changeSummary.insertions} insertion{changeSummary.insertions !== 1 ? 's' : ''}
                  </span>
                  ,{' '}
                  <span className="text-error">
                    {changeSummary.deletions} deletion{changeSummary.deletions !== 1 ? 's' : ''}
                  </span>
                </div>
              </div>

              {/* Per-task diffs */}
              {taskGroups.tasks
                .filter((task) => task.diff)
                .map((task) => (
                  <div
                    key={task.id}
                    className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg overflow-hidden"
                  >
                    <div className="flex items-center justify-between px-4 py-3 border-b border-outline-variant/10">
                      <div className="flex items-center gap-3">
                        <span className="text-[10px] font-mono font-bold text-on-surface-variant/50">
                          #{task.iteration}
                        </span>
                        <span className="text-sm text-on-surface font-medium truncate">
                          {task.title}
                        </span>
                      </div>
                      <span className="text-xs font-mono shrink-0">
                        <span className="text-on-surface-variant/50">
                          {task.diffStats?.filesChanged ?? 0} file
                          {(task.diffStats?.filesChanged ?? 0) !== 1 ? 's' : ''}
                        </span>
                        <span className="text-success ml-2">
                          +{task.diffStats?.insertions ?? 0}
                        </span>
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

      {activeTab === 'conflicts' && (
        <div
          className="flex-1"
          role="tabpanel"
          id="tabpanel-conflicts"
          aria-labelledby="tab-conflicts"
        >
          {conflictsLoading ? (
            <div className="flex flex-col items-center justify-center min-h-[200px] animate-entrance-fade">
              <div className="skeleton h-5 w-32 mb-4" />
              <div className="skeleton h-3 w-48" />
            </div>
          ) : conflicts.length === 0 ? (
            <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-12 text-center">
              <span
                className="material-symbols-outlined text-3xl text-on-surface-variant/15 mb-3 block"
                aria-hidden="true"
              >
                check_circle
              </span>
              <div className="text-on-surface-variant/50 font-mono text-xs uppercase tracking-widest">
                No conflicts
              </div>
              <p className="text-on-surface-variant/50 text-xs mt-2">
                Merge conflicts will appear here when detected
              </p>
            </div>
          ) : selectedConflict ? (
            // Conflict detail view
            <div className="space-y-4">
              <div className="flex items-center gap-3">
                <button
                  onClick={() => setSelectedConflict(null)}
                  className="text-on-surface-variant hover:text-primary transition-colors"
                >
                  <span className="material-symbols-outlined text-sm" aria-hidden="true">
                    arrow_back
                  </span>
                </button>
                <span className="text-xs font-mono text-on-surface-variant/50">
                  {selectedConflict.conflictId.slice(0, 16)}
                </span>
                <StatusBadge
                  state={
                    selectedConflict.status === 'pending'
                      ? 'running'
                      : selectedConflict.status === 'resolved'
                        ? 'completed'
                        : 'failed'
                  }
                />
              </div>

              {/* Branch flow */}
              <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3">
                <div className="flex items-center gap-3 text-xs font-mono">
                  <span className="text-on-surface/70">{selectedConflict.branch}</span>
                  <span
                    className="material-symbols-outlined text-sm text-on-surface-variant/50"
                    aria-hidden="true"
                  >
                    arrow_forward
                  </span>
                  <span className="text-on-surface/70">{selectedConflict.targetBranch}</span>
                </div>
                {selectedConflict.taskTitle && (
                  <div className="text-[10px] font-mono text-on-surface-variant/50 mt-1">
                    Task: {selectedConflict.taskTitle}
                    {selectedConflict.pipeline && (
                      <span className="ml-2">Pipeline: {selectedConflict.pipeline}</span>
                    )}
                  </div>
                )}
                {selectedConflict.aiAttempted && selectedConflict.aiError && (
                  <div className="text-[10px] font-mono text-error/60 mt-1">
                    AI resolution failed: {selectedConflict.aiError}
                  </div>
                )}
              </div>

              <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
                {/* Conflicted files */}
                <div className="lg:col-span-2">
                  <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg overflow-hidden">
                    <div className="px-4 py-2 border-b border-outline-variant/10">
                      <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
                        Conflicted Files
                      </span>
                    </div>
                    <div className="divide-y divide-outline-variant/5">
                      {selectedConflict.conflictedFiles.map((file) => (
                        <div key={file} className="px-4 py-2.5 flex items-center gap-2">
                          <span
                            className="material-symbols-outlined text-sm text-on-surface-variant/50"
                            aria-hidden="true"
                          >
                            description
                          </span>
                          <span className="text-xs font-mono text-on-surface/70 truncate">
                            {file}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                </div>

                {/* Resolution panel */}
                <div>
                  {selectedConflict.blockedTasks && selectedConflict.blockedTasks.length > 0 && (
                    <div className="bg-error/5 border border-error/15 rounded-lg px-4 py-3 mb-4">
                      <div className="text-[10px] font-mono font-bold text-error uppercase tracking-widest mb-2">
                        {selectedConflict.blockedTasks.length} blocked task
                        {selectedConflict.blockedTasks.length !== 1 ? 's' : ''}
                      </div>
                      {selectedConflict.blockedTasks.map((bt) => (
                        <div key={bt.taskId} className="text-xs text-error/60 font-mono">
                          {bt.title}
                        </div>
                      ))}
                    </div>
                  )}
                  <ResolutionPanel
                    riskLevel={
                      selectedConflict.blockedTasks && selectedConflict.blockedTasks.length > 0
                        ? 'HIGH'
                        : 'LOW'
                    }
                    onResolveAI={async () => {
                      try {
                        await api.resolveConflictAI(selectedConflict.conflictId);
                        toast.success('AI resolution started');
                      } catch {
                        toast.error('AI resolution failed');
                      }
                      setSelectedConflict(null);
                      setConflicts((prev) =>
                        prev.filter((c) => c.conflictId !== selectedConflict.conflictId),
                      );
                    }}
                    onKeepOurs={async () => {
                      try {
                        await api.resolveConflict(selectedConflict.conflictId, 'keep_ours');
                        toast.success('Resolved — kept ours');
                      } catch {
                        toast.error('Failed to resolve conflict');
                      }
                      setSelectedConflict(null);
                      setConflicts((prev) =>
                        prev.filter((c) => c.conflictId !== selectedConflict.conflictId),
                      );
                    }}
                    onAcceptTheirs={async () => {
                      try {
                        await api.resolveConflict(selectedConflict.conflictId, 'keep_theirs');
                        toast.success('Resolved — accepted theirs');
                      } catch {
                        toast.error('Failed to resolve conflict');
                      }
                      setSelectedConflict(null);
                      setConflicts((prev) =>
                        prev.filter((c) => c.conflictId !== selectedConflict.conflictId),
                      );
                    }}
                    onAbort={async () => {
                      try {
                        await api.abortConflict(selectedConflict.conflictId);
                        toast.info('Merge aborted');
                      } catch {
                        toast.error('Failed to abort merge');
                      }
                      setSelectedConflict(null);
                      setConflicts((prev) =>
                        prev.filter((c) => c.conflictId !== selectedConflict.conflictId),
                      );
                    }}
                  />
                </div>
              </div>
            </div>
          ) : (
            // Conflict list
            <div className="space-y-2">
              {conflicts.map((conflict) => (
                <button
                  key={conflict.conflictId}
                  onClick={() => setSelectedConflict(conflict)}
                  className="w-full text-left bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-4 py-3 hover:bg-surface-container-low/50 transition-colors"
                >
                  <div className="flex items-center gap-3">
                    <StatusBadge
                      state={
                        conflict.status === 'pending'
                          ? 'running'
                          : conflict.status === 'resolved'
                            ? 'completed'
                            : 'failed'
                      }
                    />
                    <div className="flex-1 min-w-0">
                      <div className="text-xs font-mono text-on-surface/70 truncate">
                        {conflict.branch} → {conflict.targetBranch}
                      </div>
                      {conflict.taskTitle && (
                        <div className="text-[10px] font-mono text-on-surface-variant/50 truncate">
                          {conflict.taskTitle}
                        </div>
                      )}
                    </div>
                    <span className="text-[10px] font-mono text-on-surface-variant/50">
                      {conflict.conflictedFiles.length} file
                      {conflict.conflictedFiles.length !== 1 ? 's' : ''}
                    </span>
                    <span
                      className="material-symbols-outlined text-sm text-on-surface-variant/50"
                      aria-hidden="true"
                    >
                      chevron_right
                    </span>
                  </div>
                </button>
              ))}
            </div>
          )}
        </div>
      )}

      {activeTab === 'metrics' && (
        <div role="tabpanel" id="tabpanel-metrics" aria-labelledby="tab-metrics">
          <MetricsTab events={eventList} loopCostUSD={loop?.costUSD} />
        </div>
      )}

      {activeTab === 'config' && (
        <div role="tabpanel" id="tabpanel-config" aria-labelledby="tab-config">
          <ConfigTab
            projectDir={loop?.projectDir}
            currentCost={loop?.costUSD}
            currentTokensIn={totalInput}
            currentTokensOut={totalOutput}
          />
        </div>
      )}

      {activeTab === 'overview-v2' && (
        <div role="tabpanel" id="tabpanel-overview-v2" aria-labelledby="tab-overview-v2">
          <OverviewV2Tab
            id={id}
            loop={loop}
            events={eventList}
            taskGroups={taskGroups}
            progressStats={progressStats}
            changeSummary={changeSummary}
            onNavigateToTasks={handleNavigateToTasks}
          />
        </div>
      )}

      {activeTab === 'overview-v3' && (
        <div role="tabpanel" id="tabpanel-overview-v3" aria-labelledby="tab-overview-v3">
          <OverviewV3Tab
            id={id}
            loop={loop}
            events={eventList}
            taskGroups={taskGroups}
            progressStats={progressStats}
            changeSummary={changeSummary}
            onNavigateToTasks={handleNavigateToTasks}
          />
        </div>
      )}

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
