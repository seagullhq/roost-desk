import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Users } from './users'

// not provided by jsdom
HTMLDialogElement.prototype.showModal = function () { this.open = true }
HTMLDialogElement.prototype.close = function () { this.open = false }

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('keeps the delete dialog open after a wrong password and describes it correctly', async () => {
  const sent: string[] = []
  vi.stubGlobal('fetch', async (_: string, init?: RequestInit) => {
    if (init?.method === 'DELETE') {
      sent.push(String(init.body))
      return new Response('wrong password', { status: 403 })
    }
    return Response.json([{ name: 'root', role: 'admin' }, { name: 'bob', role: 'user' }])
  })
  const user = userEvent.setup()
  render(<Users me={{ name: 'root', role: 'admin' }} />)

  expect(screen.queryByRole('button', { name: 'Delete root' })).toBeNull() // never yourself
  await user.click(await screen.findByRole('button', { name: 'Delete bob' }))
  const dialog = screen.getByRole('dialog', { name: 'Delete bob?' })

  await user.click(within(dialog).getByRole('button', { name: 'Delete user' }))
  expect(sent).toEqual([]) // the password is required

  await user.type(within(dialog).getByLabelText('Your password'), 'wrong guess{Enter}')
  expect((await within(dialog).findByRole('alert')).textContent).toBe('wrong password')
  expect(dialog.hasAttribute('open')).toBe(true)
  expect((within(dialog).getByLabelText('Your password') as HTMLInputElement).value).toBe('wrong guess')
})
