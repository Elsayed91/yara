import { describe, it, expect } from 'vitest';
import { groupEventsByTask } from './TaskCard.utils';
import type { YaraEvent } from '../../types/events';

function makeEvent(type: string, payload: Record<string, unknown>, ts?: string): YaraEvent {
  return {
    id: `evt-${Math.random().toString(36).slice(2, 8)}`,
    type: type as YaraEvent['type'],
    loopId: 'loop-test',
    timestamp: ts ?? new Date().toISOString(),
    payload,
  };
}

describe('groupEventsByTask', () => {
  describe('sequential mode', () => {
    it('groups events into correct tasks sequentially', () => {
      const events: YaraEvent[] = [
        makeEvent('task.started', {
          taskId: 'task-1',
          taskTitle: 'Task 1',
          agentId: '1',
          iteration: 1,
        }),
        makeEvent('stream.text', { agentId: '1', text: 'hello from task 1' }),
        makeEvent('stream.tool_use', { agentId: '1', tool: 'Bash' }),
        makeEvent('task.completed', {
          taskId: 'task-1',
          taskTitle: 'Task 1',
          agentId: '1',
          inputTokens: 100,
          outputTokens: 50,
        }),
        makeEvent('task.started', {
          taskId: 'task-2',
          taskTitle: 'Task 2',
          agentId: '1',
          iteration: 2,
        }),
        makeEvent('stream.text', { agentId: '1', text: 'hello from task 2' }),
        makeEvent('task.completed', {
          taskId: 'task-2',
          taskTitle: 'Task 2',
          agentId: '1',
          inputTokens: 200,
          outputTokens: 100,
        }),
      ];

      const { tasks, preamble } = groupEventsByTask(events);
      expect(preamble).toHaveLength(0);
      expect(tasks).toHaveLength(2);

      expect(tasks[0].id).toBe('task-1');
      expect(tasks[0].title).toBe('Task 1');
      expect(tasks[0].status).toBe('completed');
      // task.started + stream.text + stream.tool_use + task.completed = 4
      expect(tasks[0].events).toHaveLength(4);

      expect(tasks[1].id).toBe('task-2');
      expect(tasks[1].title).toBe('Task 2');
      expect(tasks[1].status).toBe('completed');
      // task.started + stream.text + task.completed = 3
      expect(tasks[1].events).toHaveLength(3);
    });
  });

  describe('parallel mode — BUG REPRODUCTION', () => {
    it('should route interleaved parallel events to the correct task cards', () => {
      // Simulate 3 parallel agents whose events arrive interleaved.
      // In real parallel execution, events from different agents are mixed
      // because they run concurrently and events arrive in non-deterministic order.
      const events: YaraEvent[] = [
        // All 3 tasks start nearly simultaneously
        makeEvent(
          'task.started',
          { taskId: 'task-A', taskTitle: 'Worker 1', agentId: '1', agentNum: 1, iteration: 1 },
          '2024-01-01T10:00:00Z',
        ),
        makeEvent(
          'task.started',
          { taskId: 'task-B', taskTitle: 'Worker 2', agentId: '2', agentNum: 2, iteration: 2 },
          '2024-01-01T10:00:01Z',
        ),
        makeEvent(
          'task.started',
          { taskId: 'task-C', taskTitle: 'Worker 3', agentId: '3', agentNum: 3, iteration: 3 },
          '2024-01-01T10:00:02Z',
        ),

        // Interleaved stream events from all 3 agents
        makeEvent(
          'stream.text',
          { agentId: '1', text: 'output from worker 1' },
          '2024-01-01T10:00:10Z',
        ),
        makeEvent(
          'stream.text',
          { agentId: '3', text: 'output from worker 3' },
          '2024-01-01T10:00:11Z',
        ),
        makeEvent('stream.tool_use', { agentId: '2', tool: 'Bash' }, '2024-01-01T10:00:12Z'),
        makeEvent(
          'stream.thinking',
          { agentId: '1', text: 'thinking from worker 1' },
          '2024-01-01T10:00:13Z',
        ),
        makeEvent(
          'stream.text',
          { agentId: '2', text: 'output from worker 2' },
          '2024-01-01T10:00:14Z',
        ),
        makeEvent('stream.tool_use', { agentId: '3', tool: 'Edit' }, '2024-01-01T10:00:15Z'),

        // Agent 2 finishes first
        makeEvent(
          'task.completed',
          {
            taskId: 'task-B',
            taskTitle: 'Worker 2',
            agentId: '2',
            inputTokens: 100,
            outputTokens: 50,
          },
          '2024-01-01T10:00:20Z',
        ),

        // More events from agents 1 and 3 (still running)
        makeEvent(
          'stream.text',
          { agentId: '1', text: 'more from worker 1' },
          '2024-01-01T10:00:25Z',
        ),
        makeEvent(
          'stream.text',
          { agentId: '3', text: 'more from worker 3' },
          '2024-01-01T10:00:26Z',
        ),

        // Agent 3 finishes
        makeEvent(
          'task.completed',
          {
            taskId: 'task-C',
            taskTitle: 'Worker 3',
            agentId: '3',
            inputTokens: 200,
            outputTokens: 100,
          },
          '2024-01-01T10:00:30Z',
        ),

        // Agent 1 finishes last
        makeEvent(
          'stream.text',
          { agentId: '1', text: 'final from worker 1' },
          '2024-01-01T10:00:35Z',
        ),
        makeEvent(
          'task.completed',
          {
            taskId: 'task-A',
            taskTitle: 'Worker 1',
            agentId: '1',
            inputTokens: 300,
            outputTokens: 150,
          },
          '2024-01-01T10:00:40Z',
        ),
      ];

      const { tasks } = groupEventsByTask(events);

      // Should have 3 task groups
      expect(tasks).toHaveLength(3);

      // Find each task by its ID
      const taskA = tasks.find((t) => t.id === 'task-A');
      const taskB = tasks.find((t) => t.id === 'task-B');
      const taskC = tasks.find((t) => t.id === 'task-C');

      expect(taskA).toBeDefined();
      expect(taskB).toBeDefined();
      expect(taskC).toBeDefined();

      // All tasks should be completed
      expect(taskA!.status).toBe('completed');
      expect(taskB!.status).toBe('completed');
      expect(taskC!.status).toBe('completed');

      // Worker 1 (task-A) should have ONLY agent 1's events
      const taskAStreamEvents = taskA!.events.filter((e) => e.type.startsWith('stream.'));
      const taskAAgentIds = new Set(
        taskAStreamEvents.map((e) => (e.payload as Record<string, unknown>).agentId),
      );
      expect(taskAAgentIds).toEqual(new Set(['1']));
      // task.started + 3 stream events from agent 1 (text, thinking, text, text) + task.completed = should have agent 1 events only
      expect(taskAStreamEvents).toHaveLength(4); // text, thinking, more text, final text

      // Worker 2 (task-B) should have ONLY agent 2's events
      const taskBStreamEvents = taskB!.events.filter((e) => e.type.startsWith('stream.'));
      const taskBAgentIds = new Set(
        taskBStreamEvents.map((e) => (e.payload as Record<string, unknown>).agentId),
      );
      expect(taskBAgentIds).toEqual(new Set(['2']));
      expect(taskBStreamEvents).toHaveLength(2); // tool_use, text

      // Worker 3 (task-C) should have ONLY agent 3's events
      const taskCStreamEvents = taskC!.events.filter((e) => e.type.startsWith('stream.'));
      const taskCAgentIds = new Set(
        taskCStreamEvents.map((e) => (e.payload as Record<string, unknown>).agentId),
      );
      expect(taskCAgentIds).toEqual(new Set(['3']));
      expect(taskCStreamEvents).toHaveLength(3); // text, tool_use, more text
    });

    it('should not cross-contaminate events when agents complete in different order', () => {
      // Agent 3 finishes first, then agent 1, then agent 2
      const events: YaraEvent[] = [
        makeEvent('task.started', { taskId: 'A', taskTitle: 'Task A', agentId: '1', iteration: 1 }),
        makeEvent('task.started', { taskId: 'B', taskTitle: 'Task B', agentId: '2', iteration: 2 }),
        makeEvent('task.started', { taskId: 'C', taskTitle: 'Task C', agentId: '3', iteration: 3 }),

        makeEvent('stream.text', { agentId: '3', text: 'agent 3 work' }),
        makeEvent('task.completed', {
          taskId: 'C',
          agentId: '3',
          inputTokens: 10,
          outputTokens: 5,
        }),

        makeEvent('stream.text', { agentId: '1', text: 'agent 1 still working' }),
        makeEvent('task.completed', {
          taskId: 'A',
          agentId: '1',
          inputTokens: 20,
          outputTokens: 10,
        }),

        makeEvent('stream.text', { agentId: '2', text: 'agent 2 still working' }),
        makeEvent('task.completed', {
          taskId: 'B',
          agentId: '2',
          inputTokens: 30,
          outputTokens: 15,
        }),
      ];

      const { tasks } = groupEventsByTask(events);

      const taskA = tasks.find((t) => t.id === 'A')!;
      const taskB = tasks.find((t) => t.id === 'B')!;
      const taskC = tasks.find((t) => t.id === 'C')!;

      // Each task's stream events should only contain events from its own agent
      const aStream = taskA.events.filter((e) => e.type === 'stream.text');
      const bStream = taskB.events.filter((e) => e.type === 'stream.text');
      const cStream = taskC.events.filter((e) => e.type === 'stream.text');

      expect(aStream).toHaveLength(1);
      expect((aStream[0].payload as Record<string, unknown>).agentId).toBe('1');
      expect((aStream[0].payload as Record<string, unknown>).text).toBe('agent 1 still working');

      expect(bStream).toHaveLength(1);
      expect((bStream[0].payload as Record<string, unknown>).agentId).toBe('2');

      expect(cStream).toHaveLength(1);
      expect((cStream[0].payload as Record<string, unknown>).agentId).toBe('3');
    });
  });

  describe('stale-task detection', () => {
    it('marks a running task as interrupted when the loop is terminal', () => {
      const events: YaraEvent[] = [
        makeEvent('task.started', { taskId: 'task-1', taskTitle: 'T1', iteration: 1 }),
        makeEvent('stream.text', { text: 'working...' }),
        // No task.completed — loop ended with the task still "running".
      ];

      const { tasks } = groupEventsByTask(events, { loopState: 'completed' });
      expect(tasks).toHaveLength(1);
      expect(tasks[0].status).toBe('interrupted');
      expect(tasks[0].interrupted).toBe(true);
    });

    it('marks a running task as interrupted after silence exceeds the threshold', () => {
      const oldTs = '2024-01-01T00:00:00Z';
      const events: YaraEvent[] = [
        makeEvent('task.started', { taskId: 'task-1', taskTitle: 'T1', iteration: 1 }, oldTs),
        makeEvent('stream.text', { text: 'last sign of life' }, oldTs),
      ];

      const now = Date.parse('2024-01-01T01:00:00Z'); // 1 hour later
      const { tasks } = groupEventsByTask(events, {
        loopState: 'running',
        staleThresholdSeconds: 30 * 60,
        now,
      });
      expect(tasks[0].status).toBe('interrupted');
    });

    it('leaves a recently-active running task alone', () => {
      const recentTs = new Date().toISOString();
      const events: YaraEvent[] = [
        makeEvent('task.started', { taskId: 'task-1', taskTitle: 'T1', iteration: 1 }, recentTs),
        makeEvent('stream.text', { text: 'just now' }, recentTs),
      ];

      const { tasks } = groupEventsByTask(events, { loopState: 'running' });
      expect(tasks[0].status).toBe('running');
      expect(tasks[0].interrupted).toBeUndefined();
    });

    it('does not touch completed or failed tasks', () => {
      const events: YaraEvent[] = [
        makeEvent('task.started', { taskId: 'task-1', taskTitle: 'T1', iteration: 1 }),
        makeEvent('task.completed', { taskId: 'task-1', inputTokens: 1, outputTokens: 1 }),
      ];
      const { tasks } = groupEventsByTask(events, { loopState: 'completed' });
      expect(tasks[0].status).toBe('completed');
    });
  });
});

