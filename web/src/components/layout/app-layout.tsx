import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useLocation } from 'wouter'
import { Bell, Box, Check, Database, Keyboard, Layers, PanelLeft, Play, Rocket, RotateCw, Search, Square, X } from 'lucide-react'
import { environments, initialDeploys, initialResources, navigation, type Deploy, type Environment, type Resource, type Section, type Status } from '../../lib/roost-desk-data'
import { readCollapsed, writeCollapsed } from '../../lib/sidebar-state'
import { useIsMobile } from '../../lib/use-is-mobile'
import { isEditable } from '../../lib/keyboard'
import { AppContext } from '../../lib/app-context'
import { Sidebar } from '../sidebar'
import { CommandPalette, type PaletteGroup } from '../command-palette'
import { AppHeader } from './app-header'
import type { ResourceAction } from '../resources/resource-row'
import { ConfirmDialog } from '../ui/confirm-dialog'
import { Dialog } from '../ui/dialog'
import { Button } from '../ui/button'
import { focusRing } from '../ui/focus'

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
  const [environment, setEnvironment] = useState<Environment>('Production')
  const [resources, setResources] = useState(initialResources)
  const [unread, setUnread] = useState(0)
  const [notice, setNotice] = useState('')
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [stack, setStack] = useState<Page[]>([{ kind: 'root' }])
  const [recent, setRecent] = useState<string[]>([])
  const [closedGroups, setClosedGroups] = useState<Record<string, boolean>>({})
  const toggleGroup = (id: string) => setClosedGroups(s => ({ ...s, [id]: !s[id] }))
  const [deploys, setDeploys] = useState<Record<string, Deploy[]>>(initialDeploys)
  const [pending, setPending] = useState<null | { kind: 'deploy'; resource: Resource } | { kind: 'rollback'; resource: Resource; deploy: Deploy }>(null)
  const timers = useRef<number[]>([])
  const h1Ref = useRef<HTMLHeadingElement>(null)
  const focusHeading = useRef(false)
  const page = stack[stack.length - 1]
  const [path, navigate] = useLocation()
  // the URL is the source of truth: /services/:id belongs to the Services section
  const current = navigation.find(n => n.path === `/${path.split('/')[1]}`)
  const section = current?.id
  const isDetail = path !== (current?.path ?? path)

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
      if (key === 'k') {
        e.preventDefault()
        setPaletteOpen(v => !v)
      } else if (key === 'b' && !isEditable(e.target)) {
        e.preventDefault()
        toggleSidebar()
      }
    }
    window.addEventListener('keydown', onKey)
    const pending = timers.current
    return () => {
      window.removeEventListener('keydown', onKey)
      pending.forEach(clearTimeout)
    }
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
    setUnread(n => n + 1)
    setNotice(msg)
  }
  const setStatusOf = (id: string, s: Status) =>
    setResources(c => c.map(r => (r.id === id ? { ...r, status: s } : r)))

  // deploy and rollback create a history entry and track its progress
  const startDeploy = (r: Resource, message: string, commit = Math.random().toString(16).slice(2, 9), branch = 'main') => {
    const id = `${r.id}-${Date.now()}`
    setStatusOf(r.id, 'building')
    setDeploys(c => ({ ...c, [r.id]: [{ id, commit, message, branch, author: 'Luca', ago: 'now', ts: Date.now(), status: 'building', progress: 0 }, ...(c[r.id] ?? [])] }))
    log(`Deploy started · ${r.name}`)
    const patch = (p: Partial<Deploy>) => setDeploys(c => ({ ...c, [r.id]: (c[r.id] ?? []).map(d => (d.id === id ? { ...d, ...p } : d)) }))
    timers.current.push(window.setTimeout(() => patch({ progress: 35 }), 800))
    timers.current.push(window.setTimeout(() => patch({ progress: 70 }), 1800))
    timers.current.push(window.setTimeout(() => {
      setDeploys(c => ({ ...c, [r.id]: (c[r.id] ?? []).map(d => {
        if (d.id === id) return { ...d, status: 'live' as const, progress: undefined, ago: 'now' }
        return d.status === 'live' ? { ...d, status: 'previous' as const } : d
      }) }))
      setStatusOf(r.id, 'running')
      log(`Deploy completed · ${r.name}`)
    }, 3000))
  }

  const rollback = (r: Resource, target: Deploy) => startDeploy(r, `Rollback to ${target.commit}`, target.commit, target.branch)

  const run = (r: Resource, act: ResourceAction | 'deploy') => {
    if (act === 'stop') { setStatusOf(r.id, 'stopped'); return log(`Stopped · ${r.name}`) }
    if (act === 'start') { setStatusOf(r.id, 'running'); return log(`Started · ${r.name}`) }
    if (act === 'deploy') return startDeploy(r, 'Manual deploy')
    // restart: no history entry
    setStatusOf(r.id, 'building')
    log(`Restart started · ${r.name}`)
    timers.current.push(window.setTimeout(() => {
      setStatusOf(r.id, 'running')
      log(`Restart completed · ${r.name}`)
    }, 3000))
  }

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
            id: `recent-${r.id}`, label: r.name, description: `${r.environment} · ${r.domain}`,
            icon: resourceIcon(r), keepOpen: true, onSelect: () => openResource(r.id),
          })) },
          { heading: 'Navigation', items: navigation.map(n => ({
            id: `nav-${n.id}`, label: n.label, icon: n.icon, onSelect: () => select(n.id),
          })) },
          { heading: 'Resources', items: resources.map(r => ({
            id: `res-${r.id}`, label: r.name, description: `${r.environment} · ${r.domain}`,
            keywords: [r.domain, r.source, r.environment], icon: resourceIcon(r),
            keepOpen: true, onSelect: () => openResource(r.id),
          })) },
          { heading: 'Environment', items: environments.map(e => ({
            id: `env-${e}`, label: `Switch to ${e}`, description: e === environment ? 'Current environment' : undefined,
            keywords: [e.toLowerCase()], icon: Layers, onSelect: () => setEnvironment(e),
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
    setUnread(0)
    requestAnimationFrame(() => document.getElementById('feed-title')?.focus())
  }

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
          environment={environment}
          unread={unread}
          notice={notice}
          onToggleSidebar={toggleSidebar}
          onOpenPalette={() => setPaletteOpen(true)}
          onOpenNotifications={openNotifications}
        />

        <main id="main" tabIndex={0} className={`scroll-thin flex-1 overflow-auto p-6 rounded ${focusRing}`}>
          {current && !isDetail && (
            <h1 ref={h1Ref} tabIndex={-1} className="mb-4 text-2xl font-semibold tracking-tight focus:outline-none">{current.label}</h1>
          )}
          <AppContext value={{
            resources, deploys, environment, setEnvironment, run,
            requestDeploy: resource => setPending({ kind: 'deploy', resource }),
            requestRollback: (resource, deploy) => setPending({ kind: 'rollback', resource, deploy }),
          }}>
            {children}
          </AppContext>
        </main>
      </div>

      {pending && (
        <ConfirmDialog
          open
          title={pending.kind === 'deploy' ? `Deploy ${pending.resource.name}?` : `Rollback ${pending.resource.name}?`}
          description={pending.kind === 'deploy'
            ? 'The new deploy will replace the live version when ready.'
            : `Return to version ${pending.deploy.commit}. Does not roll back migrations, storage or external services.`}
          confirmLabel={pending.kind === 'deploy' ? 'Start deploy' : 'Run rollback'}
          onCancel={() => setPending(null)}
          onConfirm={() => {
            if (pending.kind === 'deploy') run(pending.resource, 'deploy')
            else rollback(pending.resource, pending.deploy)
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
