import { useState } from 'react'
import { Link } from 'wouter'
import { RotateCcw, Trash2 } from 'lucide-react'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Status, type Message } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { focusRing } from '@/components/ui/focus'
import { purgeEntry, restoreEntry, type Trashed } from './files'
import { useAction } from './use-action'

export function TrashList() {
  const { data, error, reload } = useApi<Trashed[]>('/api/files/trash')
  const [message, setMessage] = useState<Message>(null)
  const [purging, setPurging] = useState<Trashed | null>(null)
  const action = useAction()

  const restore = (t: Trashed) => restoreEntry(t).then(
    () => { setMessage({ ok: true, text: `${t.name} restored.` }); reload() },
    (e: Error) => setMessage({ ok: false, text: `${t.name}: ${e.message}` }),
  )

  return (
    <section aria-label="Trash" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-sm font-semibold text-slate-900">Trash</h2>
        <Link href="/files" className={`inline-flex min-h-11 items-center rounded text-sm text-indigo-700 underline md:min-h-8 ${focusRing}`}>Back to files</Link>
      </div>
      <Status message={message} />
      {error ? <p role="alert" className="text-xs text-red-700">{error}</p>
        : !data ? <p role="status" className="text-xs text-slate-500">Loading…</p>
        : data.length === 0 ? <p className="rounded-lg border border-dashed border-slate-300 px-4 py-10 text-center text-sm text-slate-600">The trash is empty.</p>
        : (
          <ul aria-label="Deleted items" className="divide-y divide-slate-100 rounded-lg border border-slate-200 bg-white">
            {data.map(t => (
              <li key={`${t.root} ${t.id}`} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2">
                <div className="min-w-48 flex-1">
                  <p className="break-all text-sm font-medium text-slate-900">{t.name}</p>
                  <p className="break-all text-xs text-slate-600">{t.from} · deleted {new Date(t.deleted).toLocaleString()}</p>
                </div>
                <Button size="md" variant="outline" aria-label={`Restore ${t.name}`} onClick={() => restore(t)}><RotateCcw size={14} aria-hidden="true" /> Restore</Button>
                <Button aria-label={`Delete ${t.name} for good`} title="Delete for good" className="hover:text-red-700" onClick={() => { action.reset(); setPurging(t) }}><Trash2 size={14} aria-hidden="true" /></Button>
              </li>
            ))}
          </ul>
        )}
      <ConfirmDialog open={purging !== null} title={`Delete ${purging?.name} for good?`} description="This can't be undone." confirmLabel="Delete for good"
        danger busy={action.busy} error={action.error} onCancel={() => setPurging(null)}
        onConfirm={() => action.run(purgeEntry(purging!), () => { setMessage({ ok: true, text: `${purging!.name} deleted.` }); setPurging(null); reload() })} />
    </section>
  )
}
