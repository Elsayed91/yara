import { describe, it, expect, beforeEach } from 'vitest';
import {
  useLoopStore,
  selectProjects,
  mergeDiscovered,
  deriveProjectName,
  getProjectStatus,
  getProjectProgress,
  type Project,
} from './loopStore';
import type { LoopSummary, DiscoveredLoop } from '../types/events';
import { makeEvent, makeLoop } from '../test/helpers';

beforeEach(() => {
  useLoopStore.setState({ loops: {}, serverUptime: 0, wsConnected: false, selectedLoop: null });
});

// ── applyEvent ──

describe('applyEvent', () => {
  describe('loop.registered', () => {
    it('creates a loop entry with correct defaults', () => {
      const { applyEvent } = useLoopStore.getState();
      applyEvent(
        makeEvent(
          'loop.registered',
          {
            projectDir: '/home/user/proj',
            projectName: 'proj',
            engine: 'claude',
            mode: 'sequential',
            taskCount: 5,
            taskFile: 'tasks.yaml',
          },
          { loopId: 'L1' },
        ),
      );
      const loops = useLoopStore.getState().loops;
      expect(loops['L1']).toBeDefined();
      expect(loops['L1'].state).toBe('running');
      expect(loops['L1'].tasksDone).toBe(0);
      expect(loops['L1'].tasksTotal).toBe(5);
      expect(loops['L1'].inputTokens).toBe(0);
      expect(loops['L1'].outputTokens).toBe(0);
      expect(loops['L1'].costUSD).toBe(0);
      expect(loops['L1'].projectDir).toBe('/home/user/proj');
      expect(loops['L1'].engine).toBe('claude');
      expect(loops['L1'].mode).toBe('sequential');
      expect(loops['L1'].taskFile).toBe('tasks.yaml');
    });
  });

  describe('loop.deregistered', () => {
    it('transitions running loop to stopped when tasks incomplete', () => {
      useLoopStore.setState({
        loops: { L1: makeLoop({ id: 'L1', state: 'running', tasksDone: 3, tasksTotal: 350 }) },
      });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('loop.deregistered', {}, { loopId: 'L1' }));
      const loop = useLoopStore.getState().loops['L1'];
      expect(loop.state).toBe('stopped');
      expect(loop.disconnectedAt).toBeDefined();
    });

    it('transitions running loop to completed when all tasks done', () => {
      useLoopStore.setState({
        loops: { L1: makeLoop({ id: 'L1', state: 'running', tasksDone: 5, tasksTotal: 5 }) },
      });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('loop.deregistered', {}, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].state).toBe('completed');
    });

    it('transitions paused loop to stopped when tasks incomplete', () => {
      useLoopStore.setState({
        loops: { L1: makeLoop({ id: 'L1', state: 'paused', tasksDone: 1, tasksTotal: 10 }) },
      });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('loop.deregistered', {}, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].state).toBe('stopped');
    });

    it('transitions waiting_human to stopped', () => {
      useLoopStore.setState({
        loops: { L1: makeLoop({ id: 'L1', state: 'waiting_human', tasksDone: 0, tasksTotal: 3 }) },
      });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('loop.deregistered', {}, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].state).toBe('stopped');
    });

    it('preserves stopped state (does NOT overwrite)', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', state: 'stopped' }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('loop.deregistered', {}, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].state).toBe('stopped');
    });

    it('no-ops when loopId not found', () => {
      const before = useLoopStore.getState().loops;
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('loop.deregistered', {}, { loopId: 'NOPE' }));
      expect(useLoopStore.getState().loops).toEqual(before);
    });
  });

  describe('loop.state_changed', () => {
    it('updates state to newState from payload', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', state: 'running' }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('loop.state_changed', { newState: 'paused' }, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].state).toBe('paused');
    });

    it('no-ops for missing loopId', () => {
      const before = useLoopStore.getState().loops;
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('loop.state_changed', { newState: 'paused' }, { loopId: 'NOPE' }));
      expect(useLoopStore.getState().loops).toEqual(before);
    });
  });

  describe('task.completed', () => {
    it('increments tasksDone and accumulates tokens', () => {
      useLoopStore.setState({
        loops: {
          L1: makeLoop({
            id: 'L1',
            tasksDone: 1,
            inputTokens: 100,
            outputTokens: 50,
            costUSD: 0.5,
          }),
        },
      });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(
        makeEvent(
          'task.completed',
          { taskTitle: 't', inputTokens: 200, outputTokens: 80 },
          { loopId: 'L1' },
        ),
      );
      const loop = useLoopStore.getState().loops['L1'];
      expect(loop.tasksDone).toBe(2);
      expect(loop.inputTokens).toBe(300);
      expect(loop.outputTokens).toBe(130);
    });

    it('uses sessionCostUSD when provided', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', costUSD: 0.5 }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(
        makeEvent('task.completed', { taskTitle: 't', sessionCostUSD: 1.2 }, { loopId: 'L1' }),
      );
      expect(useLoopStore.getState().loops['L1'].costUSD).toBe(1.2);
    });

    it('no-ops for missing loopId', () => {
      const before = useLoopStore.getState().loops;
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('task.completed', { taskTitle: 't' }, { loopId: 'NOPE' }));
      expect(useLoopStore.getState().loops).toEqual(before);
    });
  });

  describe('task.failed', () => {
    it('does NOT increment tasksDone (failed ≠ done)', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', tasksDone: 2 }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('task.failed', { taskTitle: 't', error: 'boom' }, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].tasksDone).toBe(2);
    });

    it('does NOT change tokens or cost', () => {
      useLoopStore.setState({
        loops: { L1: makeLoop({ id: 'L1', inputTokens: 10, outputTokens: 20, costUSD: 0.3 }) },
      });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('task.failed', { taskTitle: 't' }, { loopId: 'L1' }));
      const loop = useLoopStore.getState().loops['L1'];
      expect(loop.inputTokens).toBe(10);
      expect(loop.outputTokens).toBe(20);
      expect(loop.costUSD).toBe(0.3);
    });
  });

  describe('tokens.update', () => {
    it('overwrites tasksDone with payload.tasksCompleted', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', tasksDone: 1 }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(
        makeEvent(
          'tokens.update',
          { tasksCompleted: 4, tasksFailed: 0, sessionCostUSD: 2.5 },
          { loopId: 'L1' },
        ),
      );
      const loop = useLoopStore.getState().loops['L1'];
      expect(loop.tasksDone).toBe(4);
      expect(loop.costUSD).toBe(2.5);
    });

    it('updates costUSD from sessionCostUSD', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', costUSD: 0 }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(
        makeEvent(
          'tokens.update',
          { tasksCompleted: 1, tasksFailed: 0, sessionCostUSD: 0.99 },
          { loopId: 'L1' },
        ),
      );
      expect(useLoopStore.getState().loops['L1'].costUSD).toBe(0.99);
    });
  });

  describe('cost.limit_reached', () => {
    it('action stop sets state to stopped', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', state: 'running' }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('cost.limit_reached', { action: 'stop' }, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].state).toBe('stopped');
    });

    it('action pause sets state to paused', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', state: 'running' }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('cost.limit_reached', { action: 'pause' }, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].state).toBe('paused');
    });

    it('unknown action leaves state unchanged', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', state: 'running' }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('cost.limit_reached', { action: 'warn' }, { loopId: 'L1' }));
      expect(useLoopStore.getState().loops['L1'].state).toBe('running');
    });
  });

  describe('human.question', () => {
    it('sets state to waiting_human', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', state: 'running' }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(
        makeEvent('human.question', { questionId: 'q1', question: 'pick one' }, { loopId: 'L1' }),
      );
      expect(useLoopStore.getState().loops['L1'].state).toBe('waiting_human');
    });
  });

  describe('human.response', () => {
    it('sets state to running', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1', state: 'waiting_human' }) } });
      const { applyEvent } = useLoopStore.getState();
      applyEvent(
        makeEvent('human.response', { questionId: 'q1', response: 'A' }, { loopId: 'L1' }),
      );
      expect(useLoopStore.getState().loops['L1'].state).toBe('running');
    });
  });

  describe('unknown event type', () => {
    it('returns same state object (no mutation)', () => {
      useLoopStore.setState({ loops: { L1: makeLoop({ id: 'L1' }) } });
      const before = useLoopStore.getState();
      const { applyEvent } = useLoopStore.getState();
      applyEvent(makeEvent('stream.text' as string, { text: 'hi' }, { loopId: 'L1' }));
      // The default branch returns `state` unchanged, so loops identity should be the same.
      expect(useLoopStore.getState().loops).toBe(before.loops);
    });
  });
});

