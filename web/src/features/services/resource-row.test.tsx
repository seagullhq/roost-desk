import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { SessionContext } from '@/lib/auth'
import { CertifiedContext, certifiedDomains } from '@/lib/certified'
import type { Resource } from '@/types/resource'
import { ResourceRow } from './resource-row'

// not provided by jsdom
HTMLDialogElement.prototype.showModal = function () { this.open = true }
HTMLDialogElement.prototype.close = function () { this.open = false }
afterEach(cleanup)

const service: Resource = { id: 'api', name: 'api', kind: 'app', sourceType: 'git', status: 'running', project: 'Shop', domain: 'api.example.com', source: 'github.com/a/api@main', port: '3000' }

function show(resource: Resource, role: 'admin' | 'user' = 'admin') {
  const onAction = vi.fn()
  render(
    <SessionContext.Provider value={{ name: 'x', role }}>
      <ul><ResourceRow resource={resource} onOpen={() => {}} onDeploy={() => {}} onAction={onAction} /></ul>
    </SessionContext.Provider>,
  )
  return onAction
}

it('asks before stopping a service', async () => {
  const onAction = show(service)
  const user = userEvent.setup()
  // no certificate known: plain HTTP
  expect(screen.getByRole('link', { name: /api\.example\.com/ }).getAttribute('href')).toBe('http://api.example.com')

  await user.click(screen.getByRole('button', { name: 'Stop api' }))
  expect(onAction).not.toHaveBeenCalled()
  await user.click(within(screen.getByRole('dialog', { name: 'Stop api?' })).getByRole('button', { name: 'Stop service' }))
  expect(onAction).toHaveBeenCalledWith('stop')
})

it('links with HTTPS once the domain has a certificate', () => {
  const status = (domain: string, state: 'active' | 'pending') => ({ domain, state, dns: { ok: true, found: [], warning: '' }, issuer: '', notAfter: 0, error: '' })
  render(
    <CertifiedContext value={certifiedDomains([status('api.example.com', 'active'), status('new.example.com', 'pending')])}>
      <ul>{['API.example.com', 'new.example.com'].map(domain => <ResourceRow key={domain} resource={{ ...service, id: domain, domain }} onOpen={() => {}} onDeploy={() => {}} onAction={() => {}} />)}</ul>
    </CertifiedContext>,
  )
  expect(screen.getByRole('link', { name: /API\.example\.com/ }).getAttribute('href')).toBe('https://API.example.com')
  expect(screen.getByRole('link', { name: /new\.example\.com/ }).getAttribute('href')).toBe('http://new.example.com')
})

it('shows why a service failed, and no actions to other users', () => {
  show({ ...service, status: 'failed', error: 'build failed', domain: 'internal' }, 'user')
  expect(screen.getByText('build failed')).toBeTruthy()
  expect(screen.getByText('Internal only · port 3000')).toBeTruthy()
  expect(screen.getAllByRole('button').map(b => b.textContent)).toEqual(['Open'])
})

it('opens the sub-services of a service made of several containers', async () => {
  show({ ...service, containers: [{ name: 'db', state: 'exited', image: 'docker.io/library/mariadb:11' }] })
  expect(screen.queryByRole('list', { name: 'Sub-services of api' })).toBeNull()
  await userEvent.setup().click(screen.getByRole('button', { name: '1 sub-service · 1 not running' }))
  const parts = within(screen.getByRole('list', { name: 'Sub-services of api' })).getAllByRole('listitem')
  expect(parts).toHaveLength(1)
  expect(parts[0].textContent).toContain('db')
  expect(parts[0].textContent).toContain('Stopped')
})

it('opens the sign in page of a database, as a service or inside one', async () => {
  show({ ...service, id: 'blog', containers: [{ name: 'db', state: 'running', image: 'docker.io/library/mariadb:11' }] })
  await userEvent.setup().click(screen.getByRole('button', { name: /sub-service/ }))
  expect(screen.getByRole('link', { name: /Open database db/ }).getAttribute('href')).toBe('/db/blog/db')
  cleanup()
  show({ ...service, id: 'pg', name: 'pg', kind: 'database', sourceType: 'template', template: 'postgres' })
  expect(screen.getByRole('link', { name: /Open database pg/ }).getAttribute('href')).toBe('/db/pg/app')
})
