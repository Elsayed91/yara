import { useState, useCallback } from 'react';
import { api } from '../../api/rest';
import { toast } from '../../stores/toastStore';

interface FailedTaskBannerProps {
  error?: string;
  retryable?: boolean;
  deferrals?: number;
  loopId: string;
  loopState?: string;
  taskFile?: string;
  fileState?: string;
}

function Tag({ text, bg, textColor }: { text: string; bg: string; textColor: string }) {
  return (
    <span className={`${bg} ${textColor} px-1.5 py-0.5 text-[9px] font-bold font-mono uppercase rounded tracking-tight`}>
      {text}
    </span>
  );
}

export function FailedTaskBanner({ error, retryable, deferrals, loopId, loopState, taskFile, fileState }: FailedTaskBannerProps) {
  const [continuing, setContinuing] = useState(false);
  const [message, setMessage] = useState('');
  const [sending, setSending] = useState(false);

  const isTimeout = /exit code 124|timeout/i.test(error ?? '');
  const canContinue = (loopState === 'completed' || loopState === 'stopped' || loopState === 'paused')
    && !!taskFile && fileState === 'exists';
  const canSendMessage = loopState === 'running' || loopState === 'paused' || loopState === 'waiting_human';

  const handleContinue = useCallback(async () => {
    setContinuing(true);
    try {
      await api.continueLoop(loopId);
      toast.success('Loop continued');
    } catch {
      toast.error('Failed to continue loop');
    } finally {
      setContinuing(false);
    }
  }, [loopId]);

  const handleSend = useCallback(async (e: React.FormEvent) => {
    e.preventDefault();
    if (!message.trim()) return;
    setSending(true);
    try {
      await api.sendMessage(loopId, message.trim());
      toast.success('Message sent');
      setMessage('');
    } catch {
      toast.error('Failed to send message');
    } finally {
      setSending(false);
    }
  }, [loopId, message]);

  return (
    <div className="bg-error/5 border-l-2 border-error/30 px-4 py-2.5">
      {/* Row 1: Error message + tags */}
      <div className="flex items-start gap-2">
        <span className="material-symbols-outlined text-error text-sm shrink-0 mt-0.5" aria-hidden="true">error_outline</span>
        <div className="flex-1 min-w-0">
          <p className="text-error-dim text-xs font-mono break-all line-clamp-3" title={error}>
            {error}
          </p>
          <div className="flex items-center gap-2 mt-1">
            {isTimeout && <Tag text="TIMEOUT" bg="bg-error/15" textColor="text-error" />}
            {retryable ? (
              <Tag text="RETRYABLE" bg="bg-warning/15" textColor="text-warning" />
            ) : (
              <Tag text="NON-RETRYABLE" bg="bg-surface-container-highest" textColor="text-on-surface-variant" />
            )}
            {(deferrals ?? 0) > 0 && (
              <span className="text-[10px] font-mono text-on-surface-variant/50">deferred {deferrals}x</span>
            )}
          </div>
        </div>
      </div>

      {/* Row 2: Action buttons */}
      {(canContinue || canSendMessage) && (
        <div className="flex items-center gap-2 mt-2 pt-2 border-t border-error/10">
          {canContinue && (
            <button
              onClick={handleContinue}
              disabled={continuing}
              className="px-3 py-1.5 text-xs font-medium text-primary border border-primary/20 rounded hover:bg-primary/10 transition-colors disabled:opacity-50 flex items-center gap-1.5 shrink-0"
            >
              <span className="material-symbols-outlined text-xs" aria-hidden="true">
                {continuing ? 'hourglass_empty' : 'replay'}
              </span>
              Continue Loop
            </button>
          )}
          {canSendMessage && (
            <form onSubmit={handleSend} className="flex-1 flex gap-2">
              <input
                value={message}
                onChange={(e) => setMessage(e.target.value)}
                placeholder="Send guidance..."
                className="flex-1 px-2.5 py-1.5 text-xs bg-surface-dim border border-outline-variant/15 rounded focus:outline-none focus:ring-1 focus:ring-primary text-on-surface placeholder:text-on-surface-variant/40"
              />
              <button
                type="submit"
                disabled={!message.trim() || sending}
                className="px-3 py-1.5 text-xs font-medium text-primary border border-outline-variant/20 rounded hover:bg-surface-container-high transition-colors disabled:opacity-50 shrink-0"
              >
                Send
              </button>
            </form>
          )}
        </div>
      )}
    </div>
  );
}
