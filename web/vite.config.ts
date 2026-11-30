import { fileURLToPath } from 'node:url'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vitest/config'
import type { Plugin } from 'vite'
import { redact } from '@tanstack/redact/vite'

// https://vite.dev/config/
// the first paint waits for the app, so an empty page is never shown (browsers without support ignore it)
const renderBlocking = (): Plugin => ({
  name: 'render-blocking-entry',
  apply: 'build',
  transformIndexHtml: {
    order: 'post',
    handler: html => html.replace('<script type="module"', '<script type="module" blocking="render"'),
  },
})

export default defineConfig({
  // redact only aliases part of the React graph under vitest (two runtimes), so tests use plain React
  plugins: [react(), tailwindcss(), process.env.VITEST ? null : redact(), renderBlocking()],
  // "@/..." imports, also declared in tsconfig.app.json
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
    // ws: the terminal uses a WebSocket
    proxy: { '/api': { target: 'http://localhost:8080', ws: true } },
  },
  test: {
    environment: 'jsdom',
  },
})
