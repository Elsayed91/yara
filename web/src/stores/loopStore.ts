import { create } from 'zustand';
import type { LoopSummary, YaraEvent, LoopSession, LoopRegisteredPayload, LoopStateChangedPayload, TaskCompletedPayload, TokensUpdatePayload, CostLimitPayload, DiscoveredLoop } from '../types/events';
import { eventPayload } from '../types/events';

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
        // Normalize: a loop marked "completed" with incomplete tasks is actually "stopped".
        const normalizedState =
          l.state === 'completed' && l.tasksTotal > 0 && l.tasksDone < l.tasksTotal
            ? 'stopped'
            : l.state;
        const normalized = { ...l, state: normalizedState };
        if (existing) {
          // Update from server but keep higher tasksDone (in case client saw events first).
          merged[l.id] = {
            ...normalized,
            tasksDone: Math.max(normalized.tasksDone, existing.tasksDone),
            fileState: normalized.fileState ?? existing.fileState,
          };
        } else {
          merged[l.id] = normalized;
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
          const p = eventPayload<LoopRegisteredPayload>(event);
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
            let newState = loop.state;
            if (loop.state === 'running' || loop.state === 'paused' || loop.state === 'waiting_human') {
              // Only mark "completed" if all tasks were actually done.
              newState = loop.tasksTotal > 0 && loop.tasksDone >= loop.tasksTotal
                ? 'completed'
                : 'stopped';
            }
            loops[event.loopId] = {
              ...loop,
              state: newState,
              disconnectedAt: event.timestamp,
            };
          }
          break;
        }

        case 'loop.state_changed': {
          if (loop) {
            const p = eventPayload<LoopStateChangedPayload>(event);
            loops[event.loopId] = { ...loop, state: p.newState };
          }
          break;
        }

        case 'task.completed': {
          if (loop) {
            const p = eventPayload<TaskCompletedPayload>(event);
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
          // Failed tasks are not "done" — don't inflate progress.
          // The server's tokens.update will provide the authoritative count.
          break;
        }

        case 'tokens.update': {
          if (loop) {
            const p = eventPayload<TokensUpdatePayload>(event);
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
            const p = eventPayload<CostLimitPayload>(event);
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

// ── Derived project selector ──

export interface DiscoveredFile {
  taskFile: string;
  tasksTotal: number;
  tasksDone: number;
  tasksRemaining: number;
  activeLoopID?: string;
  lastLoopID?: string;
  lastLoopState?: string;
  hasNewTasks?: boolean;
}

export interface Project {
  name: string;
  dir: string;
  loops: LoopSummary[];
  discoveredFiles: DiscoveredFile[];
  running: number;
  completed: number;
  totalProgress: number;
  status: 'active' | 'stopped' | 'completed' | 'idle';
}

export function deriveProjectName(loop: LoopSummary): string {
  if (loop.projectDir) {
    const parts = loop.projectDir.split('/');
    return parts[parts.length - 1] || loop.projectName;
  }
  return loop.projectName;
}

export function getProjectStatus(project: Project): Project['status'] {
  // running and waiting_human are both "active" states.
  if (project.running > 0) return 'active';

  const allTerminal = project.loops.length > 0 && project.loops.every(
    (l) => l.state === 'completed' || l.state === 'failed' || l.state === 'stopped',
  );

  if (allTerminal) {
    const total = project.loops.reduce((sum, l) => sum + l.tasksTotal, 0);
    const done = project.loops.reduce((sum, l) => sum + l.tasksDone, 0);
    if (total > 0 && done >= total) return 'completed';
    return 'stopped';
  }

  if (project.loops.some((l) => l.state === 'stopped' || l.state === 'paused')) return 'stopped';
  return 'idle';
}

export function getProjectProgress(project: Project): number {
  const total = project.loops.reduce((sum, l) => sum + l.tasksTotal, 0);
  const done = project.loops.reduce((sum, l) => sum + l.tasksDone, 0);
  return total > 0 ? Math.round((done / total) * 100) : 0;
}

let _cachedLoops: Record<string, LoopSummary> = {};
let _cachedProjects: Project[] = [];

/** Memoized selector — recomputes only when the loops record identity changes. */
export function selectProjects(state: { loops: Record<string, LoopSummary> }): Project[] {
  if (state.loops === _cachedLoops) return _cachedProjects;
  _cachedLoops = state.loops;

  const byDir = new Map<string, Project>();
  for (const loop of Object.values(state.loops)) {
    const dir = loop.projectDir || loop.projectName;
    const name = deriveProjectName(loop);
    if (!byDir.has(dir)) {
      byDir.set(dir, { name, dir, loops: [], discoveredFiles: [], running: 0, completed: 0, totalProgress: 0, status: 'idle' });
    }
    const proj = byDir.get(dir)!;
    proj.loops.push(loop);
    if (loop.state === 'running' || loop.state === 'waiting_human') proj.running++;
    if (loop.state === 'completed' || loop.state === 'stopped') proj.completed++;
  }

  for (const proj of byDir.values()) {
    proj.status = getProjectStatus(proj);
    proj.totalProgress = getProjectProgress(proj);
  }

  _cachedProjects = Array.from(byDir.values()).sort((a, b) => {
    if (a.running > 0 && b.running === 0) return -1;
    if (b.running > 0 && a.running === 0) return 1;
    return a.name.localeCompare(b.name);
  });
  return _cachedProjects;
}

/**
 * Merges discovered task files into the project list. Projects that exist only
 * in discovered data (no active loops) are added as new entries. Discovered
 * files already represented by an active loop are skipped.
 */
export function mergeDiscovered(projects: Project[], discovered: DiscoveredLoop[]): Project[] {
  if (discovered.length === 0) return projects;

  // Index existing projects by dir for O(1) lookup.
  const byDir = new Map<string, Project>();
  // Deep-clone so we don't mutate the cached selector output.
  for (const p of projects) {
    byDir.set(p.dir, { ...p, discoveredFiles: [] });
  }

  // Collect all loop IDs and task filenames across all projects.
  const knownLoopIDs = new Set<string>();
  const knownTaskFiles = new Set<string>();
  for (const p of projects) {
    for (const l of p.loops) {
      knownLoopIDs.add(l.id);
      if (l.taskFile) {
        knownTaskFiles.add(`${p.dir}::${l.taskFile.split('/').pop()}`);
      }
    }
  }

  for (const d of discovered) {
    // Skip if there's already a loop (active or completed) for this file.
    if (d.activeLoopID && knownLoopIDs.has(d.activeLoopID)) continue;
    if (d.lastLoopID && knownLoopIDs.has(d.lastLoopID)) continue;
    // Skip if a loop already covers the same task filename in this project.
    const dFileName = d.taskFile.split('/').pop();
    if (dFileName && knownTaskFiles.has(`${d.projectDir}::${dFileName}`)) continue;

    const file: DiscoveredFile = {
      taskFile: d.taskFile,
      tasksTotal: d.tasksTotal,
      tasksDone: d.tasksDone,
      tasksRemaining: d.tasksRemaining,
      activeLoopID: d.activeLoopID,
      lastLoopID: d.lastLoopID,
      lastLoopState: d.lastLoopState,
      hasNewTasks: d.hasNewTasks,
    };

    if (byDir.has(d.projectDir)) {
      byDir.get(d.projectDir)!.discoveredFiles.push(file);
    } else {
      // Project exists only in discovered data — create a new entry.
      const name = d.projectDir.split('/').pop() || d.projectName;
      const proj: Project = {
        name,
        dir: d.projectDir,
        loops: [],
        discoveredFiles: [file],
        running: 0,
        completed: 0,
        totalProgress: d.tasksTotal > 0 ? Math.round((d.tasksDone / d.tasksTotal) * 100) : 0,
        status: d.tasksRemaining > 0 ? 'idle' : 'completed',
      };
      byDir.set(d.projectDir, proj);
    }
  }

  // Recalculate progress for projects that gained discovered files.
  for (const proj of byDir.values()) {
    if (proj.discoveredFiles.length > 0 && proj.loops.length === 0) {
      const total = proj.discoveredFiles.reduce((s, f) => s + f.tasksTotal, 0);
      const done = proj.discoveredFiles.reduce((s, f) => s + f.tasksDone, 0);
      proj.totalProgress = total > 0 ? Math.round((done / total) * 100) : 0;
      proj.status = done >= total && total > 0 ? 'completed' : 'idle';
    }
  }

  return Array.from(byDir.values()).sort((a, b) => {
    if (a.running > 0 && b.running === 0) return -1;
    if (b.running > 0 && a.running === 0) return 1;
    return a.name.localeCompare(b.name);
  });
}
