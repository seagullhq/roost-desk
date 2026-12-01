import { useRef, useState, type DragEvent } from 'react'
import { Link, Redirect, useLocation, useSearch } from 'wouter'
import { FolderPlus, Trash2, Upload } from 'lucide-react'
import { filesHref } from '@/lib/files-href'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Status, type Message } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass, TextField } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import { Breadcrumbs } from '@/features/files/breadcrumbs'
import { FileTable } from '@/features/files/file-table'
import { createFolder, deleteEntry, listUrl, renameEntry, RequestError, writeFile, type Entry, type Listing } from '@/features/files/files'
import { Places, ServiceVolumes, volumesOf } from '@/features/files/places'
import { Preview } from '@/features/files/preview'
import { TrashList } from '@/features/files/trash'
import { claim, dirty, openFiles } from '@/features/editor/store'
import { useSession } from '@/lib/auth'
import { useAction } from '@/features/files/use-action'

export default function Files() {
  const search = new URLSearchParams(useSearch())
  const path = search.get('path') ?? ''
  if (search.get('view') === 'trash') return <TrashList />
  const service = search.get('service')
  if (service && !path) return <ServiceFiles name={service} />
  // a new folder starts clean: no selection, filter or message of the previous one
  return <FolderView key={path} path={path} />
}

// files of the editor still to save
function Unsaved() {
  claim(useSession()?.name ?? '')
  const count = openFiles().filter(dirty).length
  return count === 0 ? null : (
    <p className="rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800">
      {count} {count === 1 ? 'file has' : 'files have'} changes that aren't saved. <Link href="/files/edit" className={`font-medium underline ${focusRing}`}>Back to the editor</Link>
    </p>
  )
}

// where the Files button of a service leads: its only volume, or the choice
function ServiceFiles({ name }: { name: string }) {
  const { data, error, reload } = useApi<Listing>(listUrl(''))
  const volumes = data ? volumesOf(data.entries, name) : []
  if (error) {
    return (
      <div className="flex flex-col items-start gap-2 text-sm">
        <p role="alert" className="text-red-700">{error}</p>
        <Button size="md" variant="outline" onClick={reload}>Retry</Button>
      </div>
    )
  }
  if (!data) return <p role="status" className="text-sm text-slate-500">Loading…</p>
  if (volumes.length === 1) return <Redirect to={filesHref(volumes[0].path)} replace />
  return (
    <div className="flex flex-col gap-3">
      {volumes.length > 1 ? <ServiceVolumes name={name} entries={volumes} /> : (
        <div className={empty}>
          <p>{name} has no files to browse. They appear after the first deploy; database data isn't shown here, use Backups or the terminal.</p>
        </div>
      )}
      <Link href="/files" className={`self-start text-sm text-indigo-700 underline ${focusRing}`}>All folders</Link>
    </div>
  )
}

type Change = { kind: 'folder' } | { kind: 'rename' | 'delete'; entry: Entry }

const empty = 'flex flex-col items-center gap-3 rounded-lg border border-dashed border-slate-300 px-4 py-10 text-center text-sm text-slate-600'

