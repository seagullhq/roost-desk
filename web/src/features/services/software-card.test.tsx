import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { SessionContext } from '@/lib/auth'
import { SoftwareCard } from './software-card'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('offers to install what is missing, but only one engine', async () => {
  const item = (name: string, installed: boolean) => ({ name, installed, version: '', compose: '', service: '' })
  vi.stubGlobal('fetch', async (url: string) => Response.json(url === '/api/engine'
    ? { supported: true, engine: 'docker', caddy: false, git: false, installing: false, error: '', log: '' }
    : [item('Docker', true), item('Podman', false), item('Caddy', false), item('Git', false)]))
  render(<SessionContext.Provider value={{ name: 'admin', role: 'admin' }}><SoftwareCard /></SessionContext.Provider>)

  expect(await screen.findByRole('button', { name: 'Install Caddy' })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Install Git' })).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Install Podman' })).toBeNull()
  expect(await screen.findByText('Not needed: Docker is in use')).toBeTruthy()
  expect(screen.getByRole('heading', { name: 'Required · 1 of 2 ready' })).toBeTruthy()
  // only what is required and missing gets the primary button
  expect(screen.getByRole('button', { name: 'Install Caddy' }).className).toContain('bg-indigo-600')
  expect(screen.getByRole('button', { name: 'Install Git' }).className).not.toContain('bg-indigo-600')
})
