import { failure, sessionExpired } from '@/lib/auth'

export type Notification = { id: number; time: number; ok: boolean; title: string; detail: string; link: string }
export type Notifications = { unread: number; items: Notification[] }

async function send(method: string, url: string, body: unknown) {
  const res = await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}

export const markRead = (upTo: number) => send('POST', '/api/notifications/read', { upTo })
export const clearNotifications = () => send('DELETE', '/api/notifications', {})
