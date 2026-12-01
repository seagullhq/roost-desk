import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import Files from '@/pages/files'

// not provided by jsdom
HTMLDialogElement.prototype.showModal = function () { this.open = true }
HTMLDialogElement.prototype.close = function () { this.open = false }
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  history.replaceState(null, '', '/')
})

const modified = '2026-11-01T10:00:00Z'
const listing = {
  path: '/srv', parent: '', root: '/srv', rootName: 'Served data', truncated: false,
  entries: [
    { name: 'site', path: '/srv/site', type: 'dir', size: 0, modified },
    { name: '.env', path: '/srv/.env', type: 'file', size: 3, modified },
    { name: 'a.conf', path: '/srv/a.conf', type: 'file', size: 4, modified },
  ],
}

it('hides dot files, leads to the editor and deletes to the trash', async () => {
  history.replaceState(null, '', '/files?path=%2Fsrv')
  const sent: string[] = []
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    if (init?.method) {
      sent.push(`${init.method} ${url}`)
      return new Response(null, { status: 204 })
    }
    if (url.startsWith('/api/files/content')) return new Response('a', { headers: { ETag: '"v1"' } })
    // the list of the allowed folders, then the open one
    if (url === '/api/files?path=') return Response.json({ ...listing, path: '', root: '', entries: [{ name: 'Served data', path: '/srv', type: 'dir', size: 0, modified }] })
    return Response.json(listing)
  })
  const user = userEvent.setup()
  render(<Files />)

  await user.click(await screen.findByRole('button', { name: 'a.conf' }))
  expect(screen.queryByText('.env')).toBeNull()
  expect((await screen.findByRole('link', { name: 'Edit' })).getAttribute('href')).toBe('/files/edit?path=%2Fsrv%2Fa.conf')

  await user.click(screen.getByRole('button', { name: 'Delete a.conf' }))
  await user.click(within(screen.getByRole('dialog', { name: 'Delete a.conf?' })).getByRole('button', { name: 'Move to trash' }))
  expect(sent).toEqual(['DELETE /api/files?path=%2Fsrv%2Fa.conf'])
})

it('lists one row for each service, never one for each volume', async () => {
  history.replaceState(null, '', '/files')
  const volume = (service: string, name: string) => ({ name: `${service} / ${name}`, service, path: `/v/${service}-${name}`, type: 'dir', size: 0, modified })
  vi.stubGlobal('fetch', async () => Response.json({
    path: '', parent: '', root: '', rootName: '', truncated: false,
    entries: [{ name: 'Served data', path: '/srv', type: 'dir', size: 0, modified }, volume('blog', 'Site files'), volume('shop', 'uploads'), volume('shop', 'media')],
  }))
  render(<Files />)

  const services = within(await screen.findByRole('region', { name: 'Services' })).getAllByRole('link')
  expect(services.map(l => [l.textContent, l.getAttribute('href')])).toEqual([
    ['blogSite files', '/files?path=%2Fv%2Fblog-Site%20files'],
    ['shopuploads, media', '/files?service=shop'],
  ])
})
