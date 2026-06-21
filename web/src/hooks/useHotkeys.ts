import { useEffect } from 'react';

type HotkeyMap = Record<string, (e: KeyboardEvent) => void>;

/**
 * Registers global keyboard shortcuts. Ignores keys when the user is
 * typing in an input, textarea, select, or contentEditable element.
 * Cleans up on unmount automatically.
 */
export function useHotkeys(map: HotkeyMap) {
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if ((e.target as HTMLElement)?.isContentEditable) return;
      // Skip when any modifier except shift is held (allow ? which is shift+/)
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      // Skip when a dialog is open (let the dialog handle its own keys)
      if (document.querySelector('dialog[open]')) return;

      const fn = map[e.key];
      if (fn) {
        e.preventDefault();
        fn(e);
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, [map]);
}
