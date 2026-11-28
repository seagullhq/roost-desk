import { useEffect, useState } from 'react'
import { Command, useCommandState } from 'cmdk'
import { ArrowLeft, Search, type LucideIcon } from 'lucide-react'
import { Dialog } from './ui/dialog'
import { Kbd } from './ui/kbd'
import { Button } from './ui/button'

export type PaletteItem = {
  id: string
  label: string
  description?: string
  keywords?: string[]
  shortcut?: string
  icon: LucideIcon
  danger?: boolean
  // se true il palette resta aperto dopo la selezione (cambio livello, annulla)
  keepOpen?: boolean
  onSelect: () => void
}

export type PaletteGroup = { heading: string; items: PaletteItem[] }

type Props = {
  open: boolean
  onClose: () => void
  title: string
  placeholder: string
  groups: PaletteGroup[]
  // cambia a ogni livello: resetta il campo di ricerca
  resetKey: string
  canGoBack: boolean
  onBack: () => void
}

const groupStyle =
  '[&_[cmdk-group-heading]]:block [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:pt-2 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-slate-500'

const itemStyle =
  'group relative flex h-11 md:h-10 cursor-pointer items-center gap-2 rounded-md px-2 text-slate-700 before:absolute before:inset-y-2 before:left-0 before:w-0.5 before:rounded-full data-[selected=true]:bg-indigo-50 data-[selected=true]:text-indigo-700 data-[selected=true]:before:bg-indigo-600'

// annuncia il numero di risultati dopo una breve pausa, non a ogni tasto
function Announcer() {
  const count = useCommandState(state => state.filtered.count)
  const [msg, setMsg] = useState('')
  useEffect(() => {
    const t = window.setTimeout(() => setMsg(count === 0 ? 'Nessun risultato' : `${count} risultati`), 300)
    return () => clearTimeout(t)
  }, [count])
  return <p role="status" aria-live="polite" className="sr-only">{msg}</p>
}

export function CommandPalette({ open, onClose, title, placeholder, groups, resetKey, canGoBack, onBack }: Props) {
  return (
    <Dialog
      open={open}
      onClose={onClose}
      aria-labelledby="palette-title"
      className="m-auto w-[min(36rem,calc(100%-2rem))] max-w-none overflow-visible border-0 bg-transparent p-0 text-left backdrop:bg-slate-900/40"
    >
      <h2 id="palette-title" className="sr-only">{title}</h2>
      <Command key={resetKey} loop={false} className="flex flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-xl">
        <div className="flex items-center gap-2 px-3 pt-3 pb-2">
          {canGoBack && (
            <Button size="sm" aria-label="Indietro" onClick={onBack} className="w-8 px-0">
              <ArrowLeft size={16} aria-hidden="true" />
            </Button>
          )}
          <Search size={16} aria-hidden="true" className="shrink-0 text-slate-500" />
          <Command.Input
            autoFocus
            placeholder={placeholder}
            aria-label={placeholder}
            onKeyDown={e => {
              // Backspace su campo vuoto torna indietro (IME escluso)
              if (e.nativeEvent.isComposing || e.keyCode === 229) return
              if (e.key === 'Backspace' && canGoBack && e.currentTarget.value === '') {
                e.preventDefault()
                onBack()
              }
            }}
            className="h-8 w-full bg-transparent text-sm text-slate-900 placeholder:text-slate-500 outline-none"
          />
        </div>

        <Command.List className="scroll-thin max-h-[360px] overflow-y-auto border-t border-slate-200 p-2">
          <Command.Empty className="px-2 py-6 text-center text-sm text-slate-500">Nessun risultato</Command.Empty>
          {groups.filter(g => g.items.length > 0).map(g => (
            <Command.Group key={g.heading} heading={g.heading} className={groupStyle}>
              {g.items.map(item => (
                <Command.Item
                  key={item.id}
                  value={[item.label, ...(item.keywords ?? []), item.id].join(' ')}
                  onSelect={() => {
                    item.onSelect()
                    if (!item.keepOpen) onClose()
                  }}
                  className={itemStyle}
                >
                  <item.icon size={16} aria-hidden="true" className={`shrink-0 ${item.danger ? 'text-red-600' : 'text-slate-500'} group-data-[selected=true]:text-current`} />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="truncate text-sm leading-tight">{item.label}</span>
                    {item.description && <span className="truncate text-xs leading-tight text-slate-600">{item.description}</span>}
                  </span>
                  {item.shortcut && <Kbd className="ml-auto">{item.shortcut}</Kbd>}
                </Command.Item>
              ))}
            </Command.Group>
          ))}
        </Command.List>

        <Announcer />

        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-slate-200 px-3 py-2 text-xs text-slate-500">
          <span><Kbd>↑↓</Kbd> naviga</span>
          <span><Kbd>↵</Kbd> seleziona</span>
          <span><Kbd>Esc</Kbd> chiudi</span>
          {canGoBack && <span><Kbd>⌫</Kbd> indietro</span>}
        </div>
      </Command>
    </Dialog>
  )
}
