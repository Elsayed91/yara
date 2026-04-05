import { useCallback, useEffect, useRef, useState } from 'react';
import type { ConflictInfo, BlockedTaskInfo } from '../types/events';
import { api } from '../api/rest';
import { StatusBadge } from '../components/shared/StatusBadge';
import { ConflictDiffViewer } from '../components/conflict/ConflictDiffViewer';
import { ResolutionPanel } from '../components/conflict/ResolutionPanel';

interface ConflictDetail extends ConflictInfo {
  files?: Array<{
    path: string;
    oursContent?: string;
    theirsContent?: string;
    conflictMarkers?: string;
  }>;
}

export function ConflictsPage() {
  const [conflicts, setConflicts] = useState<ConflictInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [detail, setDetail] = useState<ConflictDetail | null>(null);

  const errorCountRef = useRef(0);

  const fetchConflicts = useCallback(() => {
    api
      .getConflicts()
      .then((data) => {
        setConflicts(data);
        setError(null);
        errorCountRef.current = 0;
      })
      .catch((e) => {
        errorCountRef.current++;
        setError(e.message ?? 'Failed to load conflicts');
      })
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    fetchConflicts();
    // Exponential backoff: 5s, 10s, 20s, 40s — caps at 40s on repeated errors.
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    const schedule = () => {
      const delay = Math.min(5000 * Math.pow(2, errorCountRef.current), 40000);
      timer = setTimeout(() => {
        if (!active) return;
        fetchConflicts();
        schedule();
      }, delay);
    };
    schedule();
    return () => { active = false; clearTimeout(timer); };
  }, [fetchConflicts]);

  // Fetch detail when a conflict is selected.
  useEffect(() => {
    if (!selectedId) {
      setDetail(null);
      return;
    }
    api
      .getConflict(selectedId)
      .then(setDetail)
      .catch(() => setDetail(null));
  }, [selectedId]);

  const selected = conflicts.find((c) => c.conflictId === selectedId);

  // If a conflict is selected, show the detail/resolution view.
  if (selected && selectedId) {
    return (
      <div className="space-y-8 animate-entrance-fade">
        {/* Header */}
        <div className="flex flex-col md:flex-row md:items-end justify-between gap-6 animate-entrance">
          <div>
            <nav className="flex items-center gap-2 text-[0.6875rem] font-mono text-on-surface-variant uppercase tracking-widest mb-2">
              <button onClick={() => setSelectedId(null)} aria-label="Back to conflicts list" className="hover:text-primary transition-colors">
                Conflicts
              </button>
              <span className="material-symbols-outlined text-[10px]" aria-hidden="true">chevron_right</span>
              <span className="text-on-surface">{selectedId.slice(0, 12)}</span>
            </nav>
            <div className="flex items-center gap-2 mb-2">
              <StatusBadge state={selected.status} />
              <span className="text-on-surface-variant font-mono text-sm">{selected.conflictId.slice(0, 16)}</span>
            </div>
            <h2 className="text-3xl font-light text-on-surface tracking-tight mb-2">Resolve Merge Conflict</h2>
            {/* Task & pipeline context */}
            {(selected.taskTitle || selected.pipeline) && (
              <div className="flex items-center gap-3 mb-2 text-sm">
                {selected.taskTitle && (
                  <span className="text-on-surface-variant">
                    <span className="text-on-surface-variant/50">Task:</span>{' '}
                    <span className="text-on-surface font-medium">{selected.taskTitle}</span>
                  </span>
                )}
                {selected.pipeline && (
                  <span className="px-2 py-0.5 bg-primary-container/20 text-primary rounded text-xs font-mono border border-primary/10">
                    {selected.pipeline}
                  </span>
                )}
              </div>
            )}
            <div className="flex items-center gap-3 font-mono text-sm text-on-surface-variant bg-surface-container-low p-3 rounded-md border border-outline-variant/10">
              <span className="text-primary">{selected.conflictedFiles[0] ?? 'unknown'}</span>
              {selected.conflictedFiles.length > 1 && (
                <span className="text-on-surface-variant/50">+{selected.conflictedFiles.length - 1} more</span>
              )}
              <span className="material-symbols-outlined text-xs" aria-hidden="true">arrow_forward</span>
              <div className="flex items-center gap-2">
                <span className="bg-surface-container-highest px-2 py-0.5 rounded text-on-surface">
                  {selected.targetBranch}
                </span>
                <span className="text-xs">←</span>
                <span className="bg-primary-container/30 text-primary px-2 py-0.5 rounded border border-primary/20">
                  {selected.branch}
                </span>
              </div>
            </div>
            {/* AI attempt notice */}
            {selected.aiAttempted && selected.aiError && (
              <div className="mt-2 flex items-start gap-2 text-xs bg-error-container/10 text-error-dim border border-error/10 rounded-md px-3 py-2">
                <span className="material-symbols-outlined text-sm mt-px" aria-hidden="true">smart_toy</span>
                <span>AI resolution attempted but failed: {selected.aiError}</span>
              </div>
            )}
          </div>
        </div>

        {/* Resolution Grid */}
        <div className="grid grid-cols-12 gap-6">
          {/* Diff Viewer */}
          <div className="col-span-12 lg:col-span-9 space-y-4">
            {(detail?.files ?? selected.conflictedFiles.map((f) => ({ path: f }))).map((file) => {
              const f = file as { path: string; oursContent?: string; theirsContent?: string; conflictMarkers?: string };
              return (
                <ConflictDiffViewer
                  key={f.path}
                  filePath={f.path}
                  oursContent={f.oursContent}
                  theirsContent={f.theirsContent}
                  conflictMarkers={f.conflictMarkers}
                />
              );
            })}
          </div>

          {/* Resolution Panel + Blocked Tasks */}
          <div className="col-span-12 lg:col-span-3 space-y-4">
            {/* Blocked tasks warning */}
            {selected.blockedTasks && selected.blockedTasks.length > 0 && (
              <div className="bg-error-container/5 border border-error/15 rounded-md p-4">
                <div className="flex items-center gap-2 text-error-dim text-xs font-mono uppercase tracking-widest mb-3">
                  <span className="material-symbols-outlined text-sm" aria-hidden="true">block</span>
                  Blocking {selected.blockedTasks.length} task{selected.blockedTasks.length > 1 ? 's' : ''}
                </div>
                <div className="space-y-2">
                  {selected.blockedTasks.map((bt: BlockedTaskInfo) => (
                    <div key={bt.taskId} className="text-xs bg-surface-container-lowest rounded px-3 py-2 border border-outline-variant/10">
                      <div className="text-on-surface font-medium truncate">{bt.title}</div>
                      {bt.pipeline && (
                        <span className="text-primary/60 font-mono">{bt.pipeline}</span>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            )}
            <ResolutionPanel
              onResolveAI={async () => {
                await api.resolveConflictAI(selectedId);
                fetchConflicts();
                setSelectedId(null);
              }}
              onKeepOurs={async () => {
                await api.resolveConflict(selectedId, 'keep_ours');
                fetchConflicts();
                setSelectedId(null);
              }}
              onAcceptTheirs={async () => {
                await api.resolveConflict(selectedId, 'keep_theirs');
                fetchConflicts();
                setSelectedId(null);
              }}
              onAbort={async () => {
                await api.abortConflict(selectedId);
                fetchConflicts();
                setSelectedId(null);
              }}
            />
          </div>
        </div>
      </div>
    );
  }

  // Conflict list view.
  return (
    <div className="space-y-8">
      <div className="animate-entrance">
        <h1 className="text-2xl sm:text-4xl font-light tracking-tight text-on-surface">Conflicts</h1>
        <p className="text-sm text-on-surface-variant mt-1">Merge conflicts requiring intervention</p>
      </div>


      {loading ? (
        <div className="text-center py-12 text-on-surface-variant/40 font-mono text-xs uppercase tracking-widest">
          Loading...
        </div>
      ) : error ? (
        <div className="flex flex-col items-center justify-center min-h-[400px] text-error-dim">
          <span className="material-symbols-outlined text-4xl mb-4 opacity-50" aria-hidden="true">error</span>
          <p className="text-sm font-mono">{error}</p>
          <button
            onClick={fetchConflicts}
            className="mt-4 px-5 py-2.5 text-sm font-medium border border-outline-variant/20 rounded hover:bg-surface-container-high transition-colors text-on-surface-variant focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            Retry
          </button>
        </div>
      ) : conflicts.length === 0 ? (
        <div className="flex flex-col items-center justify-center min-h-[400px] text-on-surface-variant animate-entrance">
          <div className="relative mb-6">
            <span className="material-symbols-outlined text-5xl opacity-20" aria-hidden="true">call_merge</span>
          </div>
          <p className="text-sm font-mono uppercase tracking-widest opacity-40">No conflicts</p>
          <p className="text-xs mt-2 opacity-25">All clear</p>
        </div>
      ) : (
        <div className="space-y-4">
          {conflicts.map((c) => (
            <button
              key={c.conflictId}
              onClick={() => setSelectedId(c.conflictId)}
              className="w-full text-left bg-surface-container-lowest ghost-border rounded-md p-5 card-hover-lift focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary animate-entrance stagger-1"
            >
              <div className="flex items-start justify-between mb-4">
                <div>
                  <div className="flex items-center gap-3 mb-2">
                    <StatusBadge state={c.status} />
                    <span className="text-[10px] font-mono text-on-surface-variant">
                      {c.conflictId.slice(0, 12)}
                    </span>
                  </div>
                  <div className="flex items-center gap-3 font-mono text-sm text-on-surface-variant">
                    <span className="text-primary">{c.branch}</span>
                    <span className="material-symbols-outlined text-xs" aria-hidden="true">arrow_forward</span>
                    <span className="bg-surface-container-highest px-2 py-0.5 rounded text-on-surface">
                      {c.targetBranch}
                    </span>
                  </div>
                </div>
                <span className="material-symbols-outlined text-on-surface-variant text-sm" aria-hidden="true">chevron_right</span>
              </div>

              {/* Task context row */}
              {(c.taskTitle || c.pipeline) && (
                <div className="flex items-center gap-3 mb-3 text-xs">
                  {c.taskTitle && (
                    <span className="text-on-surface-variant truncate max-w-[300px]">
                      {c.taskTitle}
                    </span>
                  )}
                  {c.pipeline && (
                    <span className="px-1.5 py-0.5 bg-primary-container/20 text-primary rounded text-[10px] font-mono border border-primary/10 shrink-0">
                      {c.pipeline}
                    </span>
                  )}
                  {c.aiAttempted && (
                    <span className="px-1.5 py-0.5 bg-error-container/10 text-error-dim rounded text-[10px] font-mono border border-error/10 shrink-0">
                      AI failed
                    </span>
                  )}
                </div>
              )}

              <div className="flex items-center justify-between gap-4">
                <div className="flex flex-wrap gap-2">
                  {c.conflictedFiles.map((file) => (
                    <span
                      key={file}
                      className="px-2 py-1 bg-surface-container-high rounded border border-outline-variant/15 text-[10px] font-mono text-on-surface flex items-center gap-2"
                    >
                      <span className="material-symbols-outlined text-[12px] text-primary-dim" aria-hidden="true">description</span>
                      {file}
                    </span>
                  ))}
                </div>
                {c.blockedTasks && c.blockedTasks.length > 0 && (
                  <span className="shrink-0 flex items-center gap-1.5 px-2 py-1 bg-error-container/10 text-error-dim rounded text-[10px] font-mono border border-error/10">
                    <span className="material-symbols-outlined text-[12px]" aria-hidden="true">block</span>
                    {c.blockedTasks.length} blocked
                  </span>
                )}
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
