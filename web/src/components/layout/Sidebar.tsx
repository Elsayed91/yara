import { NavLink } from 'react-router-dom';
import { useLoopStore } from '../../stores/loopStore';
import { useLayoutStore } from '../../stores/layoutStore';

const navItems = [
  { to: '/projects', icon: 'inventory_2', label: 'Projects' },
  { to: '/', icon: 'all_inclusive', label: 'Loops' },
  { to: '/conflicts', icon: 'error_outline', label: 'Conflicts' },
];

export function Sidebar() {
  const loopCount = useLoopStore((s) => Object.keys(s.loops).length);
  const sidebarOpen = useLayoutStore((s) => s.sidebarOpen);
  const closeSidebar = useLayoutStore((s) => s.closeSidebar);

  return (
    <>
      {/* Mobile backdrop */}
      {sidebarOpen && (
        <div
          className="fixed inset-0 bg-background/60 backdrop-blur-sm z-40 lg:hidden animate-entrance-fade"
          aria-hidden="true"
          onClick={closeSidebar}
        />
      )}

      <aside
        className={`fixed left-0 top-0 h-full w-full sm:w-64 flex flex-col py-6 px-4 bg-surface-container-lowest border-r border-outline-variant/10 z-40 transition-transform duration-300 ${
          sidebarOpen ? 'translate-x-0' : '-translate-x-full'
        } lg:translate-x-0`}
      >
        {/* Brand */}
        <div className="flex items-center gap-3 px-2 mb-8">
          <div className="w-8 h-8 rounded bg-primary/20 flex items-center justify-center">
            <span className="material-symbols-outlined text-primary text-lg" aria-hidden="true">
              all_inclusive
            </span>
          </div>
          <div>
            <h1 className="text-lg font-bold text-on-surface tracking-[-0.02em]">Yara</h1>
            <p className="text-[10px] uppercase tracking-[0.1em] text-on-surface-variant/50">
              Yet Another Ralph
            </p>
          </div>
        </div>

        {/* CTA */}
        <button
          disabled
          title="Coming soon"
          className="mb-6 flex items-center justify-between w-full px-3 py-2 bg-surface-container-high rounded-lg text-sm font-medium hover:bg-surface-container transition-all group disabled:cursor-not-allowed disabled:opacity-50"
        >
          <span>New Project</span>
          <span className="material-symbols-outlined text-xs opacity-50 group-hover:opacity-100" aria-hidden="true">
            add
          </span>
        </button>

        {/* Navigation */}
        <nav aria-label="Main navigation" className="flex-1 space-y-1">
          <div className="px-2 mb-2">
            <span className="text-[10px] font-bold uppercase tracking-[0.1em] text-on-surface-variant/40">
              Workspace
            </span>
          </div>
          {navItems.map(({ to, icon, label }) => (
            <NavLink
              key={to}
              to={to}
              onClick={closeSidebar}
              className={({ isActive }) =>
                `relative flex items-center gap-3 px-3 py-2 text-sm transition-all duration-200 rounded-lg ${
                  isActive
                    ? 'text-primary font-medium bg-surface-container'
                    : 'text-on-surface-variant/60 hover:text-on-surface-variant hover:bg-surface-container/50'
                }`
              }
            >
              {({ isActive }) => (
                <>
                  {isActive && <span className="sr-only">(current page)</span>}
                  {/* Active gradient indicator bar */}
                  <span
                    className={`absolute left-0 top-1/2 -translate-y-1/2 w-[2px] rounded-full transition-all duration-300 ${
                      isActive ? 'h-5 opacity-100' : 'h-0 opacity-0'
                    }`}
                    style={{ background: 'linear-gradient(180deg, var(--color-primary), var(--color-tertiary))' }}
                  />
                  <span
                    className="material-symbols-outlined"
                    aria-hidden="true"
                    style={isActive ? { fontVariationSettings: "'FILL' 1" } : undefined}
                  >
                    {icon}
                  </span>
                  <span>{label}</span>
                  {label === 'Loops' && loopCount > 0 && (
                    <span
                      className={`ml-auto text-[10px] font-mono px-1.5 py-0.5 rounded ${
                        isActive
                          ? 'text-primary bg-primary/10'
                          : 'text-on-surface-variant bg-surface-container-high'
                      }`}
                    >
                      {loopCount}
                    </span>
                  )}
                </>
              )}
            </NavLink>
          ))}
        </nav>

        {/* Footer */}
        <div className="mt-auto pt-4 border-t border-outline-variant/10 space-y-1">
          <button
            disabled
            className="flex items-center gap-3 px-3 py-2 text-on-surface-variant/40 hover:text-on-surface-variant hover:bg-surface-container/50 text-sm rounded-lg transition-all duration-200 w-full disabled:cursor-not-allowed"
            title="Coming soon"
          >
            <span className="material-symbols-outlined" aria-hidden="true">description</span>
            <span>Docs</span>
          </button>
          <button
            disabled
            className="flex items-center gap-3 px-3 py-2 text-on-surface-variant/40 hover:text-on-surface-variant hover:bg-surface-container/50 text-sm rounded-lg transition-all duration-200 w-full disabled:cursor-not-allowed"
            title="Coming soon"
          >
            <span className="material-symbols-outlined" aria-hidden="true">help_outline</span>
            <span>Help</span>
          </button>
        </div>
      </aside>
    </>
  );
}
