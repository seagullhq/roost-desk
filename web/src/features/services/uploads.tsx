import { useId, useState, type ChangeEvent } from 'react'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass } from '@/components/ui/field'
import { formatSize } from '@/features/files/files'
import { deleteUpload, uploadFile } from './api'

// files a Compose file can use as ./files/<name>
export function Uploads({ id, busy }: { id: string; busy: boolean }) {
  const { data, error, reload } = useApi<{ name: string; size: number }[]>(`/api/services/${encodeURIComponent(id)}/uploads`)
  const limit = useApi<{ maxMb: number }>('/api/settings/upload').data?.maxMb ?? 0
  const [folder, setFolder] = useState('')
  const [sending, setSending] = useState(false)
  const [failed, setFailed] = useState('')
  const [removing, setRemoving] = useState('')
  const field = useId()
  const picker = useId()

  const run = async (op: () => Promise<void>) => {
    setSending(true)
    setFailed('')
    try {
      await op()
    } catch (e) {
      setFailed((e as Error).message)
    }
    setSending(false)
    reload()
  }

  const send = (e: ChangeEvent<HTMLInputElement>) => {
    const files = [...(e.target.files ?? [])]
    // the same file can be chosen again
    e.target.value = ''
    const prefix = folder.trim().replace(/^\/+|\/+$/g, '')
    run(async () => {
      // checked first: the server cuts the connection of a file that is too large
      const large = limit > 0 && files.find(f => f.size > limit * 1024 * 1024)
      if (large) throw new Error(`${large.name} is larger than ${limit} MB. The limit is in Server Settings.`)
      for (const file of files) await uploadFile(id, prefix ? `${prefix}/${file.name}` : file.name, file)
    })
  }

  return (
    <section aria-label="Uploaded files" className="flex flex-col gap-3 rounded-lg border border-slate-200 bg-white p-4 text-sm">
      <h2 className="font-medium text-slate-700">Uploaded files</h2>
      <p className="text-xs text-slate-600">
        Use them in the Compose file as <code>./files/name</code>, then redeploy. A file with the same name is replaced.{limit > 0 && ` At most ${limit} MB each.`}
      </p>
      <div className="flex flex-wrap items-end gap-3">
        <div className="flex flex-col gap-1">
          <label htmlFor={field} className="text-xs font-medium text-slate-700">Folder (optional)</label>
          <input id={field} className={inputClass} value={folder} onChange={e => setFolder(e.target.value)} placeholder="nginx" autoCapitalize="none" />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor={picker} className="text-xs font-medium text-slate-700">Upload files</label>
          <input id={picker} type="file" multiple disabled={busy || sending} onChange={send} className="min-h-11 text-xs md:min-h-8" />
        </div>
      </div>
      {sending && <p role="status" className="text-xs text-slate-500">Working…</p>}
      {(failed || error) && <p role="alert" className="text-xs text-red-700">{failed || error}</p>}
      {data && (data.length === 0 ? <p className="text-xs text-slate-500">No files uploaded.</p> : (
        <ul className="divide-y divide-slate-100">
          {data.map(f => (
            <li key={f.name} className="flex items-center gap-3 py-1 text-xs">
              <code className="min-w-0 flex-1 break-all text-slate-900">./files/{f.name}</code>
              <span className="shrink-0 tabular-nums text-slate-500">{formatSize(f.size)}</span>
              <Button size="sm" variant="outline" className="text-red-700" disabled={busy || sending} aria-label={`Delete ${f.name}`} onClick={() => setRemoving(f.name)}>Delete</Button>
            </li>
          ))}
        </ul>
      ))}
      <ConfirmDialog
        open={removing !== ''}
        danger
        title={`Delete ${removing}?`}
        description="The file is removed from the server. A Compose file that uses it can fail at the next deploy."
        confirmLabel="Delete file"
        onCancel={() => setRemoving('')}
        onConfirm={() => {
          const name = removing
          setRemoving('')
          run(() => deleteUpload(id, name))
        }}
      />
    </section>
  )
}
