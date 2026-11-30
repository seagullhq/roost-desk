import { useId } from 'react'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { inputClass } from '@/components/ui/field'

type Props = {
  id: string
  // the edited version; empty: the one of the repository
  edited: string
  // an edited version is saved on the server
  saved: boolean
  error?: string
  onEdit: (content: string) => void
  onReset: () => void
}

// the file a Git service is built from, read-only until the user chooses to edit it
export function RepoFile({ id, edited, saved, error, onEdit, onReset }: Props) {
  const { data, error: unavailable, reload } = useApi<{ path: string; content: string }>(`/api/services/${encodeURIComponent(id)}/file`)
  const field = useId()

  if (!edited && unavailable) {
    return (
      <div className="flex flex-wrap items-center gap-3 text-xs text-slate-600">
        <p role="status">File not shown: {unavailable}</p>
        <Button size="sm" variant="outline" onClick={reload}>Retry</Button>
      </div>
    )
  }
  if (!edited && !data) return <p role="status" className="text-xs text-slate-500">Loading the file…</p>

  return (
    <div className="flex min-w-0 flex-col gap-2">
      <label htmlFor={field} className="text-xs font-medium break-all text-slate-700">Content of {data?.path ?? 'the file'}</label>
      {edited && (
        <p className="rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-900">
          This version replaces the file of the repository at every deploy: later changes in the repository to this file are ignored.
          {saved && ' To see the current file of the repository, go back to it and save.'}
        </p>
      )}
      <textarea id={field} rows={14} spellCheck={false} autoCapitalize="none" readOnly={!edited} aria-invalid={!!error}
        value={edited || data?.content || ''} onChange={e => onEdit(e.target.value)}
        className={`${inputClass} py-2 font-mono ${edited ? '' : 'bg-slate-50'}`} />
      {error && <p className="text-xs text-red-700">{error}</p>}
      <div>
        {edited
          ? <Button size="md" variant="outline" onClick={onReset}>Use the repository version</Button>
          : <Button size="md" variant="outline" disabled={!data?.content} onClick={() => onEdit(data?.content ?? '')}>Edit file</Button>}
      </div>
    </div>
  )
}
