import { certificates, type Resource } from './roost-desk-data'
import { newId } from './id'

// Certificate status: text is always present, tone only colors the badge.
export function certStatus(domain: string): { tone: 'success' | 'warning' | 'neutral'; text: string } {
  const cert = certificates.find(c => c.domain === domain.trim())
  if (!cert) return { tone: 'neutral', text: 'Automatic SSL' }
  if (cert.days < 14) return { tone: 'warning', text: `Expiring · ${cert.days} days` }
  return { tone: 'success', text: `Valid · ${cert.days} days` }
}

// One-line destination, for the table
export function destinationText(s: Site): string {
  if (s.type === 'service') return s.upstream || 'not set'
  if (s.type === 'static') return s.root || 'folder not set'
  return s.phpUpstream
}

// Panel sites. The Caddyfile and the form fields are two views of the same data:
// text is read with parseCaddyfile, the form writes it back with toCaddyfile.
// Directives the form doesn't know stay in `extra` and return to the text untouched.
export type SiteType = 'service' | 'static' | 'php'

export type Site = {
  id: string
  domain: string
  type: SiteType
  // service: reverse_proxy to host:port, optional health check
  upstream: string
  healthUri: string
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

export type FieldErrors = Partial<Record<'domain' | 'upstream' | 'healthUri' | 'root' | 'phpUpstream', string>>

export const DOMAIN = /^(\*\.)?([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?$/i
const HOST_PORT = /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?:(\d{1,5})$/i
const SOCKET = /^unix\/{2}\/?\S+\.sock$/
const ABS_PATH = /^\/\S*$/

const validPort = (hostPort: string) => {
  const port = Number(hostPort.split(':').pop())
  return port >= 1 && port <= 65535
}

export function defaultSite(type: SiteType, id: string, domain = ''): Site {
  return {
    id,
    domain,
    type,
    upstream: '',
    healthUri: '',
    root: type === 'static' ? '/srv/site' : type === 'php' ? '/var/www/html' : '',
    spa: false,
    phpUpstream: '127.0.0.1:9000',
    blockXmlrpc: type === 'php',
    securityHeaders: true,
    extra: [],
  }
}

// Initial sites come from resources with a public domain: static ones serve a folder, the others a service.
export function initialSites(resources: Resource[]): Site[] {
  return resources
    .filter(r => r.domain !== 'internal')
    .map(r => (r.sourceType === 'static'
      ? { ...defaultSite('static', r.id, r.domain), root: r.source }
      : { ...defaultSite('service', r.id, r.domain), upstream: `${r.id}:${r.port}` }))
}

// Per-field errors: the form shows them next to the fields.
export function validate(site: Site, others: Site[]): FieldErrors {
  const errors: FieldErrors = {}
  const domain = site.domain.trim()
  if (!domain) errors.domain = 'Enter a domain.'
  else if (!DOMAIN.test(domain)) errors.domain = 'Invalid domain, example: app.yourdomain.com'
  else if (others.some(o => o.id !== site.id && o.domain.trim().toLowerCase() === domain.toLowerCase())) {
    errors.domain = 'This domain is already assigned to another site.'
  }

  if (site.type === 'service') {
    if (!site.upstream) errors.upstream = 'Choose the destination service.'
    else if (!HOST_PORT.test(site.upstream) || !validPort(site.upstream)) errors.upstream = 'Invalid destination, format service:port.'
    if (site.healthUri && !ABS_PATH.test(site.healthUri)) errors.healthUri = 'The path must start with /.'
  }

  if (site.type === 'static' || site.type === 'php') {
    if (!ABS_PATH.test(site.root.trim())) errors.root = 'The folder must be an absolute path, example /srv/site.'
  }

  if (site.type === 'php') {
    const up = site.phpUpstream.trim()
    if (!(SOCKET.test(up) || (HOST_PORT.test(up) && validPort(up)))) {
      errors.phpUpstream = 'Invalid php-fpm: use service:port or unix//path.sock.'
    }
  }

  return errors
}

// ---- generation ----

const SECURITY_HEADER = ['Strict-Transport-Security "max-age=31536000"', 'X-Content-Type-Options nosniff', 'X-Frame-Options DENY', '-Server']

// Block lines: each entry may be multiline (with inner \t for sub-blocks)
function directives(s: Site): string[] {
  const out: string[] = ['encode zstd gzip']
  if (s.securityHeaders) out.push(`header {\n${SECURITY_HEADER.map(h => `\t${h}`).join('\n')}\n}`)
  // a draft with no destination or folder writes no empty line: the text stays valid
  if (s.type === 'service' && s.upstream) {
    out.push(s.healthUri
      ? `reverse_proxy ${s.upstream} {\n\thealth_uri ${s.healthUri}\n}`
      : `reverse_proxy ${s.upstream}`)
  }
  if (s.type === 'static') {
    if (s.root.trim()) out.push(`root * ${s.root.trim()}`)
    if (s.spa) out.push('try_files {path} /index.html')
    out.push('file_server')
  }
  if (s.type === 'php') {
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

const isSecurityHeader = (n: Node) =>
  n.children !== null &&
  n.head === 'header' &&
  n.children.length === SECURITY_HEADER.length &&
  SECURITY_HEADER.every(h => n.children!.some(c => c.head === h && c.children === null))

const render = (n: Node): string[] =>
  n.children === null
    ? [n.head]
    : [`${n.head} {`, ...n.children.flatMap(render).map(l => `\t${l}`), '}']

function build(domain: string, nodes: Node[], id: string): Site {
  const s = defaultSite('service', id, domain)
  const extra: string[] = []
  let php = false
  let fileServer = false
  let reverse = false
  let xmlMatcher = false
  let xmlRespond = false
  let securityFound = false

  for (const n of nodes) {
    const h = n.head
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
    } else if (isSecurityHeader(n)) {
      securityFound = true
    } else {
      extra.push(...render(n))
    }
  }

  s.type = php ? 'php' : reverse ? 'service' : fileServer ? 'static' : 'service'
  s.blockXmlrpc = xmlMatcher && xmlRespond
  if (xmlMatcher !== xmlRespond) extra.push(...(xmlMatcher ? ['@xmlrpc path /xmlrpc.php'] : ['respond @xmlrpc 403']))
  s.securityHeaders = securityFound
  s.extra = extra
  return s
}

// Parses the Caddyfile. Errors are structural (unclosed blocks, lines outside a site):
// on errors the form keeps the last valid version.
export function parseCaddyfile(text: string, previous: Site[] = []): { sites: Site[]; errors: string[] } {
  const errors: string[] = []
  const sites: Site[] = []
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
        sites.push(build(domain, root, previous[sites.length]?.id ?? newId()))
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
  return { sites, errors }
}
