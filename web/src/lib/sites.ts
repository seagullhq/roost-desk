import { certificates, type Resource } from './roost-desk-data'

// Stato del certificato: testo sempre presente, il tono colora solo il badge.
export function certStatus(domain: string): { tone: 'success' | 'warning' | 'neutral'; text: string } {
  const cert = certificates.find(c => c.domain === domain.trim())
  if (!cert) return { tone: 'neutral', text: 'SSL automatico' }
  if (cert.days < 14) return { tone: 'warning', text: `In scadenza · ${cert.days} giorni` }
  return { tone: 'success', text: `Valido · ${cert.days} giorni` }
}

// Destinazione in una riga, per la tabella
export function destinationText(s: Site): string {
  if (s.type === 'service') return s.upstream || 'da impostare'
  if (s.type === 'static') return s.root || 'cartella da impostare'
  return s.phpUpstream
}

// Siti del pannello. Il Caddyfile e i campi del modulo sono due viste dello stesso dato:
// il testo si legge con parseCaddyfile, il modulo si riscrive con toCaddyfile.
// Le direttive che il modulo non conosce restano in `extra` e tornano nel testo intatte.
export type SiteType = 'service' | 'static' | 'php'

export type Site = {
  id: string
  domain: string
  type: SiteType
  // service: reverse_proxy verso host:porta, health check opzionale
  upstream: string
  healthUri: string
  // static e php: cartella del sito sul server
  root: string
  // static: fallback su index.html per le single-page app
  spa: boolean
  // php: php-fpm come host:porta oppure unix//percorso.sock
  phpUpstream: string
  // php: blocca xmlrpc.php (vettore di attacco comune di WordPress)
  blockXmlrpc: boolean
  // tutti i tipi: intestazioni di sicurezza e rimozione di Server
  securityHeaders: boolean
  // righe del Caddyfile che il modulo non modella, senza il rientro del blocco
  extra: string[]
}

export type FieldErrors = Partial<Record<'domain' | 'upstream' | 'healthUri' | 'root' | 'phpUpstream', string>>

const DOMAIN = /^(\*\.)?([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?$/i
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

// I siti iniziali vengono dalle risorse con dominio pubblico. Tutte sono app container: tipo servizio.
export function initialSites(resources: Resource[]): Site[] {
  return resources
    .filter(r => r.domain !== 'interno')
    .map(r => ({ ...defaultSite('service', r.id, r.domain), upstream: `${r.id}:${r.port}` }))
}

// Errori per campo: il modulo li mostra accanto ai campi.
export function validate(site: Site, others: Site[]): FieldErrors {
  const errors: FieldErrors = {}
  const domain = site.domain.trim()
  if (!domain) errors.domain = 'Inserisci un dominio.'
  else if (!DOMAIN.test(domain)) errors.domain = 'Dominio non valido, esempio: app.tuodominio.it'
  else if (others.some(o => o.id !== site.id && o.domain.trim().toLowerCase() === domain.toLowerCase())) {
    errors.domain = 'Questo dominio è già assegnato a un altro sito.'
  }

  if (site.type === 'service') {
    if (!site.upstream) errors.upstream = 'Scegli il servizio di destinazione.'
    else if (!HOST_PORT.test(site.upstream) || !validPort(site.upstream)) errors.upstream = 'Destinazione non valida, formato servizio:porta.'
    if (site.healthUri && !ABS_PATH.test(site.healthUri)) errors.healthUri = 'Il percorso deve iniziare con /.'
  }

  if (site.type === 'static' || site.type === 'php') {
    if (!ABS_PATH.test(site.root.trim())) errors.root = 'La cartella deve essere un percorso assoluto, esempio /srv/sito.'
  }

  if (site.type === 'php') {
    const up = site.phpUpstream.trim()
    if (!(SOCKET.test(up) || (HOST_PORT.test(up) && validPort(up)))) {
      errors.phpUpstream = 'php-fpm non valido: usa servizio:porta oppure unix//percorso.sock.'
    }
  }

  return errors
}

// ---- generazione ----

const SECURITY_HEADER = ['Strict-Transport-Security "max-age=31536000"', 'X-Content-Type-Options nosniff', 'X-Frame-Options DENY', '-Server']

// Le righe del blocco: ogni voce può essere multilinea (con \t interno per i sottoblocchi)
function directives(s: Site): string[] {
  const out: string[] = ['encode zstd gzip']
  if (s.securityHeaders) out.push(`header {\n${SECURITY_HEADER.map(h => `\t${h}`).join('\n')}\n}`)
  // una bozza senza destinazione o cartella non scrive la riga vuota: il testo resta valido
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

// Genera il Caddyfile da tutti i siti con dominio. Anche i siti con errori ci sono: il testo resta leggibile e correggibile.
export function toCaddyfile(sites: Site[]): string {
  const withDomain = sites.filter(s => s.domain.trim() !== '')
  if (withDomain.length === 0) return ''
  return withDomain
    .map(s => [`${s.domain.trim()} {`, ...indentLines([...directives(s), ...s.extra]), '}'].join('\n'))
    .join('\n\n') + '\n'
}

// ---- lettura ----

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

// Legge il Caddyfile. Gli errori sono strutturali (blocchi non chiusi, righe fuori da un sito):
// con errori il modulo resta sull'ultima versione valida.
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
        errors.push(`Riga ${n}: atteso "dominio {"`)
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
        sites.push(build(domain, root, previous[sites.length]?.id ?? crypto.randomUUID()))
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

  if (domain !== null) errors.push(`Riga ${domainLine}: blocco "${domain}" non chiuso`)
  return { sites, errors }
}