// ── deriveProjectName ──

describe('deriveProjectName', () => {
  it('extracts last path component', () => {
    const loop = makeLoop({ projectDir: '/a/b/myproj', projectName: 'fallback' });
    expect(deriveProjectName(loop)).toBe('myproj');
  });

  it('falls back to projectName when path ends with slash', () => {
    const loop = makeLoop({ projectDir: '/a/b/', projectName: 'fallback' });
    expect(deriveProjectName(loop)).toBe('fallback');
  });

  it('falls back when projectDir is empty', () => {
    const loop = makeLoop({ projectDir: '', projectName: 'fallback' });
    expect(deriveProjectName(loop)).toBe('fallback');
  });

  it('falls back when projectDir is undefined', () => {
    const loop = makeLoop({ projectDir: undefined, projectName: 'fallback' });
    expect(deriveProjectName(loop)).toBe('fallback');
  });
});

// ── getProjectStatus ──

describe('getProjectStatus', () => {
  function proj(loops: Partial<LoopSummary>[], running = 0): Project {
    return {
      name: 'test',
      dir: '/test',
      loops: loops.map((l) => makeLoop(l)),
      discoveredFiles: [],
      running,
      completed: 0,
      totalProgress: 0,
      status: 'idle',
    };
  }

  it('returns active when running > 0', () => {
    expect(getProjectStatus(proj([{ state: 'running' }], 1))).toBe('active');
  });

  it('returns active when waiting_human (counts as running)', () => {
    expect(getProjectStatus(proj([{ state: 'waiting_human' }], 1))).toBe('active');
  });

  it('returns completed when all terminal and done >= total', () => {
    expect(getProjectStatus(proj([{ state: 'completed', tasksDone: 3, tasksTotal: 3 }]))).toBe(
      'completed',
    );
  });

  it('returns stopped when all terminal but done < total', () => {
    expect(getProjectStatus(proj([{ state: 'stopped', tasksDone: 1, tasksTotal: 3 }]))).toBe(
      'stopped',
    );
  });

  it('returns stopped when any loop is stopped/paused and not all terminal', () => {
    // Mix of paused (not terminal) + stopped — allTerminal is false because paused is not terminal
    expect(getProjectStatus(proj([{ state: 'paused' }, { state: 'stopped' }]))).toBe('stopped');
  });

  it('returns idle when no loops', () => {
    expect(getProjectStatus(proj([]))).toBe('idle');
  });

  it('treats waiting_human as an active state, not idle', () => {
    // waiting_human = loop is mid-flight awaiting a human response. That's
    // in-progress work, not idle. Prior rollup incorrectly depended on a
    // pre-computed `running` counter and missed this case.
    expect(getProjectStatus(proj([{ state: 'waiting_human' }]))).toBe('active');
  });

  it('never returns completed when any loop is still running', () => {
    // Regression for the "COMPLETE" badge shown on a project with a live loop.
    expect(
      getProjectStatus(
        proj([
          { state: 'completed', tasksTotal: 10, tasksDone: 10 },
          { state: 'running', tasksTotal: 5, tasksDone: 2 },
        ]),
      ),
    ).toBe('active');
  });

  it('requires every loop to truly finish before marking completed', () => {
    // Mixed terminal states (one completed, one stopped) must not roll up
    // to "completed" — there's unfinished work in the stopped loop.
    expect(
      getProjectStatus(
        proj([
          { state: 'completed', tasksTotal: 10, tasksDone: 10 },
          { state: 'stopped', tasksTotal: 5, tasksDone: 3 },
        ]),
      ),
    ).toBe('stopped');
  });
});

