import { failure, sessionExpired } from '@/lib/auth'

// file API of the Go server
export type Entry = { name: string; path: string; type: 'dir' | 'file' | 'database' | 'link' | 'other'; size: number; modified: string; link?: boolean; service?: string }
// root and rootName: the allowed folder that contains path
export type Listing = { path: string; parent: string; root: string; rootName: string; entries: Entry[]; truncated: boolean }
export type Trashed = { root: string; rootName: string; id: string; name: string; from: string; deleted: string }
export type Folder = { name: string; path: string; fixed: boolean }

// larger files are downloaded, not shown or edited
export const TEXT_LIMIT = 1024 * 1024

export const listUrl = (path: string) => `/api/files?path=${encodeURIComponent(path)}`
export const contentUrl = (path: string) => `/api/files/content?path=${encodeURIComponent(path)}`

export function formatSize(bytes: number) {
  if (bytes < 1000) return `${bytes} B`
  if (bytes < 1e6) return `${(bytes / 1e3).toFixed(1)} KB`
  if (bytes < 1e9) return `${(bytes / 1e6).toFixed(1)} MB`
  return `${(bytes / 1e9).toFixed(1)} GB`
}

export class RequestError extends Error {
  status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

async function send(url: string, init?: RequestInit) {
  const res = await fetch(url, init)
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw new RequestError((await failure(res)).message, res.status)
  return res
}

const json = (method: string, url: string, body: unknown) =>
  send(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })

// text with the version it was read at; or why it can't be shown
export type Content = { text: string; version: string } | { note: string }

export async function readText(path: string, signal: AbortSignal): Promise<Content> {
  const res = await send(contentUrl(path), { signal })
  if (Number(res.headers.get('Content-Length')) > TEXT_LIMIT) {
    await res.body?.cancel()
    return { note: 'File too large to show. Download it instead.' }
  }
  const bytes = await res.arrayBuffer()
  try {
    // fatal: saving a file read with replaced characters would damage it
    const text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes)
    if (!text.includes('\0')) return { text, version: res.headers.get('ETag') ?? '' }
  } catch { /* not text */ }
  return { note: 'Not a text file. Download it instead.' }
}

// version: replace only that content. overwrite: replace whatever is there
export async function writeFile(path: string, body: Blob | string, { version, overwrite }: { version?: string; overwrite?: boolean } = {}) {
  const res = await send(contentUrl(path) + (overwrite ? '&overwrite=1' : ''), {
    method: 'PUT',
    headers: { 'Content-Type': 'application/octet-stream', ...(version && { 'If-Match': version }) },
    body,
  })
  return res.headers.get('ETag') ?? ''
}

export const createFolder = (path: string, name: string) => json('POST', '/api/files/folder', { path, name })
export const renameEntry = (path: string, name: string) => json('POST', '/api/files/rename', { path, name })
export const deleteEntry = (path: string) => send(`/api/files?path=${encodeURIComponent(path)}`, { method: 'DELETE' })
export const restoreEntry = ({ root, id }: Trashed) => json('POST', '/api/files/trash', { root, id })
export const purgeEntry = ({ root, id }: Trashed) => send(`/api/files/trash?${new URLSearchParams({ root, id })}`, { method: 'DELETE' })
export const addFolder = (name: string, path: string, password: string) => json('POST', '/api/files/roots', { name, path, password })
export const removeFolder = (path: string, password: string) => json('DELETE', '/api/files/roots', { path, password })
