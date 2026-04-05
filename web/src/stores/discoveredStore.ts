import { create } from 'zustand';
import type { DiscoveredLoop } from '../types/events';

interface DiscoveredStore {
  discovered: DiscoveredLoop[];
  setDiscovered: (discovered: DiscoveredLoop[]) => void;
}

export const useDiscoveredStore = create<DiscoveredStore>((set) => ({
  discovered: [],
  setDiscovered: (discovered) => set({ discovered }),
}));
