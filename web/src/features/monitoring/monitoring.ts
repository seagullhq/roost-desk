export type Sample = { time: string; cpu: number; ram: number }
export type Monitoring = { interval: number; uptime: number | null; load: [number, number, number] | null; samples: Sample[] }
export type LogEntry = { time: string; unit: string; priority: number; message: string }

export function formatUptime(seconds: number) {
  const d = Math.floor(seconds / 86400)
  const h = Math.floor((seconds % 86400) / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  return d > 0 ? `${d}d ${h}h` : h > 0 ? `${h}h ${m}m` : `${m}m`
}

