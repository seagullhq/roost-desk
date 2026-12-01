import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Trash2, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import type { Cell, Column, Values } from './api'

type Props = {
  columns: Column[]
  // absent: a new row
  row?: Cell[]
  onClose: () => void
  save: (key: Values, old: Values, set: Values) => Promise<unknown>
  remove: (key: Values) => Promise<unknown>
  onDone: (message: string) => void
}

// what a field holds: untouched (the default of a new row), NULL, or a text
type Field = { use: boolean; isNull: boolean; text: string }

export function RowPanel({ columns, row, onClose, save, remove, onDone }: Props) {
  const insert = !row
  const initial = (i: number): Field => ({ use: !insert, isNull: row ? row[i].v === null : false, text: row?.[i].v ?? '' })
  const [fields, setFields] = useState(() => columns.map((_, i) => initial(i)))
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [asking, setAsking] = useState(false)
  const title = useRef<HTMLHeadingElement>(null)
  useEffect(() => { title.current?.focus() }, [])

  const keys = columns.filter(c => c.key > 0)
  // a row is found again by its primary key, which must have been read whole
  const keyReadable = keys.length > 0 && columns.every((c, i) => c.key === 0 || (row && !row[i].cut && !row[i].binary))
  const editable = insert || keyReadable
  const key = (): Values => Object.fromEntries(columns.flatMap((c, i) => (c.key > 0 ? [[c.name, row![i].v]] : [])))
  const changed = columns.flatMap((_, i) => {
    const f = fields[i], before = initial(i)
    return f.use && (insert || f.isNull !== before.isNull || (!f.isNull && f.text !== before.text)) ? [i] : []
  })

  const run = (request: Promise<unknown>, message: string) => {
    setBusy(true)
    setError('')
    request.then(() => onDone(message), (e: Error) => { setError(e.message); setBusy(false); setAsking(false) })
  }
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const set: Values = Object.fromEntries(changed.map(i => [columns[i].name, fields[i].isNull ? null : fields[i].text]))
    const old: Values = insert ? {} : Object.fromEntries(changed.flatMap(i => (row[i].cut || row[i].binary ? [] : [[columns[i].name, row[i].v]])))
    run(save(insert ? {} : key(), old, set), insert ? 'Row added.' : 'Row saved.')
  }
  const set = (i: number, change: Partial<Field>) => setFields(f => f.map((x, n) => (n === i ? { ...x, ...change } : x)))

  return (
    <aside aria-label={insert ? 'New row' : 'Row'} onKeyDown={e => { if (e.key === 'Escape' && !asking) onClose() }}
      className="absolute inset-y-0 right-0 z-30 flex w-full max-w-96 flex-col border-l border-slate-200 bg-white shadow-xl @5xl:static @5xl:w-96 @5xl:shadow-none">
      <div className="flex items-center justify-between gap-2 border-b border-slate-200 px-3 py-1">
        <h2 ref={title} tabIndex={-1} className={`rounded text-sm font-semibold text-slate-900 ${focusRing}`}>{insert ? 'New row' : 'Row'}</h2>
        <Button aria-label="Close row" onClick={onClose}><X size={16} aria-hidden="true" /></Button>
      </div>
      <form onSubmit={submit} className="flex min-h-0 flex-1 flex-col">
        <div className="scroll-thin flex min-h-0 flex-1 flex-col gap-3 overflow-auto p-3">
          {!editable && <p className="rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800">This table has no primary key: its rows can be read, and changed only with SQL.</p>}
          {columns.map((c, i) => {
            const f = fields[i]
            const locked = !editable || Boolean(row?.[i].cut || row?.[i].binary)
            const long = f.text.length > 60 || f.text.includes('\n') || /json/i.test(c.type)
            const common = {
              id: `field-${i}`, value: f.isNull ? '' : f.text, disabled: locked || f.isNull || !f.use, className: `${inputClass} font-mono disabled:bg-slate-100`,
              placeholder: !f.use ? c.default || 'default' : f.isNull ? 'NULL' : '', spellCheck: false, autoCapitalize: 'off',
            }
            return (
              <div key={c.name} className="flex flex-col gap-1">
                <div className="flex items-baseline justify-between gap-2 text-xs">
                  <label htmlFor={common.id} className="break-all font-medium text-slate-900">{c.name}{c.key > 0 && <span className="ml-1 font-normal text-indigo-700">primary key</span>}</label>
                  <span className="shrink-0 text-slate-600">{c.type}</span>
                </div>
                {long ? <textarea {...common} rows={4} onChange={e => set(i, { text: e.target.value })} className={`${common.className} py-1`} />
                  : <input {...common} onChange={e => set(i, { text: e.target.value })} />}
                {row?.[i].binary ? <p className="text-xs text-slate-600">Binary value of {row[i].binary} bytes.</p>
                  : row?.[i].cut ? <p className="text-xs text-slate-600">Only the beginning is shown: change it with SQL.</p> : null}
                {!locked && (
                  <div className="flex gap-4 text-xs text-slate-600">
                    {insert && <label className="flex min-h-11 items-center gap-1.5 md:min-h-6"><input type="checkbox" aria-label={`Set ${c.name}`} checked={f.use} onChange={e => set(i, { use: e.target.checked })} /> Set a value</label>}
                    {c.nullable && f.use && <label className="flex min-h-11 items-center gap-1.5 md:min-h-6"><input type="checkbox" aria-label={`${c.name} is NULL`} checked={f.isNull} onChange={e => set(i, { isNull: e.target.checked })} /> NULL</label>}
                  </div>
                )}
              </div>
            )
          })}
        </div>
        {error && <p role="alert" className="break-words px-3 py-2 text-xs text-red-700">{error}</p>}
        {editable && (
          <div className="flex items-center justify-between gap-2 border-t border-slate-200 p-3">
            {!insert ? <Button size="md" variant="outline" className="text-red-700" onClick={() => setAsking(true)}><Trash2 size={14} aria-hidden="true" /> Delete</Button> : <span />}
            <Button type="submit" size="md" variant="primary" disabled={busy || (!insert && changed.length === 0)}>{insert ? 'Add row' : 'Save row'}</Button>
          </div>
        )}
      </form>
      {!insert && (
        <ConfirmDialog open={asking} title="Delete this row?" description="This can't be undone. Linked rows may be deleted too." confirmLabel="Delete row" danger busy={busy}
          onCancel={() => setAsking(false)} onConfirm={() => run(remove(key()), 'Row deleted.')} />
      )}
    </aside>
  )
}
