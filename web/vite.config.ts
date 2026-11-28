import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vitest/config'
import { redact } from '@tanstack/redact/vite'

// https://vite.dev/config/
export default defineConfig({
  // redact only aliases part of the React graph under vitest (two runtimes), so tests use plain React
  plugins: [react(), tailwindcss(), process.env.VITEST ? null : redact()],
  server: {
    proxy: { '/api': 'http://localhost:8080' },
  },
  test: {
    environment: 'jsdom',
  },
})
