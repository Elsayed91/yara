import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/api': 'http://localhost:9902',
      '/ws': { target: 'ws://localhost:9902', ws: true },
      '/internal/ws': { target: 'ws://localhost:9902', ws: true },
    },
  },
})
