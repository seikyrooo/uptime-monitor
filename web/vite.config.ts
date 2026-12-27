import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [vue()],
  // In development the API runs on its own; in Docker nginx forwards /api.
  server: { proxy: { '/api': 'http://localhost:8080' } },
  // Small fonts stay files too: the page's CSP does not allow data: URLs.
  build: { assetsInlineLimit: 0 },
})
