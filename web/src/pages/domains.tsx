import { useEffect, useRef, useState } from 'react'
import { Plus } from 'lucide-react'
import { Link } from 'wouter'
import { useApp } from '@/lib/app-context'
import { useApi } from '@/lib/use-api'
import type { EngineState } from '@/features/services/api'
import { BrandIcon } from '@/components/ui/brand-icon'
import { newId } from '@/lib/id'
import { defaultSite, initialSites, parseCaddyfile, toCaddyfile, validate, type Site, type SiteType } from '@/features/domains/sites'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { focusRing } from '@/components/ui/focus'
import { CaddyEditor } from '@/features/domains/caddy-editor'
import { SiteInspector } from '@/features/domains/site-inspector'
import { SitesTable } from '@/features/domains/sites-table'

type View = 'sites' | 'text'
// the text view is named after the web server in use. Only Caddy has an editor:
// the sites are not converted to the other formats yet
const SERVERS = {
  caddy: { name: 'Caddy', file: 'Caddyfile' },
  nginx: { name: 'nginx', file: 'nginx config' },
  apache: { name: 'Apache', file: 'Apache config' },
  traefik: { name: 'Traefik', file: 'Traefik config' },
}
const TYPE_LABEL: Record<SiteType, string> = { service: 'Service', static: 'Static', php: 'PHP' }

export default function Domains() {
  const { resources } = useApp()
  // the editor starts from the services: begin again when their list changes
  return <DomainsEditor key={resources.map(r => r.id).join()} />
}

