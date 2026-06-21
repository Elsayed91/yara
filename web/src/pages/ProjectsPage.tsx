import { useMemo, useRef, useState, useCallback, memo } from 'react';
import { useLoopStore, selectProjects, mergeDiscovered } from '../stores/loopStore';
import type { Project, DiscoveredFile } from '../stores/loopStore';
import type { LoopSummary } from '../types/events';
import { useDiscoveredStore } from '../stores/discoveredStore';
import { useHotkeys } from '../hooks/useHotkeys';

const statusConfig = {
  active: {
    label: 'Active',
    dotClass: 'bg-primary',
    badgeClass: 'bg-primary/10 border-primary/20 text-primary',
    barClass: 'bg-primary',
  },
  stopped: {
    label: 'Stopped',
    dotClass: 'bg-warning',
    badgeClass: 'bg-warning/10 border-warning/20 text-warning',
    barClass: 'bg-warning',
  },
  completed: {
    label: 'Complete',
    dotClass: 'bg-on-surface-variant/40',
    badgeClass: 'bg-surface-container-high border-outline-variant/20 text-on-surface-variant',
    barClass: 'bg-on-surface-variant/30',
  },
  idle: {
    label: 'Idle',
    dotClass: 'bg-outline-variant',
    badgeClass: 'bg-surface-container-high border-outline-variant/20 text-on-surface-variant',
    barClass: 'bg-outline-variant/30',
  },
};

const loopStateIcons: Record<string, { icon: string; className: string }> = {
  running: { icon: 'sync', className: 'text-primary motion-safe:animate-spin' },
  paused: { icon: 'pause_circle', className: 'text-on-surface-variant' },
  stopped: { icon: 'stop_circle', className: 'text-on-surface-variant/40' },
  completed: { icon: 'check_circle', className: 'text-on-surface-variant/40' },
  pending: { icon: 'radio_button_unchecked', className: 'text-on-surface-variant/30' },
  done: { icon: 'check_circle', className: 'text-on-surface-variant/40' },
  failed: { icon: 'error', className: 'text-error/60' },
  waiting_human: { icon: 'help', className: 'text-warning motion-safe:animate-pulse' },
  resolving: { icon: 'sync', className: 'text-primary motion-safe:animate-spin' },
};

type StatusFilter = 'all' | 'active' | 'stopped' | 'completed';

// ── Memoized row components ────────────────────────────────────────────────

const LoopRow = memo(function LoopRow({
  loop,
  projectName,
  onSelectLoop,
}: {
  loop: LoopSummary;
  projectName: string;
  onSelectLoop?: (loopId: string, projectName?: string) => void;
}) {
  const denom = Math.max(loop.tasksTotal, loop.tasksDone);
  const progress = denom > 0 ? Math.min(100, Math.round((loop.tasksDone / denom) * 100)) : 0;
  const stateIcon = loopStateIcons[loop.state] ?? loopStateIcons.pending;
  const isDeleted = !!(loop as LoopSummary & { deletedAt?: string }).deletedAt;

  return (
    <button
      onClick={() => onSelectLoop?.(loop.id, projectName)}
      className={`w-full text-left flex flex-col gap-2 px-4 py-3 sm:grid sm:grid-cols-12 sm:items-center sm:gap-0 sm:px-6 hover:bg-surface-container-low/50 transition-colors border-b border-outline-variant/5 last:border-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary ${isDeleted ? 'opacity-40' : ''}`}
    >
      <div className="sm:col-span-5 flex items-center gap-3 sm:pl-7">
        <span
          className={`material-symbols-outlined text-sm ${stateIcon.className}`}
          aria-label={loop.state}
        >
          {stateIcon.icon}
        </span>
        <span
          className="text-xs font-mono text-on-surface-variant truncate"
          title={loop.taskFile || loop.id}
        >
          {loop.taskFile ? loop.taskFile.split('/').pop() : loop.id}
        </span>
      </div>
      <div className="sm:col-span-4 text-xs font-mono text-on-surface-variant">
        {loop.tasksDone}/{loop.tasksTotal}
      </div>
      <div className="sm:col-span-3 sm:pr-8">
        <div className="h-1 bg-surface-container-high rounded-full overflow-hidden">
          <div
            className={`h-full rounded-full transition-transform duration-500 origin-left ${loop.state === 'running' ? 'gradient-progress' : 'bg-on-surface-variant/20'}`}
            style={{ transform: `scaleX(${progress / 100})` }}
          />
        </div>
      </div>
    </button>
  );
});

