// Minimal hash-based routing so a reload (or a shared/bookmarked link) lands
// back on the same view instead of resetting to the project list. We keep the
// existing in-memory View shape and just mirror it into location.hash.

export type View =
  | { page: 'projects'; expandProject?: string }
  | { page: 'loop'; loopId: string; projectName?: string };

export function viewToHash(view: View): string {
  if (view.page === 'loop') return `#/loop/${encodeURIComponent(view.loopId)}`;
  if (view.expandProject) return `#/projects/${encodeURIComponent(view.expandProject)}`;
  return '#/';
}

export function hashToView(hash: string): View {
  const parts = hash.replace(/^#\/?/, '').split('/').filter(Boolean);
  if (parts[0] === 'loop' && parts[1]) {
    return { page: 'loop', loopId: decodeURIComponent(parts[1]) };
  }
  if (parts[0] === 'projects' && parts[1]) {
    return { page: 'projects', expandProject: decodeURIComponent(parts[1]) };
  }
  return { page: 'projects' };
}
