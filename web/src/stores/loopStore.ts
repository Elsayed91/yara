import { create } from 'zustand';
import type { LoopSummary, YaraEvent, LoopSession } from '../types/events';

interface LoopStore {
  loops: Record<string, LoopSummary>;
  serverUptime: number;
  wsConnected: boolean;
  selectedLoop: LoopSession | null;

  setSnapshot: (loops: LoopSummary[], uptime: number) => void;
  setServerUptime: (uptime: number) => void;
  setWsConnected: (connected: boolean) => void;
  applyEvent: (event: YaraEvent) => void;
  removeLoop: (loopId: string) => void;
  setSelectedLoop: (loop: LoopSession | null) => void;
}

export const useLoopStore = create<LoopStore>((set) => ({
  loops: {},
  serverUptime: 0,
  wsConnected: false,
  selectedLoop: null,

  setSnapshot: (loops, uptime) =>
    set((state) => {
      // Merge snapshot loops with any existing loops to preserve client-side state.
      const merged = { ...state.loops };
      for (const l of loops) {
        const existing = merged[l.id];
        if (existing) {
          // Update from server but keep higher tasksDone (in case client saw events first).
          merged[l.id] = {
            ...l,
            tasksDone: Math.max(l.tasksDone, existing.tasksDone),
            fileState: l.fileState ?? existing.fileState,
          };
        } else {
          merged[l.id] = l;
        }
      }
      return { loops: merged, serverUptime: uptime };
    }),

  setServerUptime: (uptime) => set({ serverUptime: uptime }),
  setWsConnected: (connected) => set({ wsConnected: connected }),

  applyEvent: (event) =>
    set((state) => {
      const loops = { ...state.loops };
      const loop = loops[event.loopId];

      switch (event.type) {
        case 'loop.registered': {
          const p = event.payload as {
            projectDir: string;
            projectName: string;
            engine: string;
            mode: string;
            taskCount: number;
            taskFile?: string;
          };
          loops[event.loopId] = {
            id: event.loopId,
            projectDir: p.projectDir ?? '',
            projectName: p.projectName,
            engine: p.engine,
            mode: p.mode,
            state: 'running',
            tasksDone: 0,
            tasksTotal: p.taskCount,
            inputTokens: 0,
            outputTokens: 0,
            costUSD: 0,
            taskFile: p.taskFile,
            fileState: 'exists',
          };
          break;
        }

        case 'loop.deregistered': {
          if (loop) {
            loops[event.loopId] = {
              ...loop,
              state: loop.state === 'running' || loop.state === 'paused' ? 'completed' : loop.state,
              disconnectedAt: event.timestamp,
            };
          }
          break;
        }

        case 'loop.state_changed': {
          if (loop) {
            const p = event.payload as { newState: string };
            loops[event.loopId] = { ...loop, state: p.newState };
          }
          break;
        }

        case 'task.completed': {
          if (loop) {
            const p = event.payload as {
              inputTokens?: number;
              outputTokens?: number;
              costUSD?: number;
              sessionCostUSD?: number;
            };
            loops[event.loopId] = {
              ...loop,
              tasksDone: loop.tasksDone + 1,
              inputTokens: loop.inputTokens + (p.inputTokens ?? 0),
              outputTokens: loop.outputTokens + (p.outputTokens ?? 0),
              costUSD: p.sessionCostUSD ?? loop.costUSD,
            };
          }
          break;
        }

        case 'task.failed': {
          if (loop) {
            loops[event.loopId] = { ...loop, tasksDone: loop.tasksDone + 1 };
          }
          break;
        }

        case 'tokens.update': {
          if (loop) {
            const p = event.payload as {
              tasksCompleted: number;
              tasksFailed: number;
              sessionCostUSD?: number;
            };
            loops[event.loopId] = {
              ...loop,
              tasksDone: p.tasksCompleted,
              costUSD: p.sessionCostUSD ?? loop.costUSD,
            };
          }
          break;
        }

        case 'cost.limit_reached': {
          if (loop) {
            const p = event.payload as { action: string };
            if (p.action === 'stop') {
              loops[event.loopId] = { ...loop, state: 'stopped' };
            } else if (p.action === 'pause') {
              loops[event.loopId] = { ...loop, state: 'paused' };
            }
          }
          break;
        }

        case 'human.question': {
          if (loop) {
            loops[event.loopId] = { ...loop, state: 'waiting_human' };
          }
          break;
        }

        case 'human.response': {
          if (loop) {
            loops[event.loopId] = { ...loop, state: 'running' };
          }
          break;
        }

        default:
          return state;
      }

      return { loops };
    }),

  removeLoop: (loopId) =>
    set((state) => {
      const loops = { ...state.loops };
      delete loops[loopId];
      return { loops };
    }),

  setSelectedLoop: (loop) => set({ selectedLoop: loop }),
}));
