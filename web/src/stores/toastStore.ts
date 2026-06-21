import { create } from 'zustand';

export interface Toast {
  id: string;
  message: string;
  variant: 'success' | 'error' | 'info';
}

let nextId = 0;
const pausedToasts = new Set<string>();

interface ToastStore {
  toasts: Toast[];
  add: (message: string, variant?: Toast['variant']) => void;
  dismiss: (id: string) => void;
  pause: (id: string) => void;
  resume: (id: string) => void;
}

function scheduleDismiss(id: string, delay: number) {
  setTimeout(() => {
    if (pausedToasts.has(id)) return; // paused — resume will re-schedule
    pausedToasts.delete(id);
    useToastStore.setState((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }));
  }, delay);
}

export const useToastStore = create<ToastStore>((set) => ({
  toasts: [],
  add: (message, variant = 'info') => {
    const id = String(++nextId);
    set((s) => ({ toasts: [...s.toasts, { id, message, variant }] }));
    scheduleDismiss(id, variant === 'error' ? 6000 : 4000);
  },
  dismiss: (id) => {
    pausedToasts.delete(id);
    set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }));
  },
  pause: (id) => {
    pausedToasts.add(id);
  },
  resume: (id) => {
    pausedToasts.delete(id);
    scheduleDismiss(id, 2000);
  },
}));

/** Convenience for use outside React components (e.g. in catch blocks). */
export const toast = {
  success: (msg: string) => useToastStore.getState().add(msg, 'success'),
  error: (msg: string) => useToastStore.getState().add(msg, 'error'),
  info: (msg: string) => useToastStore.getState().add(msg, 'info'),
};
