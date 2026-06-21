import { useEffect, useRef, useCallback } from 'react';

interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description: string;
  confirmLabel: string;
  confirmVariant?: 'danger' | 'primary';
  loading?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  confirmVariant = 'danger',
  loading = false,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    const el = dialogRef.current;
    if (!el) return;
    if (open && !el.open) {
      previousFocusRef.current = document.activeElement as HTMLElement;
      el.showModal();
      cancelRef.current?.focus();
    } else if (!open && el.open) {
      el.close();
      previousFocusRef.current?.focus();
    }
  }, [open]);

  // Focus trap: cycle focus within dialog.
  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onCancel();
        return;
      }
      if (e.key !== 'Tab') return;

      const dialog = dialogRef.current;
      if (!dialog) return;
      const focusable = dialog.querySelectorAll<HTMLElement>(
        'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
      );
      if (focusable.length === 0) return;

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
    [onCancel],
  );

  if (!open) return null;

  const confirmClass =
    confirmVariant === 'danger'
      ? 'bg-error text-on-error hover:bg-error/80'
      : 'bg-tertiary-fixed text-on-tertiary-fixed hover:bg-tertiary-fixed/80';

  return (
    <dialog
      ref={dialogRef}
      className="fixed inset-0 z-[100] bg-transparent"
      aria-labelledby="confirm-dialog-title"
      aria-describedby="confirm-dialog-desc"
      onKeyDown={handleKeyDown}
      onCancel={(e) => {
        e.preventDefault();
        onCancel();
      }}
      onClick={(e) => {
        if (e.target === dialogRef.current) onCancel();
      }}
    >
      {/* Panel */}
      <div className="fixed inset-0 flex items-center justify-center p-4">
        <div
          className="bg-surface-container-highest/90 backdrop-blur-xl border border-outline-variant/15 rounded-lg p-6 w-full max-w-md signature-glow"
          onClick={(e) => e.stopPropagation()}
        >
          <h2 id="confirm-dialog-title" className="text-lg font-semibold text-on-surface mb-2">
            {title}
          </h2>
          <p id="confirm-dialog-desc" className="text-sm text-on-surface-variant mb-6">
            {description}
          </p>
          <div className="flex justify-end gap-3">
            <button
              ref={cancelRef}
              onClick={onCancel}
              disabled={loading}
              className="px-4 py-2 text-sm font-medium text-on-surface-variant border border-outline-variant/15 rounded hover:bg-surface-bright/10 transition-colors disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            >
              Cancel
            </button>
            <button
              onClick={onConfirm}
              disabled={loading}
              className={`px-4 py-2 text-sm font-semibold rounded transition-all motion-safe:active:scale-[0.98] disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${confirmClass}`}
            >
              {loading ? (
                <span className="flex items-center gap-2">
                  <span
                    className="w-3 h-3 border-2 border-current border-t-transparent rounded-full animate-spin"
                    aria-hidden="true"
                  />
                  Processing...
                </span>
              ) : (
                confirmLabel
              )}
            </button>
          </div>
        </div>
      </div>
    </dialog>
  );
}