const DiscoveredFileRow = memo(function DiscoveredFileRow({
  file,
  projectName,
  onSelectLoop,
}: {
  file: DiscoveredFile;
  projectName: string;
  onSelectLoop?: (loopId: string, projectName?: string) => void;
}) {
  const denom = Math.max(file.tasksTotal, file.tasksDone);
  const progress = denom > 0 ? Math.min(100, Math.round((file.tasksDone / denom) * 100)) : 0;
  const fileName = file.taskFile.split('/').pop() ?? file.taskFile;
  const derivedState =
    file.tasksRemaining === 0 ? 'completed' : file.tasksDone > 0 ? 'stopped' : 'pending';
  const stateIcon = loopStateIcons[derivedState] ?? loopStateIcons.pending;

  // Derive ID matching the Go server's slug logic.
  const derivedId = (fileName.replace(/\.[^.]+$/, '') || 'loop')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '');

  return (
    <button
      onClick={() => onSelectLoop?.(derivedId, projectName)}
      className="w-full text-left flex flex-col gap-2 px-4 py-3 sm:grid sm:grid-cols-12 sm:items-center sm:gap-0 sm:px-6 hover:bg-surface-container-low/50 transition-colors border-b border-outline-variant/5 last:border-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary"
    >
      <div className="sm:col-span-5 flex items-center gap-3 sm:pl-7">
        <span
          className={`material-symbols-outlined text-sm ${stateIcon.className}`}
          aria-label={derivedState}
        >
          {stateIcon.icon}
        </span>
        <span className="text-xs font-mono text-on-surface-variant truncate" title={file.taskFile}>
          {fileName}
        </span>
      </div>
      <div className="sm:col-span-4 text-xs font-mono text-on-surface-variant">
        {file.tasksDone}/{file.tasksTotal}
      </div>
      <div className="sm:col-span-3 sm:pr-8">
        <div className="h-1 bg-surface-container-high rounded-full overflow-hidden">
          <div
            className="h-full rounded-full bg-on-surface-variant/20 transition-transform duration-500 origin-left"
            style={{ transform: `scaleX(${progress / 100})` }}
          />
        </div>
      </div>
    </button>
  );
});

const ProjectRow = memo(function ProjectRow({
  project,
  isExpanded,
  onToggle,
  onSelectLoop,
}: {
  project: Project;
  isExpanded: boolean;
  onToggle: (dir: string) => void;
  onSelectLoop?: (loopId: string, projectName?: string) => void;
}) {
  const cfg = statusConfig[project.status];
  const fileCount = project.loops.length + project.discoveredFiles.length;

  return (
    <div>
      {/* Project row — stacked on mobile, grid on sm+ */}
      <div
        role="button"
        tabIndex={0}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onToggle(project.dir);
          }
        }}
        aria-expanded={isExpanded}
        aria-label={`${project.name} — ${cfg.label}, ${project.totalProgress}% complete`}
        className="flex flex-col gap-3 px-4 py-4 sm:grid sm:grid-cols-12 sm:items-center sm:gap-0 sm:px-6 hover:bg-surface-container-low/50 transition-all cursor-pointer group focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-primary/50"
        onClick={() => onToggle(project.dir)}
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
            <span className="text-sm font-semibold text-on-surface block truncate">
              {project.name}
            </span>
            <span
              className="text-[10px] font-mono text-on-surface-variant/50 block truncate"
              title={project.dir}
            >
              {project.dir}
            </span>
          </div>
          {/* Status badge inline on mobile */}
          <div className="sm:hidden">
            <span
              className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full border text-[10px] font-bold uppercase tracking-tight ${cfg.badgeClass}`}
            >
              <span
                className={`w-1.5 h-1.5 rounded-full ${cfg.dotClass} ${project.status === 'active' ? 'motion-safe:animate-pulse' : ''}`}
              />
              {cfg.label}
            </span>
          </div>
        </div>

        {/* Mobile: compact meta row */}
        <div className="flex items-center gap-4 pl-7 sm:hidden">
          <span className="text-xs text-on-surface-variant font-mono">
            {fileCount} loop{fileCount !== 1 ? 's' : ''}
            {project.running > 0 && (
              <span className="text-primary ml-1">({project.running} running)</span>
            )}
          </span>
          <span
            className={`text-xs font-mono ${project.status === 'active' ? 'text-primary' : 'text-on-surface-variant/50'}`}
          >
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
          <span
            className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full border text-[10px] font-bold uppercase tracking-tight ${cfg.badgeClass}`}
          >
            <span
              className={`w-1.5 h-1.5 rounded-full ${cfg.dotClass} ${project.status === 'active' ? 'motion-safe:animate-pulse' : ''}`}
            />
            {cfg.label}
          </span>
        </div>

        <div className="hidden sm:block sm:col-span-2 text-xs text-on-surface-variant font-mono">
          {fileCount} loop{fileCount !== 1 ? 's' : ''}
          {project.running > 0 && (
            <span className="text-primary ml-1">({project.running} running)</span>
          )}
        </div>

        <div className="hidden sm:block sm:col-span-3 pr-8">
          <div className="flex flex-col gap-1.5">
            <div className="flex justify-between text-[10px] font-mono">
              <span className="text-on-surface-variant/50">
                {project.totalProgress === 100
                  ? 'Complete'
                  : project.status === 'active'
                    ? 'Processing...'
                    : ''}
              </span>
              <span
                className={
                  project.status === 'active' ? 'text-primary' : 'text-on-surface-variant/50'
                }
              >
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
          {project.loops.map((loop) => (
            <LoopRow
              key={loop.id}
              loop={loop}
              projectName={project.name}
              onSelectLoop={onSelectLoop}
            />
          ))}

          {/* Discovered task files (not yet running) */}
          {project.discoveredFiles.map((file) => (
            <DiscoveredFileRow
              key={file.taskFile}
              file={file}
              projectName={project.name}
              onSelectLoop={onSelectLoop}
            />
          ))}
        </div>
      )}
    </div>
  );
});

