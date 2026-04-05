import { BrowserRouter, Routes, Route, useLocation, Link } from 'react-router-dom';
import { lazy, Suspense, useRef, useEffect, useState } from 'react';
import { Sidebar } from './components/layout/Sidebar';
import { Header } from './components/layout/Header';
import { useWebSocket } from './api/websocket';

function NotFoundPage() {
  return (
    <div className="flex flex-col items-center justify-center min-h-[400px] text-on-surface-variant animate-entrance">
      <span className="material-symbols-outlined text-5xl opacity-20 mb-4" aria-hidden="true">search_off</span>
      <p className="text-lg font-semibold text-on-surface mb-1">Page not found</p>
      <p className="text-sm opacity-60 mb-6">The page you're looking for doesn't exist.</p>
      <Link to="/" className="text-sm font-medium text-primary hover:underline">Back to Dashboard</Link>
    </div>
  );
}

const DashboardPage = lazy(() => import('./pages/DashboardPage').then((m) => ({ default: m.DashboardPage })));
const LoopDetailPage = lazy(() => import('./pages/LoopDetailPage').then((m) => ({ default: m.LoopDetailPage })));
const ConflictsPage = lazy(() => import('./pages/ConflictsPage').then((m) => ({ default: m.ConflictsPage })));
const ProjectsPage = lazy(() => import('./pages/ProjectsPage').then((m) => ({ default: m.ProjectsPage })));

function PageFallback() {
  return (
    <div className="flex flex-col items-center justify-center min-h-[300px] animate-entrance-fade">
      <div className="skeleton h-5 w-32 mb-4" />
      <div className="skeleton h-3 w-48" />
    </div>
  );
}

/** Cross-fade wrapper that triggers on route change */
function PageTransition({ children }: { children: React.ReactNode }) {
  const location = useLocation();
  const [visible, setVisible] = useState(true);
  const prevKey = useRef(location.pathname);

  useEffect(() => {
    if (location.pathname !== prevKey.current) {
      prevKey.current = location.pathname;
      setVisible(false);
      const t = setTimeout(() => setVisible(true), 50);
      return () => clearTimeout(t);
    }
  }, [location.pathname]);

  return (
    <div
      className="transition-opacity duration-200 ease-out"
      style={{ opacity: visible ? 1 : 0 }}
    >
      {children}
    </div>
  );
}

function AppLayout() {
  useWebSocket(`ws://${window.location.host}/ws`);

  return (
    <>
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-[200] focus:px-4 focus:py-2 focus:bg-primary focus:text-on-primary focus:rounded-md focus:text-sm focus:font-semibold"
      >
        Skip to content
      </a>
      <Header />
      <Sidebar />
      <main id="main" className="mt-14 p-4 sm:p-6 lg:ml-64 lg:p-8 min-h-screen">
        <Suspense fallback={<PageFallback />}>
          <PageTransition>
            <Routes>
              <Route path="/" element={<DashboardPage />} />
              <Route path="/loops/:id" element={<LoopDetailPage />} />
              <Route path="/conflicts" element={<ConflictsPage />} />
              <Route path="/projects" element={<ProjectsPage />} />
              <Route path="*" element={<NotFoundPage />} />
            </Routes>
          </PageTransition>
        </Suspense>
      </main>
      {/* Breathing ambient glow */}
      <div className="fixed top-0 right-0 w-[500px] h-[500px] bg-primary/5 blur-[120px] rounded-full pointer-events-none -z-10 ambient-breathe hidden lg:block" aria-hidden="true" />
      <div className="fixed bottom-0 left-0 w-[300px] h-[300px] bg-tertiary/5 blur-[100px] rounded-full pointer-events-none -z-10 ambient-breathe hidden lg:block" style={{ animationDelay: '3s' }} aria-hidden="true" />
    </>
  );
}

export default function App() {
  return (
    <BrowserRouter>
      <AppLayout />
    </BrowserRouter>
  );
}
