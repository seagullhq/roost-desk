import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { EngineNotice } from './engine-notice'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('says what is missing and sends to Server Settings, without install buttons', async () => {
  vi.stubGlobal('fetch', async () => Response.json({ supported: true, engine: 'docker', proxy: '', git: false, installing: false, error: '', log: '' }))
  render(<EngineNotice />)

  expect(await screen.findByText('Setup incomplete: a web server missing.')).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Open Server Settings' }).getAttribute('href')).toBe('/settings/software')
  expect(screen.queryByRole('button')).toBeNull()
})
