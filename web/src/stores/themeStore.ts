import { create } from 'zustand';

type Theme = 'system' | 'dark' | 'light';

interface ThemeStore {
  theme: Theme;
  setTheme: (theme: Theme) => void;
}

function applyTheme(theme: Theme) {
  const root = document.documentElement;
  root.classList.remove('dark', 'light');
  if (theme !== 'system') {
    root.classList.add(theme);
  }
  try {
    localStorage.setItem('yara-theme', theme);
  } catch { /* noop */ }
}

function getInitialTheme(): Theme {
  try {
    const stored = localStorage.getItem('yara-theme') as Theme | null;
    if (stored === 'dark' || stored === 'light' || stored === 'system') {
      applyTheme(stored);
      return stored;
    }
  } catch { /* noop */ }
  // Default: dark (matches the original design)
  applyTheme('dark');
  return 'dark';
}

export const useThemeStore = create<ThemeStore>((set) => ({
  theme: getInitialTheme(),
  setTheme: (theme) => {
    applyTheme(theme);
    set({ theme });
  },
}));
