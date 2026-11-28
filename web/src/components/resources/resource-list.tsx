import { useState } from 'react'
import { useLocation } from 'wouter'
import { useApp } from '../../lib/app-context'
import { environments, type Resource, type Status } from '../../lib/roost-desk-data'
import { Button } from '../ui/button'
import { focusRing } from '../ui/focus'
import { ResourceRow, type ResourceAction } from './resource-row'

export function ResourceList({ include = () => true }: { include?: (r: Resource) => boolean }) {
  const { resources, loading, loadError, environment, setEnvironment, run, requestDeploy } = useApp()
  const [, navigate] = useLocation()
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState<'all' | Status>('all')
  const visible = resources.filter(r =>
    r.environment === environment &&
    include(r) &&
    (status === 'all' || r.status === status) &&
    `${r.name} ${r.domain} ${r.source}`.toLowerCase().includes(search.toLowerCase()),
  )

  return (
    <>
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <div className="flex rounded-md border border-slate-200 bg-white p-0.5">
          {environments.map(env => (
            <Button key={env} size="md" variant={environment === env ? 'primary' : 'ghost'} aria-pressed={environment === env}
              onClick={() => setEnvironment(env)} className="min-h-11 px-3 text-xs md:min-h-8">
              {env}
            </Button>
          ))}
        </div>
        <input
          aria-label="Filter services or domains"
          placeholder="Filter services or domains…"
          value={search}
          onChange={e => setSearch(e.target.value)}
          className={`min-h-11 min-w-40 flex-1 rounded-md border border-slate-200 bg-white px-3 text-xs md:min-h-8 ${focusRing}`}
        />
        <select aria-label="Filter by status" value={status} onChange={e => setStatus(e.target.value as 'all' | Status)}
          className={`shrink-0 min-h-11 rounded-md border border-slate-200 bg-white px-2 text-xs md:min-h-8 ${focusRing}`}>
          <option value="all">All statuses</option>
          <option value="running">Running</option>
          <option value="building">Building</option>
          <option value="stopped">Stopped</option>
          <option value="failed">Failed</option>
        </select>
      </div>

      {loadError ? (
        <p role="alert" className="py-10 text-center text-red-700">Services unavailable: {loadError}</p>
      ) : loading ? (
        <p role="status" className="py-10 text-center text-slate-500">Loading…</p>
      ) : visible.length === 0 ? (
        <p className="py-10 text-center text-slate-500">No resources match the filters.</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {visible.map(r => (
            <ResourceRow
              key={r.id}
              resource={r}
              onOpen={() => navigate(`/services/${r.id}`)}
              onDeploy={() => requestDeploy(r)}
              onAction={(a: ResourceAction) => run(r, a)}
            />
          ))}
        </ul>
      )}
    </>
  )
}
