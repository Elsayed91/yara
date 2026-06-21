import { useToastStore } from '../../stores/toastStore';

const variantStyles = {
  success: 'border-success/20 text-success',
  error: 'border-error/20 text-error',
  info: 'border-outline-variant/20 text-on-surface-variant',
};

const variantIcons = {
  success: 'check_circle',
  error: 'error',
  info: 'info',
};

export function ToastContainer() {
  const toasts = useToastStore((s) => s.toasts);
  const dismiss = useToastStore((s) => s.dismiss);
  const pause = useToastStore((s) => s.pause);
  const resume = useToastStore((s) => s.resume);

  if (toasts.length === 0) return null;

  return (
    <div className="fixed bottom-10 left-1/2 -translate-x-1/2 z-[90] flex flex-col items-center gap-2 pointer-events-none">
      {toasts.map((t) => (
        <div
          key={t.id}
          role="status"
          aria-live="polite"
          onMouseEnter={() => pause(t.id)}
          onMouseLeave={() => resume(t.id)}
          onFocus={() => pause(t.id)}
          onBlur={() => resume(t.id)}
          className={`pointer-events-auto flex items-center gap-2 px-4 py-2 bg-surface-container-highest/90 backdrop-blur-sm border rounded-md text-xs font-mono animate-entrance ${variantStyles[t.variant]}`}
        >
          <span className="material-symbols-outlined text-sm" aria-hidden="true">
            {variantIcons[t.variant]}
          </span>
          <span>{t.message}</span>
          <button
            onClick={() => dismiss(t.id)}
            className="ml-2 text-on-surface-variant/40 hover:text-on-surface-variant transition-colors"
            aria-label="Dismiss"
          >
            <span className="material-symbols-outlined text-xs" aria-hidden="true">
              close
            </span>
          </button>
        </div>
      ))}
    </div>
  );
}
