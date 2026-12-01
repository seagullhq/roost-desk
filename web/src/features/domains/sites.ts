import { DOMAIN } from '@/lib/domain'
import { newId } from '@/lib/id'

// One-line destination, for the table
export function destinationText(s: Site): string {
  if (s.kind === 'service') return s.upstream || s.serviceId || 'not set'
  if (s.kind === 'static') return s.root || 'folder not set'
  return s.phpUpstream
}

// Panel sites. The Caddyfile and the form fields are two views of the same data:
// text is read with parseCaddyfile, the form writes it back with toCaddyfile.
// Directives the form doesn't know stay in `extra` and return to the text untouched.
export type SiteType = 'service' | 'static' | 'php'

// a site as the server reads and writes it
export type Site = {
  domain: string
  kind: SiteType
  // empty for static and php
  serviceId: string
  // the domain of the service form: it can't be renamed or deleted here
  primary: boolean
  // service: reverse_proxy to host:port (set by the server), optional health check
  upstream: string
  healthUri: string
  forceHttps: boolean
  hsts: boolean
  www: 'none' | 'to-www' | 'to-apex'
  // 0: automatic, otherwise the id of a panel certificate
  certificate: number
  // static and php: site folder on the server
  root: string
  // static: fallback to index.html for single-page apps
  spa: boolean
  // php: php-fpm as host:port or unix//path.sock
  phpUpstream: string
  // php: block xmlrpc.php (common WordPress attack vector)
  blockXmlrpc: boolean
  // all types: security headers and Server removal
  securityHeaders: boolean
  // Caddyfile lines the form doesn't model, without the block indentation
  extra: string[]
}

// a site being edited: `orig` is its domain on the server, null until saved
export type Draft = Site & { id: string; orig: string | null }

// what the web server in use can write; the server refuses the rest
export function abilities(proxy: string) {
  return {
    files: proxy === 'caddy' || proxy === 'nginx' || proxy === 'apache',
    health: proxy === 'caddy' || proxy === 'apache' || proxy === 'traefik',
    extra: proxy === 'caddy',
  }
}

export type FieldErrors = Partial<Record<'domain' | 'serviceId' | 'healthUri' | 'root' | 'phpUpstream', string>>

