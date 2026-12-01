import { sessionExpired } from '@/lib/auth'

export type Target = { service: string; container: string; engine: 'postgres' | 'mysql'; image: string; running: boolean }
export type Hint = { engine: Target['engine']; engineName: string; user: string; database: string }
export type About = { service: string; container: string; user: string; database: string; engine: string }
export type DbTable = { schema: string; name: string; kind: 'table' | 'view'; rows: number }
export type Column = { name: string; type: string; nullable: boolean; default: string; key: number }
// v null: NULL. binary and cut values can only be looked at
export type Cell = { v: string | null; binary?: number; cut?: boolean }
export type Result = { columns: string[]; rows: Cell[][]; more: boolean; affected?: number }
export type Page = Result & { schema: Column[] }
export type Filter = { column: string; op: string; value: string }
export type Values = Record<string, string | null>

// the token of the database session stays in this tab; the password is never kept
const keyOf = (target: string) => `roost-db:${target}`
export const readToken = (target: string) => { try { return sessionStorage.getItem(keyOf(target)) ?? '' } catch { return '' } }
export const writeToken = (target: string, token: string) => {
  try {
    if (token) sessionStorage.setItem(keyOf(target), token)
    else sessionStorage.removeItem(keyOf(target))
  } catch { /* the session is asked again after a reload */ }
}

export class DbError extends Error {
  status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

export async function call<T>(method: string, url: string, token = '', body?: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, {
    method, signal,
    headers: { ...(body !== undefined || method !== 'GET' ? { 'Content-Type': 'application/json' } : {}), ...(token && { 'X-Database-Session': token }) },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 401) sessionExpired()
  if (!res.ok) {
    // errors of the database explain what to fix, and can be long
    const text = (await res.text()).trim()
    throw new DbError(text && text.length < 2000 ? text : `Request failed (HTTP ${res.status})`, res.status)
  }
  return res.status === 204 ? undefined as T : res.json()
}

export const targetName = (t: { service: string; container: string }) => (t.container === 'app' ? t.service : `${t.service} / ${t.container}`)
export const dbHref = (t: { service: string; container: string }) => `/db/${encodeURIComponent(t.service)}/${encodeURIComponent(t.container)}`
