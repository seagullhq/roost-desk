import { useId, useState, type ReactNode } from 'react'
import { Link } from 'wouter'
import { ChevronDown, Container as ContainerIcon, CornerDownRight, ExternalLink, FileCode, FileText, FolderInput, FolderOpen, GitBranch, Pin, Play, RotateCw, Square, TriangleAlert } from 'lucide-react'
import type { Container, Resource, ResourceAction, SourceType, Status } from '@/types/resource'
import { useSession } from '@/lib/auth'
import { useDomainHref } from '@/lib/certified'
import { Badge, type Tone } from '@/components/ui/badge'
import { BrandIcon, type Brand } from '@/components/ui/brand-icon'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { focusRing } from '@/components/ui/focus'
import { canOpen, OpenDatabase } from '@/features/databases/open-database'
import { hasFiles, serviceFilesHref } from './has-files'

export const statusLabel: Record<Status, string> = { running: 'Running', building: 'Working', stopped: 'Stopped', failed: 'Failed' }
export const statusTone: Record<Status, Tone> = { running: 'success', building: 'warning', stopped: 'neutral', failed: 'danger' }
export const sourceLabel: Record<SourceType, string> = { git: 'Git', image: 'Image', compose: 'Compose', template: 'Template', static: 'Static' }
// the same icons of the New service catalog
const sourceIcon = { git: GitBranch, image: ContainerIcon, compose: FileText, static: FileCode, template: ContainerIcon }

type Props = {
  resource: Resource
  onOpen: () => void
  onDeploy: () => void
  onAction: (a: ResourceAction) => void
  onMove?: () => void
  onPin?: (pinned: boolean) => void
  // makes a sub-service the main one
  onMain?: (container: string) => void
  // listed under its project: the name isn't repeated
  grouped?: boolean
}

const columns = 'grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 px-3 py-3 @3xl:grid-cols-[auto_minmax(0,1.2fr)_6rem_minmax(0,1fr)_auto] @3xl:px-4'
const brands: Brand[] = ['mariadb', 'postgres', 'redis', 'wordpress', 'ghost', 'uptime-kuma']

// A container of a service, besides the main one. Actions are on the whole service.
function SubService({ container: c, database, onMain }: { container: Container; database?: ReactNode; onMain?: () => void }) {
  // "docker.io/library/mariadb:11" is a mariadb
  const image = c.image.split('/').pop()!.split(/[:@]/)[0]
  const brand = brands.find(b => b === image)
  return (
    <li className={columns}>
      <span className="flex w-6 justify-center"><CornerDownRight size={16} aria-hidden="true" className="text-slate-400" /></span>
      <div className="flex min-w-0 items-center gap-2">
        {brand ? <BrandIcon brand={brand} size={20} /> : <ContainerIcon size={20} aria-hidden="true" className="shrink-0 text-slate-600" />}
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold text-slate-900">{c.name}</p>
          <p className="truncate text-xs text-slate-600" title={c.image}>Image · {c.image}</p>
        </div>
      </div>
      <span className="justify-self-end @3xl:justify-self-start">
        <Badge tone={c.state === 'running' ? 'success' : c.state === 'restarting' ? 'warning' : 'neutral'}>
          {c.state === 'running' ? 'Running' : c.state === 'restarting' ? 'Working' : 'Stopped'}
        </Badge>
      </span>
      <p className="col-span-2 col-start-2 truncate text-xs text-slate-700 @3xl:col-span-1 @3xl:col-start-auto">Internal only</p>
      <div className={`col-span-3 items-center justify-end gap-1.5 @3xl:col-span-1 @3xl:flex @3xl:min-w-72 ${onMain || database ? 'flex' : 'hidden'}`}>
        {database}
        {onMain && <Button size="md" aria-label={`Set ${c.name} as the main service`} onClick={onMain}>Set as main</Button>}
      </div>
    </li>
  )
}

