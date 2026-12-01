import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { createRoot, type Root } from 'react-dom/client'
import App from './app'
import { navigation } from '@/config/navigation'

// plain createRoot instead of testing-library: it resolves to the same runtime as the app (redact)
let root: Root
let host: HTMLElement

beforeAll(() => {
  // not provided by jsdom
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  Element.prototype.scrollIntoView = () => {}
  const api = { id: 'api', type: 'image', name: 'northstar-api', project: 'Northstar', domain: '', port: 80, image: 'nginx', status: 'running', error: '' }
  vi.stubGlobal('fetch', async (url: string) => (url === '/api/services' ? Response.json([api]) : new Response('unavailable', { status: 503 })))
})
afterEach(() => {
  root.unmount()
  host.remove()
})

function open(path: string) {
  window.history.pushState({}, '', path)
  host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
  root.render(<App />)
}
const heading = () => host.querySelector('h1')?.textContent

describe('routes', () => {
  it.each(navigation.map(n => [n.path, n.label]))('%s renders the %s page', async (path, label) => {
    open(path)
    await vi.waitFor(() => expect(heading()).toBe(label))
    expect(host.textContent).not.toContain('Page not found')
  })

  it('renders the service detail', async () => {
    open('/services/api')
    await vi.waitFor(() => expect(heading()).toBe('northstar-api'))
  })

  it('renders the new service form', async () => {
    open('/services/new')
    await vi.waitFor(() => expect(heading()).toBe('New service'))
  })

  it('renders the profile page', async () => {
    open('/profile')
    await vi.waitFor(() => expect(heading()).toBe('My profile'))
    expect(host.textContent).not.toContain('Page not found')
  })

  it('says that the domains page is only a preview', async () => {
    open('/domains')
    await vi.waitFor(() => expect(host.textContent).toContain('not connected to the server'))
  })

  it('goes from the catalog to the form of the choice', async () => {
    open('/services/new')
    const card = await vi.waitFor(() => {
      const found = [...host.querySelectorAll('button')].find(b => b.textContent?.startsWith('PostgreSQL'))
      expect(found).toBeTruthy()
      return found!
    })
    card.click()
    await vi.waitFor(() => expect(host.querySelector('form[aria-label="New PostgreSQL"]')).toBeTruthy())
    // a database has no domain, and its name is suggested
    expect(host.querySelector('form')?.textContent).not.toContain('Domain')
    expect([...host.querySelectorAll('input')].map(i => i.value)).toContain('postgres')
  })

  it.each(['/settings/software', '/settings/users'])('%s keeps the Server Settings title', async path => {
    open(path)
    await vi.waitFor(() => expect(heading()).toBe('Server Settings'))
    expect(host.textContent).not.toContain('Page not found')
  })

  it('renders not found for unknown paths', async () => {
    open('/nope')
    await vi.waitFor(() => expect(host.textContent).toContain('Page not found'))
  })
})
