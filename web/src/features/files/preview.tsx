import { useEffect, useRef, useState } from 'react'
import { Link } from 'wouter'
import { editorHref } from '@/lib/files-href'
import { Download, Pencil, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'
import { contentUrl, formatSize, readText, type Content, type Entry } from './files'

type Props = { entry: Entry; onClose: () => void }

export function Preview({ entry, onClose }: Props) {
  const [content, setContent] = useState<Content | null>(null)
  const [error, setError] = useState('')
  const title = useRef<HTMLHeadingElement>(null)

  useEffect(() => { title.current?.focus() }, [])
  useEffect(() => {
    const abort = new AbortController()
    setError('')
    readText(entry.path, abort.signal).then(
      c => { if (!abort.signal.aborted) setContent(c) },
      (e: Error) => { if (!abort.signal.aborted) setError(e.message) },
    )
    return () => abort.abort()
  }, [entry.path])

  const text = content && 'text' in content ? content : null

  return (
    // above the list when there is no room beside it
    <aside aria-label="File preview" onKeyDown={e => { if (e.key === 'Escape') onClose() }}
      className="order-first flex min-w-0 flex-col gap-3 rounded-lg border border-slate-200 bg-white p-3 @5xl:sticky @5xl:top-0 @5xl:order-none @5xl:self-start">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <h2 ref={title} tabIndex={-1} className={`break-all rounded text-sm font-semibold text-slate-900 ${focusRing}`}>{entry.name}</h2>
          <p className="text-xs tabular-nums text-slate-500">{formatSize(entry.size)} · {new Date(entry.modified).toLocaleString()}</p>
        </div>
        <Button aria-label="Close preview" onClick={onClose}><X size={16} aria-hidden="true" /></Button>
      </div>
      {error ? <p role="alert" className="text-xs text-red-700">{error}</p>
        : !content ? <p role="status" className="text-xs text-slate-500">Loading…</p>
        : 'note' in content ? <p className="text-xs text-slate-600">{content.note}</p>
        : content.text === '' ? <p className="text-xs text-slate-600">This file is empty.</p>
        : <pre tabIndex={0} aria-label="File content" className={`scroll-thin max-h-72 overflow-auto rounded-md bg-slate-50 p-2 text-xs @5xl:max-h-[60vh] ${focusRing}`}>{content.text}</pre>}
      <div className="flex flex-wrap gap-2">
        {text && (
          <Link href={editorHref(entry.path)} className={`inline-flex min-h-11 items-center gap-2 rounded-md bg-indigo-600 px-3 text-sm text-white hover:bg-indigo-500 md:min-h-8 ${focusRing}`}>
            <Pencil size={14} aria-hidden="true" /> Edit
          </Link>
        )}
        <a href={contentUrl(entry.path)} download className={`inline-flex min-h-11 items-center gap-2 rounded-md border border-slate-200 px-3 text-sm text-slate-600 hover:bg-slate-50 md:min-h-8 ${focusRing}`}>
          <Download size={14} aria-hidden="true" /> Download
        </a>
      </div>
    </aside>
  )
}
