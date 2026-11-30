import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AuthGate } from './auth-gate'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  localStorage.clear()
})

it('offers the main services after the first setup', async () => {
  let created = false
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    if (url === '/api/setup') {
      created = true
      return new Response(null, { status: 204 })
    }
    if (url === '/api/engine') return Response.json({ supported: true, engine: '', proxy: '', git: false, installing: false, error: '', log: '' })
    return Response.json({ setupRequired: !created, user: created ? { name: 'admin', role: 'admin' } : null })
  }))
  // not provided by jsdom
  HTMLDialogElement.prototype.showModal = function () { this.open = true }
  HTMLDialogElement.prototype.close = function () { this.open = false }
  const user = userEvent.setup()
  render(<AuthGate><p>panel</p></AuthGate>)

  await user.type(await screen.findByLabelText('Setup code'), 'code')
  await user.type(screen.getByLabelText('User name'), 'admin')
  await user.type(screen.getByLabelText('Password'), 'long-password')
  await user.type(screen.getByLabelText('Repeat password'), 'long-password')
  await user.click(screen.getByRole('button', { name: 'Create administrator' }))

  expect(await screen.findByRole('button', { name: 'Install Docker' })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Install Podman' })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Install Caddy' })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Install nginx' })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Install Apache' })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Install Git' })).toBeTruthy()
  expect(screen.queryByText('panel')).toBeNull()

  await user.click(screen.getByRole('button', { name: 'Install Docker' }))
  expect(screen.getByText(/Only Docker is installed, not Podman/)).toBeTruthy()
  await user.click(screen.getByRole('button', { name: 'Cancel' }))

  await user.click(screen.getByRole('button', { name: 'Continue to the panel' }))
  expect(screen.getByText('panel')).toBeTruthy()
})

it('shows the panel at once after a reload, then the login if the session is gone', async () => {
  localStorage.setItem('roost:user', JSON.stringify({ name: 'admin', role: 'admin' }))
  let answer!: (r: Response) => void
  vi.stubGlobal('fetch', () => new Promise<Response>(resolve => { answer = resolve }))
  render(<AuthGate><p>panel</p></AuthGate>)
  expect(screen.getByText('panel')).toBeTruthy() // before the server answers

  answer(Response.json({ setupRequired: false, user: null }))
  expect(await screen.findByRole('button', { name: 'Log in' })).toBeTruthy()
  expect(screen.queryByText('panel')).toBeNull()
  expect(localStorage.getItem('roost:user')).toBeNull()
})
