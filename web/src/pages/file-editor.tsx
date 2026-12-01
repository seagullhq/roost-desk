import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useLocation, useSearch } from 'wouter'
import { ArrowLeft, PanelLeft } from 'lucide-react'
import { editorHref, filesHref } from '@/lib/files-href'
import { useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { focusRing } from '@/components/ui/focus'
import { listUrl, readText, RequestError, TEXT_LIMIT, writeFile, type Listing } from '@/features/files/files'
import { languageOf } from '@/features/editor/languages'
import * as store from '@/features/editor/store'
import { nameOf, Tabs } from '@/features/editor/tabs'
import { Tree } from '@/features/editor/tree'
import type { mount } from '@/features/editor/editor-view'

const folderOf = (path: string) => path.slice(0, path.lastIndexOf('/')) || '/'

export default function FileEditor() {
  const path = new URLSearchParams(useSearch()).get('path') ?? ''
  const [, navigate] = useLocation()
  const user = useSession()?.name ?? ''
  store.claim(user)
  const [, setVersion] = useState(0)
  useEffect(() => store.subscribe(() => setVersion(v => v + 1)), [])
  const files = store.openFiles()
  const current = store.getBuffer(path)

  const [problem, setProblem] = useState('')
  const [message, setMessage] = useState('')
  const [saving, setSaving] = useState('')
  const [conflict, setConflict] = useState('')
  const [closing, setClosing] = useState<store.Buffer | null>(null)
  const [cursor, setCursor] = useState({ line: 1, column: 1 })
  const [treeOpen, setTreeOpen] = useState(false)
  const host = useRef<HTMLDivElement>(null)
  const [editor, setEditor] = useState<ReturnType<typeof mount> | null>(null)
  const [broken, setBroken] = useState(false)

  // the tree starts from the allowed folder that holds the shown file
  const folder = useApi<Listing>(path ? listUrl(folderOf(path)) : listUrl('')).data

  const show = useCallback((to: string) => navigate(editorHref(to), { replace: true }), [navigate])

  // without a file in the address, the last one that was open
  useEffect(() => {
    if (!path && files.length) show(files[files.length - 1].path)
  }, [path, files, show])

  useEffect(() => {
    setProblem('')
    setMessage('')
    setTreeOpen(false)
    if (!path || store.getBuffer(path)) return
    if (store.openFiles().length >= store.MAX_OPEN) {
      setProblem(`Close a file first: at most ${store.MAX_OPEN} stay open.`)
      return
    }
    const abort = new AbortController()
    readText(path, abort.signal).then(
      c => {
        if (abort.signal.aborted) return
        if ('note' in c) setProblem(c.note)
        else store.add(store.fromServer(path, c.text, c.version))
      },
      (e: Error) => { if (!abort.signal.aborted) setProblem(e.message) },
    )
    return () => abort.abort()
  }, [path])

  const ready = current !== undefined
  useEffect(() => {
    if (!ready || editor) return
    let live = true
    import('@/features/editor/editor-view').then(
      m => {
        if (!live || !host.current) return
        setEditor(m.mount(host.current, c => {
          setCursor({ line: c.line, column: c.column })
          const b = store.getBuffer(c.path)
          if (!b) return
          if (c.text === undefined || c.text === b.text) b.view = c.state
          else store.update(c.path, { text: c.text, view: c.state })
        }))
      },
      // after an update of the panel the old files of the web app are gone
      () => { if (live) setBroken(true) },
    )
    return () => { live = false }
  }, [ready, editor])
  useEffect(() => () => editor?.destroy(), [editor])
  useEffect(() => {
    const b = store.getBuffer(path)
    if (editor && b) editor.show(b.path, b.view, b.text, Boolean(b.readOnly))
  }, [editor, path, ready, current?.reloads])

  const save = useCallback(async () => {
    const b = store.getBuffer(path)
    if (!b || b.readOnly || !store.dirty(b) || saving) return
    const sent = b.text
    const content = store.toServer(b, sent)
    if (new TextEncoder().encode(content).length > TEXT_LIMIT) {
      setProblem('The file is larger than 1 MB: it can’t be saved from the editor.')
      return
    }
    setSaving(b.path)
    setProblem('')
    setMessage('')
    try {
      let version = await writeFile(b.path, content, { version: b.version })
      version ||= await latest(b.path)
      // what was typed meanwhile stays, still to save
      store.update(b.path, { saved: sent, version })
      setMessage(`${nameOf(b.path)} saved.`)
    } catch (e) {
      if (e instanceof RequestError && e.status === 412) setConflict(b.path)
      else setProblem(`Not saved: ${(e as Error).message}`)
    } finally {
      setSaving('')
    }
  }, [path, saving])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
        e.preventDefault()
        save()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [save])

  const close = (b: store.Buffer) => {
    const i = files.findIndex(f => f.path === b.path)
    store.close(b.path)
    setClosing(null)
    if (b.path !== path) return
    const next = files[i + 1] ?? files[i - 1]
    navigate(next ? editorHref(next.path) : filesHref(folderOf(b.path)), { replace: true })
  }

  // the answer to a conflict: take the file of the server, or write over it
  const resolve = async (keep: 'mine' | 'theirs') => {
    const b = store.getBuffer(conflict)
    setConflict('')
    if (!b) return
    try {
      const theirs = await readText(b.path, new AbortController().signal).catch((e: Error) => {
        if (e instanceof RequestError && e.status === 404) return null
        throw e
      })
      if (theirs && 'note' in theirs) throw new Error(theirs.note)
      if (keep === 'theirs') {
        if (!theirs) throw new Error('The file no longer exists on the server.')
        store.update(b.path, { ...store.fromServer(b.path, theirs.text, theirs.version), view: undefined, reloads: (b.reloads ?? 0) + 1 })
        setMessage(`${nameOf(b.path)} reloaded.`)
        return
      }
      const sent = b.text
      const version = await writeFile(b.path, store.toServer(b, sent), theirs ? { version: theirs.version } : {})
      store.update(b.path, { saved: sent, version: version || await latest(b.path) })
      setMessage(`${nameOf(b.path)} saved.`)
    } catch (e) {
      setProblem((e as Error).message)
    }
  }

  const root = folder?.root
  const tree = root ? <Tree key={root} path={root} name={folder.rootName} active={path} onOpen={show} /> : <p className="p-2 text-xs text-slate-500">Open a folder from Files.</p>
  const unsaved = current && store.dirty(current)

  return (
    <div className="@container flex h-full min-h-96 flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <Link href={filesHref(path ? folderOf(path) : '')} className={`inline-flex min-h-11 items-center gap-2 rounded-md px-2 text-sm text-slate-600 hover:bg-slate-100 md:min-h-8 ${focusRing}`}>
          <ArrowLeft size={14} aria-hidden="true" /> Files
        </Link>
        <h1 className="min-w-0 flex-1 truncate text-sm font-semibold text-slate-900" title={path}>{path || 'Editor'}</h1>
        <Button size="md" variant="outline" className="@4xl:hidden" aria-expanded={treeOpen} onClick={() => setTreeOpen(!treeOpen)}>
          <PanelLeft size={14} aria-hidden="true" /> Folders
        </Button>
        <Button size="md" variant="primary" disabled={!unsaved || Boolean(current.readOnly) || saving !== ''} onClick={save}>{saving ? 'Saving…' : 'Save'}</Button>
      </div>
      {(problem || broken) && <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{broken ? 'The editor could not be loaded. Reload the page; unsaved changes would be lost, so copy them first.' : problem}</p>}
      {current?.readOnly && <p className="rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800">{current.readOnly}</p>}

      <div className="flex min-h-0 flex-1 overflow-hidden rounded-lg border border-slate-200 bg-white">
        <nav aria-label="Folders" className={`scroll-thin w-full shrink-0 overflow-auto p-1 @4xl:block @4xl:w-60 @4xl:border-r @4xl:border-slate-200 ${treeOpen ? 'block' : 'hidden'}`}>{tree}</nav>
        <div className={`min-w-0 flex-1 flex-col @4xl:flex ${treeOpen ? 'hidden' : 'flex'}`}>
          {files.length > 0 && <Tabs files={files} active={path} panel="editor-panel" onSelect={show} onClose={b => (store.dirty(b) ? setClosing(b) : close(b))} />}
          <div id="editor-panel" role="tabpanel" aria-label={path ? nameOf(path) : 'Editor'} className="relative min-h-0 flex-1">
            {/* always mounted: the editor lives here */}
            <div ref={host} className={`absolute inset-0 ${current ? '' : 'invisible'}`} />
            {!current && <p role="status" className="p-4 text-sm text-slate-500">{!path ? 'Choose a file from the folders.' : problem ? '' : 'Loading…'}</p>}
          </div>
          {current && (
            <div className="flex flex-wrap items-center gap-x-4 border-t border-slate-200 bg-slate-50 px-3 py-1 text-xs tabular-nums text-slate-600">
              <span>Line {cursor.line}, column {cursor.column}</span>
              <span>{languageOf(path)?.name ?? 'Plain text'}</span>
              <span>UTF-8</span>
              <span>{current.windows ? 'CRLF' : 'LF'}</span>
              <span className="hidden @2xl:inline">Esc then Tab leaves the editor</span>
              <span className={`ml-auto ${unsaved ? 'text-amber-700' : ''}`}>{unsaved ? 'Not saved' : 'Saved'}</span>
            </div>
          )}
        </div>
      </div>
      <p role="status" className="sr-only">{message}</p>

      <ConfirmDialog open={closing !== null} title={`Close ${closing ? nameOf(closing.path) : ''}?`} description="The changes that aren't saved are lost." confirmLabel="Discard and close"
        danger onCancel={() => setClosing(null)} onConfirm={() => close(closing!)} />
      <ConfirmDialog open={conflict !== ''} title="The file changed on the server" description={`${nameOf(conflict)} was changed or removed after you opened it. Your text is still here.`} confirmLabel="Overwrite with mine"
        danger onCancel={() => setConflict('')} onConfirm={() => resolve('mine')}>
        <Button size="md" variant="outline" onClick={() => resolve('theirs')}>Discard mine and reload</Button>
      </ConfirmDialog>
    </div>
  )
}

// the version of a file, when saving didn't say it
async function latest(path: string) {
  const c = await readText(path, new AbortController().signal)
  return 'version' in c ? c.version : ''
}
