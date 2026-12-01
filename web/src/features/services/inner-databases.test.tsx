import { afterEach, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { initialResources } from '@/testing/fixtures'
import { InnerDatabases } from './inner-databases'

afterEach(cleanup)

it('lists the databases inside services, with their service', () => {
  const [first, second] = initialResources
  render(<InnerDatabases resources={[{ ...first, databases: [{ name: 'postgres', state: 'running', image: 'docker.io/library/postgres:17' }] }, second]} />)
  expect(screen.getAllByRole('listitem')).toHaveLength(1)
  expect(screen.getByRole('link', { name: `Open ${first.name}, the service of postgres` }).getAttribute('href')).toBe(`/services/${first.id}`)
})
