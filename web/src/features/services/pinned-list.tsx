import { useEffect, useRef, useState } from 'react'
import type { Resource } from '@/types/resource'
import { Link, useLocation } from 'wouter'
import { TriangleAlert } from 'lucide-react'
import { useApp } from '@/lib/app-context'
import { useSession } from '@/lib/auth'
import { focusRing } from '@/components/ui/focus'
import { ResourceRow } from './resource-row'
import { ProjectSection } from './project-section'
import { readClosed, writeClosed } from './closed-projects'

const link = `inline-flex min-h-11 items-center rounded font-medium text-indigo-700 underline md:min-h-8 ${focusRing}`
const box = `flex flex-col items-center gap-1 rounded-lg border border-dashed border-slate-300 px-4 py-10 text-center ${focusRing}`

// what the current user pinned, in pin order: projects first, then single services
export function PinnedList() {
  const { resources, projects, loading, loadError, run, requestDeploy, pin, pinProject, setMain } = useApp()
  const [, navigate] = useLocation()
  const admin = useSession()?.role === 'admin'
  const [message, setMessage] = useState('')
  const area = useRef<HTMLDivElement>(null)
  const [closed, setClosed] = useState(readClosed)
  // position of the pin button whose item is leaving the page
  const removed = useRef<number | null>(null)
  const byPin = <T extends { pinned?: number }>(list: T[]) => list.filter(x => x.pinned).sort((a, b) => a.pinned! - b.pinned!)
  const folders = byPin(projects)
  const inFolder = new Set(folders.map(p => p.id))
  // a service of a pinned project is shown there only
  const loose = byPin(resources).filter(r => !inFolder.has(r.projectId ?? 0))
  const failed = resources.filter(r => !r.pinned && !inFolder.has(r.projectId ?? 0) && r.status === 'failed').length
  const empty = folders.length === 0 && loose.length === 0

  // pin buttons that can be focused: not the ones of a closed project
  const pinButtons = () => [...area.current!.querySelectorAll<HTMLElement>('[aria-pressed]')].filter(b => !b.closest('[hidden]'))
  const leaving = (name: string) => {
    removed.current = pinButtons().indexOf(document.activeElement as HTMLElement)
    setMessage(`${name} removed from the dashboard`)
  }

  // focus goes to the next pin, or to the empty state
  useEffect(() => {
    if (removed.current === null) return
    const pins = pinButtons()
    const target = pins[Math.min(Math.max(removed.current, 0), pins.length - 1)] ?? area.current!.querySelector<HTMLElement>('[tabindex]')
    removed.current = null
    target?.focus()
  }, [folders.length, loose.length])

  const toggle = (id: number) => {
    const next = closed.includes(id) ? closed.filter(x => x !== id) : [...closed, id]
    setClosed(next)
    writeClosed(next)
  }

  const rows = (list: Resource[], label: string, grouped: boolean) => (
    <div className="@container">
      <ul aria-label={label} className="divide-y divide-slate-100 rounded-lg border border-slate-200 bg-white">
        {list.map(r => (
          <ResourceRow
            key={r.id}
            resource={r}
            grouped={grouped}
            onOpen={() => navigate(`/services/${r.id}`)}
            onDeploy={() => requestDeploy(r)}
            onAction={a => run(r, a)}
            onMain={c => setMain(r, c)}
            onPin={on => {
              // inside a pinned project the row stays
              if (!grouped) leaving(r.name)
              pin(r, on)
            }}
          />
        ))}
      </ul>
    </div>
  )

  return (
    <div ref={area}>
      <p role="status" className="sr-only">{message}</p>
      {loadError ? (
        <p role="alert" className="py-10 text-center text-red-700">Services unavailable: {loadError}</p>
      ) : loading ? (
        <p className="py-10 text-center text-slate-500">Loading…</p>
      ) : (<>
        {failed > 0 && (
          <p className="mb-3 flex flex-wrap items-center gap-x-2 rounded-md bg-red-50 px-3 text-xs text-red-700">
            <TriangleAlert size={14} aria-hidden="true" className="shrink-0" />
            {failed} unpinned {failed === 1 ? 'service' : 'services'} failed
            <Link href="/services?status=failed" className={`${link} text-red-700`}>View</Link>
          </p>
        )}
        {!empty ? (
          <div className="flex flex-col gap-4">
            {folders.map(p => {
              const services = resources.filter(r => r.projectId === p.id)
              return (
                <ProjectSection key={p.id} project={p} services={services}
                  open={!closed.includes(p.id)} onToggle={() => toggle(p.id)}
                  onPin={on => { leaving(`Category ${p.name}`); pinProject(p, on) }}>
                  {rows(services, `Services of ${p.name}`, true)}
                </ProjectSection>
              )
            })}
            {loose.length > 0 && rows(loose, 'Pinned services', false)}
          </div>
        ) : resources.length === 0 ? (
          <div className={box} tabIndex={-1}>
            <p className="text-slate-600">No services yet.</p>
            {admin && <Link href="/services/new" className={link}>Create the first one</Link>}
          </div>
        ) : (
          <div className={box} tabIndex={-1}>
            <p className="text-slate-600">Nothing pinned yet. Pin services or categories to see them here.</p>
            <Link href="/services" className={link}>Go to Services</Link>
          </div>
        )}
      </>)}
    </div>
  )
}
