import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const target = process.env.VITE_API_TARGET || 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [vue()],
  build: { outDir: '../internal/webui/dist', emptyOutDir: true },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target,
        changeOrigin: true,
        // The Go API checks that Origin matches its own host on unsafe requests.
        configure: (proxy) => proxy.on('proxyReq', (req) => req.setHeader('Origin', target)),
      },
    },
  },
  test: { environment: 'jsdom' },
})
