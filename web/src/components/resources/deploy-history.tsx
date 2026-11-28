import type { Deploy, DeployStatus } from '../../lib/roost-desk-data'
import { Badge, type Tone } from '../ui/badge'
import { Button } from '../ui/button'

export const deployTone: Record<DeployStatus, Tone> = { live: 'success', building: 'warning', queued: 'neutral', failed: 'danger', previous: 'neutral' }
export const deployLabel: Record<DeployStatus, string> = { live: 'Live', building: 'In build', queued: 'In coda', failed: 'Fallito', previous: 'Precedente' }

// cronologia dei deploy: rollback solo sulle versioni precedenti (confermato a monte)
export function DeployHistory({ deploys, onRollback }: { deploys: Deploy[]; onRollback: (d: Deploy) => void }) {
  if (deploys.length === 0) return <p className="text-sm text-slate-500">Nessun deploy ancora.</p>
  return (
    <ul className="divide-y divide-slate-100">
      {deploys.map(d => (
        <li key={d.id} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 py-2 text-xs">
          <code className="font-mono text-slate-700">{d.commit}</code>
          <span className="min-w-0 flex-1 truncate text-sm text-slate-900">{d.message}</span>
          <Badge tone={deployTone[d.status]}>{deployLabel[d.status]}</Badge>
          <span className="text-slate-500">{d.branch} · {d.author} · {d.ago}</span>
          {d.status === 'building' && (
            <div role="progressbar" aria-label="Avanzamento build" aria-valuemin={0} aria-valuemax={100} aria-valuenow={d.progress ?? 0} className="h-1.5 w-full rounded-full bg-slate-200">
              <div className="h-full rounded-full bg-indigo-600 transition-[width] duration-300 motion-reduce:transition-none" style={{ width: `${d.progress ?? 0}%` }} />
            </div>
          )}
          {d.status === 'previous' && (
            <Button variant="outline" size="md" className="px-2.5 text-xs" aria-label={`Rollback a ${d.commit}`} onClick={() => onRollback(d)}>Rollback</Button>
          )}
        </li>
      ))}
    </ul>
  )
}
