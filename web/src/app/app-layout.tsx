import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useLocation } from 'wouter'
import { Bell, Box, Check, Database, Keyboard, PanelLeft, Play, Rocket, RotateCw, Search, Square, X } from 'lucide-react'
import { type Project, type Resource } from '@/types/resource'
import { navigation, type Section } from '@/config/navigation'
import { useApi } from '@/lib/use-api'
import { useSession } from '@/lib/auth'
import { NotificationsDialog } from '@/features/notifications/notifications'
import { markRead, type Notifications } from '@/features/notifications/api'
import { pinProject, pinService, setMainContainer, serviceAction, toResource, type ApiService, type ServiceAction } from '@/features/services/api'
import { usePins } from '@/features/services/use-pins'
import { readCollapsed, writeCollapsed } from './sidebar-state'
import { useIsMobile } from './use-is-mobile'
import { isEditable } from './keyboard'
import { AppContext } from '@/lib/app-context'
import { CertifiedContext, certifiedDomains } from '@/lib/certified'
import type { DomainStatus } from '@/features/domains/api'
import { Sidebar } from '@/components/layout/sidebar'
import { CommandPalette, type PaletteGroup } from '@/components/layout/command-palette'
import { AppHeader } from '@/components/layout/app-header'
import { EngineNotice } from '@/features/services/engine-notice'
import type { ResourceAction } from '@/types/resource'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { Dialog } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'

const verbs = { start: 'Start', stop: 'Stop', restart: 'Restart', deploy: 'Deploy' } as const

// palette levels: root, resource actions, action confirmation, shortcuts
type Page =
  | { kind: 'root' }
  | { kind: 'resource'; id: string }
  | { kind: 'confirm'; id: string; act: 'stop' | 'restart' | 'deploy' }
  | { kind: 'help' }