function DomainsEditor() {
  const { resources } = useApp()
  // two views of the same data: the form rewrites the text, the text updates the form when valid
  const [sites, setSites] = useState<Site[]>(() => initialSites(resources))
  const [text, setText] = useState(() => toCaddyfile(initialSites(resources)))
  const [textErrors, setTextErrors] = useState<string[]>([])
  const [selectedId, setSelectedId] = useState<string | null>(() => sites[0]?.id ?? null)
  const [filter, setFilter] = useState('')
  const [view, setView] = useState<View>('sites')
  const [confirmDelete, setConfirmDelete] = useState(false)
  // empty while loading or without a web server: Caddy is shown
  const proxy = useApi<EngineState>('/api/engine', 10_000).data?.proxy
  const id = proxy === 'nginx' || proxy === 'apache' || proxy === 'traefik' ? proxy : 'caddy'
  const server = SERVERS[id]
  const views: { id: View; label: string }[] = [{ id: 'sites', label: 'Sites' }, { id: 'text', label: server.file }]
  const domainRef = useRef<HTMLInputElement>(null)
  const focusNew = useRef(false)

  const selected = sites.find(s => s.id === selectedId) ?? null
  const broken = sites.filter(s => Object.keys(validate(s, sites)).length > 0).length

  useEffect(() => {
    if (!focusNew.current) return
    focusNew.current = false
    domainRef.current?.focus()
  }, [selectedId])

  // edit from form or table: updates sites and rewrites the text
  const commit = (next: Site[]) => {
    setSites(next)
    setText(toCaddyfile(next))
    setTextErrors([])
  }

  // edit from text: updates sites if parseable, otherwise keeps the last valid version
  const onText = (value: string) => {
    setText(value)
    const parsed = parseCaddyfile(value, sites)
    setTextErrors(parsed.errors)
    if (parsed.errors.length === 0) {
      setSites(parsed.sites)
      if (!parsed.sites.some(s => s.id === selectedId)) setSelectedId(parsed.sites[0]?.id ?? null)
    }
  }

  const patch = (p: Partial<Site>) => {
    if (!selected) return
    commit(sites.map(s => (s.id === selected.id ? { ...s, ...p } : s)))
  }

  const changeType = (type: SiteType) => {
    if (!selected) return
    commit(sites.map(s => (s.id === selected.id
      ? { ...defaultSite(type, s.id, s.domain), securityHeaders: s.securityHeaders, extra: s.extra }
      : s)))
  }

  const addSite = (type: SiteType) => {
    const id = newId()
    // local placeholder domain: the block shows up in the text right away, rename it in the detail
    commit([...sites, defaultSite(type, id, `new-${sites.length + 1}.localhost`)])
    // stay on the current view: the block appears in text and table
    focusNew.current = true
    setSelectedId(id)
  }

  const removeSelected = () => {
    if (!selected) return
    const rest = sites.filter(s => s.id !== selected.id)
    commit(rest)
    setSelectedId(rest[0]?.id ?? null)
    setConfirmDelete(false)
  }

  return (
    <section aria-label="Domains and SSL" className="flex min-h-0 flex-col gap-3">
      <p className="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-900">
        <strong>Preview.</strong> This page is not connected to the server: nothing here is saved or sent to {server.name}, and it
        differs from the configuration in use. Services get their domain from the service form.
      </p>
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <div role="group" aria-label="View" className="inline-flex rounded-md border border-slate-200 bg-white p-0.5">
            {views.map(v => (
              <Button key={v.id} size="md" variant={view === v.id ? 'primary' : 'ghost'} aria-pressed={view === v.id}
                onClick={() => setView(v.id)} className="min-h-11 px-3 text-xs md:min-h-8">
                {v.label}
              </Button>
            ))}
          </div>
          {(['service', 'static', 'php'] as SiteType[]).map(t => (
            <Button key={t} size="md" onClick={() => addSite(t)} className={`min-h-11 px-3 text-xs md:min-h-8 ${focusRing}`}>
              <Plus size={14} aria-hidden="true" /> {TYPE_LABEL[t]}
            </Button>
          ))}
        </div>
        {proxy && (
          <p className="ml-auto flex items-center gap-2 text-xs text-slate-700">
            <BrandIcon brand={id} />{server.name} in use
            <Link href="/settings/software" className={`inline-flex min-h-11 items-center rounded text-indigo-700 underline md:min-h-8 ${focusRing}`}>Change web server</Link>
          </p>
        )}
        <p className="text-xs text-slate-500" role="status" aria-live="polite">
          {textErrors.length > 0
            ? `Text has ${textErrors.length} errors: the form shows the last valid version`
            : broken > 0 ? `${broken} sites with errors` : `${sites.length} sites · preview only`}
        </p>
      </header>

      {view === 'sites' && (
        // large screens: table and detail side by side, each with its own scroll, no page scroll
        <div className="grid min-h-0 gap-4 xl:h-[calc(100dvh-15rem)] xl:grid-cols-[minmax(0,1fr)_400px]">
          <div className="scroll-thin min-h-0 overflow-auto rounded-md border border-slate-200 bg-white p-3">
            <SitesTable sites={sites} selectedId={selectedId} onSelect={setSelectedId} filter={filter} onFilter={setFilter} />
          </div>
          <div className="scroll-thin min-h-0 overflow-auto rounded-md border border-slate-200 bg-white p-4">
            {selected ? (
              <SiteInspector
                site={selected}
                sites={sites}
                resources={resources}
                domainRef={domainRef}
                onPatch={patch}
                onChangeType={changeType}
                onDelete={() => setConfirmDelete(true)}
              />
            ) : (
              <p className="text-xs text-slate-500">No site selected. Add one with the buttons above.</p>
            )}
          </div>
        </div>
      )}

      {view === 'text' && id !== 'caddy' && (
        <section aria-labelledby="config-title" className="flex flex-col items-center gap-2 rounded-md border border-dashed border-slate-300 bg-white px-4 py-12 text-center">
          <BrandIcon brand={id} />
          <h2 id="config-title" className="text-sm font-semibold text-slate-900">{server.file}</h2>
          <p className="max-w-md text-xs text-slate-600">
            The editor for {server.name} is not available yet: sites are not converted from the Caddyfile. Use the Sites view.
          </p>
        </section>
      )}

      {view === 'text' && id === 'caddy' && (
        <section aria-labelledby="caddy-title" className="flex flex-col gap-2 rounded-md border border-slate-200 bg-white p-4">
          <h2 id="caddy-title" className="text-sm font-semibold text-slate-900">Caddyfile</h2>
          <CaddyEditor value={text} onChange={onText} invalid={textErrors.length > 0} describedBy="caddy-status" />
          <div id="caddy-status" role="status" aria-live="polite" className="text-xs">
            {textErrors.length > 0 ? (
              <ul className="list-disc pl-5 text-red-700">
                {textErrors.map((e, i) => <li key={i}>{e}</li>)}
              </ul>
            ) : (
              <p className="text-green-700">Text is valid · {sites.length} sites</p>
            )}
          </div>
          <p className="text-xs text-slate-500">
            Preview: these changes are not sent to Caddy yet. Directives the form doesn't know stay in the text as they are.
          </p>
        </section>
      )}

      <ConfirmDialog
        open={confirmDelete}
        title={`Delete ${selected?.domain.trim() || 'this site'}?`}
        description="The site is removed from this preview only. Nothing changes on the server."
        confirmLabel="Delete site"
        onConfirm={removeSelected}
        onCancel={() => setConfirmDelete(false)}
      />
    </section>
  )
}
