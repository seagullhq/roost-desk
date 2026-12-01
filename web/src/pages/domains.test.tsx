import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { AppContext } from '@/lib/app-context'
import Domains from './domains'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('follows the web server in use, without converting the Caddyfile', async () => {
  vi.stubGlobal('fetch', async () => Response.json({ proxy: 'nginx' }))
  render(<AppContext value={{ resources: [] } as never}><Domains /></AppContext>)

  fireEvent.click(await screen.findByRole('button', { name: 'nginx config' }))
  expect(screen.getByText(/editor for nginx is not available yet/)).toBeTruthy()
  expect(screen.queryByRole('textbox', { name: 'Caddyfile' })).toBeNull()
})
