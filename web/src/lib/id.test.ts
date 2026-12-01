import { afterEach, expect, it, vi } from 'vitest'
import { parseCaddyfile } from '@/features/domains/sites'

afterEach(() => vi.unstubAllGlobals())

// over plain HTTP the browser has no crypto.randomUUID
it('creates sites with distinct ids without crypto.randomUUID', () => {
  vi.stubGlobal('crypto', {})
  const { sites, errors } = parseCaddyfile('a.example.com {\n  reverse_proxy a:80\n}\nb.example.com {\n  reverse_proxy b:80\n}\n', [])
  expect(errors).toHaveLength(2) // unknown destinations, the blocks are read anyway
  expect(new Set(sites.map(s => s.id)).size).toBe(2)
})
