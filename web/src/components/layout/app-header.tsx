import { Bell, Menu, PanelLeftClose, PanelLeftOpen, Search, Server } from 'lucide-react'
import { useSession } from '../../lib/auth'
import { UserMenu } from './user-menu'
import type { Environment } from '../../lib/roost-desk-data'
import { NAV_ID } from '../sidebar'
import { Badge } from '../ui/badge'
import { Button } from '../ui/button'
import { Kbd } from '../ui/kbd'

type Props = {
  isMobile: boolean
  collapsed: boolean
  drawerOpen: boolean
  environment: Environment
  unread: number
  notice: string
  onToggleSidebar: () => void
  onOpenPalette: () => void
  onOpenNotifications: () => void
}

export function AppHeader({
  isMobile, collapsed, drawerOpen, environment, unread, notice,
  onToggleSidebar, onOpenPalette, onOpenNotifications,
}: Props) {
  const session = useSession()
  const toggleLabel = isMobile ? 'Navigation menu' : collapsed ? 'Expand menu' : 'Collapse menu'
  const toggleExpanded = isMobile ? drawerOpen : !collapsed

  return (
    <header className="flex h-14 shrink-0 items-center gap-2 border-b border-slate-200 bg-white px-4">
      <Button onClick={onToggleSidebar} aria-controls={NAV_ID} aria-expanded={toggleExpanded} aria-label={toggleLabel}>
        {isMobile ? <Menu size={18} /> : collapsed ? <PanelLeftOpen size={17} /> : <PanelLeftClose size={17} />}
      </Button>

      {/* single server: the panel runs on the same host, so it's a label, not a switcher */}
      <span aria-hidden="true" className="mx-1 hidden h-4 w-px bg-slate-200 md:block" />
      <span className="flex min-w-0 items-center gap-1.5 text-sm text-slate-600" title="srv-production-01">
        <Server size={14} className="shrink-0" aria-hidden="true" />
        <span className="truncate">srv-production-01</span>
      </span>
      <span className="hidden sm:inline-flex">
        <Badge tone={environment === 'Production' ? 'warning' : 'neutral'}>
          <span className="sr-only">Environment: </span>{environment}
        </Badge>
      </span>

      <div className="ml-auto flex items-center gap-2">
        {/* mobile: icon like menu and bell. From md: field with label and shortcut, 224×32px */}
        <Button
          onClick={onOpenPalette}
          aria-label="Search"
          aria-keyshortcuts="Meta+K Control+K"
          className="w-11 justify-center px-0 text-slate-600 md:h-8 md:min-h-0 md:w-56 md:justify-start md:gap-2 md:border-slate-200 md:bg-white md:px-2.5 md:text-slate-500 md:hover:bg-slate-50 md:hover:text-slate-700"
        >
          <Search size={16} aria-hidden="true" className="shrink-0" />
          <span aria-hidden="true" className="hidden flex-1 truncate text-left md:inline">Search…</span>
          <Kbd fineOnly aria-hidden="true">⌘K</Kbd>
        </Button>

        <Button onClick={onOpenNotifications} aria-label={unread > 0 ? `Notifications, ${unread} unread` : 'Notifications'} className="relative">
          <Bell size={17} aria-hidden="true" />
          {unread > 0 && (
            <span aria-hidden="true" className="absolute top-0.5 right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-indigo-600 px-1 text-[10px] font-semibold text-white">
              {unread > 9 ? '9+' : unread}
            </span>
          )}
        </Button>
        {session && <UserMenu user={session} />}
        {/* announces new events only, not every update */}
        <p role="status" className="sr-only">{notice}</p>
      </div>
    </header>
  )
}
