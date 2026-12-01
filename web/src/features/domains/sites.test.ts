import { describe, expect, it } from 'vitest'
import { defaultSite, parseCaddyfile, toCaddyfile, toSite, validate, type Draft, saveOrder } from './sites'

const base = (over: Partial<Draft>): Draft => ({ ...defaultSite('service', 'a'), domain: 'a.it', serviceId: 'api', upstream: 'api:8080', ...over })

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
    expect(validate(base({ serviceId: '' }), []).serviceId).toMatch(/Choose/)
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
    expect(parsed.sites).toEqual(sites)
    expect(toCaddyfile(parsed.sites)).toBe(text)
  })

  it('keeps unknown directives as raw lines', () => {
    const text = 'site.it {\n\treverse_proxy api:8080\n\tlog\n\theader /x {\n\t\tX-Foo bar\n\t}\n}\n'
    const { sites, errors } = parseCaddyfile(text, [], [base({ domain: 'site.it' })])
    expect(errors).toEqual([])
    expect(sites[0].kind).toBe('service')
    expect(sites[0].extra).toEqual(['log', 'header /x {', '\tX-Foo bar', '}'])
    expect(toCaddyfile(sites)).toContain('\tlog\n\theader /x {\n\t\tX-Foo bar\n\t}')
  })

  it('reports unclosed blocks and lines outside a site', () => {
    expect(parseCaddyfile('a.it {\n\treverse_proxy x:1\n').errors).toEqual(['Line 1: block "a.it" not closed'])
    expect(parseCaddyfile('reverse_proxy x:1\n').errors).toEqual(['Line 1: expected "domain {"'])
  })

  it('keeps what the text cannot express, also across a rename', () => {
    const sites = [base({ domain: 'api.it', id: '1', orig: 'api.it', certificate: 3, forceHttps: false, www: 'to-www', hsts: true })]
    const { sites: parsed, errors } = parseCaddyfile(toCaddyfile(sites).replace('api.it', 'new.it'), sites)
    expect(errors).toEqual([])
    expect(toSite(parsed[0])).toEqual({ ...toSite(sites[0]), domain: 'new.it' })
    expect(parsed[0].orig).toBe('api.it')
  })

  it('refuses to rename or redirect the domain of a service', () => {
    const sites = [base({ domain: 'api.it', primary: true })]
    expect(parseCaddyfile(toCaddyfile(sites).replace('api.it', 'new.it'), sites).errors[0]).toMatch(/service form/)
    expect(parseCaddyfile(toCaddyfile(sites).replace('api:8080', 'db:1'), sites).errors[0]).toMatch(/destination/)
  })

  it('refuses a service block with an unknown destination', () => {
    expect(parseCaddyfile('x.it {\n\treverse_proxy x:1\n}\n').errors[0]).toMatch(/unknown destination/)
  })
})

describe('saveOrder', () => {
  const saved = (domain: string): Draft => ({ ...defaultSite('static', domain, domain), orig: domain })
  const renamed = (from: string, to: string): Draft => ({ ...saved(from), domain: to })
  const before = ['a.com', 'b.com'].map(saved)

  it('renames first the site that frees a name', () => {
    const added = defaultSite('static', 'new', 'a.com')
    const { order, cycle } = saveOrder([added, renamed('a.com', 'b.com'), renamed('b.com', 'c.com')], before)
    expect(order.map(s => s.domain)).toEqual(['c.com', 'b.com', 'a.com'])
    expect(cycle).toEqual([])
  })

  it('counts the redirected name', () => {
    const takes: Draft = { ...renamed('a.com', 'x.com'), www: 'to-www' }
    const frees = saveOrder([takes, renamed('www.x.com', 'z.com')], [saved('a.com'), saved('www.x.com')])
    expect(frees.order.map(s => s.domain)).toEqual(['z.com', 'x.com'])
  })

  it('reports a swap', () => {
    const { cycle } = saveOrder([renamed('a.com', 'B.com'), renamed('b.com', 'a.com'), defaultSite('static', 'n', 'n.com')], before)
    expect(cycle).toEqual(['B.com', 'a.com'])
  })
})
