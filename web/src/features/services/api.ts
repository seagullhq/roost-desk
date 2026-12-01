import type { Resource } from '@/types/resource'
import { failure, sessionExpired } from '@/lib/auth'
import { templates, type ServiceSpec } from './new-service'

// services of the server, as returned by /api/services
export type ApiService = ServiceSpec & { id: string; projectId?: number; pinned?: number; status: Resource['status']; error: string; containers?: Resource['containers']; databases?: Resource['containers']; main?: string; mainChosen?: string; canChooseMain?: boolean }
export type ServiceDetail = ApiService & { secrets: Record<string, string>; host: string; deployLog: string; logs: string }
export type EngineState = { supported: boolean; engine: string; proxy: string; git: boolean; installing: boolean; error: string; log: string }
export type ServiceAction = 'deploy' | 'start' | 'stop' | 'restart' | 'delete'

export function toResource(s: ApiService): Resource {
  const template = templates.find(t => t.id === s.template)
  const source = {
    git: `${s.repo?.replace(/^https:\/\//, '')}@${s.branch}`,
    image: s.image ?? '',
    compose: 'compose.yaml',
    template: `${template?.name ?? s.template} · template`,
    static: s.folder ?? '',
  }[s.type]
  return {
    id: s.id, name: s.name, project: s.project, projectId: s.projectId, pinned: s.pinned,
    kind: template?.kind ?? 'app', sourceType: s.type, source,
    domain: s.domain || 'internal', port: String(s.port || '—'),
    status: s.status, template: s.template, error: s.error, containers: s.containers, databases: s.databases, main: s.main, canChooseMain: s.canChooseMain,
  }
}

async function post(url: string, body: unknown) {
  const res = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
  return res
}

export const createService = async (spec: ServiceSpec): Promise<{ id: string }> => (await post('/api/services', spec)).json()

// what a repository would build, before the service exists
export type Inspection = { build: '' | 'dockerfile' | 'compose' | 'node'; file: string; node: string; start: string; before: string }
export const inspectRepo = async (repo: string, branch: string): Promise<Inspection> => (await post('/api/services/inspect', { repo, branch })).json()
export async function updateService(id: string, spec: ServiceSpec) {
  const res = await fetch(`/api/services/${encodeURIComponent(id)}`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(spec) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}
export const serviceAction = (id: string, action: ServiceAction) => post(`/api/services/${encodeURIComponent(id)}/${action}`, {})
export const installEngine = (engine: string) => post('/api/engine/install', { engine })

async function change(method: string, url: string, body?: unknown) {
  // a body, even empty, keeps the request out of reach of other sites' forms
  const res = await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body ?? {}) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}

const uploadUrl = (id: string, name: string) => `/api/services/${encodeURIComponent(id)}/uploads?name=${encodeURIComponent(name)}`

export async function uploadFile(id: string, name: string, file: Blob) {
  const res = await fetch(uploadUrl(id, name), { method: 'PUT', headers: { 'Content-Type': 'application/octet-stream' }, body: file })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}
export const deleteUpload = (id: string, name: string) => change('DELETE', uploadUrl(id, name))

export const switchWebServer = (name: string) => change('POST', '/api/webserver', { name })

export const createProject = (name: string) => change('POST', '/api/projects', { name })
export const renameProject = (id: number, name: string) => change('PUT', `/api/projects/${id}`, { name })
export const deleteProject = (id: number) => change('DELETE', `/api/projects/${id}`)
export const moveService = (id: string, projectId: number) => change('PUT', `/api/services/${encodeURIComponent(id)}/project`, { projectId })
const setPin = (url: string, pinned: boolean) => change(pinned ? 'PUT' : 'DELETE', url)
export const pinService = (id: string, pinned: boolean) => setPin(`/api/services/${encodeURIComponent(id)}/pin`, pinned)
export const pinProject = (id: number, pinned: boolean) => setPin(`/api/projects/${id}/pin`, pinned)
// empty: back to the automatic choice
export const setMainContainer = (id: string, container: string) => change('PUT', `/api/services/${encodeURIComponent(id)}/main`, { container })
