import { useState, useEffect, useRef } from 'react';
import { api } from '../../api/rest';
import { toast } from '../../stores/toastStore';
import type { YaraEvent, HumanQuestionPayload, HumanResponsePayload } from '../../types/events';
import { eventPayload } from '../../types/events';

const urgencyStyles: Record<string, { bg: string; text: string; label: string }> = {
  critical: { bg: 'bg-error/15', text: 'text-error', label: 'CRITICAL' },
  high: { bg: 'bg-warning/15', text: 'text-warning', label: 'HIGH' },
  normal: { bg: 'bg-primary/15', text: 'text-primary', label: 'NORMAL' },
  low: { bg: 'bg-success/15', text: 'text-success', label: 'LOW' },
};

interface Props {
  events: YaraEvent[];
}

export function HumanInteractionPanel({ events }: Props) {
  const [response, setResponse] = useState('');
  const [sending, setSending] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  // Find the most recent unanswered question.
  const questionEvent = [...events].reverse().find((e) => e.type === 'human.question');
  const responseEvents = events.filter((e) => e.type === 'human.response');
  const timeoutEvents = events.filter((e) => e.type === 'human.timeout');

  // Check if the current question has been answered or timed out.
  const question = questionEvent ? (questionEvent.payload as HumanQuestionPayload) : null;
  const isAnswered = question
    ? responseEvents.some(
        (e) => eventPayload<HumanResponsePayload>(e).questionId === question.questionId,
      ) ||
      timeoutEvents.some(
        (e) => eventPayload<HumanResponsePayload>(e).questionId === question.questionId,
      )
    : true;

  const activeQuestion = question && !isAnswered ? question : null;

  // Countdown timer.
  const [remaining, setRemaining] = useState<number | null>(null);
  useEffect(() => {
    if (!activeQuestion?.timeout || !questionEvent) {
      // Intentional reset when no active/timed question — clears any stale countdown.
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setRemaining(null);
      return;
    }
    const askedAt = new Date(questionEvent.timestamp).getTime();
    const timeoutMs = activeQuestion.timeout * 1000;
    const update = () => {
      const left = Math.max(0, timeoutMs - (Date.now() - askedAt));
      setRemaining(Math.ceil(left / 1000));
    };
    update();
    const interval = setInterval(update, 1000);
    return () => clearInterval(interval);
  }, [activeQuestion, questionEvent]);

  useEffect(() => {
    if (activeQuestion) {
      inputRef.current?.focus();
    }
    // Re-focus only when the question identity changes, not on every render that
    // produces a new activeQuestion object — keying on questionId is intentional.
    // eslint-disable-next-line react-hooks/exhaustive-deps -- focus is keyed on questionId, not object identity
  }, [activeQuestion?.questionId]);

  if (!activeQuestion) return null;

  const urgency = urgencyStyles[activeQuestion.urgency ?? 'normal'] ?? urgencyStyles.normal;

  const handleAnswer = async (text: string, decision?: string) => {
    if (!text.trim()) return;
    setSending(true);
    try {
      await api.answerQuestion(activeQuestion.questionId, text, decision);
      setResponse('');
    } catch {
      toast.error('Failed to send response');
    } finally {
      setSending(false);
    }
  };

  const handleOptionClick = (option: string) => {
    const decision =
      option.toLowerCase() === 'approve'
        ? 'approve'
        : option.toLowerCase() === 'reject'
          ? 'reject'
          : 'freeform';
    handleAnswer(option, decision);
  };

  return (
    <div
      className={`bg-surface-container-lowest border-2 border-warning/30 rounded-lg overflow-hidden animate-entrance ${urgency.bg}`}
    >
      {/* Header */}
      <div className="flex items-center justify-between px-4 py-2.5 border-b border-warning/20">
        <div className="flex items-center gap-2">
          <span className="material-symbols-outlined text-warning text-sm" aria-hidden="true">
            help
          </span>
          <span className="text-xs font-bold font-mono uppercase tracking-wider text-warning">
            Human Input Required
          </span>
        </div>
        <div className="flex items-center gap-2">
          <span
            className={`px-1.5 py-0.5 text-[9px] font-bold font-mono uppercase rounded ${urgency.bg} ${urgency.text}`}
          >
            {urgency.label}
          </span>
          {remaining !== null && remaining > 0 && (
            <span className="text-[10px] font-mono text-on-surface-variant/60 tabular-nums">
              {Math.floor(remaining / 60)}:{String(remaining % 60).padStart(2, '0')}
            </span>
          )}
        </div>
      </div>

      {/* Question body */}
      <div className="px-4 py-3">
        {activeQuestion.taskTitle && (
          <div className="text-[10px] font-mono text-on-surface-variant/50 mb-1.5">
            Task: {activeQuestion.taskTitle}
          </div>
        )}
        <p className="text-sm text-on-surface leading-relaxed mb-3">{activeQuestion.question}</p>

        {/* Context info */}
        {activeQuestion.context && Object.keys(activeQuestion.context).length > 0 && (
          <div className="bg-surface-dim rounded px-3 py-2 mb-3">
            {Object.entries(activeQuestion.context).map(([key, value]) => (
              <div key={key} className="flex gap-2 text-[10px] font-mono">
                <span className="text-on-surface-variant/50">{key}:</span>
                <span className="text-on-surface-variant">{value}</span>
              </div>
            ))}
          </div>
        )}

        {/* Option buttons */}
        {activeQuestion.options && activeQuestion.options.length > 0 ? (
          <div className="flex flex-wrap gap-2 mb-3">
            {activeQuestion.options.map((opt) => (
              <button
                key={opt}
                onClick={() => handleOptionClick(opt)}
                disabled={sending}
                className="px-3 py-1.5 text-xs font-medium border border-outline-variant/30 rounded hover:bg-surface-container-high transition-colors disabled:opacity-50"
              >
                {opt}
              </button>
            ))}
          </div>
        ) : (
          /* Default approve/reject buttons */
          <div className="flex gap-2 mb-3">
            <button
              onClick={() => handleAnswer('approve', 'approve')}
              disabled={sending}
              className="px-3 py-1.5 text-xs font-medium bg-success/15 text-success border border-success/30 rounded hover:bg-success/25 transition-colors disabled:opacity-50"
            >
              Approve
            </button>
            <button
              onClick={() => handleAnswer('reject', 'reject')}
              disabled={sending}
              className="px-3 py-1.5 text-xs font-medium bg-error/15 text-error border border-error/30 rounded hover:bg-error/25 transition-colors disabled:opacity-50"
            >
              Reject
            </button>
          </div>
        )}

        {/* Free-text response */}
        <div className="flex gap-2">
          <input
            ref={inputRef}
            type="text"
            value={response}
            aria-label="Respond to agent question"
            onChange={(e) => setResponse(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && response.trim()) {
                handleAnswer(response);
              }
            }}
            placeholder="Type a response..."
            disabled={sending}
            className="flex-1 px-3 py-1.5 text-xs bg-surface-dim border border-outline-variant/20 rounded focus:outline-none focus:ring-1 focus:ring-warning disabled:opacity-50 text-on-surface placeholder:text-on-surface-variant/50"
          />
          <button
            onClick={() => handleAnswer(response)}
            disabled={sending || !response.trim()}
            className="px-3 py-1.5 text-xs font-medium bg-warning/15 text-warning border border-warning/30 rounded hover:bg-warning/25 transition-colors disabled:opacity-50"
          >
            {sending ? 'Sending...' : 'Send'}
          </button>
        </div>
      </div>
    </div>
  );
}
