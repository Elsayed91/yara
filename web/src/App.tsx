import { lazy, Suspense, useState, useCallback, useEffect, useRef } from 'react';
import { Header } from './components/layout/Header';
import { useWebSocket } from './api/websocket';
import { useLoopStore } from './stores/loopStore';

const ProjectsPage = lazy(() => import('./pages/ProjectsPage').then((m) => ({ default: m.ProjectsPage })));
const LoopDetailPage = lazy(() => import('./pages/LoopDetailPage').then((m) => ({ default: m.LoopDetailPage })));

function PageFallback() {
  return (
    <div className="flex flex-col items-center justify-center min-h-[300px] animate-entrance-fade">
      <div className="skeleton h-5 w-32 mb-4" />
      <div className="skeleton h-3 w-48" />
    </div>
  );
}

type View =
  | { page: 'projects'; expandProject?: string }
  | { page: 'loop'; loopId: string; projectName?: string };

function formatUptime(seconds: number) {
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m ${s}s`;
  return `${m}m ${s}s`;
}

export default function App() {
  useWebSocket(`ws://${window.location.host}/ws`);
  const serverUptime = useLoopStore((s) => s.serverUptime);
  const wsConnected = useLoopStore((s) => s.wsConnected);

  // Local tick so uptime updates every second without waiting for server pushes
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

  const [view, setView] = useState<View>({ page: 'projects' });
  const [fadeIn, setFadeIn] = useState(true);

  const navigateTo = useCallback((next: View) => {
    setFadeIn(false);
    setTimeout(() => {
      setView(next);
      setFadeIn(true);
    }, 100);
  }, []);

  const goToProjects = useCallback((expandProject?: string) => {
    navigateTo({ page: 'projects', expandProject });
  }, [navigateTo]);

  const goToLoop = useCallback((loopId: string, projectName?: string) => {
    navigateTo({ page: 'loop', loopId, projectName });
  }, [navigateTo]);

  return (
    <>
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-[200] focus:px-4 focus:py-2 focus:bg-primary focus:text-on-primary focus:rounded-md focus:text-sm focus:font-semibold"
      >
        Skip to content
      </a>
      <Header
        breadcrumb={view.page === 'loop' ? {
          projectName: view.projectName,
          loopId: view.loopId,
          onHome: () => goToProjects(),
          onProjectClick: view.projectName ? () => goToProjects(view.projectName) : () => goToProjects(),
        } : undefined}
        onBrandClick={() => goToProjects()}
      />
      <main id="main" className="mt-14 pb-10 p-4 sm:p-6 lg:p-8 min-h-screen">
        <Suspense fallback={<PageFallback />}>
          <div
            className="transition-opacity duration-150 ease-out"
            style={{ opacity: fadeIn ? 1 : 0 }}
          >
            {view.page === 'projects' && (
              <ProjectsPage onSelectLoop={goToLoop} expandProject={view.page === 'projects' ? view.expandProject : undefined} />
            )}
            {view.page === 'loop' && (
              <LoopDetailPage loopId={view.loopId} onBack={goToProjects} />
            )}
          </div>
        </Suspense>
      </main>
      {/* Status footer */}
      <footer className="fixed bottom-0 left-0 right-0 z-50 flex items-center justify-center gap-2 py-1.5 bg-surface-dim/80 backdrop-blur-sm border-t border-outline-variant/10 text-[10px] font-mono uppercase tracking-widest">
        {wsConnected ? (
          <>
            <span className="w-1.5 h-1.5 rounded-full bg-success animate-pulse" />
            <span className="text-on-surface-variant/50">Uptime {formatUptime(displayUptime)}</span>
          </>
        ) : (
          <>
            <span className="w-1.5 h-1.5 rounded-full bg-error/60" />
            <span className="text-on-surface-variant/50">Not connected to server</span>
          </>
        )}
      </footer>
      {/* Breathing ambient glow */}
      <div className="fixed top-0 right-0 w-[500px] h-[500px] bg-primary/5 blur-[120px] rounded-full pointer-events-none -z-10 ambient-breathe hidden lg:block" aria-hidden="true" />
      <div className="fixed bottom-0 left-0 w-[300px] h-[300px] bg-tertiary/5 blur-[100px] rounded-full pointer-events-none -z-10 ambient-breathe hidden lg:block" style={{ animationDelay: '3s' }} aria-hidden="true" />
    </>
  );
}
