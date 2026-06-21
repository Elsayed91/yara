import type { YaraEvent, LoopSummary } from '../types/events';

let _counter = 0;

export function makeEvent(
  type: string,
  payload: Record<string, unknown>,
  opts?: { loopId?: string; ts?: string; id?: string },
): YaraEvent {
  return {
    id: opts?.id ?? `evt-${++_counter}`,
    type: type as YaraEvent['type'],
    loopId: opts?.loopId ?? 'loop-test',
    timestamp: opts?.ts ?? new Date().toISOString(),
    payload,
  };
}

export function makeLoop(overrides?: Partial<LoopSummary>): LoopSummary {
  return {
    id: `loop-${++_counter}`,
    projectDir: '/home/user/project',
    projectName: 'project',
    engine: 'claude',
    mode: 'sequential',
    state: 'running',
    tasksDone: 0,
    tasksTotal: 3,
    inputTokens: 0,
    outputTokens: 0,
    costUSD: 0,
    ...overrides,
  };
}
