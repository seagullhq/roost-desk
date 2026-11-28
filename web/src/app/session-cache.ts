import type { User } from '@/lib/auth'

// Name and role of the last signed-in user, only to draw the page while the server
// answers. It grants nothing: the session is the HttpOnly cookie and the server
// checks every request.
const KEY = 'roost:user'

export function readUser(): User | null {
  try {
    const user = JSON.parse(localStorage.getItem(KEY) ?? 'null')
    return typeof user?.name === 'string' && (user.role === 'admin' || user.role === 'user') ? user : null
  } catch {
    return null // storage blocked or content damaged
  }
}

export function writeUser(user: User | null) {
  try {
    if (user) localStorage.setItem(KEY, JSON.stringify(user))
    else localStorage.removeItem(KEY)
  } catch {
    // storage blocked: only the instant reload is lost
  }
}
