import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AppContext, type AppState } from '@/lib/app-context'
import { SessionContext } from '@/lib/auth'
import { initialResources } from '@/testing/fixtures'
import { PinnedList } from './pinned-list'

// not provided by jsdom
HTMLDialogElement.prototype.showModal = function () { this.open = true }
HTMLDialogElement.prototype.close = function () { this.open = false }
afterEach(cleanup)

it('lists only the pinned services, in pin order, and reports other failures', async () => {
  const [first, second, third] = initialResources
  const state: AppState = {
    resources: [{ ...first, pinned: 2 }, { ...second, pinned: 1 }, { ...third, status: 'failed' }],
    projects: [], loading: false, loadError: '', reload: vi.fn(), run: vi.fn(), remove: vi.fn(), requestDeploy: vi.fn(), pin: vi.fn(), pinProject: vi.fn(), setMain: vi.fn(),
  }
  // pins are for every user, not only administrators
  render(
    <SessionContext.Provider value={{ name: 'x', role: 'user' }}>
      <AppContext value={state}><PinnedList /></AppContext>
    </SessionContext.Provider>,
  )

  const pins = screen.getAllByRole('button', { pressed: true })
  expect(pins.map(b => b.getAttribute('aria-label'))).toEqual([second, first].map(r => `Pin ${r.name} to dashboard`))
  expect(screen.queryByRole('link', { name: third.name })).toBeNull()
  expect(screen.getByText(/1 unpinned service failed/)).toBeTruthy()

  await userEvent.setup().click(pins[0])
  expect(state.pin).toHaveBeenCalledWith(state.resources[1], false)
})

it('shows a pinned project with its services, each once', async () => {
  const [first, second] = initialResources
  const shop = { id: 1, name: 'Shop', pinned: 1 }
  const state: AppState = {
    // the first is pinned too: it stays inside its project
    resources: [{ ...first, projectId: 1, pinned: 1 }, { ...second, projectId: 1, status: 'failed' }],
    projects: [shop], loading: false, loadError: '', reload: vi.fn(), run: vi.fn(), remove: vi.fn(), requestDeploy: vi.fn(), pin: vi.fn(), pinProject: vi.fn(), setMain: vi.fn(),
  }
  render(
    <SessionContext.Provider value={{ name: 'x', role: 'user' }}>
      <AppContext value={state}><PinnedList /></AppContext>
    </SessionContext.Provider>,
  )

  expect(screen.getAllByRole('link', { name: first.name })).toHaveLength(1)
  expect(screen.getByRole('link', { name: second.name })).toBeTruthy()
  expect(screen.queryByText(/unpinned/)).toBeNull()

  await userEvent.setup().click(screen.getByRole('button', { name: 'Pin category Shop to dashboard' }))
  expect(state.pinProject).toHaveBeenCalledWith(shop, false)
})
