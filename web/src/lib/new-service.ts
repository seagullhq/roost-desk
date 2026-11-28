import type { Environment, Resource } from './roost-desk-data'
import { DOMAIN } from './sites'

export type ServiceType = 'static' | 'docker' | 'template' | 'git'

// body of POST /api/services
export type ServiceSpec = {
  type: 'static' | 'image' | 'compose' | 'template' | 'git'
  name: string
  environment: Environment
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
  // image, compose and git
  port: string
  // template
  template: string
  // git
  repo: string
  branch: string
}

export const emptyDraft: Draft = {
  type: 'git', name: '', project: '', domain: '', folder: '/srv/site',
  dockerMode: 'image', image: '', compose: 'services:\n  app:\n    image: nginx:alpine\n', expose: 'app',
  port: '3000', template: templates[0].id, repo: '', branch: 'main',
}

export type DraftErrors = Partial<Record<'name' | 'domain' | 'folder' | 'image' | 'compose' | 'expose' | 'port' | 'repo' | 'branch', string>>

const NAME = /^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$/
const IMAGE = /^[a-z0-9]+([._\-/:][a-z0-9]+)*(:[\w][\w.-]{0,127})?(@sha256:[a-f0-9]{64})?$/
// https without credentials, or SSH in the user@host:path form
const REPO = /^(https:\/\/[^\s/@]+(\/[^\s@]+)+|[\w.-]+@[\w.-]+:[^\s]+)$/
const BRANCH = /^(?!-)(?!.*\.\.)[\w./-]+$/

const needsPort = (d: Draft) => d.type === 'docker' || d.type === 'git'

export function validateDraft(d: Draft, resources: Resource[], environment: Environment): DraftErrors {
  const errors: DraftErrors = {}
  const here = resources.filter(r => r.environment === environment)

  if (!NAME.test(d.name)) errors.name = 'Use lowercase letters, digits and dashes (max 40).'
  else if (here.some(r => r.name === d.name)) errors.name = `A service with this name already exists in ${environment}.`

  const domain = d.domain.trim().toLowerCase()
  if (domain && !DOMAIN.test(domain)) errors.domain = 'Invalid domain, example: app.yourdomain.com'
  else if (domain && resources.some(r => r.domain.toLowerCase() === domain)) errors.domain = 'This domain is already in use.'
  else if (!domain && d.type === 'static') errors.domain = 'A static site needs a domain.'

  if (d.type === 'static' && !/^\/\S*$/.test(d.folder.trim())) errors.folder = 'Enter an absolute path, example /srv/site.'
  if (d.type === 'docker' && d.dockerMode === 'image' && !IMAGE.test(d.image.trim())) errors.image = 'Invalid image, example: nginx:alpine'
  // a basic check only: the file is not parsed as YAML
  if (d.type === 'docker' && d.dockerMode === 'compose' && !/^services:\s*$/m.test(d.compose)) errors.compose = 'The file needs a top level "services:" section.'
  if (d.type === 'docker' && d.dockerMode === 'compose' && domain && !/^[A-Za-z0-9][\w.-]*$/.test(d.expose.trim())) errors.expose = 'Name of the Compose service that receives the domain.'
  if (d.type === 'template' && domain && templates.find(t => t.id === d.template)?.kind !== 'app') errors.domain = 'Databases stay internal: leave the domain empty.'
  if (d.type === 'git') {
    if (!REPO.test(d.repo.trim())) errors.repo = 'Use https://host/owner/repo (without credentials) or git@host:owner/repo.'
    if (!BRANCH.test(d.branch.trim())) errors.branch = 'Invalid branch name.'
  }
  const port = Number(d.port)
  if (needsPort(d) && !(/^\d+$/.test(d.port) && port >= 1 && port <= 65535)) errors.port = 'Port between 1 and 65535.'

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
  }
}

// turns a valid draft into the request for the server
export function toSpec(d: Draft, environment: Environment): ServiceSpec {
  const base = { name: d.name, environment, project: d.project.trim(), domain: d.domain.trim().toLowerCase(), port: 0 }
  const port = Number(d.port)
  switch (d.type) {
    case 'static': return { ...base, type: 'static', folder: d.folder.trim() }
    case 'template': return { ...base, type: 'template', template: d.template }
    case 'git': return { ...base, type: 'git', port, repo: d.repo.trim(), branch: d.branch.trim() }
    case 'docker': return d.dockerMode === 'image'
      ? { ...base, type: 'image', port, image: d.image.trim() }
      : { ...base, type: 'compose', port, compose: d.compose, expose: d.expose.trim() }
  }
}
