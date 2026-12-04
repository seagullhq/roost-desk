import { useEffect, useRef, useState } from 'react'
import { Plus } from 'lucide-react'
import { Link } from 'wouter'
import { useApp } from '@/lib/app-context'
import { useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { BrandIcon } from '@/components/ui/brand-icon'
import { newId } from '@/lib/id'
import { abilities, defaultSite, parseCaddyfile, saveOrder, toCaddyfile, toDraft, toSite, validate, type Draft, type Site, type SiteType } from '@/features/domains/sites'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { focusRing } from '@/components/ui/focus'
import { CaddyEditor } from '@/features/domains/caddy-editor'
import { SiteInspector } from '@/features/domains/site-inspector'
import { SitesTable } from '@/features/domains/sites-table'
import { CertificatesCard } from '@/features/domains/certificates-card'
import { CertbotCard } from '@/features/domains/certbot-card'
import { PublicIpsCard } from '@/features/domains/public-ips-card'
import { DomainStatusPanel } from '@/features/domains/domain-status'
import { domainUrl, request, type Certificate, type Domains as Data, type DomainStatus } from '@/features/domains/api'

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
  if (useSession()?.role !== 'admin') return <p className="text-sm text-slate-600">Domains and certificates are managed by administrators only.</p>
  return <Load />
}

function Load() {
  const { data, error, reload } = useApi<Data>('/api/domains')
  if (error) {
    return (
      <div className="flex flex-wrap items-center gap-3">
        <p role="alert" className="text-sm text-red-700">{error}</p>
        <Button size="sm" variant="outline" onClick={reload}>Retry</Button>
      </div>
    )
  }
  if (!data) return <p role="status" className="text-xs text-slate-500">Loading…</p>
  return <DomainsEditor initial={data} />
}

// the sites on the server and the ones being edited
type Editing = { data: Data; saved: Draft[]; sites: Draft[]; text: string; textErrors: string[]; selectedId: string | null }

// selected: the domain to keep selected after a reload
function begin(data: Data, selected?: string): Editing {
  const sites = (data.sites ?? []).map(s => toDraft(s))
  const found = sites.find(s => s.domain === selected) ?? sites[0]
  return { data, saved: sites, sites, text: toCaddyfile(sites), textErrors: [], selectedId: found?.id ?? null }
}

const same = (a: Site, b: Site) => JSON.stringify(toSite(a)) === JSON.stringify(toSite(b))

