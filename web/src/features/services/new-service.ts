import type { Resource } from '@/types/resource'
import { DOMAIN } from '@/lib/domain'

export type ServiceType = 'static' | 'docker' | 'template' | 'git'

// body of POST /api/services
export type ServiceSpec = {
  type: 'static' | 'image' | 'compose' | 'template' | 'git'
  name: string
  project: string
  domain: string
  port: number
  folder?: string
  image?: string
  compose?: string
  expose?: string
  template?: string
  repo?: string
  branch?: string
  build?: 'dockerfile' | 'compose'
  file?: string
  node?: string
  start?: string
  before?: string
  persist?: string
  env?: string
  content?: string
}

export type Template = { id: string; name: string; description: string; kind: Resource['kind']; port: string }

export const templates: Template[] = [
  { id: 'wordpress', name: 'WordPress', description: 'Site and blog, with its database', kind: 'app', port: '80' },
  { id: 'ghost', name: 'Ghost', description: 'Publishing and newsletters', kind: 'app', port: '2368' },
  { id: 'uptime-kuma', name: 'Uptime Kuma', description: 'Uptime monitoring', kind: 'app', port: '3001' },
  { id: 'postgres', name: 'PostgreSQL', description: 'Relational database', kind: 'database', port: '5432' },
  { id: 'mariadb', name: 'MariaDB', description: 'Relational database', kind: 'database', port: '3306' },
  { id: 'redis', name: 'Redis', description: 'In-memory cache', kind: 'cache', port: '6379' },
]

export type Draft = {
  type: ServiceType
  name: string
  project: string
  domain: string
  // static
  folder: string
  // docker
  dockerMode: 'image' | 'compose'
  image: string
  compose: string
  // compose: service that receives the domain
  expose: string
  // image, compose and git; empty: the default of the type
  port: string
  // template
  template: string
  // git
  repo: string
  branch: string
  // empty: detected from the repository at each deploy
  gitBuild: '' | 'dockerfile' | 'compose'
  // empty: the default of the build
  gitFile: string
  // image, compose and git
  env: string
  // git: the file edited in the panel; empty: the one of the repository
  gitContent: string
  // git, when the repository is a Node.js project: major version, empty to read it from package.json
  nodeVersion: string
  // git, when the repository is a Node.js project: start command, empty for the default
  start: string
  // git, when the repository is a Node.js project: command run before the start, empty for the default
  before: string
  // git, when the repository is a Node.js project: folder inside the container, kept between deploys
  persist: string
}

export const emptyDraft: Draft = {
  type: 'git', name: '', project: '', domain: '', folder: '/srv/site',
  dockerMode: 'image', image: '', compose: 'services:\n  app:\n    image: nginx:alpine\n', expose: 'app',
  port: '', template: templates[0].id, repo: '', branch: 'main', gitBuild: '', gitFile: '', env: '', gitContent: '',
  nodeVersion: '', start: '', before: '', persist: '',
}

export type DraftErrors = Partial<Record<'name' | 'project' | 'domain' | 'folder' | 'image' | 'compose' | 'expose' | 'port' | 'repo' | 'branch' | 'gitFile' | 'env' | 'gitContent' | 'nodeVersion' | 'start' | 'before' | 'persist', string>>

// the same rules of the server (internal/services/compose.go): keep them aligned
const NAME = /^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$/
const IMAGE = /^[a-z0-9]+([._\-/:][a-z0-9]+)*(:\w[\w.-]{0,127})?(@sha256:[a-f0-9]{64})?$/
// https without credentials, or SSH in the user@host:path form
const REPO = /^(https:\/\/[A-Za-z0-9][^\s/@]*(\/[^\s@]+)+|[A-Za-z0-9_][\w.-]*@[A-Za-z0-9][\w.-]*:[\w~./-]+)$/
const BRANCH = /^(?!.*\.\.)\w[\w./-]*$/
// a path inside the repository
const FILE = /^(?!(.*\/)?\.\.(\/|$))[\w.][\w./-]{0,199}$/
// the same as the server: a major version
const NODE = /^[1-9][0-9]$/
// a folder inside the container: absolute, no dots
const PERSIST = /^\/[A-Za-z0-9_][A-Za-z0-9_/-]{0,199}$/

