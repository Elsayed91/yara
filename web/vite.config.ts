import { defineConfig } from 'vite';
import million from 'million/compiler';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
  // million.vite must run before @vitejs/plugin-react so it transforms JSX
  // before React's transform. `auto` lets Million find and optimize components
  // itself; telemetry is off (no phone-home from an OSS build).
  plugins: [million.vite({ auto: true, telemetry: false }), react(), tailwindcss()],
  server: {
    proxy: {
      '/api': 'http://localhost:9902',
      '/ws': { target: 'ws://localhost:9902', ws: true },
      '/internal/ws': { target: 'ws://localhost:9902', ws: true },
    },
  },
});