// ── getProjectProgress ──

describe('getProjectProgress', () => {
  function proj(loops: Partial<LoopSummary>[]): Project {
    return {
      name: 'test',
      dir: '/test',
      loops: loops.map((l) => makeLoop(l)),
      discoveredFiles: [],
      running: 0,
      completed: 0,
      totalProgress: 0,
      status: 'idle',
    };
  }

  it('returns 0 when total is zero', () => {
    expect(getProjectProgress(proj([{ tasksTotal: 0 }]))).toBe(0);
  });

  it('returns correct percentage for partial progress', () => {
    expect(getProjectProgress(proj([{ tasksDone: 1, tasksTotal: 3 }]))).toBe(33);
  });

  it('returns 100 when done === total', () => {
    expect(getProjectProgress(proj([{ tasksDone: 5, tasksTotal: 5 }]))).toBe(100);
  });

  it('aggregates across multiple loops', () => {
    expect(
      getProjectProgress(
        proj([
          { tasksDone: 2, tasksTotal: 4 },
          { tasksDone: 3, tasksTotal: 6 },
        ]),
      ),
    ).toBe(50);
  });
});

// ── selectProjects ──

describe('selectProjects', () => {
  it('groups loops by projectDir', () => {
    const loops: Record<string, LoopSummary> = {
      L1: makeLoop({ id: 'L1', projectDir: '/a', projectName: 'a' }),
      L2: makeLoop({ id: 'L2', projectDir: '/a', projectName: 'a' }),
      L3: makeLoop({ id: 'L3', projectDir: '/b', projectName: 'b' }),
    };
    const projects = selectProjects({ loops });
    expect(projects).toHaveLength(2);
    const a = projects.find((p) => p.dir === '/a')!;
    expect(a.loops).toHaveLength(2);
    const b = projects.find((p) => p.dir === '/b')!;
    expect(b.loops).toHaveLength(1);
  });

  it('sorts active projects before inactive', () => {
    const loops: Record<string, LoopSummary> = {
      L1: makeLoop({ id: 'L1', projectDir: '/zzz', state: 'running' }),
      L2: makeLoop({ id: 'L2', projectDir: '/aaa', state: 'completed' }),
    };
    const projects = selectProjects({ loops });
    expect(projects[0].dir).toBe('/zzz');
    expect(projects[1].dir).toBe('/aaa');
  });

  it('returns cached result when loops identity unchanged', () => {
    const loops: Record<string, LoopSummary> = {
      L1: makeLoop({ id: 'L1', projectDir: '/x' }),
    };
    const first = selectProjects({ loops });
    const second = selectProjects({ loops });
    expect(first).toBe(second);
  });

  it('computes running and completed counts', () => {
    const loops: Record<string, LoopSummary> = {
      L1: makeLoop({ id: 'L1', projectDir: '/p', state: 'running' }),
      L2: makeLoop({ id: 'L2', projectDir: '/p', state: 'completed' }),
      L3: makeLoop({ id: 'L3', projectDir: '/p', state: 'stopped' }),
    };
    const projects = selectProjects({ loops });
    const p = projects.find((pr) => pr.dir === '/p')!;
    expect(p.running).toBe(1);
    // completed count includes both 'completed' and 'stopped' per source
    expect(p.completed).toBe(2);
  });
});

