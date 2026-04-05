import { memo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import type { LoopSummary } from '../../types/events';
import { StatusBadge } from '../shared/StatusBadge';
import { ConfirmDialog } from '../shared/ConfirmDialog';
import { useLoopStore } from '../../stores/loopStore';
import { api } from '../../api/rest';

export const LoopCard = memo(function LoopCard({ loop, index = 0 }: { loop: LoopSummary; index?: number }) {
  const navigate = useNavigate();
  const [confirmStop, setConfirmStop] = useState(false);
  const [confirmTerminate, setConfirmTerminate] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [terminating, setTerminating] = useState(false);
  const [continuing, setContinuing] = useState(false);
  const progress = loop.tasksTotal > 0 ? Math.round((loop.tasksDone / loop.tasksTotal) * 100) : 0;

  const isDisconnected = !!loop.disconnectedAt;
  const isActive = !isDisconnected && (loop.state === 'running' || loop.state === 'paused' || loop.state === 'waiting_human');
  const isFinished = !isActive;
  const fileDeleted = loop.fileState === 'deleted';
  const fileExists = loop.taskFile && loop.fileState === 'exists';
  const canDismiss = isFinished && !fileExists;
  const canContinue = isFinished && fileExists;

  const handlePause = (e: React.MouseEvent | React.KeyboardEvent) => {
    e.stopPropagation();
    api.pauseLoop(loop.id);
  };

  const handleResume = (e: React.MouseEvent | React.KeyboardEvent) => {
    e.stopPropagation();
    api.resumeLoop(loop.id);
  };

  const handleStopClick = (e: React.MouseEvent | React.KeyboardEvent) => {
    e.stopPropagation();
    setConfirmStop(true);
  };

  const handleStopConfirm = async () => {
    setStopping(true);
    try { await api.stopLoop(loop.id); } finally { setStopping(false); setConfirmStop(false); }
  };

  const handleTerminateClick = (e: React.MouseEvent | React.KeyboardEvent) => {
    e.stopPropagation();
    setConfirmTerminate(true);
  };

  const handleTerminateConfirm = async () => {
    setTerminating(true);
    try { await api.terminateLoop(loop.id); } finally { setTerminating(false); setConfirmTerminate(false); }
  };

  const handleContinue = async (e: React.MouseEvent | React.KeyboardEvent) => {
    e.stopPropagation();
    setContinuing(true);
    try { await api.continueLoop(loop.id); } finally { setContinuing(false); }
  };

  const removeLoop = useLoopStore((s) => s.removeLoop);

  const handleDismiss = (e: React.MouseEvent | React.KeyboardEvent) => {
    e.stopPropagation();
    api.deleteLoop(loop.id).catch(() => {});
    removeLoop(loop.id);
  };

  const handleCardKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      navigate(`/loops/${loop.id}`);
    }
  };

  const staggerClass = `stagger-${Math.min(index + 1, 8)}`;

  return (
    <div
      role="button"
      tabIndex={0}
      onClick={() => navigate(`/loops/${loop.id}`)}
      onKeyDown={handleCardKeyDown}
      aria-label={`${loop.projectName} — ${loop.state}, ${progress}% complete`}
      className={`gradient-border-card rounded-md p-5 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary group animate-entrance ${staggerClass}`}
    >
      <div className="flex justify-between items-start mb-4">
        <div className="min-w-0">
          <h3 className="text-on-surface font-semibold text-sm tracking-tight group-hover:text-primary transition-colors truncate" title={loop.projectName}>
            {loop.projectName}
          </h3>
          <p className="text-[10px] font-mono text-on-surface-variant mt-0.5">
            ID: {loop.id.slice(0, 12)}
          </p>
        </div>
        <div className="flex items-center gap-1.5">
          {fileDeleted && (
            <span className="px-1.5 py-0.5 text-[10px] font-mono uppercase tracking-wider bg-error/10 text-error rounded-sm">
              Deleted
            </span>
          )}
          <StatusBadge state={loop.state} />
        </div>
      </div>

      <div className="space-y-3">
        <div>
          <div className="flex justify-between text-[10px] mb-1.5">
            <span className="text-on-surface-variant font-mono uppercase tracking-widest">
              {loop.mode === 'parallel' ? 'Parallel' : 'Sequential'}
            </span>
            <span className="text-on-surface font-bold tabular-nums">{progress}%</span>
          </div>
          <div className="w-full bg-surface-container-highest h-1 rounded-sm overflow-hidden">
            <div
              className={`h-full transition-transform duration-500 origin-left ${
                loop.state === 'running' ? 'gradient-progress' : 'bg-on-surface-variant/30'
              }`}
              style={{ transform: `scaleX(${progress / 100})` }}
            />
          </div>
        </div>

        <div className="flex justify-between items-center text-[10px] font-mono text-on-surface-variant border-t border-outline-variant/10 pt-3">
          <span className="flex items-center gap-1">
            <span className="material-symbols-outlined text-xs" aria-hidden="true">smart_toy</span>
            {loop.engine}
          </span>
          <span className="tabular-nums">
            {loop.tasksDone}/{loop.tasksTotal} tasks
          </span>
          {loop.costUSD > 0 && (
            <span className="tabular-nums text-primary" title="Estimated session cost">
              ${loop.costUSD < 0.01 ? loop.costUSD.toFixed(4) : loop.costUSD.toFixed(2)}
            </span>
          )}
          <div className="flex gap-1">
            {/* Pause (running only) */}
            {loop.state === 'running' && (
              <button
                onClick={handlePause}
                onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handlePause(e); } }}
                aria-label={`Pause ${loop.projectName}`}
                className="min-w-[44px] min-h-[44px] flex items-center justify-center hover:bg-surface-container-highest rounded text-on-surface transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">pause</span>
              </button>
            )}
            {/* Resume (paused only) */}
            {loop.state === 'paused' && (
              <button
                onClick={handleResume}
                onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleResume(e); } }}
                aria-label={`Resume ${loop.projectName}`}
                className="min-w-[44px] min-h-[44px] flex items-center justify-center hover:bg-surface-container-highest rounded text-primary transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">play_arrow</span>
              </button>
            )}
            {/* Stop — graceful, after current task (active loops) */}
            {isActive && (
              <button
                onClick={handleStopClick}
                onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleStopClick(e); } }}
                aria-label={`Stop ${loop.projectName}`}
                className="min-w-[44px] min-h-[44px] flex items-center justify-center hover:bg-surface-container-highest rounded text-on-surface-variant transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                title="Stop after current task"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">stop</span>
              </button>
            )}
            {/* Terminate — force kill now (active loops) */}
            {isActive && (
              <button
                onClick={handleTerminateClick}
                onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleTerminateClick(e); } }}
                aria-label={`Terminate ${loop.projectName}`}
                className="min-w-[44px] min-h-[44px] flex items-center justify-center hover:bg-surface-container-highest rounded text-error transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                title="Terminate immediately"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">cancel</span>
              </button>
            )}
            {/* Continue — restart a stopped/completed loop */}
            {canContinue && (
              <button
                onClick={handleContinue}
                onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleContinue(e); } }}
                disabled={continuing}
                aria-label={`Continue ${loop.projectName}`}
                className="min-w-[44px] min-h-[44px] flex items-center justify-center hover:bg-surface-container-highest rounded text-primary transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-50"
                title="Continue loop"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">
                  {continuing ? 'hourglass_empty' : 'replay'}
                </span>
              </button>
            )}
            {/* Dismiss — only when file is deleted */}
            {canDismiss && (
              <button
                onClick={handleDismiss}
                onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleDismiss(e); } }}
                aria-label={`Remove ${loop.projectName}`}
                className="min-w-[44px] min-h-[44px] flex items-center justify-center hover:bg-surface-container-highest rounded text-on-surface-variant transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                title="Remove permanently"
              >
                <span className="material-symbols-outlined text-sm" aria-hidden="true">close</span>
              </button>
            )}
          </div>
        </div>
      </div>
      <ConfirmDialog
        open={confirmStop}
        title="Stop loop?"
        description={`This will stop the loop for "${loop.projectName}". The current task will finish before stopping.`}
        confirmLabel="Stop"
        confirmVariant="danger"
        loading={stopping}
        onConfirm={handleStopConfirm}
        onCancel={() => setConfirmStop(false)}
      />
      <ConfirmDialog
        open={confirmTerminate}
        title="Terminate loop?"
        description={`This will immediately terminate the loop for "${loop.projectName}". The current task will be interrupted.`}
        confirmLabel="Terminate"
        confirmVariant="danger"
        loading={terminating}
        onConfirm={handleTerminateConfirm}
        onCancel={() => setConfirmTerminate(false)}
      />
    </div>
  );
});