// ── Main page component ────────────────────────────────────────────────────

export function ProjectsPage({
  onSelectLoop,
  expandProject,
}: {
  onSelectLoop?: (loopId: string, projectName?: string) => void;
  expandProject?: string;
}) {
  const baseProjects = useLoopStore(selectProjects);
  const discovered = useDiscoveredStore((s) => s.discovered);
  const projects = useMemo(
    () => mergeDiscovered(baseProjects, discovered),
    [baseProjects, discovered],
  );
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set());
  const [searchInput, setSearchInput] = useState('');
  const [debouncedSearch, setDebouncedSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [showDeleted, setShowDeleted] = useState(false);
  const searchRef = useRef<HTMLInputElement>(null);
  const debounceTimer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useHotkeys(
    useMemo(
      () => ({
        '/': () => searchRef.current?.focus(),
      }),
      [],
    ),
  );

  const handleSearchChange = useCallback((value: string) => {
    setSearchInput(value);
    clearTimeout(debounceTimer.current);
    if (value === '') {
      setDebouncedSearch('');
    } else {
      debounceTimer.current = setTimeout(() => setDebouncedSearch(value), 150);
    }
  }, []);

  const clearSearch = useCallback(() => {
    setSearchInput('');
    setDebouncedSearch('');
    clearTimeout(debounceTimer.current);
  }, []);

  // Auto-expand a project when navigated to from breadcrumb.
  // "Adjust state during render when a prop changes" pattern: compare against
  // the previously-seen expandProject held in state, so we expand exactly once
  // per navigation without a set-state-in-effect cascade.
  const [seenExpandProject, setSeenExpandProject] = useState<string | undefined>(undefined);
  if (expandProject && expandProject !== seenExpandProject) {
    setSeenExpandProject(expandProject);
    const match = projects.find((p) => p.name === expandProject || p.dir === expandProject);
    if (match) {
      setExpanded(new Set([match.dir]));
    }
  }

  const deletedCount = useMemo(
    () =>
      projects.reduce(
        (n, p) =>
          n + p.loops.filter((l) => !!(l as LoopSummary & { deletedAt?: string }).deletedAt).length,
        0,
      ),
    [projects],
  );

  const visibleProjects = useMemo(() => {
    if (showDeleted) return projects;
    return projects
      .map((p) => {
        const live = p.loops.filter((l) => !(l as LoopSummary & { deletedAt?: string }).deletedAt);
        if (live.length === p.loops.length) return p;
        return { ...p, loops: live };
      })
      .filter((p) => p.loops.length > 0 || p.discoveredFiles.length > 0);
  }, [projects, showDeleted]);

  const filtered = useMemo(() => {
    return visibleProjects.filter((p) => {
      if (statusFilter !== 'all' && p.status !== statusFilter) return false;
      if (debouncedSearch) {
        const q = debouncedSearch.toLowerCase();
        return p.name.toLowerCase().includes(q) || p.dir.toLowerCase().includes(q);
      }
      return true;
    });
  }, [visibleProjects, debouncedSearch, statusFilter]);

  const toggleExpand = useCallback((dir: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(dir)) next.delete(dir);
      else next.add(dir);
      return next;
    });
  }, []);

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
          <span
            className="material-symbols-outlined text-on-surface-variant/50 text-sm mr-2"
            aria-hidden="true"
          >
            search
          </span>
          <input
            ref={searchRef}
            type="text"
            value={searchInput}
            onChange={(e) => handleSearchChange(e.target.value)}
            placeholder="Search projects..."
            aria-label="Search projects (press / to focus)"
            className="bg-transparent border-none focus:outline-none text-sm w-full text-on-surface placeholder:text-on-surface-variant/50"
          />
          {searchInput && (
            <button
              onClick={clearSearch}
              className="min-w-[44px] min-h-[44px] flex items-center justify-center text-on-surface-variant/50 hover:text-on-surface-variant"
            >
              <span className="material-symbols-outlined text-sm" aria-hidden="true">
                close
              </span>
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
          <span className="material-symbols-outlined text-5xl opacity-20 mb-6" aria-hidden="true">
            inventory_2
          </span>
          <p className="text-sm font-mono uppercase tracking-widest opacity-40">
            {projects.length === 0 ? 'No projects' : 'No matches'}
          </p>
          <p className="text-xs mt-2 opacity-25">
            {projects.length === 0
              ? 'Track a project with `yara track` to get started'
              : 'Try a different search or filter'}
          </p>
        </div>
      ) : (
        <div className="bg-surface-container-lowest rounded-xl border border-outline-variant/10 overflow-hidden flex flex-col min-h-0 flex-1">
          {/* Column headers — hidden on mobile */}
          <div className="hidden sm:grid grid-cols-12 px-6 py-3 border-b border-outline-variant/10 shrink-0">
            <div className="col-span-5 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant/50">
              Project / Path
            </div>
            <div className="col-span-2 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant/50">
              Status
            </div>
            <div className="col-span-2 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant/50">
              Loops
            </div>
            <div className="col-span-3 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant/50">
              Progress
            </div>
          </div>

          {/* Scrollable rows */}
          <div className="overflow-y-auto flex-1 divide-y divide-outline-variant/5">
            {filtered.map((project) => (
              <ProjectRow
                key={project.dir}
                project={project}
                isExpanded={expanded.has(project.dir)}
                onToggle={toggleExpand}
                onSelectLoop={onSelectLoop}
              />
            ))}
          </div>

          {/* Footer */}
          <div className="px-6 py-3 border-t border-outline-variant/10 shrink-0 flex items-center justify-between">
            {(() => {
              const lc = filtered.reduce(
                (s, p) => s + p.loops.length + p.discoveredFiles.length,
                0,
              );
              return (
                <span className="text-[10px] text-on-surface-variant/50 font-mono">
                  {filtered.length} project{filtered.length !== 1 ? 's' : ''} · {lc} loop
                  {lc !== 1 ? 's' : ''}
                </span>
              );
            })()}
            {deletedCount > 0 && (
              <button
                onClick={() => setShowDeleted((v) => !v)}
                className="group relative text-on-surface-variant/30 hover:text-on-surface-variant/60 transition-colors"
                aria-label={showDeleted ? 'Hide deleted loops' : 'Show deleted loops'}
              >
                <span className="material-symbols-outlined text-sm">
                  {showDeleted ? 'visibility' : 'visibility_off'}
                </span>
                <span className="pointer-events-none absolute bottom-full left-1/2 -translate-x-1/2 mb-1.5 px-2 py-1 text-[10px] font-mono whitespace-nowrap rounded bg-inverse-surface text-inverse-on-surface opacity-0 group-hover:opacity-100 transition-opacity">
                  {showDeleted ? 'Hide' : 'Show'} {deletedCount} deleted loop
                  {deletedCount !== 1 ? 's' : ''}
                </span>
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
