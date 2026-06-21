const stateStyles: Record<string, { bg: string; text: string; dot?: string; glow?: string }> = {
  running: {
    bg: 'bg-primary/15',
    text: 'text-primary',
    dot: 'bg-primary motion-safe:animate-pulse',
    glow: 'shadow-[0_0_12px_4px] shadow-primary/40 ring-1 ring-primary/30',
  },
  paused: {
    bg: 'bg-secondary-container',
    text: 'text-on-secondary-container',
    dot: 'bg-secondary',
  },
  stopped: { bg: 'bg-surface-container-highest', text: 'text-on-surface-variant' },
  completed: { bg: 'bg-surface-container-highest', text: 'text-on-surface-variant' },
  pending: { bg: 'bg-surface-container-highest', text: 'text-on-surface-variant/50' },
  done: { bg: 'bg-surface-container-highest', text: 'text-on-surface-variant' },
  failed: {
    bg: 'bg-error/15',
    text: 'text-error',
    glow: 'shadow-[0_0_12px_4px] shadow-error/35 ring-1 ring-error/30',
  },
  waiting_human: {
    bg: 'bg-warning/15',
    text: 'text-warning',
    dot: 'bg-warning motion-safe:animate-pulse',
    glow: 'shadow-[0_0_12px_4px] shadow-warning/40 ring-1 ring-warning/30',
  },
  resolving: {
    bg: 'bg-primary/15',
    text: 'text-primary',
    dot: 'bg-primary motion-safe:animate-ping',
    glow: 'shadow-[0_0_12px_4px] shadow-primary/40 ring-1 ring-primary/30',
  },
  resolved: { bg: 'bg-surface-container-highest', text: 'text-on-surface-variant' },
};

export function StatusBadge({ state }: { state: string }) {
  const style = stateStyles[state] ?? stateStyles.pending;
  return (
    <span
      className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 ${style.bg} ${style.text} ${style.glow ?? ''} text-[0.625rem] font-bold font-mono rounded tracking-tighter uppercase`}
      role="status"
    >
      {style.dot && <span className={`w-1.5 h-1.5 rounded-full ${style.dot}`} />}
      {state}
    </span>
  );
}
