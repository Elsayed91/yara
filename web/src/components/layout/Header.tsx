import { useEffect, useRef, useState } from 'react';
import { useLoopStore } from '../../stores/loopStore';
import { useLayoutStore } from '../../stores/layoutStore';
import { useThemeStore } from '../../stores/themeStore';

function formatUptime(seconds: number) {
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m ${s}s`;
  return `${m}m ${s}s`;
}

export function Header() {
  const loopCount = useLoopStore((s) => Object.keys(s.loops).length);
  const runningCount = useLoopStore((s) =>
    Object.values(s.loops).filter((l) => l.state === 'running').length
  );
  const serverUptime = useLoopStore((s) => s.serverUptime);
  const totalTokens = useLoopStore((s) => {
    let total = 0;
    for (const loop of Object.values(s.loops)) {
      total += (loop.inputTokens ?? 0) + (loop.outputTokens ?? 0);
    }
    return total;
  });
  const toggleSidebar = useLayoutStore((s) => s.toggleSidebar);

  const tokenDisplay = totalTokens >= 1_000_000
    ? `${(totalTokens / 1_000_000).toFixed(1)}M`
    : totalTokens >= 1000
      ? `${(totalTokens / 1000).toFixed(0)}k`
      : totalTokens > 0 ? String(totalTokens) : '';
  const theme = useThemeStore((s) => s.theme);
  const setTheme = useThemeStore((s) => s.setTheme);

  // Track scroll for glass header intensity (RAF-throttled)
  const [scrolled, setScrolled] = useState(false);
  useEffect(() => {
    let ticking = false;
    const onScroll = () => {
      if (!ticking) {
        requestAnimationFrame(() => {
          setScrolled(window.scrollY > 8);
          ticking = false;
        });
        ticking = true;
      }
    };
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  // Local tick so we don't push store updates every second.
  const [localOffset, setLocalOffset] = useState(0);
  const baseRef = useRef(serverUptime);
  if (serverUptime !== baseRef.current) {
    baseRef.current = serverUptime;
    setLocalOffset(0);
  }
  useEffect(() => {
    if (serverUptime === 0) return;
    const interval = setInterval(() => setLocalOffset((o) => o + 1), 1000);
    return () => clearInterval(interval);
  }, [serverUptime]);
  const displayUptime = serverUptime > 0 ? serverUptime + localOffset : 0;

  const cycleTheme = () => {
    const next = theme === 'dark' ? 'light' : theme === 'light' ? 'system' : 'dark';
    setTheme(next);
  };

  const themeIcon = theme === 'dark' ? 'dark_mode' : theme === 'light' ? 'light_mode' : 'routine';
  const themeLabel =
    theme === 'dark'
      ? 'Dark mode (click to switch to light)'
      : theme === 'light'
        ? 'Light mode (click to switch to system)'
        : 'System theme (click to switch to dark)';

  return (
    <header
      className="glass-header fixed top-0 right-0 left-0 lg:left-64 z-50 flex justify-between items-center px-4 sm:px-6 h-14 border-b border-outline-variant/15 transition-all duration-300"
      data-scrolled={scrolled}
    >
      <div className="flex items-center gap-4 sm:gap-6">
        <button
          onClick={toggleSidebar}
          aria-label="Toggle navigation menu"
          className="min-w-[44px] min-h-[44px] flex items-center justify-center text-on-surface-variant hover:text-primary transition-colors rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary lg:hidden"
        >
          <span className="material-symbols-outlined" aria-hidden="true">menu</span>
        </button>

        {/* Daemon status — connection indicator always visible, full details on md+ */}
        <div className="flex items-center gap-4 text-[0.6875rem] font-mono uppercase tracking-wider">
          <span className="flex items-center gap-1.5 text-on-surface-variant">
            {displayUptime > 0 ? (
              <span className="w-1.5 h-1.5 rounded-full bg-success animate-pulse" />
            ) : (
              <span className="w-1.5 h-1.5 rounded-full bg-outline-variant" />
            )}
            <span className="hidden md:inline">
              {displayUptime > 0 ? formatUptime(displayUptime) : 'Connecting...'}
            </span>
          </span>
          {runningCount > 0 && (
            <span className="hidden md:inline text-primary font-medium">
              {runningCount} running
            </span>
          )}
          <span className="hidden md:inline text-on-surface-variant">
            {loopCount} loop{loopCount !== 1 ? 's' : ''}
          </span>
          {tokenDisplay && (
            <span className="hidden md:inline text-on-surface-variant">
              {tokenDisplay} tokens
            </span>
          )}
        </div>
      </div>

      <div className="flex items-center gap-1">
        <button
          onClick={cycleTheme}
          aria-label={themeLabel}
          className="p-2 text-on-surface-variant hover:text-primary hover:bg-surface-container/50 transition-colors rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        >
          <span className="material-symbols-outlined" aria-hidden="true">{themeIcon}</span>
        </button>
        <button
          aria-label="View notifications"
          className="p-2 text-on-surface-variant hover:text-primary hover:bg-surface-container/50 transition-colors rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        >
          <span className="material-symbols-outlined" aria-hidden="true">notifications</span>
        </button>
      </div>
    </header>
  );
}
