import {
  lazy,
  Suspense,
  useState,
  useCallback,
  useEffect,
  useRef,
  useMemo,
  Component,
} from 'react';
import type { ReactNode } from 'react';
import { Header } from './components/layout/Header';
import { KeyboardHelp } from './components/shared/KeyboardHelp';
import { ToastContainer } from './components/shared/ToastContainer';
import { useHotkeys } from './hooks/useHotkeys';
import { useWebSocket } from './api/websocket';
import { useLoopStore } from './stores/loopStore';
import { viewToHash, hashToView, type View } from './utils/route';

const ProjectsPage = lazy(() =>
  import('./pages/ProjectsPage').then((m) => ({ default: m.ProjectsPage })),
);
const LoopDetailPage = lazy(() =>
  import('./pages/LoopDetailPage').then((m) => ({ default: m.LoopDetailPage })),
);

function PageFallback() {
  return (
    <div className="flex flex-col items-center justify-center min-h-[300px] animate-entrance-fade">
      <div className="skeleton h-5 w-32 mb-4" />
      <div className="skeleton h-3 w-48" />
    </div>
  );
}

class PageErrorBoundary extends Component<{ children: ReactNode }, { error: Error | null }> {
  state: { error: Error | null } = { error: null };
  static getDerivedStateFromError(error: Error) {
    return { error };
  }
  render() {
    if (this.state.error) {
      return (
        <div className="flex flex-col items-center justify-center min-h-[300px] text-on-surface-variant animate-entrance">
          <span className="material-symbols-outlined text-4xl opacity-20 mb-4" aria-hidden="true">
            error
          </span>
          <p className="text-sm font-semibold text-on-surface mb-1">Something went wrong</p>
          <p className="text-xs opacity-60 mb-4">{this.state.error.message}</p>
          <button
            onClick={() => this.setState({ error: null })}
            className="text-sm font-medium text-primary hover:underline"
          >
            Try again
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}

function formatUptime(seconds: number) {
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m ${s}s`;
  return `${m}m ${s}s`;
}

function StatusFooter() {
  const serverUptime = useLoopStore((s) => s.serverUptime);
  const wsConnected = useLoopStore((s) => s.wsConnected);

  const [localOffset, setLocalOffset] = useState(0);
  // Reset the local counter whenever the server reports a new uptime.
  // "Adjust state during render when an input changes" pattern: hold the
  // previous value in state (not a ref) so the comparison is render-safe.
  const [prevUptime, setPrevUptime] = useState(serverUptime);
  if (serverUptime !== prevUptime) {
    setPrevUptime(serverUptime);
    setLocalOffset(0);
  }
  useEffect(() => {
    if (serverUptime === 0 || !wsConnected) return;
    const interval = setInterval(() => setLocalOffset((o) => o + 1), 1000);
    return () => clearInterval(interval);
  }, [serverUptime, wsConnected]);
  const displayUptime = serverUptime > 0 ? serverUptime + localOffset : 0;

  return (
    <footer className="fixed bottom-0 left-0 right-0 z-50 flex items-center justify-center gap-2 py-1.5 bg-surface-dim/80 backdrop-blur-sm border-t border-outline-variant/10 text-[10px] font-mono uppercase tracking-widest">
      {wsConnected ? (
        <>
          <span className="w-1.5 h-1.5 rounded-full bg-success motion-safe:animate-pulse" />
          <span className="text-on-surface-variant/50">Uptime {formatUptime(displayUptime)}</span>
        </>
      ) : (
        <>
          <span className="w-1.5 h-1.5 rounded-full bg-error/60" />
          <span className="text-on-surface-variant/50">Not connected to server</span>
        </>
      )}
      <span className="text-on-surface-variant/25 hidden sm:inline">·</span>
      <span className="text-on-surface-variant/25 hidden sm:inline">
        Press{' '}
        <kbd className="px-1 border border-outline-variant/20 rounded text-on-surface-variant/40">
          ?
        </kbd>{' '}
        for shortcuts
      </span>
    </footer>
  );
}

export default function App() {
  useWebSocket(`ws://${window.location.host}/ws`);

  const [view, setView] = useState<View>(() => hashToView(window.location.hash));
  const [fadeIn, setFadeIn] = useState(true);
  const [helpOpen, setHelpOpen] = useState(false);

  // Mirror the current view into location.hash so reload/bookmark/share work.
  // selfNav distinguishes our own hash writes from real back/forward navigation
  // (which should drive setView) — without it the two would echo each other.
  const selfNav = useRef(false);
  useEffect(() => {
    const target = viewToHash(view);
    if (window.location.hash !== target) {
      selfNav.current = true;
      window.location.hash = target;
    }
  }, [view]);
  useEffect(() => {
    const onHash = () => {
      if (selfNav.current) {
        selfNav.current = false;
        return;
      }
      setView(hashToView(window.location.hash));
    };
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  const navigateTo = useCallback((next: View) => {
    setFadeIn(false);
    setTimeout(() => {
      setView(next);
      setFadeIn(true);
    }, 100);
  }, []);

  const goToProjects = useCallback(
    (expandProject?: string) => {
      navigateTo({ page: 'projects', expandProject });
    },
    [navigateTo],
  );

  const goToLoop = useCallback(
    (loopId: string, projectName?: string) => {
      navigateTo({ page: 'loop', loopId, projectName });
    },
    [navigateTo],
  );

  // Global hotkey — ? for help
  useHotkeys(
    useMemo(
      () => ({
        '?': () => setHelpOpen((o) => !o),
      }),
      [],
    ),
  );

  // Escape: close help overlay first, or close ConfirmDialog, or navigate back.
  // KeyboardHelp is a div (not a <dialog>), so we check helpOpen directly.
  // ConfirmDialog is a <dialog> — check via DOM query.
  const helpOpenRef = useRef(helpOpen);
  // Keep the ref in sync with the latest helpOpen so the keydown handler below
  // reads the current value without re-subscribing on every toggle. Syncing in
  // an effect (not during render) keeps refs out of the render body.
  useEffect(() => {
    helpOpenRef.current = helpOpen;
  }, [helpOpen]);
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      const tag = (e.target as HTMLElement)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      // If help overlay is open, close it (don't navigate)
      if (helpOpenRef.current) {
        setHelpOpen(false);
        e.preventDefault();
        return;
      }
      // If a native dialog is open (ConfirmDialog), let it handle Escape
      if (document.querySelector('dialog[open]')) return;
      if (view.page === 'loop') {
        e.preventDefault();
        goToProjects();
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, [view.page, goToProjects]);

  const breadcrumb = useMemo(() => {
    if (view.page !== 'loop') return undefined;
    return {
      projectName: view.projectName,
      loopId: view.loopId,
      onHome: () => goToProjects(),
      onProjectClick: view.projectName
        ? () => goToProjects(view.projectName)
        : () => goToProjects(),
    };
  }, [view, goToProjects]);

  return (
    <>
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-[200] focus:px-4 focus:py-2 focus:bg-primary focus:text-on-primary focus:rounded-md focus:text-sm focus:font-semibold"
      >
        Skip to content
      </a>
      <Header breadcrumb={breadcrumb} onBrandClick={goToProjects} />
      <main id="main" className="mt-14 pb-10 p-4 sm:p-6 lg:p-8 min-h-screen">
        <PageErrorBoundary>
          <Suspense fallback={<PageFallback />}>
            <div
              className="transition-opacity duration-150 ease-out"
              style={{ opacity: fadeIn ? 1 : 0 }}
            >
              {view.page === 'projects' && (
                <ProjectsPage
                  onSelectLoop={goToLoop}
                  expandProject={view.page === 'projects' ? view.expandProject : undefined}
                />
              )}
              {view.page === 'loop' && (
                <LoopDetailPage loopId={view.loopId} onBack={goToProjects} />
              )}
            </div>
          </Suspense>
        </PageErrorBoundary>
      </main>
      <StatusFooter />
      {/* Breathing ambient glow */}
      <div
        className="fixed top-0 right-0 w-[500px] h-[500px] bg-primary/5 blur-[80px] rounded-full pointer-events-none -z-10 ambient-breathe hidden lg:block"
        aria-hidden="true"
      />
      <div
        className="fixed bottom-0 left-0 w-[300px] h-[300px] bg-tertiary/5 blur-[60px] rounded-full pointer-events-none -z-10 ambient-breathe hidden lg:block"
        style={{ animationDelay: '3s' }}
        aria-hidden="true"
      />
      <ToastContainer />
      <KeyboardHelp open={helpOpen} onClose={() => setHelpOpen(false)} />
    </>
  );
}
