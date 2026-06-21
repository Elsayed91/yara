import { useMemo, useRef, useEffect, useCallback, lazy, Suspense } from 'react';
import { useVirtualizer } from '@tanstack/react-virtual';
import type { YaraEvent } from '../../types/events';
import type { TaskGroup } from './TaskCard';
import { FailedTaskBanner } from './FailedTaskBanner';
import { api } from '../../api/rest';
import { toast } from '../../stores/toastStore';

// Lazy-load rich content to keep the base bundle small
const RichMarkdownLazy = lazy(() => import('./RichContent').then(m => ({ default: m.RichMarkdown })));
const RichResultLazy = lazy(() => import('./RichContent').then(m => ({ default: m.RichResult })));
const RichEditDiffLazy = lazy(() => import('./RichContent').then(m => ({ default: m.RichEditDiff })));
const RichWriteContentLazy = lazy(() => import('./RichContent').then(m => ({ default: m.RichWriteContent })));

function RichMarkdown(props: { text: string; className?: string }) {
  return <Suspense fallback={<span className={`whitespace-pre-wrap break-all ${props.className ?? ''}`}>{props.text}</span>}><RichMarkdownLazy {...props} /></Suspense>;
}
function RichResult(props: { text: string; className?: string }) {
  return <Suspense fallback={<span className={`whitespace-pre-wrap break-all ${props.className ?? ''}`}>{props.text}</span>}><RichResultLazy {...props} /></Suspense>;
}
function RichEditDiff(props: { filePath: string; oldStr: string; newStr: string; className?: string }) {
  return <Suspense fallback={<pre className="text-on-surface-variant/50 whitespace-pre-wrap break-all text-xs">{props.oldStr ? `─ old:\n${props.oldStr}\n` : ''}+ new:\n{props.newStr}</pre>}><RichEditDiffLazy {...props} /></Suspense>;
}
function RichWriteContent(props: { filePath: string; content: string; className?: string }) {
  return <Suspense fallback={<pre className="text-on-surface-variant/50 whitespace-pre-wrap break-all text-xs">{props.content}</pre>}><RichWriteContentLazy {...props} /></Suspense>;
}

// ---------------------------------------------------------------------------
// Helpers — same as LoopDetailPage MonitorLine
// ---------------------------------------------------------------------------

