import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    // запити /api/* проксуються на Go-бекенд, тож CORS не потрібен
    proxy: {
      '/api': 'http://localhost:8081',
    },
  },
})
