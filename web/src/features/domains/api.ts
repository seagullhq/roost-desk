import { sessionExpired } from '@/lib/auth'
import type { Tone } from '@/components/ui/badge'
import type { Site } from './sites'

export type Domains = { proxy: string; serverIps: string[] | null; publicIps?: string[] | null; sites: Site[] | null; firewallWarning?: string }

export type DomainState = 'dns' | 'pending' | 'active' | 'expiring' | 'failed' | 'expired' | 'http'

export type DomainStatus = {
  domain: string
  state: DomainState
  dns: { ok: boolean; found: string[] | null; warning: string }
  issuer: string
  // unix seconds, 0 without a certificate
  notAfter: number
  error: string
}

export type Certificate = { id: number; names: string[]; issuer: string; notAfter: number; source: 'upload' | 'dns'; error: string }

export const STATE: Record<DomainState, { label: string; tone: Tone }> = {
  dns: { label: 'DNS not ready', tone: 'warning' },
  pending: { label: 'Waiting for certificate', tone: 'warning' },
  active: { label: 'Active', tone: 'success' },
  expiring: { label: 'Expiring', tone: 'warning' },
  failed: { label: 'Failed', tone: 'danger' },
  expired: { label: 'Expired', tone: 'danger' },
  http: { label: 'HTTP only', tone: 'neutral' },
}

export const day = (unix: number) => new Date(unix * 1000).toLocaleDateString(undefined, { dateStyle: 'medium' })

// a certificate name covers the domain: the same name, or a wildcard over its first label
export const covers = (names: string[], domain: string) => {
  const d = domain.toLowerCase()
  return names.some(n => n.toLowerCase() === d || (n.startsWith('*.') && d.slice(d.indexOf('.') + 1) === n.slice(2).toLowerCase()))
}

// errors carry the HTTP status: a refused retry (409) can be forced
export class ApiError extends Error {
  status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

export async function request(method: string, url: string, body?: unknown) {
  const res = await fetch(url, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 401) sessionExpired()
  if (!res.ok) {
    // not `failure`: the reason of a rejected configuration is long and must be read
    const text = (await res.text()).trim()
    throw new ApiError(text.slice(0, 2000) || `Request failed (HTTP ${res.status})`, res.status)
  }
  return res
}

export const domainUrl = (domain: string) => `/api/domains/${encodeURIComponent(domain)}`
