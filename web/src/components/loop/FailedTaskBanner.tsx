import { useState, useCallback } from 'react';

interface FailedTaskBannerProps {
  error?: string;
  retryable?: boolean;
  deferrals?: number;
  onRetry?: () => Promise<void>;
}

export function FailedTaskBanner({ error, retryable, deferrals, onRetry }: FailedTaskBannerProps) {
  const isTimeout = /exit code 124|timeout/i.test(error ?? '');
  const [retrying, setRetrying] = useState(false);

  const handleRetry = useCallback(async () => {
    if (!onRetry) return;
    setRetrying(true);
    try {
      await onRetry();
    } finally {
      setRetrying(false);
    }
  }, [onRetry]);

  return (
    <div className="flex items-center gap-2.5 px-5 py-2 border-t border-outline-variant/5">
      <span className="relative flex h-1.5 w-1.5 shrink-0">
        <span className="absolute inline-flex h-full w-full rounded-full bg-error/40 animate-ping" />
        <span className="relative inline-flex h-1.5 w-1.5 rounded-full bg-error/70" />
      </span>
      <p className="text-xs font-mono text-on-surface-variant/70 truncate flex-1" title={error}>
        {error}
      </p>
      {isTimeout && (
        <span className="text-[0.6875rem] font-mono uppercase tracking-widest text-error/40 shrink-0">
          timeout
        </span>
      )}
      <span className="text-[0.6875rem] font-mono uppercase tracking-widest text-on-surface-variant/30 shrink-0">
        {retryable ? 'retryable' : 'terminal'}
      </span>
      {(deferrals ?? 0) > 0 && (
        <span className="text-[0.6875rem] font-mono text-on-surface-variant/25 shrink-0">
          {deferrals}×
        </span>
      )}
      {onRetry && (
        <button
          onClick={handleRetry}
          disabled={retrying}
          title="Continue loop"
          className="w-6 h-6 flex items-center justify-center rounded-sm border border-outline-variant/20 text-on-surface-variant/40 hover:text-primary hover:border-primary/30 hover:bg-surface-bright/10 transition-all disabled:opacity-40 shrink-0"
        >
          <span className="material-symbols-outlined text-sm" aria-hidden="true">
            {retrying ? 'hourglass_empty' : 'replay'}
          </span>
        </button>
      )}
    </div>
  );
}
