import { memo, useState } from 'react';
import type { DiscoveredLoop } from '../../types/events';
import { api } from '../../api/rest';

export const DiscoveredCard = memo(function DiscoveredCard({ loop, index = 0 }: { loop: DiscoveredLoop; index?: number }) {
  const [starting, setStarting] = useState(false);
  const taskFileName = loop.taskFile.split('/').pop() ?? loop.taskFile;
  const progress = loop.tasksTotal > 0 ? Math.round((loop.tasksDone / loop.tasksTotal) * 100) : 0;
  const staggerClass = `stagger-${Math.min(index + 1, 8)}`;

  const handleStart = async (e: React.MouseEvent) => {
    e.stopPropagation();
    setStarting(true);
    try {
      await api.startLoop(loop.projectDir, loop.taskFile);
    } catch {
      // TODO: surface error
    } finally {
      setStarting(false);
    }
  };

  // Don't show if there's an active loop for this file
  if (loop.activeLoopID) return null;

  // Don't show if all tasks are done and no new tasks
  if (loop.tasksRemaining === 0 && !loop.hasNewTasks) return null;

  return (
    <div
      className={`gradient-border-card rounded-md p-5 animate-entrance ${staggerClass}`}
    >
      <div className="flex justify-between items-start mb-4">
        <div className="min-w-0">
          <h3 className="text-on-surface font-semibold text-sm tracking-tight truncate" title={loop.projectName}>
            {loop.projectName}
          </h3>
          <p className="text-[10px] font-mono text-on-surface-variant mt-0.5 truncate" title={loop.taskFile}>
            {taskFileName}
          </p>
        </div>
        <div className="flex items-center gap-1.5">
          {loop.hasNewTasks && (
            <span className="px-1.5 py-0.5 text-[10px] font-mono uppercase tracking-wider bg-primary/10 text-primary rounded-sm">
              New tasks
            </span>
          )}
          <span className="px-1.5 py-0.5 text-[10px] font-mono uppercase tracking-wider bg-surface-container-highest text-on-surface-variant rounded-sm">
            Ready
          </span>
        </div>
      </div>

      <div className="space-y-3">
        <div>
          <div className="flex justify-between text-[10px] mb-1.5">
            <span className="text-on-surface-variant font-mono uppercase tracking-widest">
              Tasks
            </span>
            <span className="text-on-surface font-bold tabular-nums">{progress}%</span>
          </div>
          <div className="w-full bg-surface-container-highest h-1 rounded-sm overflow-hidden">
            <div
              className="h-full bg-on-surface-variant/30 transition-transform duration-500 origin-left"
              style={{ transform: `scaleX(${progress / 100})` }}
            />
          </div>
        </div>

        <div className="flex justify-between items-center text-[10px] font-mono text-on-surface-variant border-t border-outline-variant/10 pt-3">
          <span className="tabular-nums">
            {loop.tasksDone}/{loop.tasksTotal} tasks ({loop.tasksRemaining} remaining)
          </span>
          <button
            onClick={handleStart}
            disabled={starting}
            className="flex items-center gap-1 px-3 py-1.5 bg-tertiary-fixed text-on-tertiary-fixed text-[10px] font-bold uppercase tracking-wider rounded-sm hover:opacity-90 transition-opacity disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            <span className="material-symbols-outlined text-sm" aria-hidden="true">
              {starting ? 'hourglass_empty' : 'play_arrow'}
            </span>
            {loop.hasNewTasks ? 'Resume' : 'Start'}
          </button>
        </div>
      </div>
    </div>
  );
});
