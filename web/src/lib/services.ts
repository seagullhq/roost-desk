import type { Resource } from './roost-desk-data'
import { failure, sessionExpired } from './auth'
import { templates, type ServiceSpec } from './new-service'

// services of the server, as returned by /api/services
export type ApiService = ServiceSpec & { id: string; status: Resource['status']; error: string }
export type ServiceDetail = ApiService & { secrets: Record<string, string>; host: string; deployLog: string; logs: string }
export type EngineState = { supported: boolean; engine: string; caddy: boolean; installing: boolean; error: string; log: string }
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
    id: s.id, name: s.name, environment: s.environment, project: s.project,
    kind: template?.kind ?? 'app', sourceType: s.type, source,
    domain: s.domain || 'internal', port: String(s.port || '—'),
    status: s.status, ram: '—', cpu: '—',
  }
}

async function post(url: string, body: unknown) {
  const res = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
  return res
}

export const createService = async (spec: ServiceSpec): Promise<{ id: string }> => (await post('/api/services', spec)).json()
export async function updateService(id: string, spec: ServiceSpec) {
  const res = await fetch(`/api/services/${encodeURIComponent(id)}`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(spec) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}
export const serviceAction = (id: string, action: ServiceAction) => post(`/api/services/${encodeURIComponent(id)}/${action}`, {})
export const installEngine = (engine: string) => post('/api/engine/install', { engine })