function FolderView({ path }: { path: string }) {
  const { data, error, reload } = useApi<Listing>(listUrl(path))
  const places = useApi<Listing>(listUrl('')).data
  const [, navigate] = useLocation()
  const [filter, setFilter] = useState('')
  const [hidden, setHidden] = useState(false)
  const [selected, setSelected] = useState('')
  const [change, setChange] = useState<Change | null>(null)
  const [name, setName] = useState('')
  const [message, setMessage] = useState<Message>(null)
  const [uploading, setUploading] = useState('')
  const [over, setOver] = useState(false)
  const picker = useRef<HTMLInputElement>(null)
  const opener = useRef<HTMLElement | null>(null)
  const action = useAction()

  if (error) {
    return (
      <div className="flex flex-col items-start gap-2 text-sm">
        <p role="alert" className="text-red-700">{error}</p>
        {path && <Link href="/files" className={`text-indigo-700 underline ${focusRing}`}>Back to the folders</Link>}
        <Button size="md" variant="outline" onClick={reload}>Retry</Button>
      </div>
    )
  }
  if (!data) return <p role="status" className="text-sm text-slate-500">Loading…</p>

  const dotted = data.entries.filter(e => e.name.startsWith('.')).length
  const query = filter.trim().toLowerCase()
  const visible = data.entries.filter(e => (hidden || !e.name.startsWith('.')) && e.name.toLowerCase().includes(query))
  const current = data.entries.find(e => e.path === selected)

  const upload = async (files: File[]) => {
    if (!files.length || uploading) return
    const failed: string[] = []
    let done = 0
    for (const [i, file] of files.entries()) {
      setUploading(`Uploading ${i + 1} of ${files.length}: ${file.name}`)
      const to = `${path.replace(/\/$/, '')}/${file.name}`
      try {
        try {
          await writeFile(to, file)
        } catch (e) {
          if (!(e instanceof RequestError && e.status === 409)) throw e
          if (!window.confirm(`${file.name}: ${e.message}. Replace it?`)) continue
          await writeFile(to, file, { overwrite: true })
        }
        done++
      } catch (e) {
        failed.push(`${file.name}: ${(e as Error).message}`)
      }
    }
    setUploading('')
    setMessage(failed.length ? { ok: false, text: `Not uploaded. ${failed.join('; ')}` } : { ok: true, text: `${done} ${done === 1 ? 'file' : 'files'} uploaded.` })
    reload()
  }

  const drag = (e: DragEvent) => {
    if (!path || !e.dataTransfer.types.includes('Files')) return false
    e.preventDefault()
    return true
  }

  const start = (c: Change) => {
    action.reset()
    setMessage(null)
    setName(c.kind === 'rename' ? c.entry.name : '')
    setChange(c)
  }
  const finish = (text: string) => () => {
    setChange(null)
    setSelected('')
    setMessage({ ok: true, text })
    reload()
  }
  const confirm = () => {
    if (change?.kind === 'folder') action.run(createFolder(path, name), finish(`Folder ${name} created.`))
    if (change?.kind === 'rename') action.run(renameEntry(change.entry.path, name), finish(`Renamed to ${name}.`))
    if (change?.kind === 'delete') action.run(deleteEntry(change.entry.path), finish(`${change.entry.name} moved to the trash.`))
  }
  const target = change && change.kind !== 'folder' ? change.entry.name : ''

  return (
    <section aria-label="Files" className="@container flex flex-col gap-3"
      onDragOver={e => { if (drag(e)) setOver(true) }}
      onDragLeave={e => { if (!e.currentTarget.contains(e.relatedTarget as Node)) setOver(false) }}
      onDrop={e => { if (drag(e)) { setOver(false); upload([...e.dataTransfer.files]) } }}>
      <div className="flex flex-wrap items-center gap-2">
        {places && places.entries.length > 0 && (
          <select aria-label="Go to folder" value={data.root} onChange={e => navigate(filesHref(e.target.value))} className={`${inputClass} !w-auto max-w-48`}>
            <option value="">All folders</option>
            {places.entries.map(p => <option key={p.path} value={p.path}>{p.name}</option>)}
          </select>
        )}
        {path ? <Breadcrumbs listing={data} /> : <span className="flex-1" />}
        <Link href="/files?view=trash" className={`inline-flex min-h-11 items-center gap-2 rounded-md px-3 text-sm text-slate-600 hover:bg-slate-100 md:min-h-8 ${focusRing}`}>
          <Trash2 size={14} aria-hidden="true" /> Trash
        </Link>
        {path && <>
          <Button size="md" variant="outline" onClick={() => start({ kind: 'folder' })}><FolderPlus size={14} aria-hidden="true" /> New folder</Button>
          <Button size="md" variant="primary" disabled={uploading !== ''} onClick={() => picker.current?.click()}><Upload size={14} aria-hidden="true" /> Upload</Button>
          <input ref={picker} type="file" multiple hidden aria-label="Files to upload" onChange={e => { upload([...e.target.files ?? []]); e.target.value = '' }} />
        </>}
      </div>

      {path && (
        <div className="flex flex-wrap items-center gap-3">
          <input aria-label="Filter this folder" placeholder="Filter this folder…" value={filter} onChange={e => setFilter(e.target.value)} className={`${inputClass} min-w-40 flex-1`} />
          {dotted > 0 && (
            <label className="flex min-h-11 items-center gap-2 text-xs text-slate-600 md:min-h-8">
              <input type="checkbox" checked={hidden} onChange={e => setHidden(e.target.checked)} /> Show hidden files ({dotted})
            </label>
          )}
        </div>
      )}

      <Unsaved />

      <p role="status" className={uploading ? 'text-xs text-slate-600' : 'sr-only'}>{uploading || (path ? `${visible.length} items shown` : '')}</p>
      <Status message={message} />

      {!path && data.entries.length > 0 ? <Places entries={data.entries} /> : <div className={`grid min-w-0 gap-4 ${current ? '@5xl:grid-cols-[minmax(0,1fr)_360px]' : ''}`}>
        <div className={`@container min-w-0 rounded-lg ${over ? 'ring-2 ring-indigo-600' : ''}`}>
          {visible.length > 0 ? (
            <FileTable label={`Content of ${path}`} entries={visible} selected={selected}
              onOpen={e => { opener.current = document.activeElement as HTMLElement; setSelected(e.path) }}
              onRename={entry => start({ kind: 'rename', entry })}
              onDelete={entry => start({ kind: 'delete', entry })} />
          ) : (
            <div className={empty}>
              {!path ? <p>No folder to show. Administrators add folders in Server Settings.</p>
                : query ? <><p>No names match the filter.</p><Button size="md" variant="outline" onClick={() => setFilter('')}>Clear filter</Button></>
                : dotted ? <p>Only hidden files here.</p>
                : <p>This folder is empty. Upload files or drop them here.</p>}
            </div>
          )}
          {data.truncated && <p className="mt-2 text-xs text-slate-500">Only the first {data.entries.length} entries are shown.</p>}
        </div>
        {current && (
          <Preview key={current.path} entry={current}
            onClose={() => { setSelected(''); requestAnimationFrame(() => opener.current?.focus()) }} />
        )}
      </div>}

      <ConfirmDialog open={change !== null}
        title={change?.kind === 'folder' ? 'New folder' : change?.kind === 'rename' ? `Rename ${target}` : `Delete ${target}?`}
        description={change?.kind === 'delete' ? 'It moves to the trash, where you can restore it. Services using it may stop working.' : change?.kind === 'rename' ? 'Services that use the old name may stop working.' : 'Created in the current folder.'}
        confirmLabel={change?.kind === 'folder' ? 'Create folder' : change?.kind === 'rename' ? 'Rename' : 'Move to trash'}
        danger={change?.kind === 'delete'} busy={action.busy} error={action.error} onCancel={() => setChange(null)} onConfirm={confirm}>
        {change && change.kind !== 'delete' && <TextField label="Name" value={name} onChange={e => setName(e.target.value)} autoComplete="off" autoCapitalize="none" maxLength={255} />}
      </ConfirmDialog>
    </section>
  )
}
