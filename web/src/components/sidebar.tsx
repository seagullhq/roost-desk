import type { ReactNode } from 'react'
import { ChevronDown } from 'lucide-react'
import { navigation, type Section } from '../lib/roost-desk-data'
import { focusRing } from './ui/focus'

// id della nav: il toggle lo referenzia con aria-controls
export const NAV_ID = 'sidebar-nav'

type Props = {
  collapsed: boolean
  section: Section
  onSelect: (section: Section) => void
  // stato dei sottomenu tenuto dal genitore: true = chiuso. Assente = tutti aperti.
  closedGroups?: Record<string, boolean>
  onToggleGroup?: (id: string) => void
}

type NavItem = (typeof navigation)[number]
type Group = { item: NavItem; children: NavItem[] }

// le voci con child: true seguono il padre e finiscono nel suo sottomenu
const groups: Group[] = navigation.reduce<Group[]>((acc, item) => {
  if (item.child) acc[acc.length - 1]?.children.push(item)
  else acc.push({ item, children: [] })
  return acc
}, [])

// Le etichette restano nel DOM (nome accessibile invariato) e vengono chiuse con max-width + opacity.
// Il ritardo le fa seguire la larghezza della sidebar: in chiusura il testo resta mentre la sidebar si restringe,
// in apertura compare solo quando c'è spazio. Stessa durata e curva della larghezza (300ms, ease-in-out).
const labelBase = 'min-w-0 overflow-hidden whitespace-nowrap transition-[opacity,max-width] ease-in-out motion-reduce:transition-none motion-reduce:delay-0'
// chiusura: il testo resta un attimo mentre la sidebar si restringe. apertura: compare insieme alla larghezza.
const timing = (collapsed: boolean) => (collapsed ? 'delay-150 duration-150' : 'delay-0 duration-200')
const labelOpen = 'max-w-48 opacity-100'
const labelClosed = 'max-w-0 opacity-0'

export function Sidebar({ collapsed, section, onSelect, closedGroups = {}, onToggleGroup = () => {} }: Props) {
  const isOpen = (id: string) => !closedGroups[id]

  return (
    <div className="flex h-full flex-col">
      {/* stessa altezza (h-14) e bordo della topbar: la linea prosegue senza salti */}
      {/* padding fisso: il margine sinistro non cambia durante l'animazione, "f." resta sull'asse delle icone */}
      <div className="relative -mx-3 -mt-3 mb-3 flex h-14 items-center overflow-hidden border-b border-slate-200 px-5 text-base font-bold tracking-tight">
        <span aria-hidden="true" className={`absolute left-5 whitespace-nowrap transition-opacity ease-in-out motion-reduce:transition-none motion-reduce:delay-0 ${collapsed ? 'opacity-100' : 'opacity-0'} ${timing(collapsed)}`}>f.</span>
        <span className={`${labelBase} ${collapsed ? labelClosed : labelOpen} ${timing(collapsed)}`}>roost-desk</span>
      </div>

      <nav id={NAV_ID} aria-label="Principale">
        <ul className="flex flex-col gap-1">
          {groups.map(({ item, children }) => {
            const hasChildren = children.length > 0
            const open = isOpen(item.id)
            const subId = `sub-${item.id}`
            return (
              <li key={item.id} className="group relative">
                {hasChildren && !collapsed ? (
                  <div className={`flex items-center rounded-md hover:bg-slate-100 ${section === item.id ? 'bg-indigo-50 font-medium text-indigo-700' : ''}`}>
                    <NavButton item={item} active={section === item.id} collapsed={collapsed} onSelect={onSelect} flush />
                    <button
                      type="button"
                      aria-expanded={open}
                      aria-controls={subId}
                      aria-label={`${open ? 'Chiudi' : 'Apri'} il sottomenu di ${item.label}`}
                      onClick={() => onToggleGroup(item.id)}
                      className={`flex size-11 md:size-8 shrink-0 items-center justify-center rounded text-slate-500 ${focusRing}`}
                    >
                      <ChevronDown size={16} aria-hidden="true" className={`transition-transform motion-reduce:transition-none ${open ? 'rotate-180' : ''}`} />
                    </button>
                  </div>
                ) : (
                  <NavButton item={item} active={section === item.id} collapsed={collapsed} onSelect={onSelect} />
                )}
                {hasChildren && (open || collapsed) && (
                  <ul id={subId} className="mt-1 flex w-full flex-col gap-1">
                    {children.map(c => (
                      <li key={c.id} className="group relative w-full">
                        <NavButton item={c} active={section === c.id} collapsed={collapsed} onSelect={onSelect} child />
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            )
          })}
        </ul>
      </nav>
    </div>
  )
}

function NavButton({ item, active, collapsed, onSelect, child = false, flush = false }: {
  item: NavItem
  active: boolean
  collapsed: boolean
  onSelect: (s: Section) => void
  child?: boolean
  // dentro una riga con freccia: niente sfondo proprio, lo dà il contenitore
  flush?: boolean
}) {
  const Icon = item.icon
  return (
    <>
      <button
        type="button"
        onClick={() => onSelect(item.id)}
        aria-current={active ? 'page' : undefined}
        aria-describedby={collapsed ? `tip-${item.id}` : undefined}
        className={`relative flex min-h-11 md:min-h-8 w-full min-w-0 flex-1 items-center gap-2 rounded-md py-1.5 text-left ${child ? 'pl-7 pr-2 text-[13px]' : 'px-2'} ${focusRing} ${flush ? '' : 'hover:bg-slate-100'} ${!flush && active ? 'bg-indigo-50 font-medium text-indigo-700' : ''}`}
      >
        <Icon size={16} aria-hidden="true" className="shrink-0" />
        <span className={`${labelBase} ${collapsed ? labelClosed : labelOpen} ${timing(collapsed)}`}>{item.label}</span>
      </button>
      {collapsed && <Tooltip id={`tip-${item.id}`}>{item.label}</Tooltip>}
    </>
  )
}

function Tooltip({ id, children }: { id: string; children: ReactNode }) {
  return (
    <span
      role="tooltip"
      id={id}
      className="pointer-events-none invisible absolute top-1/2 left-full z-30 ml-2 -translate-y-1/2 rounded-md bg-slate-900 px-2 py-1 text-xs whitespace-nowrap text-white opacity-0 shadow transition-opacity duration-150 group-hover:visible group-hover:opacity-100 group-has-[:focus-visible]:visible group-has-[:focus-visible]:opacity-100 motion-reduce:transition-none"
    >
      {children}
    </span>
  )
}
