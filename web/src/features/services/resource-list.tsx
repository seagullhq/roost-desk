import { useState, type ReactNode } from 'react'
import { Link, useLocation, useSearch } from 'wouter'
import { FolderPlus } from 'lucide-react'
import { useApp } from '@/lib/app-context'
import { useSession } from '@/lib/auth'
import type { Project, Resource, ResourceAction, Status } from '@/types/resource'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'
import { ProjectDialog, type ProjectChange } from './project-dialog'
import { ProjectSection } from './project-section'
import { ResourceRow } from './resource-row'
import { readClosed, writeClosed } from './closed-projects'

type Props = {
  include?: (r: Resource) => boolean
  // buttons of the page, at the end of the toolbar
  actions?: ReactNode
}

export function ResourceList({ include, actions }: Props) {
  const { resources, projects, reload, loading, loadError, run, requestDeploy, pin, pinProject, setMain } = useApp()
  const [, navigate] = useLocation()
  const admin = useSession()?.role === 'admin'
  const [search, setSearch] = useState('')
  // the dashboard links here with ?status=failed
  const linked = new URLSearchParams(useSearch()).get('status')
  const [status, setStatus] = useState<'all' | Status>(linked === 'failed' ? linked : 'all')
  const [change, setChange] = useState<ProjectChange | null>(null)
  const [message, setMessage] = useState('')
  const [closed, setClosed] = useState(readClosed)
  const all = include ? resources.filter(include) : resources
  const query = search.trim().toLowerCase()
  const visible = all.filter(r =>
    (status === 'all' || r.status === status) &&
    `${r.name} ${r.domain} ${r.source} ${r.project}`.toLowerCase().includes(query),
  )
  const filtered = query !== '' || status !== 'all'
  // an empty project is shown only in the complete, unfiltered list
  const showEmpty = !include && !filtered
  const toggle = (id: number) => {
    const next = closed.includes(id) ? closed.filter(x => x !== id) : [...closed, id]
    setClosed(next)
    writeClosed(next)
  }

  const rows = (list: Resource[], label: string) => (
    // the rows follow the width of this box, which is narrower beside the dashboard panel
    <div className="@container">
      <ul aria-label={label} className="divide-y divide-slate-100 rounded-lg border border-slate-200 bg-white">
        {list.map(r => (
          <ResourceRow
            key={r.id}
            resource={r}
            grouped={projects.length > 0}
            onOpen={() => navigate(`/services/${r.id}`)}
            onDeploy={() => requestDeploy(r)}
            onAction={(a: ResourceAction) => run(r, a)}
            onPin={on => pin(r, on)}
            onMain={c => setMain(r, c)}
            onMove={() => setChange({ kind: 'move', service: r })}
          />
        ))}
      </ul>
    </div>
  )

  // projects in the order of the server; services of an unknown one are never hidden
  const known = new Set(projects.map(p => p.id))
  const groups: { project: Project | null; services: Resource[] }[] = [
    ...projects.map(p => ({ project: p, services: visible.filter(r => r.projectId === p.id) })),
    { project: null, services: visible.filter(r => !known.has(r.projectId ?? 0)) },
  ].filter(g => g.services.length > 0 || (showEmpty && g.project !== null))

  return (
    <>
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <input
          aria-label="Filter services or domains"
          placeholder="Filter by name, domain or category…"
          value={search}
          onChange={e => setSearch(e.target.value)}
          className={`min-h-11 min-w-40 flex-1 rounded-md border border-slate-200 bg-white px-3 text-base md:min-h-8 md:text-xs ${focusRing}`}
        />
        <select aria-label="Filter by status" value={status} onChange={e => setStatus(e.target.value as 'all' | Status)}
          className={`shrink-0 min-h-11 rounded-md border border-slate-200 bg-white px-2 text-base md:min-h-8 md:text-xs ${focusRing}`}>
          <option value="all">All statuses</option>
          <option value="running">Running</option>
          <option value="building">Working</option>
          <option value="stopped">Stopped</option>
          <option value="failed">Failed</option>
        </select>
        {admin && (
          <Button size="md" variant="outline" onClick={() => setChange({ kind: 'create' })}>
            <FolderPlus size={14} aria-hidden="true" /> New category
          </Button>
        )}
        {actions}
      </div>

      {/* always mounted: results of a filter or of a change are announced */}
      <p role="status" className="sr-only">{message || (!loading && !loadError ? `${visible.length} of ${all.length} services shown` : '')}</p>

      {loadError ? (
        <p role="alert" className="py-10 text-center text-red-700">Services unavailable: {loadError}</p>
      ) : loading ? (
        <p className="py-10 text-center text-slate-500">Loading…</p>
      ) : visible.length === 0 && groups.length === 0 ? (
        <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-slate-300 px-4 py-10 text-center">
          {all.length === 0 ? (<>
            <p className="text-slate-600">No services yet.</p>
            {admin && <Link href="/services/new" className={`inline-flex min-h-11 items-center rounded font-medium text-indigo-700 underline md:min-h-8 ${focusRing}`}>Create the first one</Link>}
          </>) : (<>
            <p className="text-slate-600">No services match the filters.</p>
            <Button size="md" variant="outline" onClick={() => { setSearch(''); setStatus('all') }}>Clear filters</Button>
          </>)}
        </div>
      ) : projects.length === 0 ? (
        rows(visible, 'Services')
      ) : (
        <div className="flex flex-col gap-4">
          {groups.map(({ project, services }) => {
            const id = project?.id ?? 0
            return (
              <ProjectSection key={id} project={project} services={services}
                // while filtering, matches are always visible
                open={filtered || !closed.includes(id)} onToggle={() => toggle(id)}
                onPin={project ? on => pinProject(project, on) : undefined}
                onRename={admin && project ? () => setChange({ kind: 'rename', project }) : undefined}
                onDelete={admin && project ? () => setChange({ kind: 'delete', project, services: resources.filter(r => r.projectId === id).length }) : undefined}>
                {rows(services, `Services of ${project?.name ?? 'Uncategorized'}`)}
              </ProjectSection>
            )
          })}
        </div>
      )}

      {change && (
        <ProjectDialog change={change} projects={projects} onClose={() => setChange(null)}
          onDone={text => { setChange(null); setMessage(text); reload() }} />
      )}
    </>
  )
}
