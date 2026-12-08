import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    rollupOptions: {
      output: {
        // Stable vendor chunks: an app-only change reuses the cached React,
        // Radix and query-builder bundles.
        manualChunks(id: string) {
          if (!id.includes('node_modules')) return
          if (id.includes('react-querybuilder')) return 'vendor-querybuilder'
          if (id.includes('@tanstack/react-query')) return 'vendor-query'
          if (id.includes('@radix-ui')) return 'vendor-radix'
          if (id.includes('fumadocs')) return 'vendor-docs'
          if (id.includes('lucide-react') || id.includes('sonner') || id.includes('cmdk')) return 'vendor-ui'
          return 'vendor'
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://localhost:8080',
      '/auth': 'http://localhost:8081',
      '/healthz': 'http://localhost:8080',
    },
  },
})
