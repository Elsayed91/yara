import type { YaraEvent, TaskStartedPayload, TaskCompletedPayload, TaskFailedPayload } from '../../types/events';
import { eventPayload } from '../../types/events';

interface PipelineStep {
  title: string;
  status: 'complete' | 'active' | 'pending';
  subtitle: string;
}

function deriveSteps(events: YaraEvent[]): PipelineStep[] {
  const steps: PipelineStep[] = [];
  let currentActive = false;

  for (const evt of events) {
    if (evt.type === 'task.started') {
      const p = eventPayload<TaskStartedPayload>(evt);
      if (!currentActive) {
        steps.push({ title: p.taskTitle, status: 'active', subtitle: 'ANALYZING...' });
        currentActive = true;
      }
    } else if (evt.type === 'task.completed') {
      const p = eventPayload<TaskCompletedPayload>(evt);
      const existing = steps.find((s) => s.title === p.taskTitle);
      if (existing) {
        existing.status = 'complete';
        existing.subtitle = p.durationMs ? `${Math.round(p.durationMs / 1000)}s` : 'COMPLETE';
        currentActive = false;
      } else {
        steps.push({ title: p.taskTitle, status: 'complete', subtitle: 'COMPLETE' });
      }
    } else if (evt.type === 'task.failed') {
      const p = eventPayload<TaskFailedPayload>(evt);
      const existing = steps.find((s) => s.title === p.taskTitle);
      if (existing) {
        existing.status = 'complete';
        existing.subtitle = 'FAILED';
        currentActive = false;
      }
    }
  }

  // If no events, show placeholder steps.
  if (steps.length === 0) {
    return [
      { title: 'Waiting for tasks', status: 'pending', subtitle: 'PENDING' },
    ];
  }

  return steps;
}

export function TaskPipeline({ events }: { events: YaraEvent[] }) {
  const steps = deriveSteps(events);

  return (
    <div className="p-5 border border-outline-variant/15 bg-surface-container-lowest rounded-lg">
      <h3 className="text-[0.6875rem] font-bold text-on-surface-variant uppercase tracking-widest mb-6">
        Pipeline Progress
      </h3>
      <ol className="space-y-6 relative" aria-label="Task pipeline">
        {/* Connector line */}
        <div className="absolute left-[9px] top-2 bottom-2 w-px bg-outline-variant/30" aria-hidden="true" />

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
                  <span className="material-symbols-outlined text-[12px] text-on-primary font-bold" aria-hidden="true">check</span>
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
              <span className={`text-xs font-semibold truncate ${step.status === 'active' ? 'text-primary' : 'text-on-surface'}`}>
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
