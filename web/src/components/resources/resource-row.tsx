import { useId, useState } from 'react'
import { ChevronDown, Play, RotateCw, Square } from 'lucide-react'
import type { Resource, SourceType, Status } from '../../lib/roost-desk-data'
import { useSession } from '../../lib/auth'
import type { Tone } from '../ui/badge'
import { Button } from '../ui/button'

export type ResourceAction = 'start' | 'stop' | 'restart'

export const statusLabel: Record<Status, string> = { running: 'Running', building: 'Working', stopped: 'Stopped', failed: 'Failed' }
export const statusTone: Record<Status, Tone> = { running: 'success', building: 'warning', stopped: 'neutral', failed: 'danger' }
const dot: Record<Status, string> = { running: 'bg-green-600', building: 'bg-amber-600', stopped: 'bg-slate-400', failed: 'bg-red-600' }
export const sourceLabel: Record<SourceType, string> = { git: 'Git', image: 'Image', compose: 'Compose', template: 'Template', static: 'Static' }

type Props = {
  resource: Resource
  onOpen: () => void
  onDeploy: () => void
  onAction: (a: ResourceAction) => void
}

// compact row (48px): name link, domain, status, main action. The chevron opens key fields.
export function ResourceRow({ resource: r, onOpen, onDeploy, onAction }: Props) {
  const [open, setOpen] = useState(false)
  const detailsId = useId()
  const source: SourceType = r.sourceType ?? (r.kind === 'app' ? 'git' : 'image')
  // actions are for administrators: the server enforces it
  const admin = useSession()?.role === 'admin'
  const canDeploy = admin && r.status !== 'building' && r.kind === 'app' && source !== 'template' && source !== 'static'
  const stopped = r.status === 'stopped'

  return (
    <li className="rounded-lg border border-slate-200 bg-white">
      <div className="flex h-12 items-center gap-3 px-3">
        <a
          href={`/services/${r.id}`}
          onClick={e => { e.preventDefault(); onOpen() }}
          className="min-w-0 flex-1 truncate font-medium text-slate-900 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 sm:w-40 sm:flex-none"
        >
          {r.name}
        </a>
        <span className="hidden min-w-0 flex-1 truncate text-sm text-slate-500 sm:block">{r.domain}</span>
        <span className="inline-flex shrink-0 items-center gap-1.5 text-sm text-slate-700">
          <span aria-hidden="true" className={`size-2 rounded-full ${dot[r.status]}`} />
          <span className="sr-only sm:not-sr-only">{statusLabel[r.status]}</span>
        </span>
        {canDeploy ? (
          <Button variant="primary" size="md" className="shrink-0 px-3 sm:px-2.5" onClick={onDeploy} aria-label={`Deploy ${r.name}`}>
            Deploy
          </Button>
        ) : (
          <Button variant="outline" size="md" className="shrink-0 px-3 sm:px-2.5" onClick={onOpen} aria-label={`Manage ${r.name}`}>
            Manage
          </Button>
        )}
        <button
          type="button"
          aria-expanded={open}
          aria-controls={detailsId}
          aria-label={`${open ? 'Close' : 'Details of'} ${r.name}`}
          onClick={() => setOpen(v => !v)}
          className="flex size-11 shrink-0 items-center justify-center rounded-md text-slate-500 hover:bg-slate-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 sm:size-8"
        >
          <ChevronDown size={16} aria-hidden="true" className={`transition-transform motion-reduce:transition-none ${open ? 'rotate-180' : ''}`} />
        </button>
      </div>

      {open && (
        <div id={detailsId} className="grid gap-x-6 gap-y-1 border-t border-slate-200 px-3 py-2 text-sm sm:grid-cols-3">
          <p className="sm:hidden"><span className="text-slate-500">Domain: </span>{r.domain}</p>
          <p><span className="text-slate-500">Source: </span>{sourceLabel[source]} · {r.source}</p>
          <p><span className="text-slate-500">Project: </span>{r.project}</p>
          {admin && <div className="flex items-center gap-1 sm:col-span-3">
            {stopped
              ? <Button variant="outline" aria-label={`Start ${r.name}`} title="Start" onClick={() => onAction('start')}><Play size={14} /></Button>
              : <Button variant="outline" aria-label={`Stop ${r.name}`} title="Stop" onClick={() => onAction('stop')}><Square size={14} /></Button>}
            <Button variant="outline" aria-label={`Restart ${r.name}`} title="Restart" onClick={() => onAction('restart')}><RotateCw size={14} /></Button>
          </div>}
        </div>
      )}
    </li>
  )
}
