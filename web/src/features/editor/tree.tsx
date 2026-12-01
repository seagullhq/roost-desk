import { useState } from 'react'
import { ChevronRight, File, Folder, Lock } from 'lucide-react'
import { useApi } from '@/lib/use-api'
import { focusRing } from '@/components/ui/focus'
import { listUrl, type Listing } from '@/features/files/files'

type Props = { path: string; name: string; active: string; onOpen: (path: string) => void }

const row = `flex min-h-11 w-full items-center gap-1.5 rounded pr-2 text-left text-xs md:min-h-7 ${focusRing}`

// nested lists with a button for each folder: read only when opened
export function Tree(props: Props) {
  return (
    <ul className="text-slate-800">
      <TreeFolder {...props} level={0} initially />
    </ul>
  )
}

function TreeFolder({ path, name, active, onOpen, level, initially }: Props & { level: number; initially?: boolean }) {
  // the folders that lead to the shown file start open
  const [open, setOpen] = useState(initially || active.startsWith(`${path}/`))
  return (
    <li>
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className={`${row} hover:bg-slate-100`} style={{ paddingLeft: level * 12 + 4 }}>
        <ChevronRight size={14} aria-hidden="true" className={`shrink-0 text-slate-400 ${open ? 'rotate-90' : ''}`} />
        <Folder size={14} aria-hidden="true" className="shrink-0 fill-indigo-50 text-indigo-600" />
        <span className="truncate">{name}</span>
      </button>
      {open && <Children path={path} active={active} onOpen={onOpen} level={level + 1} />}
    </li>
  )
}

function Children({ path, active, onOpen, level }: Omit<Props, 'name'> & { level: number }) {
  const { data, error } = useApi<Listing>(listUrl(path))
  const indent = { paddingLeft: level * 12 + 22 }
  if (error) return <p role="alert" style={indent} className="py-1 text-xs text-red-700">{error}</p>
  if (!data) return <p role="status" style={indent} className="py-1 text-xs text-slate-500">Loading…</p>
  if (data.entries.length === 0) return <p style={indent} className="py-1 text-xs text-slate-500">Empty</p>
  return (
    <ul>
      {data.entries.map(e => e.type === 'dir' ? (
        <TreeFolder key={e.path} path={e.path} name={e.name} active={active} onOpen={onOpen} level={level} />
      ) : (
        <li key={e.path}>
          <button type="button" disabled={e.type !== 'file'} aria-current={e.path === active || undefined} onClick={() => onOpen(e.path)}
            title={e.type === 'database' ? 'Database, locked' : e.name}
            className={`${row} ${e.path === active ? 'bg-indigo-50 font-medium' : 'enabled:hover:bg-slate-100'} disabled:text-slate-400`} style={indent}>
            {e.type === 'database' ? <Lock size={14} aria-hidden="true" className="shrink-0" /> : <File size={14} aria-hidden="true" className="shrink-0 text-slate-500" />}
            <span className="truncate">{e.name}</span>
          </button>
        </li>
      ))}
      {data.truncated && <li style={indent} className="py-1 text-xs text-slate-500">More entries not shown</li>}
    </ul>
  )
}
