import { useRef, useState, type KeyboardEvent } from 'react'
import { ArrowLeft } from 'lucide-react'
import { certificates, type Deploy, type Resource, type SourceType } from '../../lib/roost-desk-data'
import { Badge } from '../ui/badge'
import { Button } from '../ui/button'
import { DeployHistory } from './deploy-history'
import { sourceLabel, statusLabel, type ResourceAction } from './resource-row'

type Tab = 'panoramica' | 'deploy' | 'log' | 'domini' | 'impostazioni'
const tabName: Record<Tab, string> = { panoramica: 'Panoramica', deploy: 'Deploy', log: 'Log', domini: 'Domini', impostazioni: 'Impostazioni' }

type Props = {
  resource: Resource
  deploys: Deploy[]
  onBack: () => void
  onDeploy: () => void
  onRollback: (d: Deploy) => void
  onAction: (a: ResourceAction) => void
}

// pagina dedicata del servizio: intestazione, percorso, schede (APG tabs con frecce, Home, End)
export function ServicePage({ resource: r, deploys, onBack, onDeploy, onRollback, onAction }: Props) {
  const source: SourceType = r.sourceType ?? (r.kind === 'app' ? 'git' : 'image')
  const isDeployable = r.kind === 'app' && (source === 'git' || source === 'image')
  const tabs: Tab[] = isDeployable
    ? ['panoramica', 'deploy', 'log', 'domini', 'impostazioni']
    : r.kind === 'app' ? ['panoramica', 'log', 'domini', 'impostazioni'] : ['panoramica', 'log', 'impostazioni']
  const [tab, setTab] = useState<Tab>('panoramica')
  const refs = useRef<Record<string, HTMLButtonElement | null>>({})
  const live = deploys.find(d => d.status === 'live') ?? deploys[0]
  const cert = certificates.find(c => c.domain === r.domain)

  const onKey = (e: KeyboardEvent) => {
    const i = tabs.indexOf(tab)
    let next = i
    if (e.key === 'ArrowRight') next = (i + 1) % tabs.length
    else if (e.key === 'ArrowLeft') next = (i - 1 + tabs.length) % tabs.length
    else if (e.key === 'Home') next = 0
    else if (e.key === 'End') next = tabs.length - 1
    else return
    e.preventDefault()
    setTab(tabs[next])
    refs.current[tabs[next]]?.focus()
  }

  return (
    <div className="flex flex-col gap-4">
      <nav aria-label="Percorso" className="flex items-center gap-2 text-sm text-slate-500">
        <Button variant="ghost" size="md" className="px-2 text-sm" onClick={onBack}>
          <ArrowLeft size={14} aria-hidden="true" /> Servizi
        </Button>
        <span aria-hidden="true">/</span>
        <span className="truncate text-slate-700" aria-current="page">{r.name}</span>
      </nav>

      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-2xl font-semibold tracking-tight text-slate-900">{r.name}</h1>
            <Badge tone={r.status === 'stopped' ? 'neutral' : r.status === 'building' ? 'warning' : 'success'}>{statusLabel[r.status]}</Badge>
            <Badge tone="neutral">{sourceLabel[source]}</Badge>
          </div>
          <p className="mt-1 text-sm text-slate-500">{r.domain} · {r.source}</p>
        </div>
        {isDeployable && (
          <Button variant="primary" size="md" className="px-4" onClick={onDeploy} aria-label={`Deploy di ${r.name}`}>Deploy</Button>
        )}
      </header>

      <div role="tablist" aria-label="Sezioni del servizio" onKeyDown={onKey} className="flex gap-1 overflow-x-auto border-b border-slate-200">
        {tabs.map(t => (
          <button
            key={t}
            ref={el => { refs.current[t] = el }}
            id={`tab-${t}`}
            role="tab"
            type="button"
            aria-selected={tab === t}
            aria-controls={`panel-${t}`}
            tabIndex={tab === t ? 0 : -1}
            onClick={() => setTab(t)}
            className={`min-h-11 shrink-0 border-b-2 px-3 text-sm font-medium md:min-h-9 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 ${tab === t ? 'border-indigo-600 text-indigo-700' : 'border-transparent text-slate-600 hover:text-slate-900'}`}
          >
            {tabName[t]}
          </button>
        ))}
      </div>

      <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`} tabIndex={0} className="rounded-lg focus:outline-none focus-visible:outline-2 focus-visible:outline-indigo-600">
        {tab === 'panoramica' && (
          <dl className="grid gap-x-8 gap-y-3 rounded-lg border border-slate-200 bg-white p-4 text-sm sm:grid-cols-2">
            <div><dt className="text-slate-500">Sorgente</dt><dd className="text-slate-900">{sourceLabel[source]} · {r.source}</dd></div>
            <div><dt className="text-slate-500">Dominio</dt><dd className="text-slate-900">{r.domain}</dd></div>
            <div><dt className="text-slate-500">Porta</dt><dd className="tabular-nums text-slate-900">{r.port}</dd></div>
            <div><dt className="text-slate-500">Risorse</dt><dd className="tabular-nums text-slate-900">{r.ram} · CPU {r.cpu}</dd></div>
            {source === 'template' && (
              <div><dt className="text-slate-500">Aggiornamenti</dt><dd><Badge tone="warning">Aggiornamento disponibile</Badge></dd></div>
            )}
            {live && isDeployable && (
              <div><dt className="text-slate-500">Ultimo deploy</dt><dd className="text-slate-900"><code className="font-mono">{live.commit}</code> · {live.branch} · {live.ago}</dd></div>
            )}
          </dl>
        )}
        {tab === 'deploy' && (
          <div className="rounded-lg border border-slate-200 bg-white px-4 py-2">
            <DeployHistory deploys={deploys} onRollback={onRollback} />
          </div>
        )}
        {tab === 'log' && (
          <p className="rounded-lg border border-slate-200 bg-white p-4 text-sm text-slate-600">Log di build e di runtime non sono ancora collegati in questa demo.</p>
        )}
        {tab === 'domini' && (
          <div className="rounded-lg border border-slate-200 bg-white p-4 text-sm">
            <p className="font-medium text-slate-900">{r.domain}</p>
            <p className="mt-1 text-slate-600">
              {cert ? `Certificato valido · scade tra ${cert.days} giorni` : 'Nessun certificato registrato'}
            </p>
          </div>
        )}
        {tab === 'impostazioni' && (
          <div className="flex flex-wrap gap-2 rounded-lg border border-slate-200 bg-white p-4">
            {r.status === 'stopped'
              ? <Button variant="outline" size="md" onClick={() => onAction('start')}>Avvia</Button>
              : <Button variant="outline" size="md" onClick={() => onAction('stop')}>Ferma</Button>}
            <Button variant="outline" size="md" onClick={() => onAction('restart')}>Riavvia</Button>
          </div>
        )}
      </div>
    </div>
  )
}
