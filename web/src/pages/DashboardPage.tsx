import { useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { LoopGrid } from '../components/dashboard/LoopGrid';
import { useDiscoveredStore } from '../stores/discoveredStore';
import { api } from '../api/rest';

export function DashboardPage() {
  const navigate = useNavigate();
  const conflictCount = 0; // TODO: wire from conflict store
  const setDiscovered = useDiscoveredStore((s) => s.setDiscovered);

  // Fetch discovered loops on mount (WS only sends updates on changes).
  useEffect(() => {
    api.getDiscovered().then(setDiscovered).catch(() => {});
  }, [setDiscovered]);

  return (
    <div className="space-y-6">
      <h1 className="sr-only">Dashboard</h1>
      {/* Conflict alert */}
      {conflictCount > 0 && (
        <button
          onClick={() => navigate('/conflicts')}
          className="w-full bg-error-container/20 border-l-4 border-error p-4 flex items-center justify-between rounded-r-md text-left hover:bg-error-container/30 transition-colors animate-entrance"
        >
          <div className="flex items-center gap-4">
            <div className="w-10 h-10 rounded bg-error/10 flex items-center justify-center text-error">
              <span className="material-symbols-outlined" aria-hidden="true">warning</span>
            </div>
            <div>
              <h3 className="text-on-surface font-bold text-sm tracking-tight">Pending Intervention Required</h3>
              <p className="text-on-surface-variant text-xs font-mono">
                {conflictCount} Merge Conflict{conflictCount > 1 ? 's' : ''} detected.
              </p>
            </div>
          </div>
          <span className="px-4 py-1.5 bg-error text-on-error text-xs font-bold rounded">Resolve</span>
        </button>
      )}

      <div className="animate-entrance">
        <LoopGrid />
      </div>
    </div>
  );
}
