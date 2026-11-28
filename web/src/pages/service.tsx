import { useRef, useState, type KeyboardEvent } from 'react'
import { Link, useLocation } from 'wouter'
import { useApp } from '../lib/app-context'
import { ArrowLeft } from 'lucide-react'
import { certificates, type Deploy, type Resource, type SourceType } from '../lib/roost-desk-data'
import { Badge } from '../components/ui/badge'
import { Button } from '../components/ui/button'
import { DeployHistory } from '../components/resources/deploy-history'
import { sourceLabel, statusLabel, type ResourceAction } from '../components/resources/resource-row'

type Tab = 'overview' | 'deploy' | 'log' | 'domains' | 'settings'
const tabName: Record<Tab, string> = { overview: 'Overview', deploy: 'Deploy', log: 'Logs', domains: 'Domains', settings: 'Settings' }

type Props = {
  resource: Resource
  deploys: Deploy[]
  onBack: () => void
  onDeploy: () => void
  onRollback: (d: Deploy) => void
  onAction: (a: ResourceAction) => void
}

export default function Service({ params }: { params: { id: string } }) {
  const { resources, deploys, run, requestDeploy, requestRollback } = useApp()
  const [, navigate] = useLocation()
  const r = resources.find(x => x.id === params.id)
  if (!r) return <p className="text-slate-500">Service not found. <Link href="/services" className="text-indigo-600 underline">Back to list</Link></p>

  return (
    <ServiceDetail
      key={r.id}
      resource={r}
      deploys={deploys[r.id] ?? []}
      onBack={() => navigate('/services')}
      onDeploy={() => requestDeploy(r)}
      onRollback={d => requestRollback(r, d)}
      onAction={a => run(r, a)}
    />
  )
}

// dedicated service page: header, breadcrumb, tabs (APG tabs with arrows, Home, End)
function ServiceDetail({ resource: r, deploys, onBack, onDeploy, onRollback, onAction }: Props) {
  const source: SourceType = r.sourceType ?? (r.kind === 'app' ? 'git' : 'image')
  const isDeployable = r.kind === 'app' && (source === 'git' || source === 'image')
  const tabs: Tab[] = isDeployable
    ? ['overview', 'deploy', 'log', 'domains', 'settings']
    : r.kind === 'app' ? ['overview', 'log', 'domains', 'settings'] : ['overview', 'log', 'settings']
  const [tab, setTab] = useState<Tab>('overview')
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
      <nav aria-label="Breadcrumb" className="flex items-center gap-2 text-sm text-slate-500">
        <Button variant="ghost" size="md" className="px-2 text-sm" onClick={onBack}>
          <ArrowLeft size={14} aria-hidden="true" /> Services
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
          <Button variant="primary" size="md" className="px-4" onClick={onDeploy} aria-label={`Deploy ${r.name}`}>Deploy</Button>
        )}
      </header>

      <div role="tablist" aria-label="Service sections" onKeyDown={onKey} className="flex gap-1 overflow-x-auto border-b border-slate-200">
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
        {tab === 'overview' && (
          <dl className="grid gap-x-8 gap-y-3 rounded-lg border border-slate-200 bg-white p-4 text-sm sm:grid-cols-2">
            <div><dt className="text-slate-500">Source</dt><dd className="text-slate-900">{sourceLabel[source]} · {r.source}</dd></div>
            <div><dt className="text-slate-500">Domain</dt><dd className="text-slate-900">{r.domain}</dd></div>
            <div><dt className="text-slate-500">Port</dt><dd className="tabular-nums text-slate-900">{r.port}</dd></div>
            <div><dt className="text-slate-500">Resources</dt><dd className="tabular-nums text-slate-900">{r.ram} · CPU {r.cpu}</dd></div>
            {source === 'template' && (
              <div><dt className="text-slate-500">Updates</dt><dd><Badge tone="warning">Update available</Badge></dd></div>
            )}
            {live && isDeployable && (
              <div><dt className="text-slate-500">Last deploy</dt><dd className="text-slate-900"><code className="font-mono">{live.commit}</code> · {live.branch} · {live.ago}</dd></div>
            )}
          </dl>
        )}
        {tab === 'deploy' && (
          <div className="rounded-lg border border-slate-200 bg-white px-4 py-2">
            <DeployHistory deploys={deploys} onRollback={onRollback} />
          </div>
        )}
        {tab === 'log' && (
          <p className="rounded-lg border border-slate-200 bg-white p-4 text-sm text-slate-600">Build and runtime logs are not wired up in this demo yet.</p>
        )}
        {tab === 'domains' && (
          <div className="rounded-lg border border-slate-200 bg-white p-4 text-sm">
            <p className="font-medium text-slate-900">{r.domain}</p>
            <p className="mt-1 text-slate-600">
              {cert ? `Valid certificate · expires in ${cert.days} days` : 'No certificate registered'}
            </p>
          </div>
        )}
        {tab === 'settings' && (
          <div className="flex flex-wrap gap-2 rounded-lg border border-slate-200 bg-white p-4">
            {r.status === 'stopped'
              ? <Button variant="outline" size="md" onClick={() => onAction('start')}>Start</Button>
              : <Button variant="outline" size="md" onClick={() => onAction('stop')}>Stop</Button>}
            <Button variant="outline" size="md" onClick={() => onAction('restart')}>Restart</Button>
          </div>
        )}
      </div>
    </div>
  )
}
