import { useCallback, useEffect, useState } from 'react'
import { failure, sessionExpired } from './auth'

// fetches a JSON endpoint, again every refreshMs when given; data is dropped on errors.
// An empty url fetches nothing
export function useApi<T>(url: string, refreshMs?: number) {
  const [state, setState] = useState<{ url: string; data: T | null; error: string }>({ url, data: null, error: '' })
  const [version, setVersion] = useState(0)

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    const abort = new AbortController()
    async function load() {
      if (!url) return
      try {
        const res = await fetch(url, { signal: abort.signal })
        if (res.status === 401) sessionExpired()
        if (!res.ok) throw await failure(res)
        const data: T = await res.json()
        if (!abort.signal.aborted) setState({ url, data, error: '' })
      } catch (e) {
        if (!abort.signal.aborted) setState({ url, data: null, error: (e as Error).message })
      }
      if (refreshMs && !abort.signal.aborted) timer = setTimeout(load, refreshMs)
    }
    load()
    return () => {
      abort.abort()
      clearTimeout(timer)
    }
  }, [url, refreshMs, version])

  const reload = useCallback(() => setVersion(v => v + 1), [])
  // results of a previous url are not shown for the new one
  const current = state.url === url ? state : { data: null, error: '' }
  return { data: current.data, error: current.error, reload }
}
