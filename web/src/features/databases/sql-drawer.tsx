import { useEffect, useRef, useState } from 'react'
import { X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { call, type Result } from './api'
import { Grid } from './grid'

type Props = {
  token: string
  postgres: boolean
  tables: string[]
  // kept by the page while the drawer is closed
  text: string
  onText: (text: string) => void
  onClose: () => void
  // data may have changed
  onWrite: () => void
  onEnded: (e: Error) => boolean
}

const count = (n: number) => `${n} ${n === 1 ? 'row' : 'rows'}`

export function SqlDrawer({ token, postgres, tables, text, onText, onClose, onWrite, onEnded }: Props) {
  const [write, setWrite] = useState(false)
  const [result, setResult] = useState<Result | null>(null)
  const [error, setError] = useState('')
  const [running, setRunning] = useState<AbortController | null>(null)
  const [broken, setBroken] = useState(false)
  const host = useRef<HTMLDivElement>(null)
  // the editor is created once and reads the latest values from here
  const latest = useRef({ text, write, running: false })
  latest.current = { text, write, running: running !== null }

  const run = () => {
    const { text, write, running } = latest.current
    if (running || !text.trim()) return
    const abort = new AbortController()
    setRunning(abort)
    setError('')
    setResult(null)
    call<Result>('POST', '/api/database/query', token, { sql: text, write }, abort.signal).then(
      r => { setResult(r); setRunning(null); if (write) onWrite() },
      (e: Error) => {
        setRunning(null)
        if (!onEnded(e)) setError(abort.signal.aborted ? 'Cancelled. The database may still finish the statement.' : e.message)
      },
    )
  }
  const runner = useRef(run)
  runner.current = run

  useEffect(() => {
    let dispose: (() => void) | undefined
    let left = false
    import('./sql-view').then(
      m => {
        if (!left && host.current) dispose = m.mountSql(host.current, { text: latest.current.text, postgres, tables, onChange: onText, onRun: () => runner.current() })
      },
      () => setBroken(true),
    )
    return () => { left = true; dispose?.() }
  }, [])

  return (
    <section aria-label="SQL" className="flex h-1/2 min-h-72 shrink-0 flex-col border-t border-slate-200 bg-white">
      <div className="flex flex-wrap items-center gap-3 border-b border-slate-200 px-3 py-1">
        <h2 className="text-sm font-semibold text-slate-900">SQL</h2>
        <Button size="md" variant={write ? 'danger' : 'primary'} disabled={running !== null || !text.trim()} onClick={run}>{running ? 'Running…' : write ? 'Run and change data' : 'Run'}</Button>
        {running && <Button size="md" variant="outline" onClick={() => running.abort()}>Cancel</Button>}
        <label className="flex min-h-11 items-center gap-1.5 text-xs text-slate-700 md:min-h-8">
          <input type="checkbox" checked={write} onChange={e => setWrite(e.target.checked)} /> Allow changes
        </label>
        <span className="flex-1 text-xs text-slate-600">{write ? 'Statements take effect at once.' : 'Read-only: nothing is saved.'}</span>
        <Button aria-label="Close SQL" onClick={onClose}><X size={16} aria-hidden="true" /></Button>
      </div>
      <div ref={host} className="h-28 shrink-0 overflow-hidden border-b border-slate-200">
        {broken && <textarea aria-label="SQL query" value={text} onChange={e => onText(e.target.value)} className="size-full resize-none bg-white p-2 font-mono text-xs" />}
      </div>
      <p role="status" className="px-3 py-1 text-xs text-slate-600">
        {running ? 'Running the query…' : result ? (result.affected !== undefined ? `Done. ${count(result.affected)} changed.` : `${count(result.rows.length)}${result.more ? ', more not shown' : ''}.`) : ''}
      </p>
      {error && <p role="alert" className="mx-3 mb-2 rounded-md bg-red-50 px-3 py-2 font-mono text-xs whitespace-pre-wrap text-red-700">{error}</p>}
      <div className="scroll-thin min-h-0 flex-1 overflow-auto">
        {result && result.columns.length > 0 && <Grid label="Result of the query" columns={result.columns} rows={result.rows} />}
      </div>
    </section>
  )
}
