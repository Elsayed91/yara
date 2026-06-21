import { useState, useMemo } from 'react';
import type { StreamUsagePayload } from '../../types/events';
import { eventPayload } from '../../types/events';
import { EventRow } from './EventRow';
import { StatusBadge } from '../shared/StatusBadge';
import { formatTokens } from '../../utils/format';
import type { TaskGroup } from './TaskCard.utils';

// Re-export the type for existing importers (e.g. ConversationView). This is a
// type-only re-export, so it is erased at build time and does not break
// react-refresh/only-export-components.
export type { TaskGroup, GroupingContext } from './TaskCard.utils';

const MAX_VISIBLE_EVENTS = 200;

export function TaskCard({
  task,
  defaultOpen,
  globalExpanded,
}: {
  task: TaskGroup;
  defaultOpen: boolean;
  globalExpanded: boolean;
}) {
  const [open, setOpen] = useState(defaultOpen);
  const [showAll, setShowAll] = useState(false);

  // Prefer task.completed token counts; fall back to summing stream.usage events.
  const totalTokens = useMemo(() => {
    const fromCompleted = task.inputTokens + task.outputTokens;
    if (fromCompleted > 0) return fromCompleted;
    let input = 0,
      output = 0;
    for (const e of task.events) {
      if (e.type === 'stream.usage') {
        const p = eventPayload<StreamUsagePayload>(e);
        input += p.inputTokens ?? 0;
        output += p.outputTokens ?? 0;
      }
    }
    return input + output;
  }, [task.inputTokens, task.outputTokens, task.events]);

  const streamEvents = useMemo(
    () =>
      task.events.filter(
        (e) => e.type !== 'task.started' && e.type !== 'task.completed' && e.type !== 'task.failed',
      ),
    [task.events],
  );

  const displayEvents = useMemo(
    () =>
      !showAll && streamEvents.length > MAX_VISIBLE_EVENTS
        ? streamEvents.slice(-MAX_VISIBLE_EVENTS)
        : streamEvents,
    [streamEvents, showAll],
  );
  const hiddenCount = streamEvents.length - displayEvents.length;

  return (
    <div className="ghost-border rounded-lg overflow-hidden bg-surface-container-lowest animate-entrance">
      {/* Task header — always visible */}
      <button
        onClick={() => setOpen(!open)}
        aria-expanded={open}
        aria-controls={`task-events-${task.id}`}
        className="w-full px-4 py-3 flex items-center gap-3 hover:bg-surface-container-low/50 transition-colors text-left"
      >
        {/* Expand chevron */}
        <span
          className={`material-symbols-outlined text-sm text-on-surface-variant transition-transform duration-200 ${open ? 'rotate-90' : ''}`}
          aria-hidden="true"
        >
          chevron_right
        </span>

        {/* Task number */}
        <span className="text-[10px] font-mono text-on-surface-variant bg-surface-container-high px-1.5 py-0.5 rounded shrink-0">
          #{task.iteration}
        </span>

        {/* Title */}
        <span className="text-sm font-medium text-on-surface truncate flex-1">{task.title}</span>

        {/* Status badge */}
        <StatusBadge state={task.status} />

        {/* Token count + cost */}
        {totalTokens > 0 && (
          <span className="text-[10px] font-mono text-on-surface-variant shrink-0 tabular-nums">
            {formatTokens(totalTokens)}
            {task.costUSD > 0 &&
              ` · $${task.costUSD < 0.01 ? task.costUSD.toFixed(4) : task.costUSD.toFixed(2)}`}
          </span>
        )}

        {/* Agent indicator for parallel */}
        {task.agentNum && (
          <span className="text-[10px] font-mono text-on-surface-variant shrink-0">
            Agent #{task.agentNum}
          </span>
        )}
      </button>

      {/* Task events — smooth expand/collapse via grid */}
      <div
        className="grid transition-[grid-template-rows,opacity] duration-300 ease-out"
        style={{
          gridTemplateRows: open ? '1fr' : '0fr',
          opacity: open ? 1 : 0,
        }}
      >
        <div className="overflow-hidden">
          <div
            id={`task-events-${task.id}`}
            className="border-t border-outline-variant/10 px-4 py-3 font-mono text-[0.8125rem] leading-relaxed space-y-0.5"
          >
            {displayEvents.length === 0 && hiddenCount === 0 ? (
              <div className="text-on-surface-variant/50 text-center py-4 text-xs uppercase tracking-widest">
                {task.status === 'running' ? 'Working...' : 'No detailed events captured'}
              </div>
            ) : (
              <>
                {hiddenCount > 0 && (
                  <button
                    onClick={() => setShowAll(true)}
                    className="w-full text-center py-2 text-[10px] font-mono text-on-surface-variant hover:text-primary transition-colors"
                  >
                    {hiddenCount} earlier events hidden — show all
                  </button>
                )}
                {displayEvents.map((evt) => (
                  <EventRow key={evt.id} event={evt} globalExpanded={globalExpanded} />
                ))}
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
