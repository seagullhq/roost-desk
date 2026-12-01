// ids of the projects this browser keeps closed: a convenience, nothing depends on it
const KEY = 'roost:closed-projects'

export function readClosed(): number[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    return Array.isArray(value) ? value.filter(v => typeof v === 'number') : []
  } catch {
    return []
  }
}

export function writeClosed(ids: number[]) {
  try {
    localStorage.setItem(KEY, JSON.stringify(ids))
  } catch {
    // storage blocked: the state lasts until the page is left
  }
}
