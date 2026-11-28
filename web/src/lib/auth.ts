import { createContext, useContext } from 'react'

export type User = { name: string; role: 'admin' | 'user' }
export type SessionState = { setupRequired: boolean; user: User | null }

export const MIN_PASSWORD = 10

// fired when the server session may have changed: AuthGate reads it again
export const SESSION_EVENT = 'roost:session'
export const sessionExpired = () => window.dispatchEvent(new Event(SESSION_EVENT))

// null outside AuthGate (tests render the app without it)
export const SessionContext = createContext<User | null>(null)
export const useSession = () => useContext(SessionContext)

// the server answers errors with a short plain-text message
export async function failure(res: Response) {
  const text = (await res.text()).trim()
  return new Error(text && text.length < 200 ? text : `Request failed (HTTP ${res.status})`)
}

async function send(method: string, url: string, body?: unknown) {
  const res = await fetch(url, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  })
  if (!res.ok) throw await failure(res)
  return res
}

export const getSession = async (): Promise<SessionState> => (await send('GET', '/api/session')).json()
export const setup = (token: string, name: string, password: string) => send('POST', '/api/setup', { token, name, password })
export const login = (name: string, password: string) => send('POST', '/api/login', { name, password })
export const logout = () => send('POST', '/api/logout').finally(sessionExpired)
export const logoutAll = () => send('POST', '/api/logout-all', {}).finally(sessionExpired)
export const changePassword = (current: string, password: string, signOutOthers: boolean) => send('POST', '/api/password', { current, password, signOutOthers })
export const getUsers = async (): Promise<User[]> => (await send('GET', '/api/users')).json()
// adminPassword: the server asks for it again, an open session is not enough
export const createUser = (name: string, password: string, role: User['role'], adminPassword: string) => send('POST', '/api/users', { name, password, role, adminPassword })
export const deleteUser = (name: string, adminPassword: string) => send('DELETE', `/api/users/${encodeURIComponent(name)}`, { password: adminPassword })
