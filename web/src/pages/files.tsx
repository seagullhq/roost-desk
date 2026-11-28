import { useEffect, useState } from 'react'
import { Link, useSearch } from 'wouter'
import { ArrowLeft, Download, File, Folder, Link2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'
import { contentUrl, formatSize, getListing, readPreview, type Entry, type Listing } from '@/features/files/files'
import { filesHref } from '@/lib/files-href'

type State =
  | { kind: 'loading' }
  | { kind: 'error'; message: string }
  | { kind: 'ok'; listing: Listing }

const card = 'rounded-md border border-slate-200 bg-white'

export default function Files() {
  const path = new URLSearchParams(useSearch()).get('path') ?? ''
  const [state, setState] = useState<State>({ kind: 'loading' })
  const [selected, setSelected] = useState<Entry | null>(null)
  const [reload, setReload] = useState(0)

  useEffect(() => {
    const abort = new AbortController()
    setState({ kind: 'loading' })
    setSelected(null)
    getListing(path, abort.signal).then(
      listing => {
        if (!abort.signal.aborted) setState({ kind: 'ok', listing })
      },
      (e: Error) => {
        if (!abort.signal.aborted) setState({ kind: 'error', message: e.message })
      },
    )
    return () => abort.abort()
  }, [path, reload])

  if (state.kind === 'loading') return <p role="status" className="text-xs text-slate-500">Loading…</p>
  if (state.kind === 'error') {
    return (
      <div className="flex flex-col items-start gap-2 text-xs">
        <p role="alert" className="text-red-700">{state.message}</p>
        {path && <Link href="/files" className={`text-indigo-700 underline ${focusRing}`}>Back to the folders</Link>}
        <Button size="sm" variant="outline" onClick={() => setReload(n => n + 1)}>Retry</Button>
      </div>
    )
  }

  const { listing } = state
  return (
    <section aria-label="Files" className="flex flex-col gap-3">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2 text-xs">
          {listing.path && (
            <Link href={filesHref(listing.parent)} aria-label="Parent folder" className={`rounded p-1 text-slate-600 hover:bg-slate-100 ${focusRing}`}>
              <ArrowLeft size={16} aria-hidden="true" />
            </Link>
          )}
          <h2 className="min-w-0 break-all text-sm font-semibold text-slate-900">{listing.path || 'Folders'}</h2>
        </div>
      </header>

      {listing.entries.length === 0 ? (
        <p className="text-xs text-slate-500">{listing.path ? 'This folder is empty.' : 'None of the configured folders exists on the server.'}</p>
      ) : (
        <ul className={`divide-y divide-slate-100 ${card}`}>
          {listing.entries.map(e => <Row key={e.path} entry={e} onSelect={setSelected} />)}
        </ul>
      )}
      {listing.truncated && <p className="text-xs text-slate-500">Only the first {listing.entries.length} entries are shown.</p>}
      {selected && <Preview key={selected.path} entry={selected} />}
    </section>
  )
}

function Row({ entry, onSelect }: { entry: Entry; onSelect: (e: Entry) => void }) {
  const cls = `flex min-h-11 w-full items-center gap-2 px-3 text-left text-xs md:min-h-8 ${focusRing}`
  const Icon = entry.type === 'dir' ? Folder : entry.type === 'link' ? Link2 : File
  const body = (
    <>
      <Icon size={14} aria-hidden="true" className="shrink-0 text-slate-500" />
      <span className="min-w-0 flex-1 break-all text-slate-900">{entry.name}</span>
      {entry.type === 'file' && <span className="shrink-0 tabular-nums text-slate-500">{formatSize(entry.size)}</span>}
      <time dateTime={entry.modified} className="hidden shrink-0 tabular-nums text-slate-500 sm:block">{new Date(entry.modified).toLocaleString()}</time>
    </>
  )
  return (
    <li>
      {entry.type === 'dir' ? (
        <Link href={filesHref(entry.path)} className={`${cls} hover:bg-slate-50`}>{body}</Link>
      ) : entry.type === 'file' || entry.type === 'link' ? (
        // a link may point to a file or a folder: the preview reports what can't be read
        <button type="button" onClick={() => onSelect(entry)} className={`${cls} hover:bg-slate-50`}>{body}</button>
      ) : (
        <div className={cls}>{body}</div>
      )}
    </li>
  )
}

function Preview({ entry }: { entry: Entry }) {
  const [text, setText] = useState('Loading…')

  useEffect(() => {
    const abort = new AbortController()
    readPreview(entry, abort.signal).then(
      t => { if (!abort.signal.aborted) setText(t) },
      (e: Error) => { if (!abort.signal.aborted) setText(e.message) },
    )
    return () => abort.abort()
  }, [entry])

  return (
    <section aria-label="File preview" className={`flex flex-col gap-2 p-3 ${card}`}>
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <h3 className="min-w-0 break-all font-semibold text-slate-900">{entry.name}</h3>
        <a href={contentUrl(entry.path)} download className={`inline-flex items-center gap-1 text-indigo-700 underline ${focusRing}`}>
          <Download size={14} aria-hidden="true" /> Download
        </a>
      </div>
      <pre tabIndex={0} className={`scroll-thin max-h-96 overflow-auto rounded bg-slate-50 p-2 text-xs ${focusRing}`}>{text}</pre>
    </section>
  )
}
