// The open files of the editor. Kept in memory, outside the page: leaving the
// editor, a login that expires or a failed request never lose what was typed.
// Nothing is written to the storage of the browser: these files hold passwords.

export type Buffer = {
  path: string
  // content on the server, and the one being edited; both with "\n" only
  saved: string
  text: string
  // version of the file the content was read at
  version: string
  // the file uses "\r\n": put back when saving
  windows: boolean
  // why it can't be edited
  readOnly?: string
  // state of the editor (undo, cursor), owned by the editor module
  view?: unknown
  // counts the reloads from the server: the editor shows the new content
  reloads?: number
}

// each open file uses memory
export const MAX_OPEN = 20

let owner = ''
let buffers: Buffer[] = []
const listeners = new Set<() => void>()

export const dirty = (b: Buffer) => b.text !== b.saved
export const openFiles = () => buffers
export const getBuffer = (path: string) => buffers.find(b => b.path === path)

const warn = (e: BeforeUnloadEvent) => e.preventDefault()

function emit() {
  // the browser asks before closing or reloading while something isn't saved
  if (buffers.some(dirty)) window.addEventListener('beforeunload', warn)
  else window.removeEventListener('beforeunload', warn)
  listeners.forEach(l => l())
}

export function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

// the files of another user are dropped
export function claim(user: string) {
  if (owner === user) return
  owner = user
  buffers = []
  emit()
}

// the content of a file as the editor keeps it
export function fromServer(path: string, content: string, version: string): Buffer {
  const lines = content.split('\r\n')
  const rest = lines.join('')
  // a textarea or editor has one kind of line break: a mix would be rewritten
  const mixed = rest.includes('\r') || (lines.length > 1 && lines.some(l => l.includes('\n')))
  const windows = !mixed && lines.length > 1
  const text = content.replace(/\r\n?/g, '\n')
  return { path, saved: text, text, version, windows, readOnly: mixed ? 'Mixed line endings: opened read-only, so saving can’t rewrite them.' : undefined }
}

export const toServer = (b: Buffer, text = b.text) => (b.windows ? text.replace(/\n/g, '\r\n') : text)

export function add(buffer: Buffer) {
  if (!getBuffer(buffer.path)) buffers = [...buffers, buffer]
  emit()
}

export function update(path: string, change: Partial<Buffer>) {
  buffers = buffers.map(b => (b.path === path ? { ...b, ...change } : b))
  emit()
}

export function close(path: string) {
  buffers = buffers.filter(b => b.path !== path)
  emit()
}
