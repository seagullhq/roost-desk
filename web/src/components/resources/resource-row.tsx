import { useId, useState } from 'react'
import { ChevronDown, Play, RotateCw, Square } from 'lucide-react'
import type { Deploy, Resource, SourceType, Status } from '../../lib/roost-desk-data'
import { Button } from '../ui/button'

export type ResourceAction = 'start' | 'stop' | 'restart'

export const statusLabel: Record<Status, string> = { running: 'In esecuzione', building: 'In build', stopped: 'Fermo' }
const dot: Record<Status, string> = { running: 'bg-green-600', building: 'bg-amber-600', stopped: 'bg-slate-400' }
export const sourceLabel: Record<SourceType, string> = { git: 'Git', image: 'Immagine', template: 'Template', static: 'Statico' }

type Props = {
  resource: Resource
  deploys: Deploy[]
  onOpen: () => void
  onDeploy: () => void
  onAction: (a: ResourceAction) => void
}

// riga compatta (48px): nome-link, dominio, stato, azione principale. Il chevron apre i campi chiave.
export function ResourceRow({ resource: r, deploys, onOpen, onDeploy, onAction }: Props) {
  const [open, setOpen] = useState(false)
  const detailsId = useId()
  const source: SourceType = r.sourceType ?? (r.kind === 'app' ? 'git' : 'image')
  const canDeploy = r.kind === 'app' && (source === 'git' || source === 'image')
  const live = deploys.find(d => d.status === 'live') ?? deploys[0]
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
          <Button variant="primary" size="md" className="shrink-0 px-3 sm:px-2.5" onClick={onDeploy} aria-label={`Deploy di ${r.name}`}>
            Deploy
          </Button>
        ) : (
          <Button variant="outline" size="md" className="shrink-0 px-3 sm:px-2.5" onClick={onOpen} aria-label={`Gestisci ${r.name}`}>
            Gestisci
          </Button>
        )}
        <button
          type="button"
          aria-expanded={open}
          aria-controls={detailsId}
          aria-label={`${open ? 'Chiudi' : 'Dettagli di'} ${r.name}`}
          onClick={() => setOpen(v => !v)}
          className="flex size-11 shrink-0 items-center justify-center rounded-md text-slate-500 hover:bg-slate-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 sm:size-8"
        >
          <ChevronDown size={16} aria-hidden="true" className={`transition-transform motion-reduce:transition-none ${open ? 'rotate-180' : ''}`} />
        </button>
      </div>

      {open && (
        <div id={detailsId} className="grid gap-x-6 gap-y-1 border-t border-slate-200 px-3 py-2 text-sm sm:grid-cols-3">
          <p className="sm:hidden"><span className="text-slate-500">Dominio: </span>{r.domain}</p>
          <p><span className="text-slate-500">Sorgente: </span>{sourceLabel[source]} · {r.source}</p>
          <p><span className="text-slate-500">Risorse: </span>{r.ram} · CPU {r.cpu}</p>
          <p><span className="text-slate-500">Ultimo deploy: </span>{live && r.kind === 'app' && source !== 'template' ? `${live.commit} · ${live.ago}` : 'non applicabile'}</p>
          <div className="flex items-center gap-1 sm:col-span-3">
            {stopped
              ? <Button variant="outline" aria-label={`Avvia ${r.name}`} title="Avvia" onClick={() => onAction('start')}><Play size={14} /></Button>
              : <Button variant="outline" aria-label={`Ferma ${r.name}`} title="Ferma" onClick={() => onAction('stop')}><Square size={14} /></Button>}
            <Button variant="outline" aria-label={`Riavvia ${r.name}`} title="Riavvia" onClick={() => onAction('restart')}><RotateCw size={14} /></Button>
          </div>
        </div>
      )}
    </li>
  )
}
