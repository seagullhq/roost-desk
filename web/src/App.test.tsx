import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { createRoot, type Root } from 'react-dom/client'
import App from './App'
import { navigation } from './lib/roost-desk-data'

// plain createRoot instead of testing-library: it resolves to the same runtime as the app (redact)
let root: Root
let host: HTMLElement

beforeAll(() => {
  // not provided by jsdom
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  Element.prototype.scrollIntoView = () => {}
  const api = { id: 'api', type: 'image', name: 'northstar-api', environment: 'Production', project: 'Northstar', domain: '', port: 80, image: 'nginx', status: 'running', error: '' }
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

  it('renders not found for unknown paths', async () => {
    open('/nope')
    await vi.waitFor(() => expect(host.textContent).toContain('Page not found'))
  })
})