const HOST_PORT = /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?:(\d{1,5})$/i
const SOCKET = /^unix\/{2}\/?\S+\.sock$/
const ABS_PATH = /^\/\S*$/
// no character a web server reads as syntax, variable or pattern
const SITE_FOLDER = /^\/[^"'`{}\\$;<>*?#%[\]\p{C}]*$/u

const validPort = (hostPort: string) => {
  const port = Number(hostPort.split(':').pop())
  return port >= 1 && port <= 65535
}

export function defaultSite(kind: SiteType, id: string, domain = ''): Draft {
  return {
    id,
    orig: null,
    domain,
    kind,
    serviceId: '',
    primary: false,
    upstream: '',
    healthUri: '',
    forceHttps: true,
    hsts: false,
    www: 'none',
    certificate: 0,
    root: kind === 'static' ? '/srv/site' : kind === 'php' ? '/var/www/html' : '',
    spa: false,
    phpUpstream: '127.0.0.1:9000',
    blockXmlrpc: kind === 'php',
    // off for services: the server doesn't change how they behave
    securityHeaders: kind !== 'service',
    extra: [],
  }
}

// what is sent to the server; the fixed key order also makes two sites comparable as text
export const toSite = (s: Site): Site => ({
  domain: s.domain.trim(), kind: s.kind, serviceId: s.serviceId, primary: s.primary, upstream: s.upstream,
  forceHttps: s.forceHttps, hsts: s.hsts, www: s.www, certificate: s.certificate, root: s.root, spa: s.spa,
  phpUpstream: s.phpUpstream, blockXmlrpc: s.blockXmlrpc, securityHeaders: s.securityHeaders, healthUri: s.healthUri,
  extra: s.extra ?? [],
})

export const toDraft = (s: Site, id = newId()): Draft => ({ ...toSite(s), id, orig: s.domain })

// the names a site takes on the server: its domain and, with a redirect, both forms
function names(s: Site): string[] {
  const domain = s.domain.trim().toLowerCase()
  if (s.www === 'none') return [domain]
  const apex = domain.replace(/^www\./, '')
  return [...new Set([domain, apex, `www.${apex}`])]
}

// The server accepts one change at a time: a site that takes a name goes after the one
// that frees it, and new sites go last. `cycle` lists the sites that wait for each other
// (a swap): no order works for them.
export function saveOrder(changed: Draft[], saved: Draft[]): { order: Draft[]; cycle: string[] } {
  const frees = new Map(changed.map(s => {
    const before = saved.find(o => o.orig === s.orig && s.orig !== null)
    const kept = names(s)
    return [s.id, before ? names(before).filter(n => !kept.includes(n)) : []]
  }))
  const order: Draft[] = []
  let left = [...changed].sort((a, b) => Number(a.orig === null) - Number(b.orig === null))
  while (left.length > 0) {
    const next = left.find(s => !left.some(o => o !== s && frees.get(o.id)!.some(n => names(s).includes(n))))
    if (!next) break
    order.push(next)
    left = left.filter(s => s !== next)
  }
  // what only waits for a cycle is not part of it
  let cycle = left
  for (;;) {
    const blocking = cycle.filter(s => cycle.some(o => o !== s && frees.get(s.id)!.some(n => names(o).includes(n))))
    if (blocking.length === cycle.length) break
    cycle = blocking
  }
  return { order, cycle: cycle.map(s => s.domain.trim()) }
}

// Per-field errors: the form shows them next to the fields.
export function validate(site: Draft, others: Draft[]): FieldErrors {
  const errors: FieldErrors = {}
  if (site.kind === 'service' && site.healthUri && !ABS_PATH.test(site.healthUri)) errors.healthUri = 'The path must start with /.'
  // the domain of a service and its destination come from the service form
  if (site.primary) return errors

  const domain = site.domain.trim()
  if (!domain) errors.domain = 'Enter a domain.'
  else if (!DOMAIN.test(domain)) errors.domain = 'Invalid domain, example: app.yourdomain.com'
  else if (others.some(o => o.id !== site.id && o.domain.trim().toLowerCase() === domain.toLowerCase())) {
    errors.domain = 'This domain is already assigned to another site.'
  }

  if (site.kind === 'service' && !site.serviceId) errors.serviceId = 'Choose the destination service.'

  if (site.kind === 'static' || site.kind === 'php') {
    if (!SITE_FOLDER.test(site.root.trim())) {
      errors.root = 'The folder must be an absolute path, example /srv/site, without quotes or symbols such as $ ; { } * ?'
    }
  }

  if (site.kind === 'php') {
    const up = site.phpUpstream.trim()
    if (!(SOCKET.test(up) || (HOST_PORT.test(up) && validPort(up)))) {
      errors.phpUpstream = 'Invalid php-fpm: use service:port or unix//path.sock.'
    }
  }

  return errors
}

// ---- generation ----

const HSTS = 'Strict-Transport-Security "max-age=31536000"'
// the ones the server writes
const SECURITY_HEADER = ['X-Content-Type-Options "nosniff"', 'X-Frame-Options "SAMEORIGIN"', 'Referrer-Policy "strict-origin-when-cross-origin"']

// Block lines: each entry may be multiline (with inner \t for sub-blocks)
function directives(s: Site): string[] {
  const out: string[] = ['encode zstd gzip']
  const headers = [...(s.hsts ? [HSTS] : []), ...(s.securityHeaders ? SECURITY_HEADER : [])]
  if (headers.length > 0) out.push(`header {\n${headers.map(h => `\t${h}`).join('\n')}\n}`)
  // a draft with no destination or folder writes no empty line: the text stays valid
  if (s.kind === 'service' && s.upstream) {
    out.push(s.healthUri
      ? `reverse_proxy ${s.upstream} {\n\thealth_uri ${s.healthUri}\n}`
      : `reverse_proxy ${s.upstream}`)
  }
  if (s.kind === 'static') {
    if (s.root.trim()) out.push(`root * ${s.root.trim()}`)
    if (s.spa) out.push('try_files {path} /index.html')
    out.push('file_server')
  }
  if (s.kind === 'php') {
    if (s.root.trim()) out.push(`root * ${s.root.trim()}`)
    if (s.blockXmlrpc) out.push('@xmlrpc path /xmlrpc.php\nrespond @xmlrpc 403')
    out.push(`php_fastcgi ${s.phpUpstream.trim()}`)
    out.push('file_server')
  }
  return out
}

const indentLines = (chunks: string[]) => chunks.flatMap(c => c.split('\n')).map(l => `\t${l}`)

// Builds the Caddyfile from all sites with a domain. Sites with errors are included: the text stays readable and fixable.
export function toCaddyfile(sites: Site[]): string {
  const withDomain = sites.filter(s => s.domain.trim() !== '')
  if (withDomain.length === 0) return ''
  return withDomain
    .map(s => [`${s.domain.trim()} {`, ...indentLines([...directives(s), ...s.extra]), '}'].join('\n'))
    .join('\n\n') + '\n'
}

// ---- parsing ----

type Node = { head: string; children: Node[] | null }

// a header block holding only what the form writes: HSTS, the security headers, or both
function formHeaders(n: Node): { hsts: boolean; securityHeaders: boolean } | null {
  if (n.children === null || n.head !== 'header' || n.children.some(c => c.children !== null)) return null
  const lines = n.children.map(c => c.head)
  const hsts = lines.includes(HSTS)
  const rest = lines.filter(l => l !== HSTS)
  const securityHeaders = rest.length === SECURITY_HEADER.length && SECURITY_HEADER.every(h => rest.includes(h))
  return securityHeaders || (hsts && rest.length === 0) ? { hsts, securityHeaders } : null
}

const render = (n: Node): string[] =>
  n.children === null
    ? [n.head]
    : [`${n.head} {`, ...n.children.flatMap(render).map(l => `\t${l}`), '}']

type Block = { domain: string; nodes: Node[] }

// what one block says: only the fields the text can express for its kind
function build({ nodes }: Block): Draft {
  const s = defaultSite('service', '')
  const extra: string[] = []
  let php = false
  let fileServer = false
  let reverse = false
  let xmlMatcher = false
  let xmlRespond = false
  let headers = { hsts: false, securityHeaders: false }

  for (const n of nodes) {
    const h = n.head
    const found = formHeaders(n)
    if (h === 'encode zstd gzip') continue
    if (n.children === null && h.startsWith('reverse_proxy ')) {
      s.upstream = h.slice('reverse_proxy '.length).trim()
      reverse = true
    } else if (n.children !== null && h.startsWith('reverse_proxy ') && n.children.every(c => c.children === null && c.head.startsWith('health_uri '))) {
      s.upstream = h.slice('reverse_proxy '.length).trim()
      s.healthUri = n.children[0]?.head.slice('health_uri '.length).trim() ?? ''
      reverse = true
    } else if (n.children === null && h.startsWith('root * ')) {
      s.root = h.slice('root * '.length).trim()
    } else if (n.children === null && h === 'try_files {path} /index.html') {
      s.spa = true
    } else if (n.children === null && h === 'file_server') {
      fileServer = true
    } else if (n.children === null && h.startsWith('php_fastcgi ')) {
      s.phpUpstream = h.slice('php_fastcgi '.length).trim()
      php = true
    } else if (n.children === null && h === '@xmlrpc path /xmlrpc.php') {
      xmlMatcher = true
    } else if (n.children === null && h === 'respond @xmlrpc 403') {
      xmlRespond = true
    } else if (found) {
      headers = found
    } else {
      extra.push(...render(n))
    }
  }

  s.kind = php ? 'php' : reverse ? 'service' : fileServer ? 'static' : 'service'
  s.blockXmlrpc = xmlMatcher && xmlRespond
  if (xmlMatcher !== xmlRespond) extra.push(...(xmlMatcher ? ['@xmlrpc path /xmlrpc.php'] : ['respond @xmlrpc 403']))
  return { ...s, ...headers, extra }
}

// applies a block to the site it came from: what the text can't express is kept
function merge(block: Block, prev: Draft | undefined, all: Draft[]): { site: Draft; error?: string } {
  const read = build(block)
  const base = prev ?? defaultSite(read.kind, newId())
  const site: Draft = { ...base, domain: block.domain, kind: read.kind, hsts: read.hsts, securityHeaders: read.securityHeaders, extra: read.extra }
  if (read.kind === 'service') {
    // without a destination line the block can't hold a health check either
    if (read.upstream) {
      site.upstream = read.upstream
      site.healthUri = read.healthUri
    }
    if (prev?.kind !== 'service' || site.upstream !== prev.upstream) {
      site.serviceId = all.find(s => s.kind === 'service' && s.upstream !== '' && s.upstream === read.upstream)?.serviceId ?? ''
    }
  } else {
    site.serviceId = ''
    // the server repeats the php-fpm address there: kept unless the kind changes
    if (prev?.kind !== read.kind) site.upstream = ''
    site.root = read.root
    if (read.kind === 'static') site.spa = read.spa
    else {
      site.phpUpstream = read.phpUpstream
      site.blockXmlrpc = read.blockXmlrpc
    }
  }

  const name = `"${block.domain}"`
  if (prev?.primary) {
    if (prev.domain !== block.domain) return { site, error: `"${prev.domain}" is the domain of a service: rename it in the service form` }
    if (site.kind !== prev.kind || site.upstream !== prev.upstream || (site.kind !== 'service' && site.root !== prev.root)) {
      return { site, error: `${name}: the destination of a service domain can't be changed here` }
    }
  } else if (site.kind === 'service' && read.upstream && !site.serviceId) {
    return { site, error: `${name}: unknown destination, add service domains from the Sites view` }
  }
  return { site }
}

// Parses the Caddyfile. Errors are structural (unclosed blocks, lines outside a site) or changes
// the server doesn't allow: on errors the form keeps the last valid version.
// A block belongs to the site with its domain (`known` are the saved ones, so a retyped block keeps
// its options); the remaining blocks are renames, taken in order.
export function parseCaddyfile(text: string, previous: Draft[] = [], known: Draft[] = []): { sites: Draft[]; errors: string[] } {
  const errors: string[] = []
  const blocks: Block[] = []
  let domain: string | null = null
  let domainLine = 0
  let root: Node[] = []
  let stack: Node[][] = []

  const lines = text.split(/\r?\n/)
  for (let i = 0; i < lines.length; i++) {
    const t = lines[i].trim()
    const n = i + 1

    if (domain === null) {
      if (t === '' || t.startsWith('#')) continue
      const m = t.match(/^(\S+)\s*\{$/)
      if (!m) {
        errors.push(`Line ${n}: expected "domain {"`)
        continue
      }
      domain = m[1]
      domainLine = n
      root = []
      stack = []
      continue
    }

    if (t === '') continue
    if (t === '}') {
      if (stack.length === 0) {
        blocks.push({ domain, nodes: root })
        domain = null
      } else {
        root = stack.pop()!
      }
      continue
    }
    if (t.endsWith('{')) {
      const node: Node = { head: t.slice(0, -1).trim(), children: [] }
      root.push(node)
      stack.push(root)
      root = node.children!
      continue
    }
    root.push({ head: t, children: null })
  }

  if (domain !== null) errors.push(`Line ${domainLine}: block "${domain}" not closed`)
  const all = [...previous, ...known]
  const used = new Set<string>()
  const take = (s: Draft | undefined) => {
    if (s) used.add(s.id)
    return s
  }
  const named = blocks.map(b => take(all.find(s => !used.has(s.id) && s.domain.trim().toLowerCase() === b.domain.toLowerCase())))
  const sites = blocks.map((b, i) => {
    const { site, error } = merge(b, named[i] ?? take(previous.find(s => !used.has(s.id))), all)
    if (error) errors.push(error)
    return site
  })

  return { sites, errors }
}
