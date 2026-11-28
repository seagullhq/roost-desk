import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Sidebar } from './sidebar'

// vitest senza globals: RTL non ripulisce da solo tra i test
afterEach(cleanup)

describe('Sidebar', () => {
  it('marca solo la voce attiva con aria-current="page"', () => {
    render(<Sidebar collapsed={false} section="databases" onSelect={() => {}} />)
    expect(screen.getByRole('button', { name: 'Database' }).getAttribute('aria-current')).toBe('page')
    expect(screen.getByRole('button', { name: 'Dashboard' }).getAttribute('aria-current')).toBeNull()
  })

  it('in modalità ridotta ogni voce ha un nome accessibile e un tooltip collegato', () => {
    render(<Sidebar collapsed={true} section="projects" onSelect={() => {}} />)
    const btn = screen.getByRole('button', { name: 'Database' })
    const tipId = btn.getAttribute('aria-describedby')
    expect(tipId).toBeTruthy()
    const tip = document.getElementById(tipId!)
    expect(tip?.getAttribute('role')).toBe('tooltip')
    expect(tip?.textContent).toBe('Database')
  })

  it('Tab raggiunge la prima voce e Enter la seleziona', async () => {
    const onSelect = vi.fn()
    const user = userEvent.setup()
    render(<Sidebar collapsed={false} section="databases" onSelect={onSelect} />)
    await user.tab()
    expect(document.activeElement?.textContent).toContain('Dashboard')
    await user.keyboard('{Enter}')
    expect(onSelect).toHaveBeenCalledWith('projects')
  })
})
