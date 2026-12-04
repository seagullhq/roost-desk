import { useState, type ReactNode } from 'react'
import { Link, useLocation } from 'wouter'
import { ArrowLeft } from 'lucide-react'
import { useApp } from '@/lib/app-context'
import { useSession } from '@/lib/auth'
import { useDomainHref } from '@/lib/certified'
import { useApi } from '@/lib/use-api'
import type { Resource } from '@/types/resource'
import type { ServiceDetail } from '@/features/services/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { inputClass } from '@/components/ui/field'
import { Shell } from '@/features/terminal/shell'
import { Uploads } from '@/features/services/uploads'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { hasFiles, serviceFilesHref } from '@/features/services/has-files'
import { sourceLabel, statusLabel, statusTone } from '@/features/services/resource-row'

const card = 'rounded-lg border border-slate-200 bg-white p-4 text-sm'

export default function Service({ params }: { params: { id: string } }) {
  const { resources, loading } = useApp()
  const r = resources.find(x => x.id === params.id)
  if (!r) {
    if (loading) return <p role="status" className="text-slate-500">Loading…</p>
    return <p className="text-slate-500">Service not found. <Link href="/services" className="text-indigo-600 underline">Back to list</Link></p>
  }
  return <Detail key={r.id} resource={r} />
}

function Detail({ resource: r }: { resource: Resource }) {
  const { run, remove, requestDeploy } = useApp()
  const [, navigate] = useLocation()
  const admin = useSession()?.role === 'admin'
  const [deleting, setDeleting] = useState(false)
  const busy = r.status === 'building'

  return (
    <div className="flex flex-col gap-4">
      <nav aria-label="Breadcrumb" className="flex items-center gap-2 text-sm text-slate-500">
        <Button variant="ghost" size="md" className="px-2 text-sm" onClick={() => navigate('/services')}>
          <ArrowLeft size={14} aria-hidden="true" /> Services
        </Button>
        <span aria-hidden="true">/</span>
        <span className="truncate text-slate-700" aria-current="page">{r.name}</span>
      </nav>

      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-2xl font-semibold tracking-tight text-slate-900">{r.name}</h1>
            <Badge tone={statusTone[r.status]}>{statusLabel[r.status]}</Badge>
            {r.sourceType && <Badge tone="neutral">{sourceLabel[r.sourceType]}</Badge>}
          </div>
          <p className="mt-1 text-sm break-all text-slate-500">{r.domain} · {r.source}</p>
        </div>
        {admin && (
          <div className="flex flex-wrap gap-2">
            <Button variant="primary" size="md" disabled={busy} onClick={() => requestDeploy(r)}>Redeploy</Button>
            <Button variant="outline" size="md" disabled={busy} onClick={() => navigate(`/services/${r.id}/edit`)}>Edit</Button>
            {hasFiles(r) && <Button variant="outline" size="md" onClick={() => navigate(serviceFilesHref(r))}>Files</Button>}
            {r.status === 'running'
              ? <Button variant="outline" size="md" onClick={() => run(r, 'stop')}>Stop</Button>
              : <Button variant="outline" size="md" disabled={busy} onClick={() => run(r, 'start')}>Start</Button>}
            <Button variant="outline" size="md" disabled={busy} onClick={() => run(r, 'restart')}>Restart</Button>
            <Button variant="outline" size="md" disabled={busy} className="text-red-700" onClick={() => setDeleting(true)}>Delete</Button>
          </div>
        )}
      </header>

      {admin
        ? <Info id={r.id} busy={busy} />
        : <p className={`${card} text-slate-600`}>Configuration, logs and actions are visible to administrators only.</p>}

      {/* outside Info: a failed refresh of the details must not close the shell */}
      {admin && <Shell service={r} />}

      <ConfirmDialog
        open={deleting}
        title={`Delete ${r.name}?`}
        description="The containers and their volumes are removed: all the data of this service is lost. This can't be undone."
        confirmLabel="Delete service and data"
        onCancel={() => setDeleting(false)}
        onConfirm={() => {
          setDeleting(false)
          remove(r).then(ok => { if (ok) navigate('/services') })
        }}
      />
    </div>
  )
}

function Info({ id, busy }: { id: string; busy: boolean }) {
  const href = useDomainHref()
  const { data, error } = useApi<ServiceDetail>(`/api/services/${encodeURIComponent(id)}`, 3000)
  if (error) return <p role="alert" className="text-xs text-red-700">{error}</p>
  if (!data) return <p role="status" className="text-xs text-slate-500">Loading…</p>
  const secrets = Object.entries(data.secrets ?? {})

  return (
    <>
      {data.error && <p role="alert" className={`${card} border-red-300 text-red-700`}>Last operation failed: {data.error}</p>}
      <dl className={`${card} grid gap-x-8 gap-y-3 sm:grid-cols-2`}>
        <Value label="Name for other containers">{data.host}</Value>
        <Value label="Port in the container">{data.port || '—'}</Value>
        {data.canChooseMain && <MainChoice resource={data} />}
        <Value label="Category">{data.project || 'Uncategorized'}</Value>
        <Value label="Address">
          {data.domain ? <a href={href(data.domain)} target="_blank" rel="noreferrer" className="text-indigo-700 underline">{data.domain}</a> : 'Internal only'}
        </Value>
      </dl>
      {secrets.length > 0 && (
        <details className={card}>
          <summary className="cursor-pointer font-medium text-slate-700">Passwords</summary>
          <dl className="mt-2 grid gap-2">
            {secrets.map(([name, value]) => <Value key={name} label={name}><code className="break-all">{value}</code></Value>)}
          </dl>
        </details>
      )}
      {(data.type === 'compose' || (data.type === 'git' && data.build === 'compose')) && <Uploads id={id} busy={busy} />}
      {data.compose && <Output title="Compose file" text={data.compose} />}
      <Output title="Last operation" text={data.deployLog || 'No output.'} />
      <Output title="Container logs" text={data.logs || 'Available while the service is running.'} />
    </>
  )
}

// the row of the service stands for this container; the others are its sub-services
function MainChoice({ resource: s }: { resource: ServiceDetail }) {
  const { resources, setMain } = useApp()
  const r = resources.find(x => x.id === s.id)
  const names = [...new Set([s.main, ...(s.containers ?? []).map(c => c.name), s.mainChosen].filter((n): n is string => Boolean(n)))].sort()
  const automatic = s.mainChosen ? 'Automatic' : `Automatic: ${s.main || 'none recognised'}`
  return (
    <Value label="Main service">
      <select aria-label="Main service" className={`${inputClass} max-w-xs`} value={s.mainChosen ?? ''} disabled={!r || names.length === 0} onChange={e => setMain(r!, e.target.value)}>
        <option value="">{names.length === 0 ? 'Available after the first deploy' : automatic}</option>
        {names.map(n => <option key={n}>{n}</option>)}
      </select>
    </Value>
  )
}

function Value({ label, children }: { label: string; children: ReactNode }) {
  return <div className="min-w-0"><dt className="text-slate-500">{label}</dt><dd className="break-all text-slate-900">{children}</dd></div>
}

function Output({ title, text }: { title: string; text: string }) {
  return (
    <section aria-label={title} className={card}>
      <h2 className="mb-2 font-medium text-slate-700">{title}</h2>
      <pre tabIndex={0} className="scroll-thin max-h-72 overflow-auto rounded bg-slate-50 p-2 text-xs text-slate-900">{text}</pre>
    </section>
  )
}
