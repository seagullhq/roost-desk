import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AppContext } from '@/lib/app-context'
import { SessionContext } from '@/lib/auth'
import { defaultSite, toSite } from '@/features/domains/sites'
import Domains from './domains'

// not provided by jsdom
HTMLDialogElement.prototype.showModal = function () { this.open = true }
HTMLDialogElement.prototype.close = function () { this.open = false }
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const site = toSite({ ...defaultSite('service', 'a', 'api.example.com'), serviceId: 'api', primary: true, upstream: 'rd-api:80' })

// answers like the server; `refuse` makes it reject the changes
function server(proxy: string, refuse = '') {
  const sent: [string, string, unknown][] = []
  let sites = [site]
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    if (method !== 'GET') {
      sent.push([method, url, init?.body ? JSON.parse(String(init.body)) : undefined])
      if (url.endsWith('/retry') && !String(init?.body).includes('force')) return new Response('DNS does not point here', { status: 409 })
      if (refuse) return new Response(refuse, { status: 400 })
      if (method === 'PUT' && url.startsWith('/api/domains/')) sites = [JSON.parse(String(init?.body))]
      return new Response(null, { status: 204 })
    }
    if (url === '/api/domains') return Response.json({ proxy, serverIps: ['203.0.113.10'], sites })
    if (url === '/api/domains/status') {
      return Response.json([{ domain: 'api.example.com', state: 'failed', dns: { ok: false, found: [], warning: '' }, issuer: '', notAfter: 0, error: 'challenge failed' }])
    }
    return Response.json([])
  })
  render(
    <SessionContext.Provider value={{ name: 'x', role: 'admin' }}>
      <AppContext value={{ resources: [] } as never}><Domains /></AppContext>
    </SessionContext.Provider>,
  )
  return sent
}

it('follows the web server in use, without converting the Caddyfile', async () => {
  server('nginx')
  fireEvent.click(await screen.findByRole('button', { name: 'nginx config' }))
  expect(screen.getByText(/editor for nginx is not available yet/)).toBeTruthy()
  expect(screen.queryByRole('textbox', { name: 'Caddyfile' })).toBeNull()
  expect(screen.getByRole('button', { name: 'Static' })).toBeTruthy()
  // no active health checks in nginx
  expect(screen.queryByRole('textbox', { name: /^Health check/ })).toBeNull()
})

it('offers only services with Traefik, and the health check', async () => {
  server('traefik')
  expect(await screen.findByRole('textbox', { name: /^Health check/ })).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Static' })).toBeNull()
})

it('saves the public addresses without losing the edits', async () => {
  const sent = server('caddy')
  const user = userEvent.setup()
  await user.click(await screen.findByRole('checkbox', { name: /^HSTS/ }))
  await user.type(screen.getByRole('textbox', { name: 'Public IP addresses' }), '198.51.100.7, 2001:db8::1')
  await user.click(screen.getByRole('button', { name: 'Save addresses' }))
  expect(await screen.findByText('Addresses saved.')).toBeTruthy()
  expect(sent).toEqual([['PUT', '/api/settings/public-ips', { ips: ['198.51.100.7', '2001:db8::1'] }]])
  expect(screen.getByText('1 unsaved changes')).toBeTruthy()
})

it('saves the edits only on request', async () => {
  const sent = server('caddy')
  const user = userEvent.setup()
  await user.click(await screen.findByRole('checkbox', { name: /^HSTS/ }))
  expect(sent).toEqual([])
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  expect(await screen.findByText('1 sites')).toBeTruthy()
  expect(sent).toEqual([['PUT', '/api/domains/api.example.com', { ...site, hsts: true }]])
})

it('keeps the edits and shows why the server refused them', async () => {
  server('caddy', 'caddy rejected the block')
  const user = userEvent.setup()
  await user.click(await screen.findByRole('checkbox', { name: /^HSTS/ }))
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  expect((await screen.findByRole('alert')).textContent).toContain('api.example.com: caddy rejected the block')
  expect(screen.getByText('1 unsaved changes')).toBeTruthy()
})

it('forces a retry only after the server refused it', async () => {
  const sent = server('caddy')
  const user = userEvent.setup()
  expect(await screen.findByText('Last error: challenge failed')).toBeTruthy()
  const panel = within(screen.getByRole('region', { name: 'Certificate of api.example.com' }))
  expect(panel.queryByRole('button', { name: 'Retry anyway' })).toBeNull()
  await user.click(panel.getByRole('button', { name: 'Retry certificate' }))
  await user.click(await panel.findByRole('button', { name: 'Retry anyway' }))
  expect(sent.map(s => s[2])).toEqual([{}, { force: true }])
})

it('saves a new domain in lowercase, as the server stores it', async () => {
  const sent = server('caddy')
  const user = userEvent.setup()
  await user.click(await screen.findByRole('button', { name: 'Static' }))
  const domain = screen.getByDisplayValue('new-2.localhost')
  await user.clear(domain)
  await user.type(domain, 'New.Example.com')
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await vi.waitFor(() => expect(sent).toHaveLength(1))
  expect(sent[0][2]).toMatchObject({ domain: 'new.example.com' })
})
