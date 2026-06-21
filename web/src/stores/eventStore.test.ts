import { describe, it, expect, beforeEach } from 'vitest';
import { useEventStore } from './eventStore';
import { makeEvent } from '../test/helpers';

beforeEach(() => {
  useEventStore.setState({ loopEvents: {}, globalEvents: [] });
});

describe('pushEvent', () => {
  describe('basic storage', () => {
    it('appends event to correct loopId bucket', () => {
      const { pushEvent } = useEventStore.getState();
      const e1 = makeEvent('task.started', { taskTitle: 'A' }, { loopId: 'L1' });
      const e2 = makeEvent('task.started', { taskTitle: 'B' }, { loopId: 'L1' });
      pushEvent(e1);
      pushEvent(e2);
      const events = useEventStore.getState().loopEvents['L1'];
      expect(events).toHaveLength(2);
      expect(events[0]).toEqual(e1);
      expect(events[1]).toEqual(e2);
    });

    it('creates new bucket for unseen loopId', () => {
      const { pushEvent } = useEventStore.getState();
      pushEvent(makeEvent('task.started', { taskTitle: 'A' }, { loopId: 'L1' }));
      pushEvent(makeEvent('task.started', { taskTitle: 'B' }, { loopId: 'L2' }));
      expect(useEventStore.getState().loopEvents['L1']).toHaveLength(1);
      expect(useEventStore.getState().loopEvents['L2']).toHaveLength(1);
    });
  });

  describe('deduplication', () => {
    it('rejects duplicate event with same id', () => {
      const { pushEvent } = useEventStore.getState();
      const e = makeEvent('task.started', { taskTitle: 'A' }, { loopId: 'L1', id: 'dup-1' });
      pushEvent(e);
      const stateBefore = useEventStore.getState();
      pushEvent(e);
      const stateAfter = useEventStore.getState();
      expect(stateAfter.loopEvents['L1']).toHaveLength(1);
      // Returns same state reference on dedup
      expect(stateAfter).toBe(stateBefore);
    });

    it('accepts event with different id', () => {
      const { pushEvent } = useEventStore.getState();
      pushEvent(makeEvent('task.started', { taskTitle: 'A' }, { loopId: 'L1', id: 'e1' }));
      pushEvent(makeEvent('task.started', { taskTitle: 'B' }, { loopId: 'L1', id: 'e2' }));
      expect(useEventStore.getState().loopEvents['L1']).toHaveLength(2);
    });
  });

  describe('SUMMARY_TYPES and globalEvents', () => {
    it('adds summary type event to globalEvents', () => {
      const { pushEvent } = useEventStore.getState();
      pushEvent(makeEvent('loop.registered', { projectDir: '/p' }, { loopId: 'L1' }));
      expect(useEventStore.getState().globalEvents).toHaveLength(1);
    });

    it('does NOT add non-summary type (stream.text) to globalEvents', () => {
      const { pushEvent } = useEventStore.getState();
      pushEvent(makeEvent('stream.text', { text: 'hello' }, { loopId: 'L1' }));
      expect(useEventStore.getState().globalEvents).toHaveLength(0);
    });

    it('adds all expected SUMMARY_TYPES to globalEvents', () => {
      const summaryTypes = [
        'loop.registered',
        'loop.deregistered',
        'loop.state_changed',
        'task.started',
        'task.completed',
        'task.failed',
        'batch.started',
        'batch.completed',
        'merge.started',
        'merge.completed',
        'merge.failed',
        'merge.conflict_detected',
        'merge.conflict_resolved',
        'merge.conflict_unresolved',
        'tokens.update',
      ];
      for (const t of summaryTypes) {
        useEventStore.getState().pushEvent(makeEvent(t, {}, { loopId: 'L1' }));
      }
      expect(useEventStore.getState().globalEvents).toHaveLength(summaryTypes.length);
    });
  });

  describe('globalEvents trimming', () => {
    it('trims globalEvents to last 200 when exceeding limit', () => {
      const { pushEvent } = useEventStore.getState();
      for (let i = 0; i < 210; i++) {
        pushEvent(makeEvent('task.started', { taskTitle: `T${i}` }, { loopId: 'L1' }));
      }
      const global = useEventStore.getState().globalEvents;
      expect(global).toHaveLength(200);
      // The newest events are kept (slice from end)
      const lastPayload = global[global.length - 1].payload as { taskTitle: string };
      expect(lastPayload.taskTitle).toBe('T209');
      // The oldest trimmed events are gone — first kept is T10
      const firstPayload = global[0].payload as { taskTitle: string };
      expect(firstPayload.taskTitle).toBe('T10');
    });
  });
});

describe('clearLoop', () => {
  it('removes events for given loopId', () => {
    const { pushEvent, clearLoop } = useEventStore.getState();
    pushEvent(makeEvent('task.started', { taskTitle: 'A' }, { loopId: 'L1' }));
    pushEvent(makeEvent('task.started', { taskTitle: 'B' }, { loopId: 'L2' }));
    clearLoop('L1');
    expect(useEventStore.getState().loopEvents['L1']).toBeUndefined();
    expect(useEventStore.getState().loopEvents['L2']).toHaveLength(1);
  });

  it('no-ops for non-existent loopId (no crash)', () => {
    useEventStore.getState().clearLoop('NONEXISTENT');
    // Should not throw; loopEvents should still be a valid object
    expect(useEventStore.getState().loopEvents).toBeDefined();
    expect(Object.keys(useEventStore.getState().loopEvents)).toHaveLength(0);
  });
});
