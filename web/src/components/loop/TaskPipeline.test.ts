import { describe, it, expect } from 'vitest';
import { deriveSteps } from './TaskPipeline.utils';
import { makeEvent } from '../../test/helpers';

describe('deriveSteps', () => {
  it('returns placeholder step for empty events', () => {
    const steps = deriveSteps([]);
    expect(steps).toHaveLength(1);
    expect(steps[0]).toEqual({
      title: 'Waiting for tasks',
      status: 'pending',
      subtitle: 'PENDING',
    });
  });

  it('creates active step from task.started', () => {
    const events = [makeEvent('task.started', { taskTitle: 'Setup DB' })];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(1);
    expect(steps[0].title).toBe('Setup DB');
    expect(steps[0].status).toBe('active');
    expect(steps[0].subtitle).toBe('ANALYZING...');
  });

  it('shows duration in seconds when task.completed has durationMs', () => {
    const events = [
      makeEvent('task.started', { taskTitle: 'Build' }),
      makeEvent('task.completed', { taskTitle: 'Build', durationMs: 5000 }),
    ];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(1);
    expect(steps[0].status).toBe('complete');
    expect(steps[0].subtitle).toBe('5s');
  });

  it('shows COMPLETE when task.completed has no durationMs', () => {
    const events = [
      makeEvent('task.started', { taskTitle: 'Lint' }),
      makeEvent('task.completed', { taskTitle: 'Lint' }),
    ];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(1);
    expect(steps[0].status).toBe('complete');
    expect(steps[0].subtitle).toBe('COMPLETE');
  });

  it('marks failed task with FAILED subtitle and complete status', () => {
    const events = [
      makeEvent('task.started', { taskTitle: 'Deploy' }),
      makeEvent('task.failed', { taskTitle: 'Deploy', error: 'timeout' }),
    ];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(1);
    expect(steps[0].status).toBe('complete');
    expect(steps[0].subtitle).toBe('FAILED');
  });

  it('creates new step when completed without matching started', () => {
    const events = [makeEvent('task.completed', { taskTitle: 'Orphan Task' })];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(1);
    expect(steps[0].title).toBe('Orphan Task');
    expect(steps[0].status).toBe('complete');
    expect(steps[0].subtitle).toBe('COMPLETE');
  });

  it('handles sequential start-complete-start-complete producing 2 complete steps', () => {
    const events = [
      makeEvent('task.started', { taskTitle: 'Task A' }),
      makeEvent('task.completed', { taskTitle: 'Task A', durationMs: 2000 }),
      makeEvent('task.started', { taskTitle: 'Task B' }),
      makeEvent('task.completed', { taskTitle: 'Task B', durationMs: 3000 }),
    ];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(2);
    expect(steps[0]).toEqual({ title: 'Task A', status: 'complete', subtitle: '2s' });
    expect(steps[1]).toEqual({ title: 'Task B', status: 'complete', subtitle: '3s' });
  });

  it('returns placeholder when only non-task events are present', () => {
    const events = [
      makeEvent('stream.text', { text: 'hello world' }),
      makeEvent('stream.tool_use', { tool: 'Bash', input: { command: 'ls' } }),
    ];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(1);
    expect(steps[0]).toEqual({
      title: 'Waiting for tasks',
      status: 'pending',
      subtitle: 'PENDING',
    });
  });

  it('supports parallel tasks (multiple active at once)', () => {
    const events = [
      makeEvent('task.started', { taskTitle: 'First' }),
      makeEvent('task.started', { taskTitle: 'Second' }),
    ];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(2);
    expect(steps[0].title).toBe('First');
    expect(steps[0].status).toBe('active');
    expect(steps[1].title).toBe('Second');
    expect(steps[1].status).toBe('active');
  });

  it('deduplicates task.started with same title', () => {
    const events = [
      makeEvent('task.started', { taskTitle: 'Same' }),
      makeEvent('task.started', { taskTitle: 'Same' }),
    ];
    const steps = deriveSteps(events);
    expect(steps).toHaveLength(1);
  });
});
