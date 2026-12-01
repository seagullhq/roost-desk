import { LogViewer } from '@/features/monitoring/log-viewer'
import { PercentChart } from '@/features/monitoring/percent-chart'
import { useSession } from '@/lib/auth'
import { formatUptime, type Monitoring as Data } from '@/features/monitoring/monitoring'
import { useApi } from '@/lib/use-api'

export default function Monitoring() {
  const me = useSession()
  const { data, error } = useApi<Data>('/api/monitoring', 10_000)
  const samples = data?.samples ?? []

  return (
    <div className="flex flex-col gap-4">
      {error && <p role="alert" className="text-xs text-red-700">Metrics unavailable: {error}</p>}
      <dl className="grid gap-3 sm:grid-cols-2">
        <Tile label="Uptime" value={data?.uptime != null ? formatUptime(data.uptime) : '—'} />
        <Tile label="Load average (1, 5, 15 min)" value={data?.load ? data.load.map(v => v.toFixed(2)).join(' · ') : '—'} />
      </dl>
      <div className="grid gap-4 lg:grid-cols-2">
        <PercentChart title="CPU" metric="cpu" samples={samples} interval={data?.interval ?? 10} />
        <PercentChart title="RAM" metric="ram" samples={samples} interval={data?.interval ?? 10} />
      </div>
      {samples.length > 0 && (
        <details className="rounded-md border border-slate-200 bg-white p-4 text-xs">
          <summary className="cursor-pointer font-medium text-slate-700">Values as a table</summary>
          <div className="scroll-thin mt-2 max-h-64 overflow-auto">
            <table className="w-full text-left tabular-nums">
              <thead><tr><th scope="col">Time</th><th scope="col">CPU</th><th scope="col">RAM</th></tr></thead>
              <tbody>
                {[...samples].reverse().map(s => (
                  <tr key={s.time}><td>{new Date(s.time).toLocaleTimeString()}</td><td>{s.cpu.toFixed(1)}%</td><td>{s.ram.toFixed(1)}%</td></tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
      {me?.role === 'admin' ? <LogViewer /> : <p className="text-xs text-slate-500">System logs are visible to administrators only.</p>}
    </div>
  )
}

function Tile({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-md border border-slate-200 bg-white p-4">
      <dt className="text-xs text-slate-500">{label}</dt>
      <dd className="text-lg font-semibold tabular-nums text-slate-900">{value}</dd>
    </div>
  )
}
