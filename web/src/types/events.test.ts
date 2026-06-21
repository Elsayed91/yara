import { describe, it, expect } from 'vitest';
import { eventPayload } from './events';

describe('eventPayload', () => {
  it('extracts typed payload when present', () => {
    const event = { payload: { taskId: 'abc', status: 'done' } };
    const result = eventPayload<{ taskId: string; status: string }>(event);
    expect(result).toEqual({ taskId: 'abc', status: 'done' });
  });

  it('returns {} when payload is undefined', () => {
    const event = { payload: undefined };
    const result = eventPayload(event);
    expect(result).toEqual({});
  });

  it('returns {} when payload is null', () => {
    const event = { payload: null };
    const result = eventPayload(event);
    expect(result).toEqual({});
  });

  it('returns payload as-is when already an object', () => {
    const payload = { nested: { deep: true }, count: 42 };
    const event = { payload };
    const result = eventPayload(event);
    expect(result).toBe(payload);
  });
});
