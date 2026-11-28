import { useEffect, useRef, useState } from 'react'
import { Bell, Box, Check, Database, Keyboard, Layers, PanelLeft, Play, Rocket, RotateCw, Search, Square, X } from 'lucide-react'
import { environments, initialDeploys, initialResources, navigation, type Deploy, type Environment, type Resource, type Section, type Status } from './lib/roost-desk-data'
import { readCollapsed, writeCollapsed } from './lib/sidebar-state'
import { useIsMobile } from './lib/use-is-mobile'
import { isEditable } from './lib/keyboard'
import { Sidebar } from './components/sidebar'
import { CommandPalette, type PaletteGroup } from './components/command-palette'
import { AppHeader } from './components/layout/app-header'
import { ResourceRow, type ResourceAction } from './components/resources/resource-row'
import { ServicePage } from './components/resources/service-page'
import { navigate, serviceIdFromPath, usePath } from './lib/router'
import { ServerMetrics } from './components/layout/server-metrics'
import { ServerRail, ServerStatsSection } from './components/layout/server-rail'
import { ActivityFeed, type FeedItem } from './components/layout/activity-feed'
import { CertificatesPanel } from './components/layout/certificates-panel'
import { ConfirmDialog } from './components/ui/confirm-dialog'
import { Dialog } from './components/ui/dialog'
import { Button } from './components/ui/button'
import { focusRing } from './components/ui/focus'
import { DomainsPage } from './components/domains/domains-page'

const verbs = { start: 'Avvia', stop: 'Ferma', restart: 'Riavvia', deploy: 'Deploy' } as const

// livelli del palette: radice, azioni di una risorsa, conferma di un'azione, scorciatoie
type Page =
  | { kind: 'root' }
  | { kind: 'resource'; id: string }
  | { kind: 'confirm'; id: string; act: 'stop' | 'restart' | 'deploy' }
  | { kind: 'help' }

