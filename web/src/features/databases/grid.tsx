import { ArrowDown, ArrowUp, PanelRight } from 'lucide-react'
import { focusRing } from '@/components/ui/focus'
import type { Cell, Column } from './api'

export function CellText({ cell }: { cell: Cell }) {
  if (cell.v === null) return <span className="italic text-slate-600">NULL</span>
  if (cell.binary) return <span className="rounded bg-slate-200 px-1.5 text-slate-700">binary, {cell.binary} bytes</span>
  if (cell.v === '') return <span className="italic text-slate-600">empty</span>
  return <>{cell.v.length > 200 ? `${cell.v.slice(0, 200)}…` : cell.v}</>
}

type Props = {
  label: string
  columns: string[]
  schema?: Column[]
  rows: Cell[][]
  sort?: { column: string; desc: boolean }
  onSort?: (column: string) => void
  selected?: number
  onOpen?: (row: number) => void
}

export function Grid({ label, columns, schema, rows, sort, onSort, selected, onOpen }: Props) {
  return (
    <table className="min-w-full border-separate border-spacing-0 text-xs">
      <caption className="sr-only">{label}</caption>
      <thead>
        <tr>
          {onOpen && <th scope="col" className="sticky top-0 left-0 z-20 w-9 border-b border-slate-200 bg-slate-50"><span className="sr-only">Open row</span></th>}
          {columns.map((name, i) => {
            const info = schema?.[i]
            const active = sort?.column === name
            const Arrow = sort?.desc ? ArrowDown : ArrowUp
            const title = <><span className="font-medium text-slate-900">{name}</span>{info && <span className="font-normal text-slate-600">{info.type}</span>}{active && <Arrow size={12} aria-hidden="true" />}</>
            return (
              <th key={`${name} ${i}`} scope="col" aria-sort={active ? (sort.desc ? 'descending' : 'ascending') : undefined}
                className="sticky top-0 z-10 border-b border-slate-200 bg-slate-50 px-3 text-left whitespace-nowrap">
                {onSort ? <button type="button" onClick={() => onSort(name)} className={`inline-flex min-h-11 items-center gap-1.5 rounded md:min-h-8 ${focusRing}`}>{title}</button>
                  : <span className="inline-flex min-h-8 items-center gap-1.5">{title}</span>}
              </th>
            )
          })}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, r) => (
          <tr key={r} className={selected === r ? 'bg-indigo-50' : 'hover:bg-slate-100'}>
            {onOpen && (
              <td className="sticky left-0 border-b border-slate-100 bg-white px-1">
                <button type="button" aria-label={`Open row ${r + 1}`} aria-current={selected === r || undefined} onClick={() => onOpen(r)}
                  className={`flex size-11 items-center justify-center rounded text-slate-600 hover:bg-slate-100 md:size-7 ${focusRing}`}>
                  <PanelRight size={14} aria-hidden="true" />
                </button>
              </td>
            )}
            {row.map((cell, i) => (
              <td key={i} className="max-w-80 truncate border-b border-slate-100 px-3 py-1.5 font-mono text-slate-900" title={cell.v && !cell.binary ? cell.v.slice(0, 1000) : undefined}>
                <CellText cell={cell} />
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  )
}
