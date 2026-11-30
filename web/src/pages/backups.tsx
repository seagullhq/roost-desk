import { useId, useState, type ChangeEvent } from 'react'
import { useApp } from '@/lib/app-context'
import { failure, sessionExpired, useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import { formatSize } from '@/features/files/files'
import { Schedules } from '@/features/backups/schedules'
import { CompressionSelect, type Compression } from '@/features/backups/compression'

type Item = { id: string; kind: 'snapshot' | 'backup'; created: string; services: string[]; size: number; compression: Compression }
type Data = { job: { running: boolean; label: string; error: string }; items: Item[] }
type Pending = { title: string; description: string; confirm: string; danger?: boolean; run: () => Promise<void> }

async function send(method: string, url: string, body: BodyInit, type = 'application/json') {
  const res = await fetch(url, { method, headers: { 'Content-Type': type }, body })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}

export default function Backups() {
  if (useSession()?.role !== 'admin') return <p className="text-sm text-slate-600">Backups and snapshots are for administrators only.</p>
  return <Manage />
}

function Manage() {
  const { resources } = useApp()
  const { data, error, reload } = useApi<Data>('/api/backups', 3000)
  const [service, setService] = useState('')
  // of the copies made by hand
  const [snapshotFormat, setSnapshotFormat] = useState<Compression>('zstd')
  const [backupFormat, setBackupFormat] = useState<Compression>('zstd')
  const [pending, setPending] = useState<Pending | null>(null)
  const [failed, setFailed] = useState('')
  const [uploading, setUploading] = useState(false)
  const select = useId()
  const picker = useId()
  const busy = !data || data.job.running
  // a service deleted meanwhile is no longer selected
  const chosen = resources.find(r => r.id === service)

  const run = async (op: () => Promise<void>) => {
    setFailed('')
    try {
      await op()
    } catch (e) {
      setFailed((e as Error).message)
    }
    reload()
  }

  const create = (kind: Item['kind'], compression: Compression, id = '') => () =>
    send('POST', '/api/backups', JSON.stringify({ kind, service: id, compression }))

  const upload = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    setUploading(true)
    run(() => send('POST', '/api/backups/upload', file, 'application/x-tar')).finally(() => setUploading(false))
  }

  const list = (kind: Item['kind']) => {
    const items = data?.items.filter(i => i.kind === kind) ?? []
    if (!data) return <p role="status" className="text-xs text-slate-500">Loading…</p>
    if (items.length === 0) return <p className="text-xs text-slate-500">None yet.</p>
    return (
      <ul className="divide-y divide-slate-100">
        {items.map(i => {
          const when = new Date(i.created).toLocaleString()
          const name = kind === 'snapshot' ? `${i.services[0]}, ${when}` : when
          return (
            <li key={i.id} className="flex flex-wrap items-center gap-3 py-2 text-xs">
              <div className="min-w-0 flex-1">
                <p className="font-medium text-slate-900">{name}</p>
                <p className="break-words text-slate-500">
                  {formatSize(i.size)} · {i.compression}{kind === 'backup' && ` · panel and ${i.services.length} service(s)${i.services.length ? `: ${i.services.join(', ')}` : ''}`}
                </p>
              </div>
              <Button size="sm" variant="outline" disabled={busy} aria-label={`Restore ${name}`} onClick={() => setPending({
                title: `Restore the ${kind} of ${when}?`,
                description: kind === 'snapshot'
                  ? `${i.services[0]} is stopped and its configuration and volumes are replaced. Data written after the snapshot is lost. This can't be undone.`
                  : `The services of this backup are replaced, with their data. Users, categories, pins and settings go back to the backup, and everyone is logged out. Data written after the backup is lost. This can't be undone.`,
                confirm: 'Restore',
                danger: true,
                run: () => send('POST', `/api/backups/${i.id}/restore`, '{}'),
              })}>Restore</Button>
              {kind === 'backup' && <a href={`/api/backups/${i.id}/download`} download className={`rounded font-medium text-indigo-700 underline ${focusRing}`}>Download</a>}
              <Button size="sm" variant="outline" className="text-red-700" disabled={busy} aria-label={`Delete ${name}`} onClick={() => setPending({
                title: `Delete the ${kind} of ${when}?`,
                description: "It is removed from the server. This can't be undone.",
                confirm: 'Delete',
                danger: true,
                run: () => send('DELETE', `/api/backups/${i.id}`, '{}'),
              })}>Delete</Button>
            </li>
          )
        })}
      </ul>
    )
  }

  return (
    <div className="flex flex-col gap-4">
      {data?.job.running && <p role="status" className="rounded-md bg-indigo-50 px-3 py-2 text-sm text-indigo-900">{data.job.label}: running…</p>}
      {data && !data.job.running && data.job.error && <p role="alert" className="text-sm text-red-700">{data.job.label} failed: {data.job.error}</p>}
      {(failed || error) && <p role="alert" className="text-sm text-red-700">{failed || error}</p>}

      <Schedules />

      <Card title="Snapshots" description="One service, kept on this server for a quick restore. The service is stopped while it is copied.">
        <div className="flex flex-wrap items-end gap-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={select} className="text-xs font-medium text-slate-700">Service</label>
            <select id={select} className={inputClass} value={chosen?.id ?? ''} onChange={e => setService(e.target.value)}>
              <option value="">Choose a service</option>
              {resources.map(r => <option key={r.id} value={r.id}>{r.name}</option>)}
            </select>
          </div>
          <CompressionSelect value={snapshotFormat} onChange={setSnapshotFormat} />
          <Button size="md" variant="primary" disabled={busy || !chosen} onClick={() => chosen && setPending({
            title: `Create a snapshot of ${chosen.name}?`,
            description: 'If running, the service is stopped while it is copied, then started again.',
            confirm: 'Create snapshot',
            run: create('snapshot', snapshotFormat, chosen.id),
          })}>Create snapshot</Button>
        </div>
        {list('snapshot')}
      </Card>

      <Card title="Backups" description="The panel and every service. Download them: a copy on this server is lost with the server. They contain passwords and are not encrypted.">
        <div className="flex flex-wrap items-end gap-3">
          <CompressionSelect value={backupFormat} onChange={setBackupFormat} />
          <Button size="md" variant="primary" disabled={busy} onClick={() => setPending({
            title: 'Create a backup?',
            description: 'Running services are stopped one at a time while they are copied, then started again.',
            confirm: 'Create backup',
            run: create('backup', backupFormat),
          })}>Create backup</Button>
          <div className="flex flex-col gap-1">
            <label htmlFor={picker} className="text-xs font-medium text-slate-700">Upload a backup (.tar)</label>
            <input id={picker} type="file" accept=".tar" disabled={uploading} onChange={upload} className="min-h-11 text-xs md:min-h-8" />
          </div>
          {uploading && <p role="status" className="text-xs text-slate-500">Uploading…</p>}
        </div>
        {list('backup')}
      </Card>

      <ConfirmDialog
        open={!!pending}
        danger={pending?.danger}
        title={pending?.title ?? ''}
        description={pending?.description ?? ''}
        confirmLabel={pending?.confirm ?? ''}
        onCancel={() => setPending(null)}
        onConfirm={() => {
          if (pending) run(pending.run)
          setPending(null)
        }}
      />
    </div>
  )
}