// git apps usually listen on 3000, web images on 80
export const defaultPort = (d: Draft) => (d.type === 'git' ? '3000' : '80')

export const defaultFile = (d: Draft) => (d.gitBuild === 'compose' ? 'docker-compose.yml' : 'Dockerfile')

export const templateOf = (d: Draft) => templates.find(t => t.id === d.template)

// a name taken from what is being deployed, free among the existing services
export function suggestName(d: Draft, resources: Resource[]): string {
  const last = (path: string) => path.replace(/\/+$/, '').split(/[/:]/).pop() ?? ''
  const from = {
    git: () => last(d.repo.trim()).replace(/\.git$/, ''),
    docker: () => (d.dockerMode === 'image' ? last(d.image.trim().split('@')[0].replace(/:[^/:]*$/, '')) : ''),
    template: () => d.template,
    static: () => d.domain.trim().split('.')[0] || last(d.folder.trim()),
  }[d.type]()
  const base = from.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+/, '').slice(0, 36).replace(/-+$/, '')
  if (!base) return ''
  let name = base
  for (let n = 2; resources.some(r => r.name === name); n++) name = `${base}-${n}`
  return name
}

export function validateDraft(d: Draft, resources: Resource[]): DraftErrors {
  const errors: DraftErrors = {}

  if (!NAME.test(d.name)) errors.name = 'Use lowercase letters, digits and dashes (max 40).'
  else if (resources.some(r => r.name === d.name)) errors.name = 'A service with this name already exists.'
  if (new TextEncoder().encode(d.project.trim()).length > 60) errors.project = 'Category name too long.'

  const domain = d.domain.trim().toLowerCase()
  const database = d.type === 'template' && templateOf(d)?.kind !== 'app'
  if (domain && database) errors.domain = 'Databases stay internal: leave the domain empty.'
  else if (domain && (domain.startsWith('*') || domain.length > 253 || !DOMAIN.test(domain))) errors.domain = 'Invalid domain, example: app.yourdomain.com'
  // services without a domain are shown as "internal": that word is not a domain in use
  else if (domain && resources.some(r => r.domain !== 'internal' && r.domain.toLowerCase() === domain)) errors.domain = 'This domain is already in use.'
  else if (!domain && d.type === 'static') errors.domain = 'A static site needs a domain.'

  if (d.type === 'static' && !/^\/[^:]+$/.test(d.folder.trim())) errors.folder = 'Enter an absolute path, example /srv/site.'
  if (d.type === 'docker' && d.dockerMode === 'image' && !IMAGE.test(d.image.trim())) errors.image = 'Invalid image, example: nginx:alpine'
  if (d.type === 'docker' && d.dockerMode === 'compose') {
    // a basic check only: the file is not parsed as YAML
    if (!/(^|[{,])\s*["']?services["']?\s*:/m.test(d.compose)) errors.compose = 'The file needs a top level "services:" section.'
    else if (new TextEncoder().encode(d.compose).length > 64 * 1024) errors.compose = 'The file is larger than 64 KB.'
    if (domain && !/^[A-Za-z0-9][\w.-]*$/.test(d.expose.trim())) errors.expose = 'Name of the Compose service that receives the domain.'
  }
  if (d.type === 'git') {
    if (!REPO.test(d.repo.trim())) errors.repo = 'Use https://host/owner/repo (without credentials) or git@host:owner/repo.'
    if (!BRANCH.test(d.branch.trim())) errors.branch = 'Invalid branch name.'
    if (d.gitFile.trim() && !FILE.test(d.gitFile.trim())) errors.gitFile = 'A path inside the repository, without spaces.'
    if (domain && d.expose.trim() && !/^[A-Za-z0-9][\w.-]*$/.test(d.expose.trim())) errors.expose = 'Name of the Compose service that receives the domain.'
  }
  if (d.type === 'docker' || d.type === 'git') {
    const bad = d.env.trim().split('\n').findIndex(l => l.trim() !== '' && !/^(#|[A-Za-z_]\w*=)/.test(l.trim()))
    if (bad >= 0) errors.env = `Line ${bad + 1}: use NAME=value.`
    else if (new TextEncoder().encode(d.env).length > 32 * 1024) errors.env = 'The variables are larger than 32 KB.'
  }
  if (d.type === 'git' && d.nodeVersion && !NODE.test(d.nodeVersion)) errors.nodeVersion = 'A major version such as 26.'
  if (d.type === 'git' && (d.start.trim().length > 512 || /[\r\n]/.test(d.start))) errors.start = 'One line, at most 512 characters.'
  if (d.type === 'git' && (d.before.trim().length > 512 || /[\r\n]/.test(d.before))) errors.before = 'One line, at most 512 characters.'
  if (d.type === 'git' && d.persist.trim() && !PERSIST.test(d.persist.trim())) errors.persist = 'An absolute path inside the container, such as /app/storage.'
  if (d.type === 'git' && d.gitBuild === 'dockerfile' && /\.ya?ml$/i.test(d.gitFile.trim())) errors.gitFile = 'This is a Compose file: choose to build with a Compose file.'
  if (d.type === 'git' && new TextEncoder().encode(d.gitContent).length > 64 * 1024) errors.gitContent = 'The file is larger than 64 KB.'
  const port = Number(d.port || defaultPort(d))
  if ((d.type === 'docker' || d.type === 'git') && !(/^\d*$/.test(d.port) && port >= 1 && port <= 65535)) errors.port = 'Port between 1 and 65535.'

  return errors
}

// the form of an existing service
export function fromSpec(s: ServiceSpec): Draft {
  return {
    ...emptyDraft,
    type: s.type === 'image' || s.type === 'compose' ? 'docker' : s.type,
    dockerMode: s.type === 'compose' ? 'compose' : 'image',
    name: s.name,
    project: s.project,
    domain: s.domain,
    port: s.port ? String(s.port) : emptyDraft.port,
    folder: s.folder ?? emptyDraft.folder,
    image: s.image ?? '',
    compose: s.compose ?? emptyDraft.compose,
    expose: s.expose || emptyDraft.expose,
    template: s.template ?? emptyDraft.template,
    repo: s.repo ?? '',
    branch: s.branch ?? emptyDraft.branch,
    gitBuild: s.build || emptyDraft.gitBuild,
    gitFile: s.file ?? '',
    env: s.env ?? '',
    gitContent: s.content ?? '',
    nodeVersion: s.node ?? '',
    start: s.start ?? '',
    before: s.before ?? '',
    persist: s.persist ?? '',
  }
}

// turns a valid draft into the request for the server
export function toSpec(d: Draft): ServiceSpec {
  const base = { name: d.name, project: d.project.trim(), domain: d.domain.trim().toLowerCase(), port: 0 }
  const port = Number(d.port || defaultPort(d))
  const env = d.env.trim() ? { env: `${d.env.trim()}\n` } : {}
  switch (d.type) {
    case 'static': return { ...base, type: 'static', folder: d.folder.trim() }
    case 'template': return { ...base, type: 'template', template: d.template }
    case 'git': {
      const content = d.gitContent.trim() ? { content: d.gitContent } : {}
      // no build is sent unless it was chosen before: the server detects it from the repository
      const node = d.nodeVersion ? { node: d.nodeVersion } : {}
      const start = d.start.trim() ? { start: d.start.trim() } : {}
      const before = d.before.trim() ? { before: d.before.trim() } : {}
      const persist = d.persist.trim() ? { persist: d.persist.trim() } : {}
      const git = { ...base, ...env, ...content, ...node, ...start, ...before, ...persist, type: 'git' as const, port, repo: d.repo.trim(), branch: d.branch.trim(), build: d.gitBuild || undefined, file: d.gitFile.trim() || undefined }
      return d.expose.trim() ? { ...git, expose: d.expose.trim() } : git
    }
    case 'docker': return d.dockerMode === 'image'
      ? { ...base, ...env, type: 'image', port, image: d.image.trim() }
      : { ...base, ...env, type: 'compose', port, compose: d.compose, expose: d.expose.trim() }
  }
}
