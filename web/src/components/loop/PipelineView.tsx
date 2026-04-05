import { useMemo } from 'react';
import type { YaraEvent } from '../../types/events';

interface PipelineTask {
  id: string;
  title: string;
  pipeline: string;
  status: 'pending' | 'running' | 'completed' | 'failed';
}

interface PipelineLane {
  name: string;
  tasks: PipelineTask[];
  completed: number;
  total: number;
}

interface PipelineViewProps {
  events: YaraEvent[];
}

/**
 * Derives pipeline lanes and task statuses from the event stream.
 * Each task.started event may carry a `pipeline` field; tasks are grouped
 * into lanes by pipeline name and ordered by first appearance.
 */
function derivePipelines(events: YaraEvent[]): PipelineLane[] {
  const taskMap = new Map<string, PipelineTask>();
  const pipelineOrder: string[] = [];
  const pipelineSet = new Set<string>();

  for (const evt of events) {
    const p = (evt.payload ?? {}) as Record<string, unknown>;
    const taskId = String(p.taskId ?? p.taskTitle ?? '');
    const pipeline = String(p.pipeline ?? '');

    if (evt.type === 'task.started' && pipeline && taskId) {
      if (!pipelineSet.has(pipeline)) {
        pipelineSet.add(pipeline);
        pipelineOrder.push(pipeline);
      }
      if (!taskMap.has(taskId)) {
        taskMap.set(taskId, {
          id: taskId,
          title: String(p.taskTitle ?? taskId),
          pipeline,
          status: 'running',
        });
      } else {
        taskMap.get(taskId)!.status = 'running';
      }
    }

    if (evt.type === 'task.completed' && taskId && taskMap.has(taskId)) {
      taskMap.get(taskId)!.status = 'completed';
    }
    if (evt.type === 'task.failed' && taskId && taskMap.has(taskId)) {
      taskMap.get(taskId)!.status = 'failed';
    }
  }

  return pipelineOrder.map((name) => {
    const tasks = Array.from(taskMap.values()).filter((t) => t.pipeline === name);
    return {
      name,
      tasks,
      completed: tasks.filter((t) => t.status === 'completed').length,
      total: tasks.length,
    };
  });
}

const STATUS_STYLES: Record<string, { bg: string; ring: string; icon: string }> = {
  completed: { bg: 'bg-success/20', ring: 'ring-success/40', icon: 'check_circle' },
  running: { bg: 'bg-primary/20', ring: 'ring-primary/40', icon: 'pending' },
  failed: { bg: 'bg-error/20', ring: 'ring-error/40', icon: 'error' },
  pending: { bg: 'bg-surface-variant/30', ring: 'ring-outline-variant/20', icon: 'radio_button_unchecked' },
};

export function PipelineView({ events }: PipelineViewProps) {
  const pipelines = useMemo(() => derivePipelines(events), [events]);

  if (pipelines.length === 0) {
    return null;
  }

  const allDone = pipelines.every((p) => p.completed === p.total && p.total > 0);

  return (
    <div className="bg-surface-container-lowest ghost-border rounded-lg p-5 mb-4">
      <div className="flex items-center justify-between mb-4">
        <h3 className="text-[0.6875rem] font-mono text-on-surface-variant uppercase tracking-widest">
          Pipeline Progress
        </h3>
        {allDone && (
          <span className="text-[10px] font-mono text-success uppercase tracking-widest flex items-center gap-1">
            <span className="material-symbols-outlined text-xs" aria-hidden="true" style={{ fontVariationSettings: "'FILL' 1" }}>check_circle</span>
            All pipelines complete
          </span>
        )}
      </div>

      {/* Swim lanes */}
      <div className="space-y-3">
        {pipelines.map((pipeline) => {
          const progress = pipeline.total > 0 ? (pipeline.completed / pipeline.total) * 100 : 0;
          const isActive = pipeline.tasks.some((t) => t.status === 'running');

          return (
            <div key={pipeline.name} className="group">
              {/* Lane header */}
              <div className="flex items-center justify-between mb-2">
                <div className="flex items-center gap-2">
                  <span className={`w-2 h-2 rounded-full ${isActive ? 'bg-primary animate-pulse' : progress === 100 ? 'bg-success' : 'bg-surface-variant'}`} />
                  <span className="text-sm font-semibold text-on-surface">{pipeline.name}</span>
                </div>
                <span className="text-[10px] font-mono text-on-surface-variant">
                  {pipeline.completed}/{pipeline.total}
                </span>
              </div>

              {/* Progress bar */}
              <div className="h-1 bg-surface-variant/50 rounded-full mb-3 overflow-hidden">
                <div
                  className={`h-full rounded-full transition-all duration-700 ${progress === 100 ? 'bg-success' : 'gradient-progress'}`}
                  style={{ width: `${progress}%` }}
                />
              </div>

              {/* Task steps as a horizontal flow */}
              <div className="flex items-center gap-1 overflow-x-auto pb-1">
                {pipeline.tasks.map((task, i) => {
                  const style = STATUS_STYLES[task.status] ?? STATUS_STYLES.pending;
                  return (
                    <div key={task.id} className="flex items-center shrink-0">
                      {/* Task node */}
                      <div
                        className={`flex items-center gap-1.5 px-2.5 py-1.5 rounded-md ring-1 ${style.bg} ${style.ring} transition-all`}
                        title={`${task.title} (${task.status})`}
                      >
                        <span
                          className={`material-symbols-outlined text-xs ${task.status === 'running' ? 'text-primary animate-pulse' : ''}`}
                          aria-hidden="true"
                          style={task.status === 'completed' || task.status === 'failed' ? { fontVariationSettings: "'FILL' 1" } : undefined}
                        >
                          {style.icon}
                        </span>
                        <span className="text-[10px] font-mono text-on-surface truncate max-w-[140px]">
                          {task.title}
                        </span>
                      </div>

                      {/* Connector arrow */}
                      {i < pipeline.tasks.length - 1 && (
                        <span className="material-symbols-outlined text-[10px] text-on-surface-variant/20 mx-0.5 shrink-0" aria-hidden="true">
                          chevron_right
                        </span>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>

      {/* Merge indicator */}
      {pipelines.length > 1 && (
        <div className="mt-4 pt-3 border-t border-outline-variant/10 flex items-center gap-2">
          <span className="material-symbols-outlined text-sm text-on-surface-variant/40" aria-hidden="true">call_merge</span>
          <span className="text-[10px] font-mono text-on-surface-variant/40 uppercase tracking-widest">
            {allDone ? 'Merged to base' : 'Merge on completion'}
          </span>
        </div>
      )}
    </div>
  );
}
