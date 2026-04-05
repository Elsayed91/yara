import { create } from 'zustand';
import type { YaraEvent } from '../types/events';

const MAX_EVENTS_PER_LOOP = 500;
const MAX_GLOBAL_EVENTS = 200;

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
      const updated = [...existing, event];
      if (updated.length > MAX_EVENTS_PER_LOOP) {
        updated.splice(0, updated.length - MAX_EVENTS_PER_LOOP);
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
