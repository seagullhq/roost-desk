import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Sidebar } from './sidebar'

// vitest without globals: RTL doesn't clean up between tests on its own
afterEach(cleanup)

describe('Sidebar', () => {
  it('marks only the active item with aria-current="page"', () => {
    render(<Sidebar collapsed={false} section="databases" onSelect={() => {}} />)
    expect(screen.getByRole('button', { name: 'Database' }).getAttribute('aria-current')).toBe('page')
    expect(screen.getByRole('button', { name: 'Dashboard' }).getAttribute('aria-current')).toBeNull()
  })

  it('when collapsed every item has an accessible name and a linked tooltip', () => {
    render(<Sidebar collapsed={true} section="projects" onSelect={() => {}} />)
    const btn = screen.getByRole('button', { name: 'Database' })
    const tipId = btn.getAttribute('aria-describedby')
    expect(tipId).toBeTruthy()
    const tip = document.getElementById(tipId!)
    expect(tip?.getAttribute('role')).toBe('tooltip')
    expect(tip?.textContent).toBe('Database')
  })

  it('submenu is indented only when expanded; compact, it has a tooltip of its own', () => {
    render(<Sidebar collapsed={true} section="projects" onSelect={() => {}} />)
    const child = screen.getByRole('button', { name: 'Domains & SSL' })
    expect(child.className).not.toContain('pl-7')
    cleanup()
    render(<Sidebar collapsed={false} section="projects" onSelect={() => {}} />)
    expect(screen.getByRole('button', { name: 'Domains & SSL' }).className).toContain('pl-7')
    cleanup()
    render(<Sidebar collapsed={true} section="projects" onSelect={() => {}} />)
    // the parent tooltip group must not contain the child
    const parent = screen.getByRole('button', { name: 'Services' }).closest('.group')
    expect(parent?.contains(screen.getByRole('button', { name: 'Domains & SSL' }))).toBe(false)
  })

  it('a closed submenu is inert, but the compact sidebar still shows it', () => {
    const closed = { services: true }
    const { rerender } = render(<Sidebar collapsed={false} onSelect={() => {}} closedGroups={closed} />)
    const sub = () => document.getElementById('sub-services')!
    expect(sub().hasAttribute('inert')).toBe(true)
    rerender(<Sidebar collapsed={true} onSelect={() => {}} closedGroups={closed} />)
    expect(sub().hasAttribute('inert')).toBe(false)
  })

  it('Tab reaches the first item and Enter selects it', async () => {
    const onSelect = vi.fn()
    const user = userEvent.setup()
    render(<Sidebar collapsed={false} section="databases" onSelect={onSelect} />)
    await user.tab()
    expect(document.activeElement?.textContent).toContain('Dashboard')
    await user.keyboard('{Enter}')
    expect(onSelect).toHaveBeenCalledWith('projects')
  })
})
