import type {
  YaraEvent,
  TaskStartedPayload,
  TaskCompletedPayload,
  TaskFailedPayload,
} from '../../types/events';
import { eventPayload } from '../../types/events';

export interface PipelineStep {
  title: string;
  status: 'complete' | 'active' | 'pending';
  subtitle: string;
}

export function deriveSteps(events: YaraEvent[]): PipelineStep[] {
  const steps: PipelineStep[] = [];

  for (const evt of events) {
    if (evt.type === 'task.started') {
      const p = eventPayload<TaskStartedPayload>(evt);
      const existing = steps.find((s) => s.title === p.taskTitle);
      if (!existing) {
        steps.push({ title: p.taskTitle, status: 'active', subtitle: 'ANALYZING...' });
      }
    } else if (evt.type === 'task.completed') {
      const p = eventPayload<TaskCompletedPayload>(evt);
      const existing = steps.find((s) => s.title === p.taskTitle);
      if (existing) {
        existing.status = 'complete';
        existing.subtitle = p.durationMs ? `${Math.round(p.durationMs / 1000)}s` : 'COMPLETE';
      } else {
        steps.push({ title: p.taskTitle, status: 'complete', subtitle: 'COMPLETE' });
      }
    } else if (evt.type === 'task.failed') {
      const p = eventPayload<TaskFailedPayload>(evt);
      const existing = steps.find((s) => s.title === p.taskTitle);
      if (existing) {
        existing.status = 'complete';
        existing.subtitle = 'FAILED';
      }
    }
  }

  // If no events, show placeholder steps.
  if (steps.length === 0) {
    return [{ title: 'Waiting for tasks', status: 'pending', subtitle: 'PENDING' }];
  }

  return steps;
}
