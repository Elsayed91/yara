import type { YaraEvent } from '../../types/events';
import { deriveSteps } from './TaskPipeline.utils';

export function TaskPipeline({ events }: { events: YaraEvent[] }) {
  const steps = deriveSteps(events);

  return (
    <div className="p-5 border border-outline-variant/15 bg-surface-container-lowest rounded-lg">
      <h3 className="text-[0.6875rem] font-bold text-on-surface-variant uppercase tracking-widest mb-6">
        Pipeline Progress
      </h3>
      <ol className="space-y-6 relative" aria-label="Task pipeline">
        {/* Connector line */}
        <div
          className="absolute left-[9px] top-2 bottom-2 w-px bg-outline-variant/30"
          aria-hidden="true"
        />

        {steps.map((step, i) => (
          <li
            key={`${step.title}-${i}`}
            className={`relative flex gap-4 items-start ${step.status === 'pending' ? 'opacity-50' : ''}`}
            aria-current={step.status === 'active' ? 'step' : undefined}
          >
            {/* Dot */}
            <div aria-hidden="true">
              {step.status === 'complete' ? (
                <div className="z-10 w-[19px] h-[19px] rounded-full bg-primary flex items-center justify-center shrink-0">
                  <span
                    className="material-symbols-outlined text-[12px] text-on-primary font-bold"
                    aria-hidden="true"
                  >
                    check
                  </span>
                </div>
              ) : step.status === 'active' ? (
                <div className="z-10 w-[19px] h-[19px] rounded-full border-2 border-primary bg-background flex items-center justify-center shrink-0">
                  <div className="w-1.5 h-1.5 rounded-full bg-primary motion-safe:animate-pulse" />
                </div>
              ) : (
                <div className="z-10 w-[19px] h-[19px] rounded-full border-2 border-outline-variant bg-background shrink-0" />
              )}
            </div>

            {/* Label */}
            <div className="flex flex-col min-w-0">
              <span
                className={`text-xs font-semibold truncate ${step.status === 'active' ? 'text-primary' : 'text-on-surface'}`}
              >
                {step.title}
              </span>
              <span className="text-[10px] text-on-surface-variant font-mono">{step.subtitle}</span>
            </div>
          </li>
        ))}
      </ol>
    </div>
  );
}
