import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Eye, Plus, RefreshCw, SquareTerminal, Table2, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Status, type Message } from '@/components/ui/card'
import { inputClass } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import { call, DbError, type About, type DbTable, type Filter, type Page, type Values } from './api'
import { Grid } from './grid'
import { RowPanel } from './record'
import { SqlDrawer } from './sql-drawer'

const PAGE = 50
const operators: [string, string][] = [['contains', 'contains'], ['eq', 'is'], ['ne', 'is not'], ['gt', 'is greater than'], ['lt', 'is less than'], ['null', 'is NULL'], ['notnull', 'is not NULL']]
const noValue = (op: string) => op === 'null' || op === 'notnull'
const idOf = (t: DbTable) => `${t.schema}.${t.name}`

export function Workspace({ token, about, onEnded }: { token: string; about: About; onEnded: (e: Error) => boolean }) {
  const [tables, setTables] = useState<DbTable[] | null>(null)
  const [search, setSearch] = useState('')
  const [current, setCurrent] = useState<DbTable | null>(null)
  const [view, setView] = useState({ filters: [] as Filter[], sort: '', desc: false, offset: 0 })
  const [page, setPage] = useState<Page | null>(null)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)
  // open row: its index, or -1 for a new one
  const [row, setRow] = useState<number | null>(null)
  const [sqlOpen, setSqlOpen] = useState(false)
  const [sqlText, setSqlText] = useState('')
  const [draft, setDraft] = useState<Filter>({ column: '', op: 'contains', value: '' })
  const [message, setMessage] = useState<Message>(null)

  const failed = useCallback((e: Error) => { if (!onEnded(e)) setError(e.message) }, [onEnded])

  useEffect(() => {
    call<DbTable[]>('GET', '/api/database/tables', token).then(setTables, failed)
  }, [token, reload])

  useEffect(() => {
    if (!current) return
    const abort = new AbortController()
    setError('')
    call<Page>('POST', '/api/database/rows', token, { schema: current.schema, table: current.name, ...view, limit: PAGE }, abort.signal).then(
      p => { if (!abort.signal.aborted) setPage(p) },
      (e: Error) => { if (!abort.signal.aborted) { setPage(null); failed(e) } },
    )
    return () => abort.abort()
  }, [current, view, reload])

  const show = (t: DbTable) => {
    setCurrent(t)
    setPage(null)
    setRow(null)
    setMessage(null)
    setDraft({ column: '', op: 'contains', value: '' })
    setView({ filters: [], sort: '', desc: false, offset: 0 })
  }
  // another page or order: the open row is no longer the same one
  const change = (next: Partial<typeof view>) => {
    setRow(null)
    setView(v => ({ ...v, offset: 0, ...next }))
  }
  const addFilter = (e: FormEvent) => {
    e.preventDefault()
    const column = draft.column || page?.columns[0]
    if (!column) return
    change({ filters: [...view.filters, { ...draft, column }] })
    setDraft({ ...draft, value: '' })
  }
  const edit = (method: string, body: { key?: Values; old?: Values; set?: Values }) =>
    call(method, '/api/database/row', token, { schema: current!.schema, table: current!.name, ...body }).catch((e: DbError) => { onEnded(e); throw e })

  const query = search.trim().toLowerCase()
  const listed = (tables ?? []).filter(t => idOf(t).toLowerCase().includes(query))
  const schemas = [...new Set(listed.map(t => t.schema))]
  const small = `${inputClass} !w-auto`

  return (
    // the layout follows the width of the outer box: a container can't style itself
    <div className="@container flex min-h-0 flex-1 flex-col">
    <div className="flex min-h-0 flex-1 flex-col @3xl:flex-row">
      <nav aria-label="Tables" className="flex max-h-48 shrink-0 flex-col gap-2 border-b border-slate-200 bg-white p-2 @3xl:max-h-none @3xl:w-60 @3xl:border-r @3xl:border-b-0">
        <input aria-label="Filter tables" placeholder="Filter tables…" value={search} onChange={e => setSearch(e.target.value)} className={inputClass} />
        <div className="scroll-thin min-h-0 flex-1 overflow-auto">
          {!tables ? <p role="status" className="p-2 text-xs text-slate-600">Loading…</p>
            : listed.length === 0 ? <p className="p-2 text-xs text-slate-600">{tables.length ? 'No table matches.' : 'No tables yet. Create them with SQL.'}</p>
            : schemas.map(s => (
              <div key={s}>
                <h2 className="px-2 py-1 text-xs font-medium text-slate-600">{s}</h2>
                <ul>
                  {listed.filter(t => t.schema === s).map(t => {
                    const Icon = t.kind === 'view' ? Eye : Table2
                    const active = current !== null && idOf(t) === idOf(current)
                    return (
                      <li key={t.name}>
                        <button type="button" aria-current={active || undefined} onClick={() => show(t)}
                          className={`flex min-h-11 w-full items-center gap-2 rounded px-2 text-left text-xs text-slate-900 md:min-h-7 ${active ? 'bg-indigo-50 font-medium' : 'hover:bg-slate-100'} ${focusRing}`}>
                          <Icon size={14} aria-hidden="true" className="shrink-0 text-slate-600" />
                          <span className="min-w-0 flex-1 truncate">{t.name}</span>
                          {t.rows >= 0 && <span className="shrink-0 tabular-nums text-slate-600">~{Intl.NumberFormat('en', { notation: 'compact' }).format(t.rows)}<span className="sr-only"> rows</span></span>}
                        </button>
                      </li>
                    )
                  })}
                </ul>
              </div>
            ))}
        </div>
      </nav>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <div className="flex flex-wrap items-center gap-2 border-b border-slate-200 bg-white px-3 py-2">
          <h1 className="min-w-0 truncate text-sm font-semibold text-slate-900">{current ? idOf(current) : 'Choose a table'}</h1>
          <span className="flex-1" />
          {current?.kind === 'table' && page && <Button size="md" variant="outline" onClick={() => setRow(-1)}><Plus size={14} aria-hidden="true" /> New row</Button>}
          <Button aria-label="Refresh" title="Refresh" variant="outline" onClick={() => { setRow(null); setReload(n => n + 1) }}><RefreshCw size={14} aria-hidden="true" /></Button>
          <Button size="md" variant="outline" aria-expanded={sqlOpen} onClick={() => setSqlOpen(!sqlOpen)}><SquareTerminal size={14} aria-hidden="true" /> SQL</Button>
        </div>
        {page && (
          <form onSubmit={addFilter} aria-label="Filter rows" className="flex flex-wrap items-center gap-2 border-b border-slate-200 bg-white px-3 py-2">
            <select aria-label="Filter column" value={draft.column || page.columns[0]} onChange={e => setDraft({ ...draft, column: e.target.value })} className={`${small} max-w-40`}>
              {page.columns.map(c => <option key={c}>{c}</option>)}
            </select>
            <select aria-label="Filter condition" value={draft.op} onChange={e => setDraft({ ...draft, op: e.target.value })} className={small}>
              {operators.map(([v, label]) => <option key={v} value={v}>{label}</option>)}
            </select>
            {!noValue(draft.op) && <input aria-label="Filter value" value={draft.value} onChange={e => setDraft({ ...draft, value: e.target.value })} className={`${small} min-w-32 flex-1`} />}
            <Button type="submit" size="md" variant="outline">Add filter</Button>
            {view.filters.map((f, i) => (
              <span key={i} className="inline-flex items-center gap-1 rounded-full bg-indigo-50 pl-3 text-xs text-indigo-900">
                {f.column} {operators.find(o => o[0] === f.op)![1]} {noValue(f.op) ? '' : `“${f.value}”`}
                <button type="button" aria-label={`Remove filter on ${f.column}`} onClick={() => change({ filters: view.filters.filter((_, n) => n !== i) })}
                  className={`flex size-11 items-center justify-center rounded-full md:size-7 ${focusRing}`}><X size={12} aria-hidden="true" /></button>
              </span>
            ))}
          </form>
        )}
        <div className="px-3 empty:hidden"><Status message={message} /></div>
        {error && <p role="alert" className="m-3 rounded-md bg-red-50 px-3 py-2 font-mono text-xs whitespace-pre-wrap text-red-700">{error}</p>}

        <div className="relative flex min-h-0 flex-1">
          <div className="scroll-thin min-w-0 flex-1 overflow-auto bg-white">
            {!current ? <p className="p-6 text-center text-sm text-slate-600">Pick a table to see its rows, or open SQL.</p>
              : !page ? (!error && <p role="status" className="p-3 text-xs text-slate-600">Loading rows…</p>)
              : <>
                <Grid label={`Rows of ${idOf(current)}`} columns={page.columns} schema={page.schema} rows={page.rows}
                  sort={view.sort ? { column: view.sort, desc: view.desc } : undefined}
                  onSort={c => change({ sort: c, desc: view.sort === c && !view.desc })}
                  selected={row ?? undefined} onOpen={setRow} />
                {page.rows.length === 0 && <p className="p-6 text-center text-sm text-slate-600">{view.filters.length ? 'No rows match these filters.' : 'No rows in this table.'}</p>}
              </>}
          </div>
          {current && page && row !== null && (row === -1 || page.rows[row]) && (
            <RowPanel key={`${idOf(current)} ${row} ${reload}`} columns={page.schema} row={row === -1 ? undefined : page.rows[row]} onClose={() => setRow(null)}
              save={(key, old, set) => edit(row === -1 ? 'POST' : 'PUT', { key, old, set })}
              remove={key => edit('DELETE', { key })}
              onDone={text => { setRow(null); setMessage({ ok: true, text }); setReload(n => n + 1) }} />
          )}
        </div>

        {current && page && (
          <div className="flex flex-wrap items-center gap-3 border-t border-slate-200 bg-slate-50 px-3 py-1 text-xs tabular-nums text-slate-600">
            <span className="flex-1" role="status">{page.rows.length ? `Rows ${view.offset + 1}–${view.offset + page.rows.length}` : 'No rows'}</span>
            <Button size="md" variant="outline" disabled={view.offset === 0} onClick={() => change({ offset: Math.max(0, view.offset - PAGE) })}>Previous</Button>
            <Button size="md" variant="outline" disabled={!page.more} onClick={() => change({ offset: view.offset + PAGE })}>Next</Button>
          </div>
        )}

        {sqlOpen && (
          <SqlDrawer token={token} postgres={about.engine === 'PostgreSQL'} tables={(tables ?? []).map(t => t.name)} text={sqlText} onText={setSqlText}
            onClose={() => setSqlOpen(false)} onWrite={() => { setRow(null); setReload(n => n + 1) }} onEnded={onEnded} />
        )}
      </div>
    </div>
    </div>
  )
}
