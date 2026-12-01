import { useServerStats } from '@/features/dashboard/server-stats'
import { formatUptime, type Monitoring } from '@/features/monitoring/monitoring'
import { useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Card } from '@/components/ui/card'
import { UploadLimit } from './upload-limit'
import { Timezone } from './timezone'
import { BuildDns } from './build-dns'
import { Certificates } from './certificates'
import { PanelPort } from './panel-port'
import { FileFolders } from './file-folders'

type Settings = { hostname: string; os: string; arch: string; dataDir: string; breachCheck: boolean }

export function General() {
  const admin = useSession()?.role === 'admin'
  return (
    <>
      <Resources />
      {admin ? <><PanelPort /><Timezone /><BuildDns /><Certificates /><UploadLimit /><FileFolders /><Installation /></> : <p className="text-xs text-slate-600">Details of the installation are visible to administrators.</p>}
    </>
  )
}

function Resources() {
  const stats = useServerStats()
  const monitoring = useApi<Monitoring>('/api/monitoring', 10_000).data
  const uptime = monitoring?.uptime
  const tiles = [
    { label: 'CPU', ...stats.cpu },
    { label: 'Memory', ...stats.ram },
    { label: 'Disk', ...stats.disk },
    { label: 'Uptime', value: uptime == null ? '—' : formatUptime(uptime), foot: uptime == null ? 'unavailable' : 'since the last boot' },
  ]
  return (
    <Card title="Resources">
      <dl className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {tiles.map(t => (
          <div key={t.label} className="min-w-0 rounded-md bg-slate-50 p-3">
            <dt className="text-xs text-slate-600">{t.label}</dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums text-slate-900">{t.value}</dd>
            <dd className="text-xs text-slate-600">{t.foot}</dd>
          </div>
        ))}
      </dl>
    </Card>
  )
}

function Installation() {
  const { data, error, reload } = useApi<Settings>('/api/settings')
  const rows: [string, string][] = data ? [
    ['Machine name', data.hostname || 'unknown'],
    ['Operating system', data.os || 'unknown'],
    ['Architecture', data.arch],
    ['Data folder', data.dataDir],
    ['Breached password check', data.breachCheck ? 'On' : 'Off'],
  ] : []
  return (
    <Card title="Installation" description="Read only. Change these in /etc/roost-desk.env, then restart the service.">
      {error ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-xs text-red-700">{error}</p>
          <button type="button" onClick={reload} className="min-h-11 rounded text-xs font-medium text-indigo-700 underline md:min-h-8">Retry</button>
        </div>
      ) : !data ? (
        <p role="status" className="text-xs text-slate-500">Loading…</p>
      ) : (
        <dl className="divide-y divide-slate-100 text-sm">
          {rows.map(([label, value]) => (
            <div key={label} className="grid gap-1 py-2 md:grid-cols-[14rem_1fr] md:gap-4">
              <dt className="text-slate-600">{label}</dt>
              <dd className="min-w-0 break-words text-slate-900">{value}</dd>
            </div>
          ))}
        </dl>
      )}
    </Card>
  )
}
