import { useEffect, useRef, useCallback } from 'react';

interface Shortcut {
  key: string;
  label: string;
}

interface ShortcutGroup {
  title: string;
  shortcuts: Shortcut[];
}

const GLOBAL_SHORTCUTS: ShortcutGroup = {
  title: 'Global',
  shortcuts: [
    { key: '?', label: 'Show keyboard shortcuts' },
    { key: 'Esc', label: 'Go back / close overlay' },
    { key: '/', label: 'Focus search' },
  ],
};

const LOOP_SHORTCUTS: ShortcutGroup = {
  title: 'Loop Detail',
  shortcuts: [
    { key: '1', label: 'Overview tab' },
    { key: '2', label: 'Tasks View tab' },
    { key: '3', label: 'Conflicts tab' },
    { key: '4', label: 'Changes tab' },
    { key: 'p', label: 'Pause / Resume loop' },
    { key: 's', label: 'Stop loop' },
  ],
};

function Kbd({ children }: { children: string }) {
  return (
    <kbd className="inline-flex items-center justify-center min-w-[1.5rem] px-1.5 py-0.5 text-[10px] font-mono font-bold text-on-surface-variant border border-outline-variant/30 rounded bg-surface-container-high/50">
      {children}
    </kbd>
  );
}

export function KeyboardHelp({ open, onClose }: { open: boolean; onClose: () => void }) {
  const panelRef = useRef<HTMLDivElement>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (open) {
      previousFocusRef.current = document.activeElement as HTMLElement;
      panelRef.current?.focus();
    } else {
      previousFocusRef.current?.focus();
    }
  }, [open]);

  // Focus trap: cycle focus within the panel (matches ConfirmDialog pattern)
  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onClose();
        return;
      }
      if (e.key !== 'Tab') return;

      const panel = panelRef.current;
      if (!panel) return;
      const focusable = panel.querySelectorAll<HTMLElement>(
        'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
      );
      if (focusable.length === 0) {
        e.preventDefault();
        return;
      }

      const first = focusable[0];
      const last = focusable[focusable.length - 1];

      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    },
    [onClose]
  );

  if (!open) return null;

  const groups = [GLOBAL_SHORTCUTS, LOOP_SHORTCUTS];

  return (
    <div
      className="fixed inset-0 z-[100] flex items-center justify-center p-4"
      onClick={onClose}
      role="presentation"
    >
      {/* Backdrop */}
      <div className="absolute inset-0 bg-background/60 backdrop-blur-sm" aria-hidden="true" />
      {/* Panel */}
      <div
        ref={panelRef}
        role="dialog"
        aria-label="Keyboard shortcuts"
        tabIndex={-1}
        onKeyDown={handleKeyDown}
        className="relative bg-surface-container-highest/90 backdrop-blur-xl border border-outline-variant/15 rounded-2xl p-6 w-full max-w-md signature-glow outline-none"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between mb-5">
          <h2 className="text-sm font-semibold text-on-surface">Keyboard Shortcuts</h2>
          <button
            onClick={onClose}
            className="p-1 text-on-surface-variant/50 hover:text-on-surface-variant transition-colors rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            aria-label="Close"
          >
            <span className="material-symbols-outlined text-sm" aria-hidden="true">close</span>
          </button>
        </div>

        <div className="space-y-5">
          {groups.map((group) => (
            <div key={group.title}>
              <h3 className="text-[10px] font-mono font-bold text-on-surface-variant/50 uppercase tracking-widest mb-2">
                {group.title}
              </h3>
              <div className="space-y-1.5">
                {group.shortcuts.map((s) => (
                  <div key={s.key} className="flex items-center justify-between py-1">
                    <span className="text-xs text-on-surface-variant">{s.label}</span>
                    <Kbd>{s.key}</Kbd>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
