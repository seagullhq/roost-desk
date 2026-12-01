import type { ReactNode } from 'react'
import { ChevronDown } from 'lucide-react'
import { navigation, type Section } from '@/config/navigation'
import { focusRing } from '@/components/ui/focus'

// nav id: the toggle references it with aria-controls
export const NAV_ID = 'sidebar-nav'

type Props = {
  collapsed: boolean
  section?: Section
  onSelect: (section: Section) => void
  // submenu state held by the parent: true = closed. Missing = all open.
  closedGroups?: Record<string, boolean>
  onToggleGroup?: (id: string) => void
}

type NavItem = (typeof navigation)[number]
type Group = { item: NavItem; children: NavItem[] }

// items with child: true follow their parent and go in its submenu
const groups: Group[] = navigation.reduce<Group[]>((acc, item) => {
  if (item.child) acc[acc.length - 1]?.children.push(item)
  else acc.push({ item, children: [] })
  return acc
}, [])

// Labels stay in the DOM (accessible name unchanged) and are collapsed with max-width + opacity.
// No delay: on collapse text fades quickly, before the sidebar gets narrow; on expand it grows with the width.
const labelBase = 'min-w-0 overflow-hidden whitespace-nowrap transition-[opacity,max-width] ease-in-out motion-reduce:transition-none motion-reduce:delay-0'
// collapse: text leaves at once. expand: appears along with the width.
const timing = (collapsed: boolean) => (collapsed ? 'duration-100' : 'duration-200')
const labelOpen = 'max-w-48 opacity-100'
const labelClosed = 'max-w-0 opacity-0'

export function Sidebar({ collapsed, section, onSelect, closedGroups = {}, onToggleGroup = () => {} }: Props) {
  const isOpen = (id: string) => !closedGroups[id]

  return (
    <div className="flex h-full flex-col">
      {/* same height (h-14) and border as the topbar: the line continues without jumps */}
      {/* fixed padding: the left margin doesn't change during the animation, "r." stays on the icon axis */}
      <div className="relative -mx-3 -mt-3 mb-3 flex h-14 items-center overflow-hidden border-b border-slate-200 px-5 text-base font-bold tracking-tight">
        <span aria-hidden="true" className={`absolute left-5 whitespace-nowrap transition-opacity ease-in-out motion-reduce:transition-none motion-reduce:delay-0 ${collapsed ? 'opacity-100' : 'opacity-0'} ${timing(collapsed)}`}>r.</span>
        <span className={`${labelBase} ${collapsed ? labelClosed : labelOpen} ${timing(collapsed)}`}>roost-desk</span>
      </div>

      <nav id={NAV_ID} aria-label="Main">
        <ul className="flex flex-col gap-1">
          {groups.map(({ item, children }) => {
            const hasChildren = children.length > 0
            const open = isOpen(item.id)
            const subId = `sub-${item.id}`
            return (
              <li key={item.id}>
                {/* own group: hovering a submenu item must not show the parent tooltip too */}
                <div className="group relative">
                  {hasChildren && !collapsed ? (
                    <div className={`flex items-center rounded-md hover:bg-slate-100 ${section === item.id ? 'bg-indigo-50 font-medium text-indigo-700' : ''}`}>
                      <NavButton item={item} active={section === item.id} collapsed={collapsed} onSelect={onSelect} flush />
                      <button
                        type="button"
                        aria-expanded={open}
                        aria-controls={subId}
                        aria-label={`${open ? 'Close' : 'Open'} ${item.label} submenu`}
                        onClick={() => onToggleGroup(item.id)}
                        className={`flex size-11 md:size-8 shrink-0 items-center justify-center rounded text-slate-500 ${focusRing}`}
                      >
                        <ChevronDown size={16} aria-hidden="true" className={`transition-transform motion-reduce:transition-none ${open ? 'rotate-180' : ''}`} />
                      </button>
                    </div>
                  ) : (
                    <NavButton item={item} active={section === item.id} collapsed={collapsed} onSelect={onSelect} />
                  )}
                </div>
                {hasChildren && (
                  // height animates between 0fr and 1fr. Closed: inert and invisible, so out of Tab order and screen readers.
                  // With the compact sidebar the submenu is always shown.
                  <div
                    id={subId}
                    inert={!(open || collapsed)}
                    className={`grid transition-[grid-template-rows,visibility] duration-200 ease-in-out motion-reduce:transition-none ${open || collapsed ? 'visible grid-rows-[1fr]' : 'invisible grid-rows-[0fr]'}`}
                  >
                    {/* clipped only when expanded: compact tooltips stick out of the sidebar */}
                    <div className={`min-h-0 ${collapsed ? '' : 'overflow-hidden'}`}>
                      <ul className="flex w-full flex-col gap-1 pt-1">
                        {children.map(c => (
                          <li key={c.id} className="group relative w-full">
                            <NavButton item={c} active={section === c.id} collapsed={collapsed} onSelect={onSelect} child />
                          </li>
                        ))}
                      </ul>
                    </div>
                  </div>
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
  // inside a row with an arrow: no own background, the container provides it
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
        className={`relative flex min-h-11 md:min-h-8 w-full min-w-0 flex-1 items-center gap-2 rounded-md py-1.5 text-left transition-[padding] duration-300 ease-in-out motion-reduce:transition-none ${child && !collapsed ? 'pl-7 pr-2 text-[13px]' : child ? 'px-2 text-[13px]' : 'px-2'} ${focusRing} ${child ? 'focus-visible:-outline-offset-2!' : ''} ${flush ? '' : 'hover:bg-slate-100'} ${!flush && active ? 'bg-indigo-50 font-medium text-indigo-700' : ''}`}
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
