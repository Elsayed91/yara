import { useState } from 'react';
import { ConfirmDialog } from '../shared/ConfirmDialog';

interface ResolutionPanelProps {
  riskLevel?: string;
  onResolveAI: () => Promise<void>;
  onKeepOurs: () => Promise<void>;
  onAcceptTheirs: () => Promise<void>;
  onAbort: () => Promise<void>;
}

export function ResolutionPanel({
  riskLevel = 'LOW',
  onResolveAI,
  onKeepOurs,
  onAcceptTheirs,
  onAbort,
}: ResolutionPanelProps) {
  const [loading, setLoading] = useState<string | null>(null);
  const [confirmAbort, setConfirmAbort] = useState(false);

  const handleAction = async (action: () => Promise<void>, label: string) => {
    setLoading(label);
    try {
      await action();
    } finally {
      setLoading(null);
    }
  };

  return (
    <>
      <div className="bg-surface-container-lowest p-5 rounded-lg border border-outline-variant/15 flex flex-col gap-6 sticky top-20">
        <div className="space-y-1">
          <h3 className="text-sm font-bold uppercase tracking-widest text-on-surface-variant">
            Resolution Hub
          </h3>
          <p className="text-xs text-outline">Choose a path to unblock the loop.</p>
        </div>

        <div className="space-y-3">
          {/* Resolve with AI */}
          <button
            onClick={() => handleAction(onResolveAI, 'ai')}
            disabled={!!loading}
            className="w-full flex items-center justify-between p-4 bg-primary-container text-on-primary-container rounded-md group hover:bg-primary-container/80 motion-safe:active:scale-[0.98] transition-all disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            <div className="flex flex-col items-start">
              <span className="font-bold">Resolve with AI</span>
              <span className="text-[10px] opacity-70">Autonomous merge resolution</span>
            </div>
            <span
              className="material-symbols-outlined motion-safe:animate-pulse"
              aria-hidden="true"
            >
              auto_awesome
            </span>
          </button>

          {/* Keep Current */}
          <button
            onClick={() => handleAction(onKeepOurs, 'ours')}
            disabled={!!loading}
            className="w-full flex items-center justify-between p-3 bg-surface-container-lowest text-on-surface-variant rounded-md hover:text-on-surface transition-colors border border-outline-variant/15 text-xs font-medium disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            <span>Keep Current (Ours)</span>
            <span className="material-symbols-outlined text-sm" aria-hidden="true">
              keyboard_arrow_right
            </span>
          </button>

          {/* Accept Incoming */}
          <button
            onClick={() => handleAction(onAcceptTheirs, 'theirs')}
            disabled={!!loading}
            className="w-full flex items-center justify-between p-3 bg-surface-container-lowest text-on-surface-variant rounded-md hover:text-on-surface transition-colors border border-outline-variant/15 text-xs font-medium disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            <span>Accept Incoming (Theirs)</span>
            <span className="material-symbols-outlined text-sm" aria-hidden="true">
              keyboard_arrow_right
            </span>
          </button>
        </div>

        {/* Risk info */}
        <div className="pt-4 border-t border-outline-variant/10">
          <div className="flex items-center justify-between text-xs">
            <span className="text-outline">Risk Level</span>
            <span
              className={`font-mono ${riskLevel === 'HIGH' ? 'text-error' : 'text-on-surface-variant'}`}
            >
              {riskLevel}
            </span>
          </div>
        </div>

        {/* Abort */}
        <button
          onClick={() => setConfirmAbort(true)}
          disabled={!!loading}
          className="w-full flex items-center justify-center gap-2 px-4 py-2 border border-error-dim/40 text-error-dim rounded-md text-sm font-medium hover:bg-error-container/20 transition-colors disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        >
          <span className="material-symbols-outlined text-sm" aria-hidden="true">
            cancel
          </span>
          Abort Merge
        </button>
      </div>

      <ConfirmDialog
        open={confirmAbort}
        title="Abort Merge"
        description="This will cancel the merge attempt and leave the conflict unresolved. The loop will be unblocked but the branch will not be merged."
        confirmLabel="Abort Merge"
        confirmVariant="danger"
        onConfirm={() => {
          setConfirmAbort(false);
          handleAction(onAbort, 'abort');
        }}
        onCancel={() => setConfirmAbort(false)}
      />
    </>
  );
}
