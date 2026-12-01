import { useEffect, useState } from 'react'
import { sessionExpired } from '@/lib/auth'

type Usage = { used: number; total: number }
type ServerStats = { cpu: number; cores: number; ram: Usage; disk: Usage; timezone: { name: string; offset: number } }

export type StatsView = Record<'cpu' | 'ram' | 'disk' | 'timezone', { value: string; foot: string }>

const REFRESH_MS = 5000

const gb = (bytes: number) => (bytes / 1e9).toFixed(1)

function usageView({ used, total }: Usage) {
  return { value: `${gb(used)} / ${gb(total)} GB`, foot: `${Math.round((100 * used) / total)}% used` }
}

// seconds east of UTC, as "UTC+05:30"
function utcOffset(seconds: number) {
  const minutes = Math.abs(seconds) / 60
  const two = (n: number) => String(Math.floor(n)).padStart(2, '0')
  return `UTC${seconds < 0 ? '-' : '+'}${two(minutes / 60)}:${two(minutes % 60)}`
}

export function toView(s: ServerStats | null): StatsView {
  if (!s) {
    const empty = { value: '—', foot: 'unavailable' }
    return { cpu: empty, ram: empty, disk: empty, timezone: empty }
  }
  return {
    cpu: { value: `${s.cpu.toFixed(1)}%`, foot: `${s.cores} vCPU` },
    ram: usageView(s.ram),
    disk: usageView(s.disk),
    timezone: { value: s.timezone.name, foot: utcOffset(s.timezone.offset) },
  }
}

// polls GET /api/server; any failure shows "unavailable" instead of stale numbers
export function useServerStats(): StatsView {
  const [stats, setStats] = useState<ServerStats | null>(null)

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    const abort = new AbortController()
    async function poll() {
      try {
        const res = await fetch('/api/server', { signal: abort.signal })
        if (res.status === 401) sessionExpired()
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        setStats(await res.json())
      } catch {
        if (!abort.signal.aborted) setStats(null)
      }
      if (!abort.signal.aborted) timer = setTimeout(poll, REFRESH_MS)
    }
    poll()
    return () => {
      abort.abort()
      clearTimeout(timer)
    }
  }, [])

  return toView(stats)
}
