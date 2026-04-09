import { useEffect, useMemo, useRef, useState } from 'react';
import { useLoopStore, selectProjects, mergeDiscovered } from '../stores/loopStore';
import { useDiscoveredStore } from '../stores/discoveredStore';
import { useHotkeys } from '../hooks/useHotkeys';
import { StatusBadge } from '../components/shared/StatusBadge';
import { api } from '../api/rest';

const statusConfig = {
  active: { label: 'Active', dotClass: 'bg-primary', badgeClass: 'bg-primary/10 border-primary/20 text-primary', barClass: 'bg-primary' },
  stopped: { label: 'Stopped', dotClass: 'bg-warning', badgeClass: 'bg-warning/10 border-warning/20 text-warning', barClass: 'bg-warning' },
  completed: { label: 'Complete', dotClass: 'bg-on-surface-variant/40', badgeClass: 'bg-surface-container-high border-outline-variant/20 text-on-surface-variant', barClass: 'bg-on-surface-variant/30' },
  idle: { label: 'Idle', dotClass: 'bg-outline-variant', badgeClass: 'bg-surface-container-high border-outline-variant/20 text-on-surface-variant', barClass: 'bg-outline-variant/30' },
};

type StatusFilter = 'all' | 'active' | 'stopped' | 'completed';