function formatTime(ts: string): string {
  try {
    const d = new Date(ts);
    return d.toLocaleTimeString('en-US', { hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit' });
  } catch {
    return '';
  }
}

/** Extract clean summary + expandable detail from tool payloads. */
export function toolDisplay(payload: Record<string, unknown>): { tool: string; summary: string; detail: string; editOld?: string; editNew?: string; editFile?: string; writeFile?: string; writeContent?: string; isBash?: boolean } {
  const tool = String(payload.tool ?? payload.name ?? 'unknown');
  let input = payload.input;
  if (typeof input === 'string') {
    try { input = JSON.parse(input); } catch { /* keep */ }
  }
  if (!input || typeof input !== 'object') {
    return { tool, summary: payload.summary ? ` ${String(payload.summary)}` : '', detail: '' };
  }
  const obj = input as Record<string, unknown>;
  const filePath = String(obj.file_path ?? obj.path ?? '');
  const command = String(obj.command ?? '');
  const content = String(obj.content ?? '');
  const pattern = String(obj.pattern ?? '');
  const old_string = String(obj.old_string ?? '');
  const new_string = String(obj.new_string ?? '');

  // Summary: same one-liner the monitor tab shows via p.summary
  let summary = payload.summary ? ` ${String(payload.summary)}` : '';
  if (!summary) {
    if (command) summary = ` ${command}`;
    else if (filePath) summary = ` ${filePath}`;
    else if (pattern) summary = ` /${pattern}/`;
  }

  // Detail: expanded view with full tool input
  let detail = '';
  if (tool === 'Write' && content) {
    detail = `file: ${filePath}\n───\n${content}`;
    return { tool, summary, detail, writeFile: filePath, writeContent: content };
  } else if (tool === 'Edit' && (old_string || new_string)) {
    detail = `file: ${filePath}`;
    if (old_string) detail += `\n─ old:\n${old_string}`;
    if (new_string) detail += `\n+ new:\n${new_string}`;
    return { tool, summary, detail, editOld: old_string, editNew: new_string, editFile: filePath };
  } else if (tool === 'Bash' && command) {
    const desc = obj.description ? `# ${obj.description}\n` : '';
    detail = `${desc}$ ${command}`;
    return { tool, summary, detail, isBash: true };
  } else if (tool === 'Read' && filePath) {
    detail = filePath;
  } else if (tool === 'Grep' && pattern) {
    detail = `pattern: ${pattern}`;
    if (filePath) detail += `\npath: ${filePath}`;
  } else if (tool === 'TodoWrite' && Array.isArray(obj.todos)) {
    const todos = obj.todos as Array<Record<string, unknown>>;
    summary = ` ${todos.length} item${todos.length === 1 ? '' : 's'}`;
    const statusIcon = (s: unknown) => {
      if (s === 'completed') return '✓';
      if (s === 'in_progress') return '▸';
      return '○';
    };
    detail = todos
      .map((t) => `${statusIcon(t.status)} ${t.content ?? t.title ?? ''}`)
      .join('\n');
  } else {
    detail = Object.entries(obj)
      .filter(([, v]) => v !== undefined && v !== null && v !== '')
      .map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`)
      .join('\n');
  }
  return { tool, summary, detail };
}


// ---------------------------------------------------------------------------
// ConversationLine — 1:1 MonitorLine style + expand/truncate controls
// ---------------------------------------------------------------------------

interface LineProps {
  event: YaraEvent;
  expanded: boolean;
  onToggle: () => void;
  canExpand: boolean;
  rich?: boolean;
}

function ConversationLine({ event, expanded, onToggle, canExpand, rich }: LineProps) {
  const p = (event.payload ?? {}) as Record<string, unknown>;
  const ts = formatTime(event.timestamp);

  const expandBtn = canExpand ? (
    <button
      onClick={(e) => { e.stopPropagation(); onToggle(); }}
      className="shrink-0 ml-1 text-on-surface-variant/50 hover:text-on-surface-variant/60 text-[10px] font-mono transition-colors select-none"
      aria-label={expanded ? 'Collapse' : 'Expand'}
    >
      {expanded ? '−' : '+'}
    </button>
  ) : null;

  // ── stream.text ── exact monitor style
  if (event.type === 'stream.text') {
    const text = String(p.text ?? '').trimStart();
    if (!text) return null;
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        {expanded ? (
          rich ? (
            <RichMarkdown text={text} className="text-on-surface/80 flex-1 min-w-0" />
          ) : (
            <span className="text-on-surface/80 whitespace-pre-wrap break-all flex-1">{text}</span>
          )
        ) : (
          rich ? (
            <div className="text-on-surface/80 truncate flex-1"><RichMarkdown text={text.split('\n')[0]} className="inline [&>p]:inline" /></div>
          ) : (
            <span className="text-on-surface/80 truncate flex-1">{text.split('\n')[0]}</span>
          )
        )}
        {expandBtn}
      </div>
    );
  }

  // ── stream.thinking ── exact monitor style
  if (event.type === 'stream.thinking') {
    const text = String(p.text ?? '');
    if (!text) return null;
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        {expanded ? (
          rich ? (
            <div className="text-on-surface-variant/50 italic flex-1 min-w-0">
              <span className="text-on-surface-variant/50 not-italic mr-1">thinking</span>
              <RichMarkdown text={text} className="inline" />
            </div>
          ) : (
            <span className="text-on-surface-variant/50 italic whitespace-pre-wrap break-all flex-1">
              <span className="text-on-surface-variant/50 not-italic mr-1">thinking</span>
              {text}
            </span>
          )
        ) : (
          <span className="text-on-surface-variant/50 italic truncate flex-1">
            <span className="text-on-surface-variant/50 not-italic mr-1">thinking</span>
            {text.split('\n')[0]}
          </span>
        )}
        {expandBtn}
      </div>
    );
  }

  // ── stream.tool_use ── collapsed: just "⚡ Tool: Read", expanded: full detail
  if (event.type === 'stream.tool_use') {
    const { tool, summary, detail, editOld, editNew, editFile, writeFile, writeContent } = toolDisplay(p);
    const hasDetail = detail.length > 0;
    const isEdit = editOld !== undefined || editNew !== undefined;
    const isWrite = writeFile !== undefined && writeContent !== undefined;
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        <div className="text-primary/80 flex-1 min-w-0">
          <span className="mr-1" aria-hidden="true">⚡</span>
          Tool: {tool}
          {expanded && hasDetail && (
            rich && isEdit ? (
              <RichEditDiff filePath={editFile ?? ''} oldStr={editOld ?? ''} newStr={editNew ?? ''} className="mt-1 text-xs" />
            ) : rich && isWrite ? (
              <RichWriteContent filePath={writeFile} content={writeContent} className="mt-1 text-xs" />
            ) : rich ? (
              <pre className="text-on-surface-variant/50 whitespace-pre-wrap break-all mt-1 text-xs font-mono">{detail}</pre>
            ) : (
              <pre className="text-on-surface-variant/50 whitespace-pre-wrap break-all mt-1 text-xs">
                {detail}
              </pre>
            )
          )}
          {expanded && !hasDetail && <span>{summary}</span>}
        </div>
        {hasDetail && expandBtn}
      </div>
    );
  }

  // ── stream.tool_result ── collapsed: single truncated line, expanded: full output
  if (event.type === 'stream.tool_result') {
    const text = String(p.result ?? p.output ?? p.text ?? '');
    if (!text) return null;
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        {expanded ? (
          rich ? (
            <RichResult text={text} className="text-on-surface-variant/50 flex-1 min-w-0" />
          ) : (
            <span className="text-on-surface-variant/50 whitespace-pre-wrap break-all flex-1">{text}</span>
          )
        ) : (
          <span className="text-on-surface-variant/50 truncate flex-1">{text.split('\n')[0]}</span>
        )}
        {expandBtn}
      </div>
    );
  }

  // ── stream.usage ── hidden (same as monitor tab)
  if (event.type === 'stream.usage') {
    return null;
  }

  // ── non-stream events that appear in the task's event list ──
  // These don't appear in the monitor tab, but the user wants all context available.
  // Render them in the same calm style.

  if (event.type === 'human.question') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface/80">
          <span className="text-on-surface-variant/50 mr-1">question</span>
          {String(p.question ?? '')}
        </span>
      </div>
    );
  }

  if (event.type === 'human.response') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface/80">
          <span className="text-on-surface-variant/50 mr-1">answer</span>
          {String(p.response ?? '')}
        </span>
      </div>
    );
  }

  if (event.type === 'human.guidance') {
    const text = String(p.text ?? '');
    const source = String(p.source ?? 'user');
    return (
      <div className="flex gap-3 py-1 leading-relaxed bg-warning/5 rounded px-1 -mx-1">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface/80">
          <span className="text-warning/70 font-medium mr-1">guidance</span>
          <span className="text-on-surface-variant/50 mr-1">({source})</span>
          {text}
        </span>
      </div>
    );
  }

  if (event.type === 'human.timeout') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface-variant/50">
          <span className="text-on-surface-variant/50 mr-1">timeout</span>
          {String(p.question ?? '')}
        </span>
      </div>
    );
  }

  if (event.type.startsWith('hook.')) {
    const label = event.type.split('.')[1] ?? 'hook';
    const hookName = String(p.hookName ?? p.name ?? '');
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface-variant/50">
          hook.{label}{hookName ? `: ${hookName}` : ''}
        </span>
      </div>
    );
  }

  if (event.type === 'agent.spawned') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface-variant/50">
          agent spawned #{String(p.agentNum ?? '')} — {String(p.taskTitle ?? '')}
        </span>
      </div>
    );
  }

  if (event.type === 'agent.done' || event.type === 'agent.failed') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface-variant/50">
          agent {event.type === 'agent.done' ? 'done' : 'failed'} #{String(p.agentNum ?? p.agentId ?? '')}
          {event.type === 'agent.failed' && p.error ? ` — ${String(p.error)}` : ''}
        </span>
      </div>
    );
  }

  // Skip task lifecycle events — shown in container header
  if (event.type === 'task.started' || event.type === 'task.completed' || event.type === 'task.failed') {
    return null;
  }

  // ── fallback — same quiet style ──
  return (
    <div className="flex gap-3 py-0.5 leading-relaxed">
      <span className="text-on-surface-variant/50 shrink-0 tabular-nums">{ts}</span>
      <span className="text-on-surface-variant/50">{event.type}</span>
    </div>
  );
}

// ---------------------------------------------------------------------------
// TaskContainer — one task's events in a monitor-style container
// ---------------------------------------------------------------------------

interface TaskContainerProps {
  task: TaskGroup;
  globalExpanded: boolean;
  sortAsc: boolean;
  onSortToggle: () => void;
  localExpanded: Record<string, boolean | null>;
  onLocalExpandedChange: (update: Record<string, boolean | null>) => void;
  savedScrollTop?: number;
  onScroll: (scrollTop: number) => void;
  rich?: boolean;
  loopId?: string;
  loopState?: string;
  taskFile?: string;
  fileState?: string;
}

function TaskContainer({ task, globalExpanded, sortAsc, onSortToggle, localExpanded, onLocalExpandedChange, savedScrollTop, onScroll, rich, loopId, loopState, taskFile, fileState }: TaskContainerProps) {
  const scrollRef = useRef<HTMLDivElement>(null);

  // Restore scroll position on mount
  useEffect(() => {
    if (savedScrollTop && scrollRef.current) {
      scrollRef.current.scrollTop = savedScrollTop;
    }
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const toggleEvent = useCallback((id: string) => {
    const current = localExpanded[id] ?? null;
    const effective = current ?? globalExpanded;
    onLocalExpandedChange({ ...localExpanded, [id]: !effective });
  }, [globalExpanded, localExpanded, onLocalExpandedChange]);

  // All events except task lifecycle (shown in header) and usage (hidden like monitor tab)
  const events = useMemo(() => {
    return task.events.filter(
      (e) => e.type !== 'task.started' && e.type !== 'task.completed' && e.type !== 'task.failed' && e.type !== 'stream.usage'
    );
  }, [task.events]);

  const sorted = useMemo(() => {
    return sortAsc ? events : [...events].reverse();
  }, [events, sortAsc]);

  // Estimate expanded rows as taller so the virtualizer allocates enough space
  // before measureElement fires. This prevents overlap on expand toggle.
  const estimatedHeight = globalExpanded ? 120 : 24;

  const virtualizer = useVirtualizer({
    count: sorted.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => estimatedHeight,
    overscan: 20,
  });

  // Re-measure all items when expand state changes (rows resize).
  // Use a microtask to ensure DOM has updated before measuring.
  useEffect(() => {
    virtualizer.measure();
    // Double-measure after a frame to catch elements that rendered with new content.
    const raf = requestAnimationFrame(() => virtualizer.measure());
    return () => cancelAnimationFrame(raf);
  }, [globalExpanded, localExpanded, virtualizer]);

  const statusLabel =
    task.status === 'pending' ? 'pending' :
    task.status === 'running' ? 'running' :
    task.status === 'completed' ? 'completed' :
    task.status === 'interrupted' ? 'interrupted' :
    'failed';

  // File-only tasks (no events): show compact header-only card
  if (task.events.length === 0 && (task.status === 'completed' || task.status === 'pending')) {
    return (
      <div className="bg-surface-dim/50 border border-outline-variant/10 rounded-lg overflow-hidden opacity-60">
        <div className="flex items-center justify-between px-4 py-2">
          <div className="flex items-center gap-3">
            <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
              #{task.iteration}
            </span>
            <span className="text-[10px] font-mono text-on-surface-variant/50 truncate max-w-xs">
              {task.title}
            </span>
            <span className="text-[10px] font-mono text-on-surface-variant/40">
              {statusLabel}
            </span>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="bg-surface-dim border border-outline-variant/15 rounded-lg overflow-hidden">
      {/* Header — matches monitor tab header bar exactly */}
      <div className="flex items-center justify-between px-4 py-2 border-b border-outline-variant/10 bg-surface-container-lowest/50">
        <div className="flex items-center gap-3">
          <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
            #{task.iteration}
          </span>
          <span className="text-[10px] font-mono text-on-surface-variant/50 truncate max-w-xs">
            {task.title}
          </span>
          <span className={`text-[10px] font-mono ${
            task.status === 'running' ? 'text-primary/60' :
            task.status === 'completed' ? 'text-on-surface-variant/50' :
            task.status === 'interrupted' ? 'text-warning/70' :
            'text-error/60'
          }`} title={task.status === 'interrupted' ? 'Loop ended without a task.completed event — task was interrupted or the completion signal was lost' : undefined}>
            {statusLabel}
          </span>
          {task.status === 'running' && (
            <span className="w-1.5 h-1.5 rounded-full bg-primary motion-safe:animate-pulse" />
          )}
          {task.status === 'interrupted' && (
            <span className="w-1.5 h-1.5 rounded-full bg-warning/60" />
          )}
          {/* Sort toggle */}
          <button
            onClick={onSortToggle}
            className="text-on-surface-variant/50 hover:text-on-surface-variant transition-colors select-none p-0.5"
            aria-label={sortAsc ? 'Sort newest first' : 'Sort oldest first'}
            title={sortAsc ? 'Oldest first' : 'Newest first'}
          >
            <svg width="10" height="10" viewBox="0 0 12 12" fill="none" className={`transition-transform duration-200 ${sortAsc ? '' : 'rotate-180'}`}>
              <path d="M6 2v8M6 2L3 5M6 2l3 3" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
          </button>
        </div>
        <span className="text-[10px] font-mono text-on-surface-variant/50">
          {events.length} event{events.length !== 1 ? 's' : ''}
        </span>
      </div>

      {/* Error banner for failed tasks */}
      {task.status === 'failed' && task.failedError && (() => {
        const canRetry = (loopState === 'completed' || loopState === 'stopped' || loopState === 'failed')
          && !!taskFile && fileState === 'exists';
        return (
          <FailedTaskBanner
            error={task.failedError}
            retryable={task.failedRetryable}
            deferrals={task.failedDeferrals}
            onRetry={canRetry ? async () => {
              await api.continueLoop(loopId ?? '');
              toast.success('Loop continued');
            } : undefined}
          />
        );
      })()}

      {/* Events — virtualized scroll container */}
      <div
        ref={scrollRef}
        onScroll={() => { if (scrollRef.current) onScroll(scrollRef.current.scrollTop); }}
        className="max-h-[calc(100vh-20rem)] overflow-y-auto p-2 font-mono text-xs"
      >
        {sorted.length === 0 ? (
          <div className="text-on-surface-variant/50 text-center py-12 text-xs uppercase tracking-widest">
            {task.status === 'running' ? 'Waiting for events...' : 'No stream events yet'}
          </div>
        ) : (
          <div style={{ height: `${virtualizer.getTotalSize()}px`, position: 'relative' }}>
            {virtualizer.getVirtualItems().map((virtualRow) => {
              const evt = sorted[virtualRow.index];
              const idx = virtualRow.index;
              const localState = localExpanded[evt.id] ?? null;
              const effective = localState ?? globalExpanded;

              const isToolEvent = evt.type === 'stream.tool_use' || evt.type === 'stream.tool_result';
              const prevEvt = idx > 0 ? sorted[idx - 1] : null;
              const prevIsTool = prevEvt && (prevEvt.type === 'stream.tool_use' || prevEvt.type === 'stream.tool_result');
              const needsSpacer = idx > 0 && isToolEvent !== prevIsTool;

              return (
                <div
                  key={evt.id}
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
                  {needsSpacer && <div className="h-2" />}
                  <ConversationLine
                    event={evt}
                    expanded={effective}
                    onToggle={() => toggleEvent(evt.id)}
                    canExpand={true}
                    rich={rich}
                  />
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// ConversationView — the full tab
// ---------------------------------------------------------------------------

export interface ConversationViewProps {
  eventList: YaraEvent[];
  taskGroups: { tasks: TaskGroup[]; preamble: YaraEvent[] };
  isLive: boolean;
  globalExpanded: boolean;
  onGlobalExpandedChange: (v: boolean) => void;
  taskFilter: string;
  onTaskFilterChange: (v: string) => void;
  localExpanded: Record<string, boolean | null>;
  onLocalExpandedChange: React.Dispatch<React.SetStateAction<Record<string, boolean | null>>>;
  sortAsc: Record<string, boolean>;
  onSortAscChange: React.Dispatch<React.SetStateAction<Record<string, boolean>>>;
  scrollPositions: Record<string, number>;
  onScrollPositionsChange: React.Dispatch<React.SetStateAction<Record<string, number>>>;
  rich?: boolean;
  loopId?: string;
  loopState?: string;
  taskFile?: string;
  fileState?: string;
}

export function ConversationView({
  taskGroups, isLive: _isLive,
  globalExpanded, onGlobalExpandedChange,
  taskFilter, onTaskFilterChange,
  localExpanded, onLocalExpandedChange,
  sortAsc, onSortAscChange,
  scrollPositions, onScrollPositionsChange,
  rich,
  loopId, loopState, taskFile, fileState,
}: ConversationViewProps) {
  // Filter tasks — hide pending tasks (no events) to avoid clutter
  const activeTasks = useMemo(
    () => taskGroups.tasks.filter((t) => t.status !== 'pending'),
    [taskGroups.tasks],
  );
  const pendingCount = taskGroups.tasks.length - activeTasks.length;

  const displayTasks = useMemo(() => {
    if (taskFilter === 'all') return [...activeTasks].reverse();
    const task = taskGroups.tasks.find((t) => t.id === taskFilter);
    return task ? [task] : [];
  }, [activeTasks, taskGroups.tasks, taskFilter]);

  return (
    <div className="flex-1">
      {/* Controls — matches monitor tab header pattern */}
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-3">
          <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
            Conversation
          </span>

          {/* Task filter — only non-pending tasks */}
          {activeTasks.length > 0 && activeTasks.length <= 20 && (
            <div className="flex items-center gap-1 bg-surface-dim rounded p-0.5">
              <button
                onClick={() => onTaskFilterChange('all')}
                className={`px-2 py-0.5 text-[10px] font-mono rounded transition-all ${
                  taskFilter === 'all' ? 'bg-surface-container-high text-on-surface' : 'text-on-surface-variant/50 hover:text-on-surface-variant'
                }`}
              >All</button>
              {[...activeTasks].reverse().map((t) => (
                <button
                  key={t.id}
                  onClick={() => onTaskFilterChange(t.id)}
                  className={`px-2 py-0.5 text-[10px] font-mono rounded transition-all ${
                    taskFilter === t.id ? 'bg-surface-container-high text-on-surface' : 'text-on-surface-variant/50 hover:text-on-surface-variant'
                  }`}
                >#{t.iteration}</button>
              ))}
            </div>
          )}
          {activeTasks.length > 20 && (
            <select
              value={taskFilter}
              onChange={(e) => onTaskFilterChange(e.target.value)}
              aria-label="Filter by task"
              className="bg-surface-container-high border border-outline-variant/20 rounded px-2 py-0.5 text-[10px] font-mono text-on-surface focus:outline-none focus:ring-1 focus:ring-primary"
            >
              <option value="all">All tasks</option>
              {[...activeTasks].reverse().map((t) => (
                <option key={t.id} value={t.id}>#{t.iteration} — {t.title.slice(0, 50)}</option>
              ))}
            </select>
          )}
          {pendingCount > 0 && (
            <span className="text-[10px] font-mono text-on-surface-variant/30">
              +{pendingCount} pending
            </span>
          )}
        </div>

        <div className="flex items-center gap-3">
          <button
            onClick={() => onGlobalExpandedChange(!globalExpanded)}
            className="text-[10px] font-mono text-on-surface-variant/50 hover:text-on-surface-variant transition-colors select-none"
          >
            {globalExpanded ? 'collapse' : 'expand'}
          </button>

        </div>
      </div>

      {/* Task containers */}
      <div className="space-y-3">
        {displayTasks.length === 0 && taskGroups.tasks.length === 0 ? (
          <div className="bg-surface-dim border border-outline-variant/15 rounded-lg overflow-hidden">
            <div className="max-h-[calc(100vh-20rem)] overflow-y-auto p-2 font-mono text-xs">
              <div className="text-on-surface-variant/50 text-center py-12 text-xs uppercase tracking-widest">
                No stream events yet
              </div>
            </div>
          </div>
        ) : (
          displayTasks.map((task) => (
            <TaskContainer
              key={task.id}
              task={task}
              globalExpanded={globalExpanded}
              sortAsc={sortAsc[task.id] ?? true}
              onSortToggle={() => onSortAscChange((prev) => ({ ...prev, [task.id]: !(prev[task.id] ?? true) }))}
              localExpanded={localExpanded}
              onLocalExpandedChange={(updated) => onLocalExpandedChange(updated)}
              savedScrollTop={scrollPositions[task.id]}
              onScroll={(top) => onScrollPositionsChange((prev) => ({ ...prev, [task.id]: top }))}
              rich={rich}
              loopId={loopId}
              loopState={loopState}
              taskFile={taskFile}
              fileState={fileState}
            />
          ))
        )}
      </div>
    </div>
  );
}
