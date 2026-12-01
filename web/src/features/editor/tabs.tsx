import type { KeyboardEvent } from 'react'
import { X } from 'lucide-react'
import { focusRing } from '@/components/ui/focus'
import { dirty, type Buffer } from './store'

export const nameOf = (path: string) => path.slice(path.lastIndexOf('/') + 1)

type Props = { files: Buffer[]; active: string; panel: string; onSelect: (path: string) => void; onClose: (b: Buffer) => void }

// arrows move between the tabs, Delete closes the focused one
export function Tabs({ files, active, panel, onSelect, onClose }: Props) {
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const i = files.findIndex(f => f.path === active)
    const move = { ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: files.length - 1 }[e.key]
    if (move !== undefined) {
      e.preventDefault()
      const next = (move + files.length) % files.length
      onSelect(files[next].path)
      e.currentTarget.querySelectorAll<HTMLElement>('[role=tab]')[next]?.focus()
    } else if (e.key === 'Delete' && i >= 0) {
      onClose(files[i])
    }
  }
  return (
    <div role="tablist" aria-label="Open files" onKeyDown={onKey} className="scroll-thin flex min-w-0 overflow-x-auto border-b border-slate-200 bg-slate-50">
      {files.map(f => (
        <div key={f.path} role="presentation" className={`flex shrink-0 items-center border-r border-slate-200 ${f.path === active ? 'bg-white' : ''}`}>
          <button type="button" role="tab" aria-selected={f.path === active} aria-controls={panel} tabIndex={f.path === active ? 0 : -1}
            title={f.path} onClick={() => onSelect(f.path)}
            className={`flex min-h-11 items-center gap-2 pl-3 pr-1 text-xs md:min-h-9 ${f.path === active ? 'font-medium text-slate-900' : 'text-slate-600'} ${focusRing}`}>
            <span className="max-w-48 truncate">{nameOf(f.path)}</span>
            {dirty(f) && <><span aria-hidden="true" className="size-2 rounded-full bg-amber-700" /><span className="sr-only">, not saved</span></>}
          </button>
          {/* for the pointer: the keyboard uses Delete on the tab */}
          <button type="button" tabIndex={-1} aria-label={`Close ${nameOf(f.path)}`} onClick={() => onClose(f)}
            className={`mr-1 flex size-8 items-center justify-center rounded text-slate-500 hover:bg-slate-100 hover:text-slate-900 md:size-6 ${focusRing}`}>
            <X size={14} aria-hidden="true" />
          </button>
        </div>
      ))}
    </div>
  )
}
