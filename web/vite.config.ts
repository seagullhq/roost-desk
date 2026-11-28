import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vitest/config'
import { redact } from '@tanstack/redact/vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss(), redact()],
  test: {
    environment: 'jsdom',
  },
})
