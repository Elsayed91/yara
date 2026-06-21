import { memo, useEffect, useState } from 'react';
import { useThemeStore } from '../../stores/themeStore';

interface BreadcrumbProps {
  projectName?: string;
  loopId: string;
  onHome: () => void;
  onProjectClick: () => void;
}

export const Header = memo(function Header({
  breadcrumb,
  onBrandClick,
}: {
  breadcrumb?: BreadcrumbProps;
  onBrandClick?: () => void;
}) {
  const theme = useThemeStore((s) => s.theme);
  const setTheme = useThemeStore((s) => s.setTheme);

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

  const toggleTheme = () => {
    const resolved =
      theme === 'system'
        ? window.matchMedia('(prefers-color-scheme: light)').matches
          ? 'light'
          : 'dark'
        : theme;
    setTheme(resolved === 'dark' ? 'light' : 'dark');
  };

  const themeIcon = theme === 'dark' ? 'dark_mode' : theme === 'light' ? 'light_mode' : 'routine';
  const themeLabel =
    theme === 'light' ? 'Light mode (click for dark)' : 'Dark mode (click for light)';

  return (
    <header
      className="glass-header fixed top-0 right-0 left-0 z-50 flex justify-between items-center px-4 sm:px-6 lg:px-8 h-14 border-b border-outline-variant/15 transition-all duration-300"
      data-scrolled={scrolled}
    >
      <div className="flex items-center gap-4 sm:gap-6">
        {/* Brand — always visible, clickable to go home */}
        <button
          onClick={onBrandClick}
          className="flex flex-col items-center text-on-surface tracking-tight shrink-0 hover:text-primary transition-colors leading-none"
        >
          <span className="material-symbols-outlined text-lg" aria-hidden="true">
            all_inclusive
          </span>
          <span className="text-[8px] font-semibold uppercase tracking-widest">yara</span>
        </button>

        {/* Breadcrumb — when viewing a loop */}
        {breadcrumb && (
          <nav
            className="flex items-center gap-2 text-sm min-w-0 overflow-hidden"
            aria-label="Breadcrumb"
          >
            <span className="text-on-surface-variant/15" aria-hidden="true">
              /
            </span>
            <button
              onClick={breadcrumb.onProjectClick}
              className="text-on-surface-variant/50 hover:text-primary transition-colors font-mono text-xs truncate max-w-[150px]"
            >
              {breadcrumb.projectName || 'Projects'}
            </button>
            <span className="text-on-surface-variant/15" aria-hidden="true">
              /
            </span>
            <span className="text-on-surface/70 text-xs font-mono truncate">
              {breadcrumb.loopId}
            </span>
          </nav>
        )}
      </div>

      <div className="flex items-center gap-1">
        <button
          onClick={toggleTheme}
          aria-label={themeLabel}
          className="p-2 text-on-surface-variant hover:text-primary hover:bg-surface-container/50 transition-colors rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        >
          <span className="material-symbols-outlined" aria-hidden="true">
            {themeIcon}
          </span>
        </button>
      </div>
    </header>
  );
});
