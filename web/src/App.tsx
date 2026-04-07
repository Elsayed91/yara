import { lazy, Suspense, useState, useCallback } from 'react';
import { Header } from './components/layout/Header';
import { useWebSocket } from './api/websocket';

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
  | { page: 'projects' }
  | { page: 'loop'; loopId: string; projectName?: string };

export default function App() {
  useWebSocket(`ws://${window.location.host}/ws`);

  const [view, setView] = useState<View>({ page: 'projects' });
  const [fadeIn, setFadeIn] = useState(true);

  const navigateTo = useCallback((next: View) => {
    setFadeIn(false);
    setTimeout(() => {
      setView(next);
      setFadeIn(true);
    }, 100);
  }, []);

  const goToProjects = useCallback(() => {
    navigateTo({ page: 'projects' });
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
        breadcrumb={view.page === 'loop' ? { projectName: view.projectName, loopId: view.loopId, onBack: goToProjects } : undefined}
      />
      <main id="main" className="mt-14 p-4 sm:p-6 lg:p-8 min-h-screen">
        <Suspense fallback={<PageFallback />}>
          <div
            className="transition-opacity duration-150 ease-out"
            style={{ opacity: fadeIn ? 1 : 0 }}
          >
            {view.page === 'projects' && (
              <ProjectsPage onSelectLoop={goToLoop} />
            )}
            {view.page === 'loop' && (
              <LoopDetailPage loopId={view.loopId} onBack={goToProjects} />
            )}
          </div>
        </Suspense>
      </main>
      {/* Breathing ambient glow */}
      <div className="fixed top-0 right-0 w-[500px] h-[500px] bg-primary/5 blur-[120px] rounded-full pointer-events-none -z-10 ambient-breathe hidden lg:block" aria-hidden="true" />
      <div className="fixed bottom-0 left-0 w-[300px] h-[300px] bg-tertiary/5 blur-[100px] rounded-full pointer-events-none -z-10 ambient-breathe hidden lg:block" style={{ animationDelay: '3s' }} aria-hidden="true" />
    </>
  );
}
