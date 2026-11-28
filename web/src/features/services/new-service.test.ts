import { describe, expect, it } from 'vitest'
import { emptyDraft, fromSpec, suggestName, toSpec, validateDraft, type Draft } from './new-service'
import { initialResources } from '@/testing/fixtures'
import { initialSites } from '@/features/domains/sites'
import { toResource } from './api'

const draft = (p: Partial<Draft>): Draft => ({ ...emptyDraft, name: 'shop', ...p })
const errors = (p: Partial<Draft>) => Object.keys(validateDraft(draft(p), initialResources))

describe('new service', () => {
  it('accepts a valid draft of each type', () => {
    expect(errors({ repo: 'https://github.com/acme/shop' })).toEqual([])
    expect(errors({ repo: 'git@github.com:acme/shop.git' })).toEqual([])
    expect(errors({ type: 'docker', image: 'ghcr.io/acme/shop:1.2' })).toEqual([])
    expect(errors({ type: 'docker', dockerMode: 'compose' })).toEqual([])
    expect(errors({ type: 'template' })).toEqual([])
    expect(errors({ type: 'static', domain: 'shop.example.com' })).toEqual([])
  })

  it('reports invalid fields', () => {
    expect(errors({ name: 'northstar-web', repo: 'https://user:token@github.com/a/b', branch: '--x', port: '70000' }))
      .toEqual(['name', 'repo', 'branch', 'port'])
    expect(errors({ type: 'docker', image: 'bad image' })).toEqual(['image'])
    expect(errors({ type: 'docker', dockerMode: 'compose', compose: 'version: "3"' })).toEqual(['compose'])
    expect(errors({ type: 'static', folder: 'site' })).toEqual(['domain', 'folder'])
    expect(errors({ type: 'template', domain: 'northstar.io' })).toEqual(['domain'])
  })

  it('follows the rules of the server', () => {
    expect(errors({ type: 'docker', dockerMode: 'compose', compose: 'services: {}' })).toEqual([])
    expect(errors({ type: 'docker', image: 'nginx', domain: 'internal' })).toEqual([])
    expect(errors({ type: 'docker', image: 'nginx', domain: '*.example.com' })).toEqual(['domain'])
    expect(errors({ type: 'static', domain: 'a.example.com', folder: '/srv/my site' })).toEqual([])
  })

  it('suggests a free name from the source', () => {
    const name = (p: Partial<Draft>) => suggestName(draft(p), initialResources)
    expect(name({ repo: 'git@github.com:acme/My_Shop.git' })).toBe('my-shop')
    expect(name({ type: 'docker', image: 'ghcr.io/acme/api:1.2' })).toBe('api')
    expect(name({ repo: 'https://github.com/northstar/northstar-web' })).toBe('northstar-web-2')
    expect(name({ type: 'template', template: 'redis' })).toBe('redis')
    expect(name({ repo: '' })).toBe('')
  })

  it('builds the request for the server', () => {
    expect(toSpec(draft({ type: 'docker', image: 'nginx' }))).toMatchObject({ port: 80 })
    expect(toSpec(draft({ repo: ' https://github.com/acme/shop ', branch: 'dev' })))
      .toMatchObject({ type: 'git', repo: 'https://github.com/acme/shop', port: 3000 })
    expect(toSpec(draft({ type: 'docker', dockerMode: 'compose' }))).toMatchObject({ type: 'compose', expose: 'app' })
    expect(errors({ type: 'template', template: 'redis', domain: 'cache.example.com' })).toEqual(['domain'])
  })

  it('rebuilds the same request from a stored service', () => {
    for (const p of [
      { type: 'git', repo: 'https://github.com/a/b', branch: 'dev' },
      { type: 'docker', image: 'nginx' },
      { type: 'docker', dockerMode: 'compose', domain: 'a.example.com', expose: 'web' },
      { type: 'template', template: 'redis' },
      { type: 'static', domain: 'a.example.com', folder: '/srv/a' },
    ] as Partial<Draft>[]) {
      const spec = toSpec(draft(p))
      expect(toSpec(fromSpec(spec))).toEqual(spec)
    }
  })

  it('maps a static service to a static site', () => {
    const spec = toSpec(draft({ type: 'static', domain: 'shop.example.com', folder: '/srv/shop' }))
    const r = toResource({ ...spec, id: 'shop', status: 'running', error: '' })
    expect(initialSites([r])[0]).toMatchObject({ type: 'static', root: '/srv/shop' })
  })
})
