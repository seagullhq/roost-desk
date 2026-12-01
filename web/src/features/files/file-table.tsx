import { useState } from 'react'
import { Link } from 'wouter'
import { ArrowDown, ArrowUp, File, FileArchive, FileImage, FileText, Folder, Link2, Lock, Pencil, Trash2 } from 'lucide-react'
import { filesHref } from '@/lib/files-href'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'
import { formatSize, type Entry } from './files'

type Key = 'name' | 'size' | 'modified'

const icons: [RegExp, typeof File][] = [
  [/\.(png|jpe?g|gif|webp|svg|ico|avif)$/i, FileImage],
  [/\.(zip|tar|gz|bz2|xz|7z|rar)$/i, FileArchive],
  [/\.(txt|md|log|conf|ini|ya?ml|json|toml|env|html?|css|js|ts|php|py|sh|go|sql|xml)$/i, FileText],
]

function Icon({ entry }: { entry: Entry }) {
  const Glyph = entry.type === 'dir' ? Folder : entry.type === 'link' ? Link2 : entry.type === 'database' ? Lock : icons.find(([name]) => name.test(entry.name))?.[1] ?? File
  return <Glyph size={16} aria-hidden="true" className={`shrink-0 ${entry.type === 'dir' ? 'fill-indigo-50 text-indigo-600' : 'text-slate-500'}`} />
}

// folders stay first, whatever the order
export function sortEntries(entries: Entry[], key: Key, ascending: boolean) {
  const compare = (a: Entry, b: Entry) => key === 'size' ? a.size - b.size
    : key === 'modified' ? Date.parse(a.modified) - Date.parse(b.modified)
    : a.name.localeCompare(b.name, undefined, { numeric: true })
  return [...entries].sort((a, b) => Number(b.type === 'dir') - Number(a.type === 'dir') || (ascending ? compare(a, b) : -compare(a, b)))
}

type Props = {
  label: string
  entries: Entry[]
  selected?: string
  onOpen: (e: Entry) => void
  onRename: (e: Entry) => void
  onDelete: (e: Entry) => void
}

export function FileTable({ label, entries, selected, onOpen, onRename, onDelete }: Props) {
  const [sort, setSort] = useState<{ key: Key; ascending: boolean }>({ key: 'name', ascending: true })
  const rows = sortEntries(entries, sort.key, sort.ascending)

  const head = (key: Key, text: string, className: string) => {
    const active = sort.key === key
    const Arrow = sort.ascending ? ArrowUp : ArrowDown
    return (
      <th scope="col" aria-sort={active ? (sort.ascending ? 'ascending' : 'descending') : undefined} className={`px-3 font-medium ${className}`}>
        <button type="button" onClick={() => setSort({ key, ascending: active ? !sort.ascending : true })}
          className={`inline-flex min-h-11 items-center gap-1 rounded hover:text-slate-900 md:min-h-8 ${focusRing}`}>
          {text}{active && <Arrow size={12} aria-hidden="true" />}
        </button>
      </th>
    )
  }

  const name = `flex min-h-11 w-full min-w-0 items-center gap-2 rounded text-left text-slate-900 md:min-h-9 ${focusRing}`

  return (
    <div className="overflow-hidden rounded-lg border border-slate-200 bg-white">
      <table className="w-full table-fixed text-sm">
        <caption className="sr-only">{label}</caption>
        <thead>
          <tr className="border-b border-slate-200 text-left text-xs text-slate-500">
            {head('name', 'Name', '')}
            {head('size', 'Size', 'hidden w-28 @xl:table-cell')}
            {head('modified', 'Modified', 'hidden w-48 @2xl:table-cell')}
            <th scope="col" className="w-28 md:w-24"><span className="sr-only">Actions</span></th>
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-100">
          {rows.map(e => {
            const body = (
              <>
                <Icon entry={e} />
                <span className="min-w-0 truncate" title={e.name}>{e.name}</span>
                {e.link && e.type !== 'link' && <><Link2 size={12} aria-hidden="true" className="shrink-0 text-slate-400" /><span className="sr-only">(link)</span></>}
              </>
            )
            return (
              <tr key={e.path} className={`group ${selected === e.path ? 'bg-indigo-50' : 'hover:bg-slate-50'}`}>
                <th scope="row" className="px-3 text-left font-normal">
                  {e.type === 'dir' ? <Link href={filesHref(e.path)} className={`${name} font-medium hover:underline`}>{body}</Link>
                    : e.type === 'file' ? <button type="button" aria-current={selected === e.path || undefined} onClick={() => onOpen(e)} className={`${name} hover:underline`}>{body}</button>
                    : <div className={name}>{body}<span className="shrink-0 text-xs text-slate-500">{e.type === 'database' ? 'database, locked' : e.type === 'link' ? 'broken or outside link' : 'special file'}</span></div>}
                </th>
                <td className="hidden px-3 text-xs tabular-nums text-slate-600 @xl:table-cell">{e.type === 'file' || e.type === 'database' ? formatSize(e.size) : '—'}</td>
                <td className="hidden truncate px-3 text-xs tabular-nums text-slate-600 @2xl:table-cell"><time dateTime={e.modified}>{new Date(e.modified).toLocaleString()}</time></td>
                <td className="pr-2">
                  {/* always in the tab order; with a mouse, shown on the pointed or focused row */}
                  {e.type !== 'database' && <div className="flex justify-end md:opacity-0 md:group-focus-within:opacity-100 md:group-hover:opacity-100">
                    <Button aria-label={`Rename ${e.name}`} title="Rename" onClick={() => onRename(e)}><Pencil size={14} aria-hidden="true" /></Button>
                    <Button aria-label={`Delete ${e.name}`} title="Delete" className="hover:text-red-700" onClick={() => onDelete(e)}><Trash2 size={14} aria-hidden="true" /></Button>
                  </div>}
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