describe('monitorEvents filtering — BUG REPRODUCTION', () => {
  // This tests the monitor filtering logic from LoopDetailPage.tsx
  // Fixed version uses agentId→taskId mapping instead of sequential gate.

  function filterMonitorEvents(eventList: YaraEvent[], taskFilter: string): YaraEvent[] {
    if (taskFilter === 'all') {
      return eventList.filter((e) => e.type.startsWith('stream.') && e.type !== 'stream.usage');
    }
    // Build agentId → taskId map
    const agentToTask = new Map<string, string>();
    for (const e of eventList) {
      if (e.type === 'task.started') {
        const p = e.payload as Record<string, unknown>;
        const taskId = String(p.taskId ?? '');
        const agentId = p.agentId != null ? String(p.agentId) : undefined;
        if (agentId && taskId) {
          agentToTask.set(agentId, taskId);
        }
      }
    }
    const filtered: YaraEvent[] = [];
    for (const e of eventList) {
      if (e.type.startsWith('stream.') && e.type !== 'stream.usage') {
        const p = e.payload as Record<string, unknown>;
        const agentId = p.agentId != null ? String(p.agentId) : undefined;
        const ownerTaskId = agentId ? agentToTask.get(agentId) : undefined;
        if (ownerTaskId === taskFilter) {
          filtered.push(e);
        }
      }
    }
    return filtered;
  }

  it('should return only events from the filtered task in parallel mode', () => {
    const events: YaraEvent[] = [
      makeEvent('task.started', { taskId: 'task-A', agentId: '1' }),
      makeEvent('task.started', { taskId: 'task-B', agentId: '2' }),
      makeEvent('task.started', { taskId: 'task-C', agentId: '3' }),

      // Interleaved stream events
      makeEvent('stream.text', { agentId: '1', text: 'from A' }),
      makeEvent('stream.text', { agentId: '2', text: 'from B' }),
      makeEvent('stream.text', { agentId: '3', text: 'from C' }),

      // B completes first
      makeEvent('task.completed', { taskId: 'task-B', agentId: '2' }),

      // More events from A and C after B completed
      makeEvent('stream.text', { agentId: '1', text: 'more from A' }),
      makeEvent('stream.text', { agentId: '3', text: 'more from C' }),

      makeEvent('task.completed', { taskId: 'task-C', agentId: '3' }),
      makeEvent('stream.text', { agentId: '1', text: 'final from A' }),
      makeEvent('task.completed', { taskId: 'task-A', agentId: '1' }),
    ];

    // Filter for task-A: should get all 3 stream events from agent 1
    const resultA = filterMonitorEvents(events, 'task-A');
    expect(resultA).toHaveLength(3);
    expect(resultA.every((e) => (e.payload as Record<string, unknown>).agentId === '1')).toBe(true);

    // Filter for task-B: should get 1 stream event from agent 2
    const resultB = filterMonitorEvents(events, 'task-B');
    expect(resultB).toHaveLength(1);
    expect((resultB[0].payload as Record<string, unknown>).agentId).toBe('2');

    // Filter for task-C: should get 2 stream events from agent 3
    const resultC = filterMonitorEvents(events, 'task-C');
    expect(resultC).toHaveLength(2);
    expect(resultC.every((e) => (e.payload as Record<string, unknown>).agentId === '3')).toBe(true);
  });
});
