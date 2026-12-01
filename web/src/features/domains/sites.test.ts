import { describe, expect, it } from 'vitest'
import { defaultSite, initialSites, parseCaddyfile, toCaddyfile, validate, type Site } from './sites'
import { initialResources } from '@/testing/fixtures'

const base = (over: Partial<Site>): Site => ({ ...defaultSite('service', 'a'), domain: 'a.it', upstream: 'api:8080', ...over })

describe('sites', () => {
  it('generates a block per type with the expected directives', () => {
    const text = toCaddyfile([
      base({ domain: 'api.it', upstream: 'api:8080', healthUri: '/health', id: '1' }),
      defaultSite('static', '2', 'docs.it'),
      { ...defaultSite('php', '3', 'blog.it'), phpUpstream: 'php:9000' },
    ])
    expect(text).toContain('api.it {')
    expect(text).toContain('reverse_proxy api:8080 {\n\t\thealth_uri /health\n\t}')
    expect(text).toContain('docs.it {')
    expect(text).not.toContain('try_files')
    expect(text).toContain('file_server')
    expect(text).toContain('php_fastcgi php:9000')
    expect(text).toContain('@xmlrpc path /xmlrpc.php')
    expect(text).toContain('encode zstd gzip')
  })

  it('a newly added site appears in the text, even without a destination', () => {
    const text = toCaddyfile([defaultSite('service', 'n', 'new-1.localhost')])
    expect(text).toContain('new-1.localhost {')
    expect(text).not.toContain('reverse_proxy ')
    expect(parseCaddyfile(text).errors).toEqual([])
  })

  it('includes sites with errors in the text so they stay fixable', () => {
    const sites = [base({ domain: 'a..it' }), base({ domain: 'ok.it', id: 'b' })]
    const text = toCaddyfile(sites)
    expect(text).toContain('a..it {')
    expect(text).toContain('ok.it {')
    expect(validate(sites[0], sites).domain).toMatch(/Invalid domain/)
  })

  it('validates domain, duplicates, ports and folders', () => {
    expect(validate(base({ domain: 'a..it' }), []).domain).toMatch(/Invalid domain/)
    expect(validate(base({ domain: 'x.it', id: 'z' }), [base({ domain: 'X.it', id: 'y' })]).domain).toMatch(/already assigned/)
    expect(validate(base({ upstream: 'api:70000' }), []).upstream).toMatch(/Invalid destination/)
    expect(validate(defaultSite('static', 's', 's.it'), []).root).toBeUndefined()
    expect(validate({ ...defaultSite('static', 's', 's.it'), root: 'relative' }, []).root).toMatch(/absolute/)
    expect(validate({ ...defaultSite('php', 'p', 'p.it'), phpUpstream: 'unix//run/php.sock' }, []).phpUpstream).toBeUndefined()
  })

  it('the text → sites → text round-trip is stable', () => {
    const sites = [
      base({ domain: 'api.it', upstream: 'api:8080', healthUri: '/health', id: '1' }),
      defaultSite('static', '2', 'docs.it'),
      { ...defaultSite('php', '3', 'blog.it'), phpUpstream: 'php:9000' },
    ]
    const text = toCaddyfile(sites)
    const parsed = parseCaddyfile(text, sites)
    expect(parsed.errors).toEqual([])
    expect(parsed.sites.map(s => ({ ...s, id: '' }))).toEqual(sites.map(s => ({ ...s, id: '' })))
    expect(toCaddyfile(parsed.sites)).toBe(text)
  })

  it('keeps unknown directives as raw lines', () => {
    const text = 'site.it {\n\treverse_proxy api:8080\n\tlog\n\theader /x {\n\t\tX-Foo bar\n\t}\n}\n'
    const { sites, errors } = parseCaddyfile(text)
    expect(errors).toEqual([])
    expect(sites[0].type).toBe('service')
    expect(sites[0].extra).toEqual(['log', 'header /x {', '\tX-Foo bar', '}'])
    expect(toCaddyfile(sites)).toContain('\tlog\n\theader /x {\n\t\tX-Foo bar\n\t}')
  })

  it('reports unclosed blocks and lines outside a site', () => {
    expect(parseCaddyfile('a.it {\n\treverse_proxy x:1\n').errors).toEqual(['Line 1: block "a.it" not closed'])
    expect(parseCaddyfile('reverse_proxy x:1\n').errors).toEqual(['Line 1: expected "domain {"'])
  })

  it('creates a site for each public resource', () => {
    const sites = initialSites(initialResources)
    expect(sites.length).toBe(initialResources.filter(r => r.domain !== 'internal').length)
    expect(sites.every(s => s.type === 'service')).toBe(true)
  })
})
