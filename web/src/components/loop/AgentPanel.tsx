interface AgentInfo {
  engine: string;
  mode: string;
  maxParallel?: number;
  pipelineCount?: number;
}

export function AgentPanel({ engine, mode, maxParallel, pipelineCount }: AgentInfo) {
  return (
    <div className="p-5 ghost-border bg-surface-container-lowest rounded-lg">
      <div className="flex items-center justify-between mb-4">
        <h3 className="text-[0.6875rem] font-bold text-on-surface-variant uppercase tracking-widest">
          Agent Identity
        </h3>
        <span
          className="material-symbols-outlined text-primary-dim"
          aria-hidden="true"
          style={{ fontVariationSettings: "'FILL' 1" }}
        >
          smart_toy
        </span>
      </div>
      <div className="space-y-3">
        <div className="flex justify-between items-center border-b border-outline-variant/10 pb-2">
          <span className="text-sm text-on-surface-variant">Engine</span>
          <span className="text-sm font-semibold text-on-surface">{engine}</span>
        </div>
        <div className="flex justify-between items-center border-b border-outline-variant/10 pb-2">
          <span className="text-sm text-on-surface-variant">Mode</span>
          <span className="text-sm font-semibold text-on-surface capitalize">{mode}</span>
        </div>
        {(mode === 'parallel' || mode === 'pipeline') && maxParallel && (
          <div className="flex justify-between items-center border-b border-outline-variant/10 pb-2">
            <span className="text-sm text-on-surface-variant">
              {mode === 'pipeline' ? 'Max Concurrent' : 'Max Parallel'}
            </span>
            <span className="text-sm font-semibold text-on-surface">{maxParallel}</span>
          </div>
        )}
        {mode === 'pipeline' && pipelineCount != null && pipelineCount > 0 && (
          <div className="flex justify-between items-center border-b border-outline-variant/10 pb-2">
            <span className="text-sm text-on-surface-variant">Pipelines</span>
            <span className="text-sm font-semibold text-on-surface">{pipelineCount}</span>
          </div>
        )}
        <div className="flex justify-between items-center">
          <span className="text-sm text-on-surface-variant">Safety</span>
          <span className="px-1.5 py-0.5 rounded-sm bg-tertiary-fixed-dim/20 text-tertiary-fixed-dim text-[10px] font-bold uppercase tracking-tight">
            Sandbox
          </span>
        </div>
      </div>
    </div>
  );
}
