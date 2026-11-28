import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Keep the frontend and backend deployable on separate hosts. During local
// development Vite proxies /api to the Go service; set VITE_PROXY_TARGET when
// the API is not on its default port.
const runtime = globalThis as { process?: { env?: Record<string, string | undefined> } }
const apiTarget = runtime.process?.env?.VITE_PROXY_TARGET || 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': { target: apiTarget, changeOrigin: true },
      '/health': { target: apiTarget, changeOrigin: true },
    },
  },
})
