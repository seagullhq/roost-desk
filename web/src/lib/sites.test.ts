import { describe, expect, it } from 'vitest'
import { defaultSite, initialSites, parseCaddyfile, toCaddyfile, validate, type Site } from './sites'
import { initialResources } from './roost-desk-data'

const base = (over: Partial<Site>): Site => ({ ...defaultSite('service', 'a'), domain: 'a.it', upstream: 'api:8080', ...over })

describe('sites', () => {
  it('genera un blocco per ogni tipo con le direttive attese', () => {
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

  it('un sito appena aggiunto compare nel testo, anche senza destinazione', () => {
    const text = toCaddyfile([defaultSite('service', 'n', 'nuovo-1.localhost')])
    expect(text).toContain('nuovo-1.localhost {')
    expect(text).not.toContain('reverse_proxy ')
    expect(parseCaddyfile(text).errors).toEqual([])
  })

  it('include nel testo anche i siti con errori, così restano correggibili', () => {
    const sites = [base({ domain: 'a..it' }), base({ domain: 'ok.it', id: 'b' })]
    const text = toCaddyfile(sites)
    expect(text).toContain('a..it {')
    expect(text).toContain('ok.it {')
    expect(validate(sites[0], sites).domain).toMatch(/non valido/)
  })

  it('valida dominio, duplicati, porte e cartelle', () => {
    expect(validate(base({ domain: 'a..it' }), []).domain).toMatch(/non valido/)
    expect(validate(base({ domain: 'x.it', id: 'z' }), [base({ domain: 'X.it', id: 'y' })]).domain).toMatch(/già assegnato/)
    expect(validate(base({ upstream: 'api:70000' }), []).upstream).toMatch(/non valida/)
    expect(validate(defaultSite('static', 's', 's.it'), []).root).toBeUndefined()
    expect(validate({ ...defaultSite('static', 's', 's.it'), root: 'relativo' }, []).root).toMatch(/assoluto/)
    expect(validate({ ...defaultSite('php', 'p', 'p.it'), phpUpstream: 'unix//run/php.sock' }, []).phpUpstream).toBeUndefined()
  })

  it('il round-trip testo → siti → testo è stabile', () => {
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

  it('conserva le direttive sconosciute come righe grezze', () => {
    const text = 'site.it {\n\treverse_proxy api:8080\n\tlog\n\theader /x {\n\t\tX-Foo bar\n\t}\n}\n'
    const { sites, errors } = parseCaddyfile(text)
    expect(errors).toEqual([])
    expect(sites[0].type).toBe('service')
    expect(sites[0].extra).toEqual(['log', 'header /x {', '\tX-Foo bar', '}'])
    expect(toCaddyfile(sites)).toContain('\tlog\n\theader /x {\n\t\tX-Foo bar\n\t}')
  })

  it('segnala blocchi non chiusi e righe fuori da un sito', () => {
    expect(parseCaddyfile('a.it {\n\treverse_proxy x:1\n').errors).toEqual(['Riga 1: blocco "a.it" non chiuso'])
    expect(parseCaddyfile('reverse_proxy x:1\n').errors).toEqual(['Riga 1: atteso "dominio {"'])
  })

  it('crea un sito per ogni risorsa pubblica', () => {
    const sites = initialSites(initialResources)
    expect(sites.length).toBe(initialResources.filter(r => r.domain !== 'interno').length)
    expect(sites.every(s => s.type === 'service')).toBe(true)
  })
})
