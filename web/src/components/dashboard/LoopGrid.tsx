import { memo } from 'react';
import { useShallow } from 'zustand/shallow';
import { useLoopStore } from '../../stores/loopStore';
import { useDiscoveredStore } from '../../stores/discoveredStore';
import { LoopCard } from './LoopCard';
import { DiscoveredCard } from './DiscoveredCard';

const STATE_ORDER: Record<string, number> = { running: 0, waiting_human: 1, paused: 2, stopped: 3, failed: 4, completed: 5 };

export const LoopGrid = memo(function LoopGrid() {
  const loops = useLoopStore(useShallow((s) => Object.values(s.loops)
    .sort((a, b) => {
      const sa = STATE_ORDER[a.state] ?? 6;
      const sb = STATE_ORDER[b.state] ?? 6;
      if (sa !== sb) return sa - sb;
      return b.id.localeCompare(a.id);
    })
  ));

  const discovered = useDiscoveredStore(useShallow((s) => s.discovered));

  // Filter discovered to only show ones without an active loop and with remaining tasks
  const activeTaskFiles = new Set(
    loops
      .filter((l) => l.state === 'running' || l.state === 'paused' || l.state === 'waiting_human')
      .map((l) => l.taskFile)
      .filter(Boolean)
  );
  const pendingDiscovered = discovered.filter(
    (d) => !d.activeLoopID && !activeTaskFiles.has(d.taskFile) && (d.tasksRemaining > 0 || d.hasNewTasks)
  );

  const hasContent = loops.length > 0 || pendingDiscovered.length > 0;

  if (!hasContent) {
    return (
      <div className="flex flex-col items-center justify-center min-h-[400px] text-on-surface-variant animate-entrance">
        <div className="relative mb-6">
          <span className="material-symbols-outlined text-5xl opacity-20" aria-hidden="true">sync</span>
          <span className="absolute inset-0 material-symbols-outlined text-5xl opacity-5 animate-ping" aria-hidden="true">sync</span>
        </div>
        <p className="text-sm font-mono uppercase tracking-widest opacity-40">No active loops</p>
        <p className="text-xs mt-2 opacity-25">Add task files to .yara/tasks/ in a tracked project</p>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Discovered loops ready to start */}
      {pendingDiscovered.length > 0 && (
        <div>
          <h2 className="text-[11px] font-mono uppercase tracking-widest text-on-surface-variant mb-3">
            Available
          </h2>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
            {pendingDiscovered.map((d, i) => (
              <DiscoveredCard key={`${d.projectDir}::${d.taskFile}`} loop={d} index={i} />
            ))}
          </div>
        </div>
      )}

      {/* Active and historical loops */}
      {loops.length > 0 && (
        <div>
          {pendingDiscovered.length > 0 && (
            <h2 className="text-[11px] font-mono uppercase tracking-widest text-on-surface-variant mb-3">
              Loops
            </h2>
          )}
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
            {loops.map((loop, i) => (
              <LoopCard key={loop.id} loop={loop} index={i} />
            ))}
          </div>
        </div>
      )}
    </div>
  );
});