function DomainsEditor({ initial }: { initial: Data }) {
  const { resources } = useApp()
  // two views of the same data: the form rewrites the text, the text updates the form when valid
  const [state, setState] = useState(() => begin(initial))
  const { data, saved, sites, text, textErrors, selectedId } = state
  const [filter, setFilter] = useState('')
  const [view, setView] = useState<View>('sites')
  const [confirm, setConfirm] = useState<'delete' | 'save' | null>(null)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState('')
  const status = useApi<DomainStatus[]>('/api/domains/status', 15_000)
  const certificates = useApi<Certificate[]>('/api/certificates', 10_000)
  const certificateList = Array.isArray(certificates.data) ? certificates.data : null
  const caddy = data.proxy === 'caddy'
  const id = data.proxy === 'nginx' || data.proxy === 'apache' || data.proxy === 'traefik' ? data.proxy : 'caddy'
  const server = SERVERS[id]
  const views: { id: View; label: string }[] = [{ id: 'sites', label: 'Sites' }, { id: 'text', label: server.file }]
  const types: SiteType[] = abilities(data.proxy).files ? ['service', 'static', 'php'] : ['service']
  const domainRef = useRef<HTMLInputElement>(null)
  const focusNew = useRef(false)

  const byDomain = new Map((Array.isArray(status.data) ? status.data : []).map(s => [s.domain.toLowerCase(), s]))
  const unsaved = (s: Draft) => {
    const before = s.orig === null ? undefined : saved.find(o => o.orig === s.orig)
    return !before || !same(s, before)
  }
  const changed = sites.filter(unsaved)
  const removed = saved.filter(o => !sites.some(s => s.orig === o.orig))
  const pending = changed.length + removed.length
  const selected = sites.find(s => s.id === selectedId) ?? null
  const selectedDomain = selected?.domain
  const broken = changed.filter(s => Object.keys(validate(s, sites)).length > 0).length
  const lockedRemoval = removed.find(s => s.primary)

  useEffect(() => {
    if (!focusNew.current) return
    focusNew.current = false
    domainRef.current?.focus()
  }, [selectedId])

  // reads the server again; the edits are replaced
  const refresh = async (select?: string) => {
    const next: Data = await (await request('GET', '/api/domains')).json()
    setState(begin(next, select))
  }

  // only the addresses are read again: the edits stay
  const reloadAddresses = async () => {
    try {
      const next: Data = await (await request('GET', '/api/domains')).json()
      setState(s => ({ ...s, data: { ...s.data, serverIps: next.serverIps, publicIps: next.publicIps } }))
      status.reload()
    } catch (e) {
      setFailed((e as Error).message)
    }
  }

  // services changed elsewhere: their domains are read again, once there are no edits to keep
  const services = resources.map(r => `${r.id} ${r.domain}`).join()
  const seen = useRef(services)
  useEffect(() => {
    if (seen.current === services || pending > 0 || textErrors.length > 0 || busy) return
    seen.current = services
    refresh(selectedDomain).catch((e: Error) => setFailed(e.message))
  }, [services, pending, textErrors.length, busy, selectedDomain])

  // edit from form or table: updates sites and rewrites the text
  const commit = (next: Draft[], select = selectedId) => {
    setFailed('')
    setState(s => ({ ...s, sites: next, text: toCaddyfile(next), textErrors: [], selectedId: select }))
  }

  // edit from text: updates sites if parseable, otherwise keeps the last valid version
  const onText = (value: string) => {
    setFailed('')
    const parsed = parseCaddyfile(value, sites, saved)
    setState(s => {
      if (parsed.errors.length > 0) return { ...s, text: value, textErrors: parsed.errors }
      const keep = parsed.sites.some(x => x.id === s.selectedId) ? s.selectedId : parsed.sites[0]?.id ?? null
      return { ...s, text: value, textErrors: [], sites: parsed.sites, selectedId: keep }
    })
  }

  const patch = (p: Partial<Draft>) => {
    if (!selected) return
    commit(sites.map(s => (s.id === selected.id ? { ...s, ...p } : s)))
  }

  const changeType = (kind: SiteType) => {
    if (!selected) return
    const { id, orig, domain, forceHttps, hsts, www, certificate, securityHeaders, extra } = selected
    patch({ ...defaultSite(kind, id, domain), orig, forceHttps, hsts, www, certificate, securityHeaders, extra })
  }

  const addSite = (kind: SiteType) => {
    const id = newId()
    // stay on the current view: the block appears in text and table
    focusNew.current = true
    // local placeholder domain: the block shows up in the text right away, rename it in the detail
    commit([...sites, defaultSite(kind, id, `new-${sites.length + 1}.localhost`)], id)
  }

  // drops a deleted site, keeping the other edits
  const drop = (gone: Draft) => {
    setState(s => {
      const rest = s.sites.filter(x => x.id !== gone.id)
      return {
        ...s, saved: s.saved.filter(o => gone.orig === null || o.orig !== gone.orig), sites: rest,
        text: toCaddyfile(rest), textErrors: [], selectedId: rest[0]?.id ?? null,
      }
    })
    setConfirm(null)
  }

  const removeSelected = async () => {
    if (!selected) return
    if (selected.orig === null) return drop(selected)
    setBusy(true)
    try {
      await request('DELETE', domainUrl(selected.orig))
      drop(selected)
      status.reload()
    } catch (e) {
      setFailed((e as Error).message)
    }
    setBusy(false)
  }

  // one request per site; what the server accepted is recorded, so a failure leaves only the rest to save
  const save = async () => {
    setConfirm(null)
    // checked before anything is sent
    const { order, cycle } = saveOrder(changed, saved)
    if (cycle.length > 0) {
      setFailed(`${cycle.join(', ')} exchange their domains, which can't be saved at once: give one of them a temporary domain, save, then set the final one. Nothing was saved.`)
      return
    }
    setBusy(true)
    setFailed('')
    let current = ''
    try {
      for (const old of removed) {
        current = old.domain
        await request('DELETE', domainUrl(old.domain))
        setState(s => ({ ...s, saved: s.saved.filter(o => o.orig !== old.orig) }))
      }
      // a renamed domain is free for the site that takes it
      for (const site of order) {
        current = site.domain
        // the server stores domains in lowercase
        const body = { ...toSite(site), domain: site.domain.trim().toLowerCase() }
        if (site.orig === null) await request('POST', '/api/domains', body)
        else await request('PUT', domainUrl(site.orig), body)
        const done: Draft = { ...body, id: site.id, orig: body.domain }
        setState(s => ({
          ...s,
          saved: [...s.saved.filter(o => site.orig === null || o.orig !== site.orig), done],
          sites: s.sites.map(x => (x.id === site.id ? done : x)),
        }))
      }
      current = ''
      await refresh(selected?.domain.trim().toLowerCase())
    } catch (e) {
      setFailed(`${current ? `${current}: ` : ''}${(e as Error).message}`)
    }
    status.reload()
    setBusy(false)
  }

  const discard = () => {
    setFailed('')
    setState(s => begin({ ...s.data, sites: s.saved }, selected?.domain))
  }

  const blocked = textErrors.length > 0
    ? `Text has ${textErrors.length} errors: the form shows the last valid version`
    : lockedRemoval ? `${lockedRemoval.domain} is the domain of a service and can't be removed here`
      : broken > 0 ? `${broken} sites with errors` : ''

  return (
    <section aria-label="Domains and SSL" className="flex min-h-0 flex-col gap-3">
      {data.firewallWarning && (
        <p role="alert" className="rounded-md bg-amber-100 px-3 py-2 text-xs text-amber-800">
          {data.firewallWarning} <Link href="/firewall" className={`rounded font-medium underline ${focusRing}`}>Open the firewall</Link>
        </p>
      )}
      {!data.proxy && (
        <p className="rounded-md bg-amber-100 px-3 py-2 text-xs text-amber-800">
          No web server is installed. <Link href="/settings/software" className={`rounded font-medium underline ${focusRing}`}>Install one from Server Settings</Link>.
        </p>
      )}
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
          {types.map(t => (
            <Button key={t} size="md" disabled={busy} onClick={() => addSite(t)} className={`min-h-11 px-3 text-xs md:min-h-8 ${focusRing}`}>
              <Plus size={14} aria-hidden="true" /> {TYPE_LABEL[t]}
            </Button>
          ))}
          <Button size="md" variant="primary" disabled={busy || pending === 0 || blocked !== ''} className="min-h-11 px-3 text-xs md:min-h-8"
            onClick={() => (removed.length > 0 ? setConfirm('save') : save())}>
            {busy ? 'Saving…' : 'Save changes'}
          </Button>
          {(pending > 0 || textErrors.length > 0) && (
            <Button size="md" variant="outline" disabled={busy} onClick={discard} className="min-h-11 px-3 text-xs md:min-h-8">Discard</Button>
          )}
        </div>
        {data.proxy && (
          <p className="ml-auto flex items-center gap-2 text-xs text-slate-700">
            <BrandIcon brand={id} />{server.name} in use
            <Link href="/settings/software" className={`inline-flex min-h-11 items-center rounded text-indigo-700 underline md:min-h-8 ${focusRing}`}>Change web server</Link>
          </p>
        )}
        <p className="text-xs text-slate-500" role="status" aria-live="polite">
          {blocked || (pending > 0 ? `${pending} unsaved changes` : `${sites.length} sites`)}
        </p>
      </header>
      {failed && confirm !== 'delete' && <p role="alert" className="max-h-40 overflow-auto text-xs break-words whitespace-pre-wrap text-red-700">Failed: {failed}</p>}
      <p className="text-xs text-slate-500">
        {data.serverIps?.length ? <>Point the DNS of each domain to <span className="font-mono break-all">{data.serverIps.join(', ')}</span>. </> : null}
        <Link href="/settings" className={`rounded text-indigo-700 underline ${focusRing}`}>Certificate email and staging</Link>
      </p>

      {view === 'sites' && (
        // large screens: table and detail side by side, each with its own scroll
        <div inert={busy} className="grid min-h-0 gap-4 xl:h-[calc(100dvh-17rem)] xl:shrink-0 xl:grid-cols-[minmax(0,1fr)_400px]">
          <div className="scroll-thin min-h-0 overflow-auto rounded-md border border-slate-200 bg-white p-3">
            <SitesTable sites={sites} status={byDomain} unsaved={unsaved} selectedId={selectedId}
              onSelect={selectedId => setState(s => ({ ...s, selectedId }))} filter={filter} onFilter={setFilter} />
          </div>
          <div className="scroll-thin min-h-0 overflow-auto rounded-md border border-slate-200 bg-white p-4">
            {selected ? (
              <SiteInspector
                site={selected}
                sites={sites}
                resources={resources}
                certificates={certificateList ?? []}
                proxy={data.proxy}
                status={selected.orig !== null && (
                  <DomainStatusPanel key={selected.orig} domain={selected.orig} status={byDomain.get(selected.orig.toLowerCase())}
                    error={status.error} onRetried={status.reload} />
                )}
                domainRef={domainRef}
                onPatch={patch}
                onChangeType={changeType}
                onDelete={() => { setFailed(''); setConfirm('delete') }}
              />
            ) : (
              <p className="text-xs text-slate-500">No site selected. Add one with the buttons above.</p>
            )}
          </div>
        </div>
      )}

      {view === 'text' && !caddy && (
        <section aria-labelledby="config-title" className="flex flex-col items-center gap-2 rounded-md border border-dashed border-slate-300 bg-white px-4 py-12 text-center">
          <BrandIcon brand={id} />
          <h2 id="config-title" className="text-sm font-semibold text-slate-900">{server.file}</h2>
          <p className="max-w-md text-xs text-slate-600">
            {data.proxy
              ? `The editor for ${server.name} is not available yet: sites are not converted from the Caddyfile. Use the Sites view.`
              : 'The Caddyfile editor needs Caddy. Use the Sites view.'}
          </p>
        </section>
      )}

      {view === 'text' && caddy && (
        <section inert={busy} aria-labelledby="caddy-title" className="flex flex-col gap-2 rounded-md border border-slate-200 bg-white p-4">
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
            Changes are sent to Caddy with Save changes. This is a view of the sites, not the file on the server: redirects and
            certificate choices are set in the Sites view. Directives the form doesn't know stay in the text as they are.
          </p>
        </section>
      )}

      <CertificatesCard certificates={certificateList} error={certificates.error} reload={certificates.reload} />

      <CertbotCard />

      <PublicIpsCard saved={data.publicIps ?? []} onSaved={reloadAddresses} />

      <ConfirmDialog
        open={confirm === 'delete'}
        title={`Delete ${selected?.domain.trim() || 'this site'}?`}
        description={selected?.orig === null ? 'The site was never saved: nothing changes on the server.' : 'The site is removed from the server immediately.'}
        confirmLabel="Delete site"
        danger
        busy={busy}
        error={failed}
        onConfirm={removeSelected}
        onCancel={() => { setFailed(''); setConfirm(null) }}
      />
      <ConfirmDialog
        open={confirm === 'save'}
        title="Save and remove sites?"
        description={`These sites are removed from the server: ${removed.map(s => s.domain).join(', ')}.`}
        confirmLabel="Save and remove"
        danger
        onConfirm={save}
        onCancel={() => setConfirm(null)}
      />
    </section>
  )
}
