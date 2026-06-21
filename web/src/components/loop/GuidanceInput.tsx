import { useState, useMemo } from 'react';
import { api } from '../../api/rest';
import { toast } from '../../stores/toastStore';
import type { YaraEvent, HumanGuidancePayload } from '../../types/events';
import { eventPayload } from '../../types/events';

interface Props {
  loopId: string;
  events: YaraEvent[];
  loopState?: string;
}

export function GuidanceInput({ loopId, events, loopState }: Props) {
  const [text, setText] = useState('');
  const [sending, setSending] = useState(false);

  // Only show for active loops.
  const isActive =
    loopState === 'running' || loopState === 'paused' || loopState === 'waiting_human';

  // Show guidance history from events.
  const guidanceEvents = useMemo(() => events.filter((e) => e.type === 'human.guidance'), [events]);

  const handleSend = async () => {
    if (!text.trim()) return;
    setSending(true);
    try {
      await api.sendMessage(loopId, text.trim());
      setText('');
      toast.success('Guidance sent');
    } catch {
      toast.error('Failed to send guidance');
    } finally {
      setSending(false);
    }
  };

  if (!isActive) return null;

  return (
    <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg overflow-hidden">
      <div className="flex items-center justify-between px-4 py-2 border-b border-outline-variant/10">
        <div className="flex items-center gap-2">
          <span
            className="material-symbols-outlined text-on-surface-variant/50 text-sm"
            aria-hidden="true"
          >
            chat
          </span>
          <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">
            Guidance
          </span>
        </div>
        {guidanceEvents.length > 0 && (
          <span className="text-[10px] font-mono text-on-surface-variant/50">
            {guidanceEvents.length} sent
          </span>
        )}
      </div>

      {/* Guidance history (last 5) */}
      {guidanceEvents.length > 0 && (
        <div className="px-4 py-2 space-y-1 max-h-28 overflow-y-auto border-b border-outline-variant/5">
          {guidanceEvents.slice(-5).map((evt) => {
            const p = eventPayload<HumanGuidancePayload>(evt);
            return (
              <div key={evt.id} className="flex gap-2 text-[10px] font-mono">
                <span className="text-on-surface-variant/50 shrink-0">
                  {new Date(evt.timestamp).toLocaleTimeString('en-US', {
                    hour12: false,
                    hour: '2-digit',
                    minute: '2-digit',
                  })}
                </span>
                <span className="text-on-surface-variant/50">{p.source ?? 'user'}:</span>
                <span className="text-on-surface-variant truncate">{p.text}</span>
              </div>
            );
          })}
        </div>
      )}

      {/* Input */}
      <div className="flex gap-2 px-3 py-2">
        <input
          type="text"
          value={text}
          aria-label="Send guidance to loop"
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && text.trim()) {
              handleSend();
            }
          }}
          placeholder="Send guidance to the loop..."
          disabled={sending}
          className="flex-1 px-2.5 py-1.5 text-xs bg-surface-dim border border-outline-variant/15 rounded focus:outline-none focus:ring-1 focus:ring-primary disabled:opacity-50 text-on-surface placeholder:text-on-surface-variant/40"
        />
        <button
          onClick={handleSend}
          disabled={sending || !text.trim()}
          className="px-3 py-1.5 text-xs font-medium text-primary border border-outline-variant/20 rounded hover:bg-surface-container-high transition-colors disabled:opacity-50"
        >
          Send
        </button>
      </div>
    </div>
  );
}
