import { create } from 'zustand';
import type { YaraEvent } from '../types/events';

const MAX_EVENTS_PER_LOOP = 5_000_000;
const MAX_GLOBAL_EVENTS = 200;

// Lifecycle events are never trimmed — they're needed for task grouping.
const LIFECYCLE_TYPES = new Set([
  'task.started',
  'task.completed',
  'task.failed',
  'batch.started',
  'batch.completed',
  'loop.registered',
  'loop.deregistered',
  'loop.state_changed',
]);

interface EventStore {
  loopEvents: Record<string, YaraEvent[]>;
  globalEvents: YaraEvent[];

  pushEvent: (event: YaraEvent) => void;
  clearLoop: (loopId: string) => void;
}

const SUMMARY_TYPES = new Set([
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
]);

export const useEventStore = create<EventStore>((set) => ({
  loopEvents: {},
  globalEvents: [],

  pushEvent: (event) =>
    set((state) => {
      const existing = state.loopEvents[event.loopId] ?? [];
      // Deduplicate by event ID to prevent duplicates from WebSocket retries or REST backfill overlap.
      if (event.id && existing.length > 0 && existing.some((e) => e.id === event.id)) {
        return state;
      }
      let updated = [...existing, event];
      if (updated.length > MAX_EVENTS_PER_LOOP) {
        // Trim oldest non-lifecycle events first; lifecycle events are always kept.
        const excess = updated.length - MAX_EVENTS_PER_LOOP;
        let dropped = 0;
        updated = updated.filter((e) => {
          if (LIFECYCLE_TYPES.has(e.type)) return true;
          if (dropped < excess) {
            dropped++;
            return false;
          }
          return true;
        });
      }

      const loopEvents = { ...state.loopEvents, [event.loopId]: updated };

      let globalEvents = state.globalEvents;
      if (SUMMARY_TYPES.has(event.type)) {
        globalEvents = [...globalEvents, event];
        if (globalEvents.length > MAX_GLOBAL_EVENTS) {
          globalEvents = globalEvents.slice(-MAX_GLOBAL_EVENTS);
        }
      }

      return { loopEvents, globalEvents };
    }),

  clearLoop: (loopId) =>
    set((state) => {
      const loopEvents = { ...state.loopEvents };
      delete loopEvents[loopId];
      return { loopEvents };
    }),
}));
