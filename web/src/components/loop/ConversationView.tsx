import { useState, useMemo, useRef, useEffect, useCallback } from 'react';
import type { YaraEvent } from '../../types/events';
import type { TaskGroup } from './TaskCard';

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
function toolDisplay(payload: Record<string, unknown>): { tool: string; summary: string; detail: string } {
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
  } else if (tool === 'Edit' && (old_string || new_string)) {
    detail = `file: ${filePath}`;
    if (old_string) detail += `\n─ old:\n${old_string}`;
    if (new_string) detail += `\n+ new:\n${new_string}`;
  } else if (tool === 'Bash' && command) {
    const desc = obj.description ? `# ${obj.description}\n` : '';
    detail = `${desc}$ ${command}`;
  } else if (tool === 'Read' && filePath) {
    detail = filePath;
  } else if (tool === 'Grep' && pattern) {
    detail = `pattern: ${pattern}`;
    if (filePath) detail += `\npath: ${filePath}`;
  } else {
    detail = Object.entries(obj)
      .filter(([, v]) => v !== undefined && v !== null && v !== '')
      .map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`)
      .join('\n');
  }
  return { tool, summary, detail };
}

const TRUNCATE_LINES = 4;

function shouldTruncate(text: string): boolean {
  return text.split('\n').length > TRUNCATE_LINES || text.length > 300;
}

// ---------------------------------------------------------------------------
// ConversationLine — 1:1 MonitorLine style + expand/truncate controls
// ---------------------------------------------------------------------------

interface LineProps {
  event: YaraEvent;
  expanded: boolean;
  onToggle: () => void;
  canExpand: boolean;
}

function ConversationLine({ event, expanded, onToggle, canExpand }: LineProps) {
  const p = (event.payload ?? {}) as Record<string, unknown>;
  const ts = formatTime(event.timestamp);

  const expandBtn = canExpand ? (
    <button
      onClick={(e) => { e.stopPropagation(); onToggle(); }}
      className="shrink-0 ml-1 text-on-surface-variant/25 hover:text-on-surface-variant/60 text-[10px] font-mono transition-colors select-none"
      aria-label={expanded ? 'Collapse' : 'Expand'}
    >
      {expanded ? '−' : '+'}
    </button>
  ) : null;

  // ── stream.text ── exact monitor style
  if (event.type === 'stream.text') {
    const text = String(p.text ?? '').trimStart();
    if (!text) return null;
    const truncatable = shouldTruncate(text);
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className={`text-on-surface/80 whitespace-pre-wrap break-all flex-1 ${!expanded && truncatable ? 'line-clamp-4' : ''}`}>
          {text}
        </span>
        {truncatable && expandBtn}
      </div>
    );
  }

  // ── stream.thinking ── exact monitor style
  if (event.type === 'stream.thinking') {
    const text = String(p.text ?? '');
    if (!text) return null;
    const truncatable = shouldTruncate(text);
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className={`text-on-surface-variant/40 italic whitespace-pre-wrap break-all flex-1 ${!expanded && truncatable ? 'line-clamp-4' : ''}`}>
          <span className="text-on-surface-variant/30 not-italic mr-1">thinking</span>
          {text}
        </span>
        {truncatable && expandBtn}
      </div>
    );
  }

  // ── stream.tool_use ── exact monitor style + expandable detail
  if (event.type === 'stream.tool_use') {
    const { tool, summary, detail } = toolDisplay(p);
    const hasDetail = detail.length > 0;
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <div className="text-primary/80 flex-1 min-w-0">
          <span className="mr-1" aria-hidden="true">⚡</span>
          Tool: {tool}
          {!expanded && <span>{summary}</span>}
          {expanded && hasDetail && (
            <pre className="text-on-surface-variant/40 whitespace-pre-wrap break-all mt-1 text-xs">
              {detail}
            </pre>
          )}
          {expanded && !hasDetail && <span>{summary}</span>}
        </div>
        {hasDetail && expandBtn}
      </div>
    );
  }

  // ── stream.tool_result ── exact monitor style
  if (event.type === 'stream.tool_result') {
    const text = String(p.result ?? p.output ?? p.text ?? '');
    if (!text) return null;
    const truncatable = shouldTruncate(text);
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className={`text-on-surface-variant/40 whitespace-pre-wrap break-all flex-1 ${!expanded && truncatable ? 'line-clamp-4' : ''}`}>
          {text}
        </span>
        {truncatable && expandBtn}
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
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface/80">
          <span className="text-on-surface-variant/30 mr-1">question</span>
          {String(p.question ?? '')}
        </span>
      </div>
    );
  }

  if (event.type === 'human.response') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface/80">
          <span className="text-on-surface-variant/30 mr-1">answer</span>
          {String(p.response ?? '')}
        </span>
      </div>
    );
  }

  if (event.type === 'human.timeout') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface-variant/40">
          <span className="text-on-surface-variant/30 mr-1">timeout</span>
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
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface-variant/40">
          hook.{label}{hookName ? `: ${hookName}` : ''}
        </span>
      </div>
    );
  }

  if (event.type === 'agent.spawned') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface-variant/40">
          agent spawned #{String(p.agentNum ?? '')} — {String(p.taskTitle ?? '')}
        </span>
      </div>
    );
  }

  if (event.type === 'agent.done' || event.type === 'agent.failed') {
    return (
      <div className="flex gap-3 py-0.5 leading-relaxed">
        <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
        <span className="text-on-surface-variant/40">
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
      <span className="text-on-surface-variant/25 shrink-0 tabular-nums">{ts}</span>
      <span className="text-on-surface-variant/40">{event.type}</span>
    </div>
  );
}

// ---------------------------------------------------------------------------
// TaskContainer — one task's events in a monitor-style container
// ---------------------------------------------------------------------------

interface TaskContainerProps {
  task: TaskGroup;
  globalExpanded: boolean;
  globalTruncate: boolean;
}

function TaskContainer({ task, globalExpanded, globalTruncate }: TaskContainerProps) {
  const [sortAsc, setSortAsc] = useState(true); // oldest first by default
  const [localExpanded, setLocalExpanded] = useState<Record<string, boolean | null>>({});

  const toggleEvent = useCallback((id: string) => {
    setLocalExpanded((prev) => {
      const current = prev[id] ?? null;
      const effective = current ?? globalExpanded;
      return { ...prev, [id]: !effective };
    });
  }, [globalExpanded]);

  // All events except task lifecycle (shown in header) and usage (hidden like monitor tab)
  const events = useMemo(() => {
    return task.events.filter(
      (e) => e.type !== 'task.started' && e.type !== 'task.completed' && e.type !== 'task.failed' && e.type !== 'stream.usage'
    );
  }, [task.events]);

  const sorted = useMemo(() => {
    return sortAsc ? events : [...events].reverse();
  }, [events, sortAsc]);

  const statusLabel = task.status === 'running' ? 'running' : task.status === 'completed' ? 'completed' : 'failed';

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
            task.status === 'running' ? 'text-primary/60' : task.status === 'completed' ? 'text-on-surface-variant/30' : 'text-error/60'
          }`}>
            {statusLabel}
          </span>
          {task.status === 'running' && (
            <span className="w-1.5 h-1.5 rounded-full bg-primary animate-pulse" />
          )}
          {/* Sort toggle */}
          <button
            onClick={() => setSortAsc((v) => !v)}
            className="text-on-surface-variant/30 hover:text-on-surface-variant transition-colors select-none p-0.5"
            aria-label={sortAsc ? 'Sort newest first' : 'Sort oldest first'}
            title={sortAsc ? 'Oldest first' : 'Newest first'}
          >
            <svg width="10" height="10" viewBox="0 0 12 12" fill="none" className={`transition-transform duration-200 ${sortAsc ? '' : 'rotate-180'}`}>
              <path d="M6 2v8M6 2L3 5M6 2l3 3" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
          </button>
        </div>
        <span className="text-[10px] font-mono text-on-surface-variant/30">
          {events.length} event{events.length !== 1 ? 's' : ''}
        </span>
      </div>

      {/* Events — exact same scroll container + spacing as monitor tab */}
      <div className="max-h-[calc(100vh-20rem)] overflow-y-auto p-2 font-mono text-xs">
        {sorted.length === 0 ? (
          <div className="text-on-surface-variant/20 text-center py-12 text-xs uppercase tracking-widest">
            {task.status === 'running' ? 'Waiting for events...' : 'No stream events yet'}
          </div>
        ) : (
          <div className="space-y-0.5">
            {sorted.map((evt) => {
              const localState = localExpanded[evt.id] ?? null;
              const effective = !globalTruncate ? true : (localState ?? globalExpanded);
              const p = (evt.payload ?? {}) as Record<string, unknown>;

              // Determine if this event can expand
              let canExpand = false;
              if (evt.type === 'stream.text') {
                canExpand = shouldTruncate(String(p.text ?? ''));
              } else if (evt.type === 'stream.thinking') {
                canExpand = shouldTruncate(String(p.text ?? ''));
              } else if (evt.type === 'stream.tool_use') {
                const { detail } = toolDisplay(p);
                canExpand = detail.length > 0;
              } else if (evt.type === 'stream.tool_result') {
                canExpand = shouldTruncate(String(p.result ?? p.output ?? p.text ?? ''));
              }

              return (
                <ConversationLine
                  key={evt.id}
                  event={evt}
                  expanded={effective}
                  onToggle={() => toggleEvent(evt.id)}
                  canExpand={canExpand}
                />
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
}

export function ConversationView({ eventList, taskGroups, isLive }: ConversationViewProps) {
  const [globalExpanded, setGlobalExpanded] = useState(false);
  const [globalTruncate, setGlobalTruncate] = useState(true);
  const [taskFilter, setTaskFilter] = useState<string>('all');

  // Preserve scroll position when new events arrive — do NOT auto-scroll
  const scrollRef = useRef<HTMLDivElement>(null);
  const prevEventCount = useRef(eventList.length);
  const savedScroll = useRef<number | null>(null);

  useEffect(() => {
    if (eventList.length !== prevEventCount.current && scrollRef.current) {
      const el = scrollRef.current;
      const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
      if (!atBottom) {
        savedScroll.current = el.scrollTop;
      }
      prevEventCount.current = eventList.length;
    }
  }, [eventList.length]);

  useEffect(() => {
    if (savedScroll.current !== null && scrollRef.current) {
      scrollRef.current.scrollTop = savedScroll.current;
      savedScroll.current = null;
    }
  });

  // Filter tasks
  const displayTasks = useMemo(() => {
    if (taskFilter === 'all') return [...taskGroups.tasks].reverse();
    const task = taskGroups.tasks.find((t) => t.id === taskFilter);
    return task ? [task] : [];
  }, [taskGroups.tasks, taskFilter]);

  return (
    <div className="flex-1">
      {/* Controls — matches monitor tab header pattern */}
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-3">
          <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
            Conversation
          </span>

          {/* Task filter — same pattern as monitor tab */}
          {taskGroups.tasks.length > 0 && taskGroups.tasks.length <= 20 && (
            <div className="flex items-center gap-1 bg-surface-dim rounded p-0.5">
              <button
                onClick={() => setTaskFilter('all')}
                className={`px-2 py-0.5 text-[10px] font-mono rounded transition-all ${
                  taskFilter === 'all' ? 'bg-surface-container-high text-on-surface' : 'text-on-surface-variant/40 hover:text-on-surface-variant'
                }`}
              >All</button>
              {[...taskGroups.tasks].reverse().map((t) => (
                <button
                  key={t.id}
                  onClick={() => setTaskFilter(t.id)}
                  className={`px-2 py-0.5 text-[10px] font-mono rounded transition-all ${
                    taskFilter === t.id ? 'bg-surface-container-high text-on-surface' : 'text-on-surface-variant/40 hover:text-on-surface-variant'
                  }`}
                >#{t.iteration}</button>
              ))}
            </div>
          )}
          {taskGroups.tasks.length > 20 && (
            <select
              value={taskFilter}
              onChange={(e) => setTaskFilter(e.target.value)}
              className="bg-surface-container-high border border-outline-variant/20 rounded px-2 py-0.5 text-[10px] font-mono text-on-surface focus:outline-none focus:ring-1 focus:ring-primary"
            >
              <option value="all">All tasks</option>
              {[...taskGroups.tasks].reverse().map((t) => (
                <option key={t.id} value={t.id}>#{t.iteration} — {t.title.slice(0, 50)}</option>
              ))}
            </select>
          )}
        </div>

        <div className="flex items-center gap-3">
          {/* Global toggles */}
          <button
            onClick={() => setGlobalTruncate((v) => !v)}
            className="text-[10px] font-mono text-on-surface-variant/30 hover:text-on-surface-variant transition-colors select-none"
            title={globalTruncate ? 'Show full content' : 'Truncate content'}
          >
            {globalTruncate ? 'untruncate' : 'truncate'}
          </button>
          <button
            onClick={() => setGlobalExpanded((v) => !v)}
            className="text-[10px] font-mono text-on-surface-variant/30 hover:text-on-surface-variant transition-colors select-none"
          >
            {globalExpanded ? 'collapse' : 'expand'}
          </button>

          {isLive && (
            <span className="flex items-center gap-1.5 text-[10px] font-mono text-primary">
              <span className="w-1.5 h-1.5 rounded-full bg-primary animate-pulse" />
              LIVE
            </span>
          )}
        </div>
      </div>

      {/* Task containers */}
      <div ref={scrollRef} className="space-y-3">
        {displayTasks.length === 0 && taskGroups.tasks.length === 0 ? (
          <div className="bg-surface-dim border border-outline-variant/15 rounded-lg overflow-hidden">
            <div className="max-h-[calc(100vh-20rem)] overflow-y-auto p-2 font-mono text-xs">
              <div className="text-on-surface-variant/20 text-center py-12 text-xs uppercase tracking-widest">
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
              globalTruncate={globalTruncate}
            />
          ))
        )}
      </div>
    </div>
  );
}
