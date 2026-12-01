import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import FileEditor from '@/pages/file-editor'
import { SessionContext } from '@/lib/auth'
import * as store from './store'

// CodeMirror needs a real layout: a textarea stands for it
vi.mock('./editor-view', () => ({
  mount(parent: HTMLElement, onChange: (c: object) => void) {
    const area = parent.appendChild(document.createElement('textarea'))
    let path = ''
    area.setAttribute('aria-label', 'Content')
    area.addEventListener('input', () => onChange({ path, state: {}, text: area.value, line: 1, column: 1 }))
    return { show(p: string, _: unknown, text: string) { path = p; area.value = text }, destroy: () => area.remove() }
  },
}))

// not provided by jsdom
HTMLDialogElement.prototype.showModal = function () { this.open = true }
HTMLDialogElement.prototype.close = function () { this.open = false }
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  store.claim('')
  history.replaceState(null, '', '/')
})

it('keeps what was typed when the page is left, and asks on a conflict', async () => {
  history.replaceState(null, '', '/files/edit?path=%2Fsrv%2Fa.conf')
  const sent: string[] = []
  let status = 412
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    if (init?.method === 'PUT') {
      sent.push(`${(init.headers as Record<string, string>)['If-Match']} ${init.body}`)
      return new Response(status === 412 ? 'changed' : null, { status, headers: { ETag: '"v3"' } })
    }
    if (url.startsWith('/api/files/content')) return new Response('a\r\nb', { headers: { ETag: sent.length ? '"v2"' : '"v1"' } })
    return Response.json({ path: '/srv', parent: '', root: '/srv', rootName: 'Served data', truncated: false, entries: [] })
  })
  const page = <SessionContext.Provider value={{ name: 'x', role: 'user' }}><FileEditor /></SessionContext.Provider>
  const user = userEvent.setup()
  const first = render(page)
  // the content is shown once the editor is mounted
  await screen.findByDisplayValue((_, e) => (e as HTMLTextAreaElement).value === 'a\nb')
  await user.type(screen.getByRole('textbox', { name: 'Content' }), '!')
  expect(screen.getByRole('tab', { name: 'a.conf, not saved' })).toBeTruthy()

  first.unmount()
  render(page)
  await screen.findByDisplayValue((_, e) => (e as HTMLTextAreaElement).value === 'a\nb!')

  await user.keyboard('{Control>}s{/Control}')
  const dialog = await screen.findByRole('dialog', { name: 'The file changed on the server' })
  expect(dialog).toBeTruthy()
  status = 204
  await user.click(screen.getByRole('button', { name: 'Overwrite with mine' }))
  await screen.findByText('Saved')
  // windows line endings are put back; the overwrite is based on the latest version
  expect(sent).toEqual(['"v1" a\r\nb!', '"v2" a\r\nb!'])
})

it('opens a file with mixed line endings read-only', () => {
  expect(store.fromServer('/a', 'a\r\nb\nc', 'v').readOnly).toBeTruthy()
  expect(store.fromServer('/a', 'a\r\nb\r\n', 'v')).toMatchObject({ windows: true, readOnly: undefined, text: 'a\nb\n' })
})
