import { useApi } from '../../lib/monitoring'
import { Badge, type Tone } from '../ui/badge'
import { Button } from '../ui/button'

type Software = { name: string; installed: boolean; version: string; compose: string; service: string }

function state(s: Software): { text: string; tone: Tone } {
  if (!s.installed) return { text: 'Not installed', tone: 'neutral' }
  if (s.service === 'failed') return { text: 'Failed', tone: 'danger' }
  // Podman has no daemon, so a stopped unit doesn't stop it
  if (s.service && s.service !== 'active' && s.name !== 'Podman') return { text: `Service ${s.service}`, tone: 'warning' }
  return { text: 'Installed', tone: 'success' }
}

export function SoftwareCard() {
  const { data, error, reload } = useApi<Software[]>('/api/software', 10_000)

  return (
    <section aria-labelledby="software-title" className="flex flex-col gap-3 rounded-md border border-slate-200 bg-white p-4">
      <div className="flex items-center justify-between gap-2">
        <h2 id="software-title" className="text-sm font-semibold text-slate-900">Installed software</h2>
        <Button size="sm" variant="outline" onClick={reload}>Refresh</Button>
      </div>
      {error ? (
        <p role="alert" className="text-xs text-red-700">{error}</p>
      ) : !data ? (
        <p role="status" className="text-xs text-slate-500">Loading…</p>
      ) : (
        <ul className="divide-y divide-slate-100 rounded-md border border-slate-200">
          {data.map(s => (
            <li key={s.name} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-xs">
              <span className="w-16 font-semibold text-slate-900">{s.name}</span>
              <Badge tone={state(s).tone}>{state(s).text}</Badge>
              <span className="min-w-0 flex-1 break-all text-slate-600">{s.version}</span>
              {s.installed && (s.name === 'Docker' || s.name === 'Podman') && (
                <span className="basis-full break-all text-slate-600">Compose: {s.compose || 'not available'}</span>
              )}
              {s.service && <span className="basis-full text-slate-500">{s.name === 'Podman' ? 'Restart at boot' : 'Service'}: {s.service}</span>}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
