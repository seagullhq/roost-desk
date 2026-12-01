import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AppContext, type AppState } from '@/lib/app-context'
import { SessionContext } from '@/lib/auth'
import { initialResources } from '@/testing/fixtures'
import { ResourceList } from './resource-list'

// not provided by jsdom
HTMLDialogElement.prototype.showModal = function () { this.open = true }
HTMLDialogElement.prototype.close = function () { this.open = false }
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  localStorage.clear()
})

it('groups services by project and moves one without touching it', async () => {
  const sent: [string, string][] = []
  vi.stubGlobal('fetch', async (url: string, init: RequestInit) => {
    sent.push([url, String(init.body)])
    return new Response(null, { status: 204 })
  })
  const [first, second] = initialResources
  const state: AppState = {
    resources: [{ ...first, project: 'Shop', projectId: 1 }, { ...second, project: '', projectId: 0 }],
    projects: [{ id: 2, name: 'Blog' }, { id: 1, name: 'Shop' }],
    loading: false, loadError: '', reload: vi.fn(), run: vi.fn(), remove: vi.fn(), requestDeploy: vi.fn(), pin: vi.fn(), pinProject: vi.fn(), setMain: vi.fn(),
  }
  const user = userEvent.setup()
  render(
    <SessionContext.Provider value={{ name: 'x', role: 'admin' }}>
      <AppContext value={state}><ResourceList /></AppContext>
    </SessionContext.Provider>,
  )

  const section = (name: string) => within(screen.getByRole('region', { name: `Category ${name}` }))
  expect(section('Shop').getByRole('link', { name: first.name })).toBeTruthy()
  expect(section('Uncategorized').getByRole('link', { name: second.name })).toBeTruthy()
  expect(section('Blog').getByText(/No services in this category/)).toBeTruthy()

  await user.click(section('Shop').getByRole('button', { name: /^Shop/ }))
  expect(section('Shop').queryByRole('link', { name: first.name })).toBeNull() // closed

  await user.click(section('Uncategorized').getByRole('button', { name: `Move ${second.name} to a category` }))
  const dialog = within(screen.getByRole('dialog', { name: `Move ${second.name}` }))
  await user.selectOptions(dialog.getByRole('combobox'), 'Blog')
  await user.click(dialog.getByRole('button', { name: 'Move' }))
  expect(sent).toEqual([[`/api/services/${second.id}/project`, '{"projectId":2}']])
  expect(state.reload).toHaveBeenCalled()
})