export function Dashboard() {
  const isMobile = useIsMobile()
  const [collapsed, setCollapsed] = useState(readCollapsed)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [section, setSection] = useState<Section>('projects')
  const [environment, setEnvironment] = useState<Environment>('Production')
  const [resources, setResources] = useState(initialResources)
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState<'all' | Status>('all')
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
  const path = usePath()
  const serviceId = serviceIdFromPath(path)
  // pannello destro solo nella Dashboard (non nelle altre sezioni né nel dettaglio servizio)
  const showRail = section === 'projects' && !serviceId

  useEffect(() => { writeCollapsed(collapsed) }, [collapsed])

  // /services apre direttamente la sezione Servizi
  useEffect(() => { if (path === '/services') setSection('services') }, [path])

  // su desktop il drawer non esiste: chiuderlo evita che si riapra al ritorno su mobile
  useEffect(() => { if (!isMobile) setDrawerOpen(false) }, [isMobile])

  // cambio pagina: il focus va all'H1, come per una navigazione tradizionale
  useEffect(() => {
    if (!focusHeading.current) return
    focusHeading.current = false
    requestAnimationFrame(() => h1Ref.current?.focus())
  }, [section])

  // ogni apertura del palette parte dalla radice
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
    navigate('/')
    if (s !== section) focusHeading.current = true
    setSection(s)
    setDrawerOpen(false)
  }

  const log = (msg: string) => {
    setUnread(n => n + 1)
    setNotice(msg)
  }
  const setStatusOf = (id: string, s: Status) =>
    setResources(c => c.map(r => (r.id === id ? { ...r, status: s } : r)))

  // deploy e rollback creano una voce nella cronologia e ne seguono l'avanzamento
  const startDeploy = (r: Resource, message: string, commit = Math.random().toString(16).slice(2, 9), branch = 'main') => {
    const id = `${r.id}-${Date.now()}`
    setStatusOf(r.id, 'building')
    setDeploys(c => ({ ...c, [r.id]: [{ id, commit, message, branch, author: 'Luca', ago: 'ora', ts: Date.now(), status: 'building', progress: 0 }, ...(c[r.id] ?? [])] }))
    log(`Deploy avviato · ${r.name}`)
    const patch = (p: Partial<Deploy>) => setDeploys(c => ({ ...c, [r.id]: (c[r.id] ?? []).map(d => (d.id === id ? { ...d, ...p } : d)) }))
    timers.current.push(window.setTimeout(() => patch({ progress: 35 }), 800))
    timers.current.push(window.setTimeout(() => patch({ progress: 70 }), 1800))
    timers.current.push(window.setTimeout(() => {
      setDeploys(c => ({ ...c, [r.id]: (c[r.id] ?? []).map(d => {
        if (d.id === id) return { ...d, status: 'live' as const, progress: undefined, ago: 'ora' }
        return d.status === 'live' ? { ...d, status: 'previous' as const } : d
      }) }))
      setStatusOf(r.id, 'running')
      log(`Deploy completato · ${r.name}`)
    }, 3000))
  }

  const rollback = (r: Resource, target: Deploy) => startDeploy(r, `Rollback a ${target.commit}`, target.commit, target.branch)

  const run = (r: Resource, act: ResourceAction | 'deploy') => {
    if (act === 'stop') { setStatusOf(r.id, 'stopped'); return log(`Fermato · ${r.name}`) }
    if (act === 'start') { setStatusOf(r.id, 'running'); return log(`Avviato · ${r.name}`) }
    if (act === 'deploy') return startDeploy(r, 'Deploy manuale')
    // riavvio: nessuna voce nella cronologia
    setStatusOf(r.id, 'building')
    log(`Riavvio avviato · ${r.name}`)
    timers.current.push(window.setTimeout(() => {
      setStatusOf(r.id, 'running')
      log(`Riavvio completato · ${r.name}`)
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
        title: 'Comandi',
        placeholder: 'Cerca comandi o risorse…',
        groups: [
          { heading: 'Recenti', items: recentRes.map(r => ({
            id: `recent-${r.id}`, label: r.name, description: `${r.environment} · ${r.domain}`,
            icon: resourceIcon(r), keepOpen: true, onSelect: () => openResource(r.id),
          })) },
          { heading: 'Navigazione', items: navigation.map(n => ({
            id: `nav-${n.id}`, label: n.label, icon: n.icon, onSelect: () => select(n.id),
          })) },
          { heading: 'Risorse', items: resources.map(r => ({
            id: `res-${r.id}`, label: r.name, description: `${r.environment} · ${r.domain}`,
            keywords: [r.domain, r.source, r.environment], icon: resourceIcon(r),
            keepOpen: true, onSelect: () => openResource(r.id),
          })) },
          { heading: 'Ambiente', items: environments.map(e => ({
            id: `env-${e}`, label: `Passa a ${e}`, description: e === environment ? 'Ambiente attuale' : undefined,
            keywords: [e.toLowerCase()], icon: Layers, onSelect: () => setEnvironment(e),
          })) },
          { heading: 'Interfaccia', items: [
            { id: 'ui-sidebar', label: collapsed ? 'Espandi barra laterale' : 'Comprimi barra laterale', shortcut: 'Ctrl/⌘ B', icon: PanelLeft, keywords: ['menu', 'sidebar'], onSelect: toggleSidebar },
            { id: 'ui-notifications', label: 'Notifiche', description: unread > 0 ? `${unread} non lette` : 'Nessuna nuova', icon: Bell, keywords: ['avvisi', 'attività'], onSelect: openNotifications },
          ] },
          { heading: 'Aiuto', items: [
            { id: 'help-keys', label: 'Scorciatoie da tastiera', icon: Keyboard, keywords: ['shortcut', 'tasti'], keepOpen: true, onSelect: () => push({ kind: 'help' }) },
          ] },
        ],
      }
    }
    if (page.kind === 'resource') {
      const r = byId(page.id)
      if (!r) return { groups: [], title: 'Risorsa', placeholder: 'Azioni' }
      const act = (id: string, label: string, icon: PaletteGroup['items'][number]['icon'], a: 'start' | 'stop' | 'restart' | 'deploy') => ({
        id, label, icon, keepOpen: a !== 'start',
        onSelect: () => {
          if (a === 'start') { remember(r.id); run(r, 'start') }
          else push({ kind: 'confirm', id: r.id, act: a })
        },
      })
      const items = [
        r.status === 'stopped' ? act('act-start', 'Avvia', Play, 'start') : act('act-stop', 'Ferma', Square, 'stop'),
        act('act-restart', 'Riavvia', RotateCw, 'restart'),
        act('act-deploy', 'Deploy', Rocket, 'deploy'),
      ]
      return { title: r.name, placeholder: `Azioni per ${r.name}`, groups: [{ heading: r.name, items }] }
    }
    if (page.kind === 'confirm') {
      const r = byId(page.id)
      if (!r) return { groups: [], title: 'Conferma', placeholder: 'Conferma' }
      const verb = verbs[page.act]
      return {
        title: 'Conferma',
        placeholder: `Conferma: ${verb} ${r.name}`,
        groups: [{ heading: 'Conferma', items: [
          { id: 'confirm-yes', label: `Sì, ${verb.toLowerCase()} ${r.name}`, description: 'Azione immediata sul server', icon: Check, danger: true,
            onSelect: () => { remember(r.id); run(r, page.act) } },
          { id: 'confirm-no', label: 'Annulla', icon: X, keepOpen: true, onSelect: back },
        ] }],
      }
    }
    // help: solo riferimento, nessuna azione
    return {
      title: 'Scorciatoie',
      placeholder: 'Scorciatoie da tastiera',
      groups: [{ heading: 'Tastiera', items: [
        { id: 'k-palette', label: 'Apri i comandi', shortcut: 'Ctrl/⌘ K', icon: Search, keepOpen: true, onSelect: () => {} },
        { id: 'k-sidebar', label: 'Barra laterale', shortcut: 'Ctrl/⌘ B', icon: PanelLeft, keepOpen: true, onSelect: () => {} },
        { id: 'k-back', label: 'Torna al livello precedente', shortcut: '⌫', icon: X, keepOpen: true, onSelect: () => {} },
        { id: 'k-close', label: 'Chiudi', shortcut: 'Esc', icon: X, keepOpen: true, onSelect: () => {} },
      ] }],
    }
  }
  const meta = palette()
  const resetKey = `${stack.length}-${page.kind}-${'id' in page ? page.id : ''}`

  // ---- notifiche ----
  function openNotifications() {
    setUnread(0)
    requestAnimationFrame(() => document.getElementById('feed-title')?.focus())
  }

  // ---- filtri e viste ----
  const visible = resources.filter(r =>
    r.environment === environment &&
    (section !== 'databases' || r.kind !== 'app') &&
    (status === 'all' || r.status === status) &&
    `${r.name} ${r.domain} ${r.source}`.toLowerCase().includes(search.toLowerCase()),
  )
  const running = resources.filter(r => r.status === 'running').length
  const isResourceSection = ['projects', 'services', 'databases'].includes(section)
  const sectionLabel = navigation.find(n => n.id === section)?.label
  const feed: FeedItem[] = resources.flatMap(r => (deploys[r.id] ?? []).map(d => ({
    id: d.id, app: r.name, text: d.message, status: d.status, ago: d.ago, ts: d.ts,
  })))

  return (
    <div className="flex h-screen bg-slate-50 text-slate-800 text-sm">
      <a href="#main" className={`sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded focus:bg-white focus:px-3 focus:py-2 focus:shadow ${focusRing}`}>
        Vai al contenuto
      </a>

      {!isMobile && (
        <aside aria-label="Navigazione" className={`flex flex-col border-r border-slate-200 bg-white p-3 transition-[width] duration-300 ease-in-out motion-reduce:transition-none ${collapsed ? 'w-14' : 'w-56'}`}>
          <Sidebar collapsed={collapsed} section={section} onSelect={select} closedGroups={closedGroups} onToggleGroup={toggleGroup} />
        </aside>
      )}

      {isMobile && (
        <Dialog
          open={drawerOpen}
          onClose={() => setDrawerOpen(false)}
          aria-label="Menu di navigazione"
          className="inset-y-0 left-0 m-0 h-dvh max-h-none w-72 max-w-[85vw] bg-white p-0 backdrop:bg-black/30"
        >
          <div className="relative flex h-full flex-col p-3">
            <div className="absolute top-2 right-2 z-10">
              <Button aria-label="Chiudi menu" onClick={() => setDrawerOpen(false)}><X size={18} /></Button>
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
          {serviceId ? (
            byId(serviceId) ? (
              <ServicePage
                resource={byId(serviceId)!}
                deploys={deploys[serviceId] ?? []}
                onBack={() => navigate('/')}
                onDeploy={() => setPending({ kind: 'deploy', resource: byId(serviceId)! })}
                onRollback={d => setPending({ kind: 'rollback', resource: byId(serviceId)!, deploy: d })}
                onAction={(a: ResourceAction) => run(byId(serviceId)!, a)}
              />
            ) : (
              <p className="text-slate-500">Servizio non trovato. <button type="button" className="text-indigo-600 underline" onClick={() => navigate('/')}>Torna alla lista</button></p>
            )
          ) : (<>
          <h1 ref={h1Ref} tabIndex={-1} className="mb-4 text-2xl font-semibold tracking-tight focus:outline-none">{sectionLabel}</h1>

          <div className={showRail ? "xl:grid xl:grid-cols-[minmax(0,1fr)_288px] xl:items-start xl:gap-6" : ""}>
          <div className="min-w-0">
          {showRail && <ServerMetrics running={running} total={resources.length} className="xl:hidden" />}

          {isResourceSection ? (
            <>
              <div className="mb-3 flex flex-wrap items-center gap-2">
                <div className="flex rounded-md border border-slate-200 bg-white p-0.5">
                  {environments.map(env => (
                    <Button key={env} size="md" variant={environment === env ? 'primary' : 'ghost'} aria-pressed={environment === env}
                      onClick={() => setEnvironment(env)} className="min-h-11 px-3 text-xs md:min-h-8">
                      {env}
                    </Button>
                  ))}
                </div>
                <input
                  aria-label="Filtra servizi o domini"
                  placeholder="Filtra servizi o domini…"
                  value={search}
                  onChange={e => setSearch(e.target.value)}
                  className={`min-h-11 min-w-40 flex-1 rounded-md border border-slate-200 bg-white px-3 text-xs md:min-h-8 ${focusRing}`}
                />
                <select aria-label="Filtra stato" value={status} onChange={e => setStatus(e.target.value as 'all' | Status)}
                  className={`shrink-0 min-h-11 rounded-md border border-slate-200 bg-white px-2 text-xs md:min-h-8 ${focusRing}`}>
                  <option value="all">Tutti gli stati</option>
                  <option value="running">In esecuzione</option>
                  <option value="building">In build</option>
                  <option value="stopped">Fermi</option>
                </select>
              </div>

              {visible.length === 0 ? (
                <p className="py-10 text-center text-slate-500">Nessuna risorsa corrisponde ai filtri.</p>
              ) : (
                <ul className="flex flex-col gap-2">
                  {visible.map(r => (
                    <ResourceRow
                      key={r.id}
                      resource={r}
                      deploys={deploys[r.id] ?? []}
                      onOpen={() => navigate(`/services/${r.id}`)}
                      onDeploy={() => setPending({ kind: 'deploy', resource: r })}
                      onAction={(a: ResourceAction) => run(r, a)}
                    />
                  ))}
                </ul>
              )}
            </>
          ) : section === 'network' ? (
            <DomainsPage resources={resources} />
          ) : (
            <p className="text-slate-500">Sezione non ancora implementata.</p>
          )}

          </div>
          {showRail && (
          <ServerRail>
            <ServerStatsSection running={running} total={resources.length} />
            <ActivityFeed items={feed} />
            <CertificatesPanel />
          </ServerRail>
          )}
          </div>
          </>)}
        </main>
      </div>

      {pending && (
        <ConfirmDialog
          open
          title={pending.kind === 'deploy' ? `Deploy di ${pending.resource.name}?` : `Rollback di ${pending.resource.name}?`}
          description={pending.kind === 'deploy'
            ? 'Il nuovo deploy sostituirà la versione attiva quando sarà pronto.'
            : `Torna alla versione ${pending.deploy.commit}. Non riporta indietro migrazioni, storage né servizi esterni.`}
          confirmLabel={pending.kind === 'deploy' ? 'Avvia deploy' : 'Esegui rollback'}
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