// ── mergeDiscovered ──

describe('mergeDiscovered', () => {
  function baseProject(dir: string, loops: Partial<LoopSummary>[] = []): Project {
    return {
      name: dir.split('/').pop() || 'unknown',
      dir,
      loops: loops.map((l) => makeLoop({ projectDir: dir, ...l })),
      discoveredFiles: [],
      running: 0,
      completed: 0,
      totalProgress: 0,
      status: 'idle',
    };
  }

  function disc(overrides?: Partial<DiscoveredLoop>): DiscoveredLoop {
    return {
      projectName: 'proj',
      projectDir: '/proj',
      taskFile: 'tasks.yaml',
      tasksTotal: 5,
      tasksDone: 2,
      tasksRemaining: 3,
      fileModTime: '2026-01-01T00:00:00Z',
      ...overrides,
    };
  }

  it('returns projects unchanged when discovered is empty', () => {
    const projects = [baseProject('/a')];
    const result = mergeDiscovered(projects, []);
    expect(result).toBe(projects);
  });

  it('skips discovered with activeLoopID that is in existing projects', () => {
    const projects = [baseProject('/proj', [{ id: 'L1', state: 'running' }])];
    const result = mergeDiscovered(projects, [disc({ activeLoopID: 'L1' })]);
    const p = result.find((pr) => pr.dir === '/proj')!;
    expect(p.discoveredFiles).toHaveLength(0);
  });

  it('skips discovered with lastLoopID matching a completed loop', () => {
    const projects = [baseProject('/proj', [{ id: 'L1', state: 'completed' }])];
    const result = mergeDiscovered(projects, [disc({ activeLoopID: undefined, lastLoopID: 'L1' })]);
    const p = result.find((pr) => pr.dir === '/proj')!;
    expect(p.discoveredFiles).toHaveLength(0);
  });

  it('adds discovered files to existing project by dir', () => {
    const projects = [baseProject('/proj', [{ id: 'L1', state: 'running' }])];
    const result = mergeDiscovered(projects, [disc({ activeLoopID: undefined })]);
    const p = result.find((pr) => pr.dir === '/proj')!;
    expect(p.discoveredFiles).toHaveLength(1);
    expect(p.discoveredFiles[0].taskFile).toBe('tasks.yaml');
  });

  it('creates new project for unknown projectDir (idle when remaining > 0)', () => {
    const projects = [baseProject('/other')];
    const result = mergeDiscovered(projects, [disc({ projectDir: '/new', tasksRemaining: 2 })]);
    const p = result.find((pr) => pr.dir === '/new')!;
    expect(p).toBeDefined();
    expect(p.status).toBe('idle');
  });

  it('creates new project for unknown projectDir (completed when remaining === 0)', () => {
    const projects: Project[] = [];
    const result = mergeDiscovered(projects, [
      disc({ projectDir: '/done', tasksRemaining: 0, tasksDone: 5, tasksTotal: 5 }),
    ]);
    const p = result.find((pr) => pr.dir === '/done')!;
    expect(p.status).toBe('completed');
    expect(p.totalProgress).toBe(100);
  });

  it('recalculates progress for discovered-only projects (no loops)', () => {
    const projects: Project[] = [];
    const result = mergeDiscovered(projects, [
      disc({ projectDir: '/x', tasksDone: 3, tasksTotal: 10, tasksRemaining: 7 }),
      disc({
        projectDir: '/x',
        taskFile: 'b.yaml',
        tasksDone: 2,
        tasksTotal: 10,
        tasksRemaining: 8,
      }),
    ]);
    const p = result.find((pr) => pr.dir === '/x')!;
    // total=20, done=5 → 25%
    expect(p.totalProgress).toBe(25);
  });

  it('does NOT mutate the input array', () => {
    const projects = [baseProject('/proj', [{ id: 'L1', state: 'running' }])];
    const originalLen = projects[0].discoveredFiles.length;
    mergeDiscovered(projects, [disc({ activeLoopID: undefined })]);
    expect(projects[0].discoveredFiles.length).toBe(originalLen);
  });
});
