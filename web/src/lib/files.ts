import { failure, sessionExpired } from './auth'

// read-only file API of the Go server
export type Entry = { name: string; path: string; type: 'dir' | 'file' | 'link' | 'other'; size: number; modified: string }
export type Listing = { path: string; parent: string; entries: Entry[]; truncated: boolean }

const PREVIEW_LIMIT = 256 * 1024

export const filesHref = (path: string) => (path ? `/files?path=${encodeURIComponent(path)}` : '/files')
export const contentUrl = (path: string) => `/api/files/content?path=${encodeURIComponent(path)}`

export function formatSize(bytes: number) {
  if (bytes < 1000) return `${bytes} B`
  if (bytes < 1e6) return `${(bytes / 1e3).toFixed(1)} KB`
  if (bytes < 1e9) return `${(bytes / 1e6).toFixed(1)} MB`
  return `${(bytes / 1e9).toFixed(1)} GB`
}

export async function getListing(path: string, signal: AbortSignal): Promise<Listing> {
  const res = await fetch(`/api/files?path=${encodeURIComponent(path)}`, { signal })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
  return res.json()
}

export async function readPreview(entry: Entry, signal: AbortSignal): Promise<string> {
  // a link's size is the link's own, so the target size is checked on the response
  const res = await fetch(contentUrl(entry.path), { signal })
  if (!res.ok) throw await failure(res)
  if (Number(res.headers.get('Content-Length')) > PREVIEW_LIMIT) {
    await res.body?.cancel()
    return 'File too large to preview. Download it instead.'
  }
  const text = await res.text()
  return text.includes('\0') ? 'Binary file. Download it instead.' : text
}