export function AppLayout({ children }: { children: ReactNode }) {
  const isMobile = useIsMobile()
  const [collapsed, setCollapsed] = useState(readCollapsed)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const services = useApi<ApiService[]>('/api/services', 3000)
  const projects = useApi<Project[]>('/api/projects', 10_000)
  const pinFailed = ({ name }: { name: string }, e: Error) => {
    log(`Failed to save the pin of ${name}: ${e.message}`)
    window.alert(`Failed to save the pin of ${name}: ${e.message}`)
  }
  const { items: resources, pin } = usePins((services.data ?? []).map(toResource), services.data,
    (r, on) => pinService(r.id, on).then(services.reload), pinFailed)
  const { items: folders, pin: pinFolder } = usePins(Array.isArray(projects.data) ? projects.data : [], projects.data,
    (p, on) => pinProject(p.id, on).then(projects.reload), pinFailed)
  const admin = useSession()?.role === 'admin'
  // the server refuses them to the others: their address answers with the session
  const notifications = useApi<Notifications>(admin ? '/api/notifications' : '/api/session', 5000)
  const events = admin && Array.isArray(notifications.data?.items) ? notifications.data : null
  const unread = events?.unread ?? 0
  // domains that have a certificate: their links use HTTPS. Only administrators can ask
  const certificates = useApi<DomainStatus[]>(admin ? '/api/domains/status' : '', 60_000)
  const [notificationsOpen, setNotificationsOpen] = useState(false)
  const [notice, setNotice] = useState('')
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [stack, setStack] = useState<Page[]>([{ kind: 'root' }])
  const [recent, setRecent] = useState<string[]>([])
  const [closedGroups, setClosedGroups] = useState<Record<string, boolean>>({})
  const toggleGroup = (id: string) => setClosedGroups(s => ({ ...s, [id]: !s[id] }))
  const [pending, setPending] = useState<Resource | null>(null)
  const h1Ref = useRef<HTMLHeadingElement>(null)
  const focusHeading = useRef(false)
  const page = stack[stack.length - 1]
  const [path, navigate] = useLocation()
  // the URL is the source of truth: /services/:id belongs to the Services section
  const current = navigation.find(n => n.path === `/${path.split('/')[1]}`)
  const section = current?.id
  // the sections of Server Settings keep the title of the page
  const isDetail = path !== (current?.path ?? path) && section !== 'settings'
  // the profile is reached from the user menu, not from the sidebar
  const title = path === '/profile' ? 'My profile' : current?.label

  useEffect(() => { writeCollapsed(collapsed) }, [collapsed])

  // no drawer on desktop: closing it avoids it reopening when back on mobile
  useEffect(() => { if (!isMobile) setDrawerOpen(false) }, [isMobile])

  // page change: focus goes to the H1, like traditional navigation
  useEffect(() => {
    if (!focusHeading.current) return
    focusHeading.current = false
    requestAnimationFrame(() => h1Ref.current?.focus())
  }, [path])

  // every palette opening starts from the root
  useEffect(() => { if (paletteOpen) setStack([{ kind: 'root' }]) }, [paletteOpen])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey)) return
      const key = e.key.toLowerCase()
      // the code editor keeps its own shortcuts, such as Ctrl+Shift+K
      if (key === 'k' && !e.shiftKey && !e.defaultPrevented) {
        e.preventDefault()
        setPaletteOpen(v => !v)
      } else if (key === 'b' && !isEditable(e.target)) {
        e.preventDefault()
        toggleSidebar()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [isMobile])

  const toggleSidebar = () => (isMobile ? setDrawerOpen(v => !v) : setCollapsed(v => !v))

  const select = (s: Section) => {
    const target = navigation.find(n => n.id === s)!.path
    if (target !== path) {
      focusHeading.current = true
      navigate(target)
    }
    setDrawerOpen(false)
  }

  const log = (msg: string) => {
    setNotice(msg)
  }
  // asks the server; the new status arrives with the next refresh
  const act = (r: Resource, action: ServiceAction) => serviceAction(r.id, action).then(
    () => {
      log(`${action[0].toUpperCase()}${action.slice(1)} requested · ${r.name}`)
      services.reload()
      return true
    },
    (e: Error) => {
      log(`Failed to ${action} ${r.name}: ${e.message}`)
      window.alert(`Failed to ${action} ${r.name}: ${e.message}`)
      return false
    },
  )
  const run = (r: Resource, action: ResourceAction | 'deploy') => { act(r, action) }

  // ---- palette ----
  const remember = (id: string) => setRecent(c => [id, ...c.filter(x => x !== id)].slice(0, 3))
  const push = (p: Page) => setStack(s => [...s, p])
  const back = () => setStack(s => (s.length > 1 ? s.slice(0, -1) : s))
  const openResource = (id: string) => { remember(id); push({ kind: 'resource', id }) }
  const byId = (id: string) => resources.find(r => r.id === id)
  const resourceIcon = (r: Resource) => (r.kind === 'app' ? Box : Database)

  const palette = (): { groups: PaletteGroup[]; title: string; placeholder: string } => {
    if (page.kind === 'root') {
      const recentRes = recent.map(byId).filter((r): r is Resource => Boolean(r))
      return {
        title: 'Commands',
        placeholder: 'Search commands or resources…',
        groups: [
          { heading: 'Recent', items: recentRes.map(r => ({
            id: `recent-${r.id}`, label: r.name, description: `${r.project || 'Uncategorized'} · ${r.domain}`,
            icon: resourceIcon(r), keepOpen: true, onSelect: () => openResource(r.id),
          })) },
          { heading: 'Navigation', items: navigation.map(n => ({
            id: `nav-${n.id}`, label: n.label, icon: n.icon, onSelect: () => select(n.id),
          })) },
          { heading: 'Resources', items: resources.map(r => ({
            id: `res-${r.id}`, label: r.name, description: `${r.project || 'Uncategorized'} · ${r.domain}`,
            keywords: [r.domain, r.source, r.project], icon: resourceIcon(r),
            keepOpen: true, onSelect: () => openResource(r.id),
          })) },
          { heading: 'Interface', items: [
            { id: 'ui-sidebar', label: collapsed ? 'Expand sidebar' : 'Collapse sidebar', shortcut: 'Ctrl/⌘ B', icon: PanelLeft, keywords: ['menu', 'sidebar'], onSelect: toggleSidebar },
            { id: 'ui-notifications', label: 'Notifications', description: unread > 0 ? `${unread} unread` : 'Nothing new', icon: Bell, keywords: ['alerts', 'activity'], onSelect: openNotifications },
          ] },
          { heading: 'Help', items: [
            { id: 'help-keys', label: 'Keyboard shortcuts', icon: Keyboard, keywords: ['shortcut', 'keys'], keepOpen: true, onSelect: () => push({ kind: 'help' }) },
          ] },
        ],
      }
    }
    if (page.kind === 'resource') {
      const r = byId(page.id)
      if (!r) return { groups: [], title: 'Resource', placeholder: 'Actions' }
      const act = (id: string, label: string, icon: PaletteGroup['items'][number]['icon'], a: 'start' | 'stop' | 'restart' | 'deploy') => ({
        id, label, icon, keepOpen: a !== 'start',
        onSelect: () => {
          if (a === 'start') { remember(r.id); run(r, 'start') }
          else push({ kind: 'confirm', id: r.id, act: a })
        },
      })
      const items = [
        r.status === 'stopped' ? act('act-start', 'Start', Play, 'start') : act('act-stop', 'Stop', Square, 'stop'),
        act('act-restart', 'Restart', RotateCw, 'restart'),
        act('act-deploy', 'Deploy', Rocket, 'deploy'),
      ]
      return { title: r.name, placeholder: `Actions for ${r.name}`, groups: [{ heading: r.name, items }] }
    }
    if (page.kind === 'confirm') {
      const r = byId(page.id)
      if (!r) return { groups: [], title: 'Confirm', placeholder: 'Confirm' }
      const verb = verbs[page.act]
      return {
        title: 'Confirm',
        placeholder: `Confirm: ${verb} ${r.name}`,
        groups: [{ heading: 'Confirm', items: [
          { id: 'confirm-yes', label: `Yes, ${verb.toLowerCase()} ${r.name}`, description: 'Takes effect on the server immediately', icon: Check, danger: true,
            onSelect: () => { remember(r.id); run(r, page.act) } },
          { id: 'confirm-no', label: 'Cancel', icon: X, keepOpen: true, onSelect: back },
        ] }],
      }
    }
    // help: reference only, no actions
    return {
      title: 'Shortcuts',
      placeholder: 'Keyboard shortcuts',
      groups: [{ heading: 'Keyboard', items: [
        { id: 'k-palette', label: 'Open commands', shortcut: 'Ctrl/⌘ K', icon: Search, keepOpen: true, onSelect: () => {} },
        { id: 'k-sidebar', label: 'Sidebar', shortcut: 'Ctrl/⌘ B', icon: PanelLeft, keepOpen: true, onSelect: () => {} },
        { id: 'k-back', label: 'Back to previous level', shortcut: '⌫', icon: X, keepOpen: true, onSelect: () => {} },
        { id: 'k-close', label: 'Close', shortcut: 'Esc', icon: X, keepOpen: true, onSelect: () => {} },
      ] }],
    }
  }
  const meta = palette()
  const resetKey = `${stack.length}-${page.kind}-${'id' in page ? page.id : ''}`

  // ---- notifications ----
  function openNotifications() {
    setNotificationsOpen(true)
  }
  // what arrives while the list is open is read too
  const newest = events?.items[0]?.id ?? 0
  useEffect(() => {
    if (notificationsOpen && unread > 0) markRead(newest).then(notifications.reload, () => {})
  }, [notificationsOpen, newest, unread, notifications.reload])

  return (
    <div className="flex h-screen bg-slate-50 text-slate-800 text-sm">
      <a href="#main" className={`sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded focus:bg-white focus:px-3 focus:py-2 focus:shadow ${focusRing}`}>
        Skip to content
      </a>

      {!isMobile && (
        <aside aria-label="Navigation" className={`flex flex-col border-r border-slate-200 bg-white p-3 transition-[width] duration-300 ease-in-out motion-reduce:transition-none ${collapsed ? 'w-14' : 'w-56'}`}>
          <Sidebar collapsed={collapsed} section={section} onSelect={select} closedGroups={closedGroups} onToggleGroup={toggleGroup} />
        </aside>
      )}

      {isMobile && (
        <Dialog
          open={drawerOpen}
          onClose={() => setDrawerOpen(false)}
          aria-label="Navigation menu"
          className="inset-y-0 left-0 m-0 h-dvh max-h-none w-72 max-w-[85vw] bg-white p-0 backdrop:bg-black/30"
        >
          <div className="relative flex h-full flex-col p-3">
            <div className="absolute top-2 right-2 z-10">
              <Button aria-label="Close menu" onClick={() => setDrawerOpen(false)}><X size={18} /></Button>
            </div>
            <Sidebar collapsed={false} section={section} onSelect={select} closedGroups={closedGroups} onToggleGroup={toggleGroup} />
          </div>
        </Dialog>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <AppHeader
          isMobile={isMobile}
          collapsed={collapsed}
          drawerOpen={drawerOpen}
          unread={unread}
          notice={notice}
          onToggleSidebar={toggleSidebar}
          onOpenPalette={() => setPaletteOpen(true)}
          onOpenNotifications={openNotifications}
        />

        <main id="main" tabIndex={0} className={`scroll-thin flex-1 overflow-auto p-6 rounded ${focusRing}`}>
          {title && !isDetail && (
            <h1 ref={h1Ref} tabIndex={-1} className="mb-4 text-2xl font-semibold tracking-tight focus:outline-none">{title}</h1>
          )}
          {/* on every page: without an engine and Caddy the panel can't run services.
              Not in Server Settings: its software list has the install buttons */}
          {path !== '/settings/software' && <EngineNotice />}
          <CertifiedContext value={certifiedDomains(certificates.data)}>
          <AppContext value={{
            resources, run, pin,
            projects: folders, pinProject: pinFolder,
            setMain: (r, container) => {
              setMainContainer(r.id, container).then(services.reload, (e: Error) => window.alert(`Failed to change the main service of ${r.name}: ${e.message}`))
            },
            loading: !services.data && !services.error, loadError: services.error, reload: () => { services.reload(); projects.reload() },
            remove: r => act(r, 'delete'),
            requestDeploy: setPending,
          }}>
            {children}
          </AppContext>
          </CertifiedContext>
        </main>
      </div>

      <NotificationsDialog
        open={notificationsOpen}
        onClose={() => setNotificationsOpen(false)}
        admin={admin}
        items={events?.items ?? []}
        error={admin ? notifications.error : ''}
        onChange={notifications.reload}
      />

      {pending && (
        <ConfirmDialog
          open
          title={`Deploy ${pending.name}?`}
          description="The service is built again if needed and its containers are replaced."
          confirmLabel="Start deploy"
          onCancel={() => setPending(null)}
          onConfirm={() => {
            run(pending, 'deploy')
            setPending(null)
          }}
        />
      )}
      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        title={meta.title}
        placeholder={meta.placeholder}
        groups={meta.groups}
        resetKey={resetKey}
        canGoBack={stack.length > 1}
        onBack={back}
      />
    </div>
  )
}