export function ProjectsPage({ onSelectLoop, expandProject }: { onSelectLoop?: (loopId: string, projectName?: string) => void; expandProject?: string }) {
  const baseProjects = useLoopStore(selectProjects);
  const discovered = useDiscoveredStore((s) => s.discovered);
  const projects = useMemo(() => mergeDiscovered(baseProjects, discovered), [baseProjects, discovered]);
  const loopCount = useLoopStore((s) => Object.keys(s.loops).length);
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set());
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const searchRef = useRef<HTMLInputElement>(null);

  useHotkeys(useMemo(() => ({
    '/': () => searchRef.current?.focus(),
  }), []));

  // Auto-expand a project when navigated to from breadcrumb
  const expandedOnce = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (expandProject && expandProject !== expandedOnce.current) {
      expandedOnce.current = expandProject;
      const match = projects.find((p) => p.name === expandProject || p.dir === expandProject);
      if (match) {
        setExpanded(new Set([match.dir]));
      }
    }
  }, [expandProject, projects]);

  const filtered = useMemo(() => {
    return projects.filter((p) => {
      if (statusFilter !== 'all' && p.status !== statusFilter) return false;
      if (search) {
        const q = search.toLowerCase();
        return p.name.toLowerCase().includes(q) || p.dir.toLowerCase().includes(q);
      }
      return true;
    });
  }, [projects, search, statusFilter]);

  const toggleExpand = (dir: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(dir)) next.delete(dir);
      else next.add(dir);
      return next;
    });
  };

  const filterButtons: { value: StatusFilter; label: string }[] = [
    { value: 'all', label: 'All' },
    { value: 'active', label: 'Active' },
    { value: 'stopped', label: 'Stopped' },
    { value: 'completed', label: 'Completed' },
  ];

  return (
    <div className="animate-entrance flex flex-col" style={{ minHeight: 'calc(100dvh - 5rem)' }}>
      {/* Search + filter bar */}
      <div className="flex flex-wrap items-center gap-3 mb-4 shrink-0">
        <div className="flex items-center bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-3 py-2 flex-1 min-w-[200px] max-w-sm">
          <span className="material-symbols-outlined text-on-surface-variant/50 text-sm mr-2" aria-hidden="true">search</span>
          <input
            ref={searchRef}
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search projects..."
            aria-label="Search projects (press / to focus)"
            className="bg-transparent border-none focus:outline-none text-sm w-full text-on-surface placeholder:text-on-surface-variant/50"
          />
          {search && (
            <button
              onClick={() => setSearch('')}
              className="min-w-[44px] min-h-[44px] flex items-center justify-center text-on-surface-variant/50 hover:text-on-surface-variant"
            >
              <span className="material-symbols-outlined text-sm" aria-hidden="true">close</span>
            </button>
          )}
        </div>
        <div className="flex items-center gap-1 bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-0.5">
          {filterButtons.map(({ value, label }) => (
            <button
              key={value}
              onClick={() => setStatusFilter(value)}
              className={`px-3 py-1.5 text-[10px] font-bold uppercase tracking-wider rounded-md transition-all ${
                statusFilter === value
                  ? 'bg-surface-container-high text-on-surface'
                  : 'text-on-surface-variant/50 hover:text-on-surface-variant'
              }`}
            >
              {label}
            </button>
          ))}
        </div>
        <span className="text-[10px] text-on-surface-variant/50 font-mono ml-auto">
          {filtered.length}/{projects.length} project{projects.length !== 1 ? 's' : ''}
        </span>
      </div>

      {/* Table container */}
      {filtered.length === 0 ? (
        <div className="flex flex-col items-center justify-center flex-1 text-on-surface-variant">
          <span className="material-symbols-outlined text-5xl opacity-20 mb-6" aria-hidden="true">inventory_2</span>
          <p className="text-sm font-mono uppercase tracking-widest opacity-40">
            {projects.length === 0 ? 'No projects' : 'No matches'}
          </p>
          <p className="text-xs mt-2 opacity-25">
            {projects.length === 0 ? 'Track a project with `yara track` to get started' : 'Try a different search or filter'}
          </p>
        </div>
      ) : (
        <div className="bg-surface-container-lowest rounded-xl border border-outline-variant/10 overflow-hidden flex flex-col min-h-0 flex-1">
          {/* Column headers — hidden on mobile */}
          <div className="hidden sm:grid grid-cols-12 px-6 py-3 border-b border-outline-variant/10 shrink-0">
            <div className="col-span-5 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant/50">Project / Path</div>
            <div className="col-span-2 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant/50">Status</div>
            <div className="col-span-2 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant/50">Loops</div>
            <div className="col-span-3 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant/50">Progress</div>
          </div>

          {/* Scrollable rows */}
          <div className="overflow-y-auto flex-1 divide-y divide-outline-variant/5">
            {filtered.map((project) => {
              const isExpanded = expanded.has(project.dir);
              const cfg = statusConfig[project.status];

              return (
                <div key={project.dir}>
                  {/* Project row — stacked on mobile, grid on sm+ */}
                  <div
                    role="button"
                    tabIndex={0}
                    onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggleExpand(project.dir); } }}
                    aria-expanded={isExpanded}
                    aria-label={`${project.name} — ${cfg.label}, ${project.totalProgress}% complete`}
                    className="flex flex-col gap-3 px-4 py-4 sm:grid sm:grid-cols-12 sm:items-center sm:gap-0 sm:px-6 hover:bg-surface-container-low/50 transition-all cursor-pointer group"
                    onClick={() => toggleExpand(project.dir)}
                  >
                    {/* Name + chevron — always visible */}
                    <div className="sm:col-span-5 flex items-center gap-3 min-w-0">
                      <span
                        className={`material-symbols-outlined text-sm text-on-surface-variant/50 transition-transform duration-200 ${isExpanded ? 'rotate-90' : ''}`}
                        aria-hidden="true"
                      >
                        chevron_right
                      </span>
                      <div className="min-w-0 flex-1">
                        <span className="text-sm font-semibold text-on-surface block truncate">{project.name}</span>
                        <span className="text-[10px] font-mono text-on-surface-variant/50 block truncate" title={project.dir}>
                          {project.dir}
                        </span>
                      </div>
                      {/* Status badge inline on mobile */}
                      <div className="sm:hidden">
                        <span className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full border text-[10px] font-bold uppercase tracking-tight ${cfg.badgeClass}`}>
                          <span className={`w-1.5 h-1.5 rounded-full ${cfg.dotClass} ${project.status === 'active' ? 'motion-safe:animate-pulse' : ''}`} />
                          {cfg.label}
                        </span>
                      </div>
                    </div>

                    {/* Mobile: compact meta row */}
                    <div className="flex items-center gap-4 pl-7 sm:hidden">
                      <span className="text-xs text-on-surface-variant font-mono">
                        {project.loops.length} loop{project.loops.length !== 1 ? 's' : ''}
                        {project.running > 0 && (
                          <span className="text-primary ml-1">({project.running} running)</span>
                        )}
                      </span>
                      <span className={`text-xs font-mono ${project.status === 'active' ? 'text-primary' : 'text-on-surface-variant/50'}`}>
                        {project.totalProgress}%
                      </span>
                      <div className="flex-1 h-1 bg-surface-container-high rounded-full overflow-hidden">
                        <div
                          className={`h-full rounded-full transition-transform duration-500 origin-left ${cfg.barClass}`}
                          style={{ transform: `scaleX(${project.totalProgress / 100})` }}
                        />
                      </div>
                    </div>

                    {/* Desktop columns — hidden on mobile */}
                    <div className="hidden sm:block sm:col-span-2">
                      <span className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full border text-[10px] font-bold uppercase tracking-tight ${cfg.badgeClass}`}>
                        <span className={`w-1.5 h-1.5 rounded-full ${cfg.dotClass} ${project.status === 'active' ? 'motion-safe:animate-pulse' : ''}`} />
                        {cfg.label}
                      </span>
                    </div>

                    <div className="hidden sm:block sm:col-span-2 text-xs text-on-surface-variant font-mono">
                      {project.loops.length} loop{project.loops.length !== 1 ? 's' : ''}
                      {project.running > 0 && (
                        <span className="text-primary ml-1">({project.running} running)</span>
                      )}
                    </div>

                    <div className="hidden sm:block sm:col-span-3 pr-8">
                      <div className="flex flex-col gap-1.5">
                        <div className="flex justify-between text-[10px] font-mono">
                          <span className="text-on-surface-variant/50">
                            {project.totalProgress === 100 ? 'Complete' : project.status === 'active' ? 'Processing...' : ''}
                          </span>
                          <span className={project.status === 'active' ? 'text-primary' : 'text-on-surface-variant/50'}>
                            {project.totalProgress}%
                          </span>
                        </div>
                        <div className="w-full h-1 bg-surface-container-high rounded-full overflow-hidden">
                          <div
                            className={`h-full rounded-full transition-transform duration-500 origin-left ${cfg.barClass}`}
                            style={{ transform: `scaleX(${project.totalProgress / 100})` }}
                          />
                        </div>
                      </div>
                    </div>
                  </div>

                  {/* Expanded loops + discovered files */}
                  {isExpanded && (
                    <div className="bg-surface-container/30 border-t border-outline-variant/5">
                      {project.loops.map((loop) => {
                        const progress = loop.tasksTotal > 0
                          ? Math.round((loop.tasksDone / loop.tasksTotal) * 100)
                          : 0;

                        return (
                          <button
                            key={loop.id}
                            onClick={() => onSelectLoop?.(loop.id, project.name)}
                            className="w-full text-left flex flex-col gap-2 px-4 py-3 sm:grid sm:grid-cols-12 sm:items-center sm:gap-0 sm:px-6 hover:bg-surface-container-low/50 transition-colors border-b border-outline-variant/5 last:border-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary"
                          >
                            <div className="sm:col-span-5 flex items-center gap-3 sm:pl-7">
                              <StatusBadge state={loop.state} />
                              <span className="text-xs font-mono text-on-surface-variant truncate">
                                {loop.id.slice(0, 16)}
                              </span>
                              <span className="material-symbols-outlined text-sm text-on-surface-variant/50 ml-auto sm:hidden" aria-hidden="true">chevron_right</span>
                            </div>
                            <div className="flex items-center gap-3 pl-0 sm:contents text-[10px] font-mono text-on-surface-variant">
                              <span className="sm:col-span-2">
                                {loop.mode === 'parallel' ? 'Parallel' : 'Sequential'}
                              </span>
                              <span className="sm:col-span-2 text-xs">
                                {loop.engine} · {loop.tasksDone}/{loop.tasksTotal}
                              </span>
                            </div>
                            <div className="sm:col-span-3 sm:pr-8">
                              <div className="flex items-center gap-3">
                                <div className="flex-1 h-1 bg-surface-container-high rounded-full overflow-hidden">
                                  <div
                                    className={`h-full rounded-full transition-transform duration-500 origin-left ${loop.state === 'running' ? 'gradient-progress' : 'bg-on-surface-variant/20'}`}
                                    style={{ transform: `scaleX(${progress / 100})` }}
                                  />
                                </div>
                                <span className="material-symbols-outlined text-sm text-on-surface-variant/50 hidden sm:inline" aria-hidden="true">chevron_right</span>
                              </div>
                            </div>
                          </button>
                        );
                      })}

                      {/* Discovered task files (not yet running) */}
                      {project.discoveredFiles.map((file) => {
                        const progress = file.tasksTotal > 0
                          ? Math.round((file.tasksDone / file.tasksTotal) * 100)
                          : 0;
                        const fileName = file.taskFile.split('/').pop() ?? file.taskFile;
                        const canStart = file.tasksRemaining > 0;

                        return (
                          <div
                            key={file.taskFile}
                            className="w-full flex flex-col gap-2 px-4 py-3 sm:grid sm:grid-cols-12 sm:items-center sm:gap-0 sm:px-6 border-b border-outline-variant/5 last:border-0"
                          >
                            <div className="sm:col-span-5 flex items-center gap-3 sm:pl-7">
                              <span className="material-symbols-outlined text-sm text-on-surface-variant/30" aria-hidden="true">description</span>
                              <span className="text-xs font-mono text-on-surface-variant truncate" title={file.taskFile}>
                                {fileName}
                              </span>
                            </div>
                            <div className="flex items-center gap-3 pl-0 sm:contents text-[10px] font-mono text-on-surface-variant">
                              <span className="sm:col-span-2 text-on-surface-variant/50">
                                {file.tasksRemaining > 0 ? `${file.tasksRemaining} remaining` : 'All done'}
                              </span>
                              <span className="sm:col-span-2 text-xs">
                                {file.tasksDone}/{file.tasksTotal}
                              </span>
                            </div>
                            <div className="sm:col-span-3 sm:pr-8">
                              <div className="flex items-center gap-3">
                                <div className="flex-1 h-1 bg-surface-container-high rounded-full overflow-hidden">
                                  <div
                                    className="h-full rounded-full bg-on-surface-variant/20 transition-transform duration-500 origin-left"
                                    style={{ transform: `scaleX(${progress / 100})` }}
                                  />
                                </div>
                                {canStart && (
                                  <button
                                    onClick={(e) => {
                                      e.stopPropagation();
                                      api.startLoop(project.dir, file.taskFile);
                                    }}
                                    className="text-[10px] font-bold uppercase tracking-wider text-primary hover:text-primary/80 transition-colors whitespace-nowrap"
                                  >
                                    {file.lastLoopID ? 'Continue' : 'Start'}
                                  </button>
                                )}
                              </div>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              );
            })}
          </div>

          {/* Footer */}
          <div className="px-6 py-3 border-t border-outline-variant/10 shrink-0">
            <span className="text-[10px] text-on-surface-variant/50 font-mono">
              {filtered.length} project{filtered.length !== 1 ? 's' : ''} · {loopCount} total loop{loopCount !== 1 ? 's' : ''}
            </span>
          </div>
        </div>
      )}
    </div>
  );
}
