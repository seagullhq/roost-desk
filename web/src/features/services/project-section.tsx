import { useId, type ReactNode } from 'react'
import { Link } from 'wouter'
import { ChevronDown, Pencil, Pin, Plus, Trash2 } from 'lucide-react'
import type { Project, Resource } from '@/types/resource'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'

type Props = {
  // null: the services without a project
  project: Project | null
  services: Resource[]
  open: boolean
  onToggle: () => void
  // for every user; not offered for the ungrouped services
  onPin?: (pinned: boolean) => void
  // administrators only
  onRename?: () => void
  onDelete?: () => void
  children: ReactNode
}

function summary(services: Resource[]) {
  if (services.length === 0) return 'Empty'
  const failed = services.filter(s => s.status === 'failed').length
  return `${services.length} ${services.length === 1 ? 'service' : 'services'}${failed ? ` · ${failed} failed` : ''}`
}

export function ProjectSection({ project, services, open, onToggle, onPin, onRename, onDelete, children }: Props) {
  const id = useId()
  const name = project?.name ?? 'Uncategorized'

  return (
    <section aria-label={`Category ${name}`} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="min-w-0 flex-1">
          <button type="button" aria-expanded={open} aria-controls={id} onClick={onToggle}
            className={`flex min-h-11 max-w-full items-center gap-2 rounded text-left md:min-h-8 ${focusRing}`}>
            <ChevronDown size={16} aria-hidden="true" className={`shrink-0 text-slate-500 transition-transform motion-reduce:transition-none ${open ? '' : '-rotate-90'}`} />
            <span className="truncate text-sm font-semibold text-slate-900">{name}</span>
            <span className="shrink-0 text-xs font-normal text-slate-500">{summary(services)}</span>
          </button>
        </h2>
        {project && onPin && (
          <Button aria-pressed={Boolean(project.pinned)} aria-label={`Pin category ${name} to dashboard`}
            title={project.pinned ? 'Unpin from dashboard' : 'Pin to dashboard'} onClick={() => onPin(!project.pinned)}>
            <Pin size={14} aria-hidden="true" className={project.pinned ? 'fill-current text-indigo-600' : undefined} />
          </Button>
        )}
        {project && onRename && (<>
          <Link href={`/services/new?project=${encodeURIComponent(project.name)}`} aria-label={`Add a service to ${name}`} title="Add service"
            className={`flex size-11 items-center justify-center rounded-md text-slate-600 hover:bg-slate-100 md:size-8 ${focusRing}`}>
            <Plus size={16} aria-hidden="true" />
          </Link>
          <Button aria-label={`Rename ${name}`} title="Rename" onClick={onRename}><Pencil size={14} aria-hidden="true" /></Button>
          <Button aria-label={`Delete ${name}`} title="Delete category" onClick={onDelete}><Trash2 size={14} aria-hidden="true" /></Button>
        </>)}
      </div>
      <div id={id} hidden={!open}>
        {services.length > 0 ? children : (
          <p className="rounded-lg border border-dashed border-slate-300 px-4 py-6 text-center text-xs text-slate-600">
            No services in this category. Add one, or move one here.
          </p>
        )}
      </div>
    </section>
  )
}
