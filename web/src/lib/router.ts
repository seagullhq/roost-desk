import { useLocation } from 'wouter'

// lettura del percorso da wouter; navigate resta fuori dagli hook (usabile nei gestori di click)
export function usePath() {
  const [path] = useLocation()
  return path
}

export function navigate(path: string) {
  if (window.location.pathname === path) return
  window.history.pushState({}, '', path)
  window.dispatchEvent(new PopStateEvent('popstate'))
}

export function serviceIdFromPath(path: string): string | null {
  const m = /^\/services\/([^/]+)\/?$/.exec(path)
  return m ? decodeURIComponent(m[1]) : null
}