// One service of the list. Narrow containers stack it, wide ones align it in columns.
export function ResourceRow({ resource: r, onOpen, onDeploy, onAction, onMove, onPin, onMain, grouped }: Props) {
  const href = useDomainHref()
  // stop and restart interrupt the service: asked first
  const [asking, setAsking] = useState<'stop' | 'restart' | null>(null)
  const source: SourceType = r.sourceType ?? (r.kind === 'app' ? 'git' : 'image')
  // actions are for administrators: the server enforces it
  const admin = useSession()?.role === 'admin'
  const working = r.status === 'building'
  const canDeploy = admin && !working && r.kind === 'app' && source !== 'template' && source !== 'static'
  const down = r.status === 'stopped' || r.status === 'failed'
  const Icon = sourceIcon[source]
  const [open, setOpen] = useState(false)
  const subId = useId()
  const parts = r.containers ?? []
  const stopped = parts.filter(c => c.state !== 'running').length
  // the service is itself a database: a database template, or its main container is one
  const database = r.template === 'postgres' || r.template === 'mariadb' ? 'app'
    : r.databases?.find(d => d.name === r.main && canOpen(d.image))?.name

  return (
    <li className={columns}>
      {r.template
        ? <BrandIcon brand={r.template as Brand} size={24} />
        : <Icon size={24} aria-hidden="true" className="shrink-0 text-slate-600" />}

      <div className="min-w-0">
        <div className="flex items-center gap-2">
          <Link href={`/services/${r.id}`} className={`truncate rounded text-sm font-semibold text-slate-900 hover:underline ${focusRing}`}>
            {r.name}
          </Link>
          {parts.length > 0 && (
            <button type="button" aria-expanded={open} aria-controls={open ? subId : undefined} onClick={() => setOpen(!open)}
              className={`flex min-h-11 shrink-0 items-center gap-1 rounded text-xs md:min-h-6 ${stopped ? 'text-amber-700' : 'text-slate-500'} hover:text-slate-900 ${focusRing}`}>
              <ChevronDown size={14} aria-hidden="true" className={`transition-transform motion-reduce:transition-none ${open ? '' : '-rotate-90'}`} />
              {parts.length} sub-{parts.length === 1 ? 'service' : 'services'}{stopped > 0 && ` · ${stopped} not running`}
            </button>
          )}
        </div>
        <p className="truncate text-xs text-slate-600" title={r.source}>{sourceLabel[source]} · {r.source}</p>
      </div>

      <span className="justify-self-end @3xl:justify-self-start">
        <Badge tone={statusTone[r.status]}>{statusLabel[r.status]}</Badge>
      </span>

      <div className="col-span-2 col-start-2 min-w-0 text-xs @3xl:col-span-1 @3xl:col-start-auto">
        {r.domain === 'internal' ? (
          <p className="truncate text-slate-700">Internal only{r.port !== '—' && ` · port ${r.port}`}</p>
        ) : (
          <a href={href(r.domain)} target="_blank" rel="noreferrer" className={`inline-flex max-w-full items-center gap-1 rounded font-medium text-indigo-700 hover:underline ${focusRing}`}>
            <span className="truncate">{r.domain}</span>
            <ExternalLink size={12} aria-hidden="true" className="shrink-0" />
            <span className="sr-only">(opens in a new tab)</span>
          </a>
        )}
        {!grouped && r.project && <p className="truncate text-slate-500">{r.project}</p>}
      </div>

      <div className="col-span-3 flex items-center justify-end gap-1.5 @3xl:col-span-1 @3xl:min-w-72">
        {/* for every user: pins are personal. The name stays, aria-pressed tells the state */}
        {onPin && (
          <Button className="mr-2" aria-pressed={Boolean(r.pinned)} aria-label={`Pin ${r.name} to dashboard`}
            title={r.pinned ? 'Unpin from dashboard' : 'Pin to dashboard'} onClick={() => onPin(!r.pinned)}>
            <Pin size={14} aria-hidden="true" className={r.pinned ? 'fill-current text-indigo-600' : undefined} />
          </Button>
        )}
        {admin && (<>
          {onMove && <Button aria-label={`Move ${r.name} to a category`} title="Move to category" onClick={onMove}><FolderInput size={14} aria-hidden="true" /></Button>}
          {down
            ? <Button variant="outline" disabled={working} aria-label={`Start ${r.name}`} title="Start" onClick={() => onAction('start')}><Play size={14} aria-hidden="true" /></Button>
            : <Button variant="outline" disabled={working} aria-label={`Stop ${r.name}`} title="Stop" onClick={() => setAsking('stop')}><Square size={14} aria-hidden="true" /></Button>}
          <Button variant="outline" disabled={working} aria-label={`Restart ${r.name}`} title="Restart" onClick={() => setAsking('restart')}><RotateCw size={14} aria-hidden="true" /></Button>
          {hasFiles(r) && (
            <Link href={serviceFilesHref(r)} aria-label={`Files of ${r.name}`} title="Files"
              className={`inline-flex size-11 shrink-0 items-center justify-center rounded-md border border-slate-200 bg-white text-slate-600 hover:bg-slate-50 hover:text-slate-900 md:size-8 ${focusRing}`}>
              <FolderOpen size={14} aria-hidden="true" />
            </Link>
          )}
        </>)}
        {admin && database && <OpenDatabase service={r.id} container={database} name={r.name} compact />}
        {canDeploy
          ? <Button variant="outline" size="md" className="min-w-20" onClick={onDeploy} aria-label={`Deploy ${r.name}`}>Deploy</Button>
          : <Button variant="outline" size="md" className="min-w-20" onClick={onOpen} aria-label={`${admin ? 'Manage' : 'Open'} ${r.name}`}>{admin ? 'Manage' : 'Open'}</Button>}
      </div>

      {r.status === 'failed' && r.error && (
        <p className="col-span-full flex items-start gap-2 rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">
          <TriangleAlert size={14} aria-hidden="true" className="mt-0.5 shrink-0" />
          <span className="min-w-0 break-words">{r.error}</span>
        </p>
      )}

      {open && (
        // the same columns of the row, so the cells stay aligned
        <ul id={subId} aria-label={`Sub-services of ${r.name}`} className="col-span-full -mx-3 -mb-3 divide-y divide-slate-100 border-t border-slate-100 bg-slate-50 @3xl:-mx-4">
          {parts.map((c, i) => <SubService key={`${c.name} ${i}`} container={c}
            database={admin && canOpen(c.image) ? <OpenDatabase service={r.id} container={c.name} name={c.name} /> : undefined}
            onMain={admin && r.canChooseMain && onMain ? () => onMain(c.name) : undefined} />)}
        </ul>
      )}

      {admin && (
        <ConfirmDialog
          open={asking !== null}
          title={`${asking === 'restart' ? 'Restart' : 'Stop'} ${r.name}?`}
          description={asking === 'restart' ? 'The service is unavailable while its containers restart.' : 'The service stays offline until you start it again. Its data is kept.'}
          confirmLabel={asking === 'restart' ? 'Restart service' : 'Stop service'}
          onCancel={() => setAsking(null)}
          onConfirm={() => {
            onAction(asking!)
            setAsking(null)
          }}
        />
      )}
    </li>
  )
}
