import { useEffect, useRef, useState } from 'react'
import { Plus } from 'lucide-react'
import type { Resource } from '../../lib/roost-desk-data'
import { defaultSite, initialSites, parseCaddyfile, toCaddyfile, validate, type Site, type SiteType } from '../../lib/sites'
import { Button } from '../ui/button'
import { ConfirmDialog } from '../ui/confirm-dialog'
import { focusRing } from '../ui/focus'
import { CaddyEditor } from './caddy-editor'
import { SiteInspector } from './site-inspector'
import { SitesTable } from './sites-table'

type View = 'sites' | 'text'
const VIEWS: { id: View; label: string }[] = [
  { id: 'sites', label: 'Siti' },
  { id: 'text', label: 'Caddyfile' },
]
const TYPE_LABEL: Record<SiteType, string> = { service: 'Servizio', static: 'Statico', php: 'PHP' }

export function DomainsPage({ resources }: { resources: Resource[] }) {
  // due viste dello stesso dato: il modulo riscrive il testo, il testo aggiorna il modulo se è valido
  const [sites, setSites] = useState<Site[]>(() => initialSites(resources))
  const [text, setText] = useState(() => toCaddyfile(initialSites(resources)))
  const [textErrors, setTextErrors] = useState<string[]>([])
  const [selectedId, setSelectedId] = useState<string | null>(() => sites[0]?.id ?? null)
  const [filter, setFilter] = useState('')
  const [view, setView] = useState<View>('sites')
  const [confirmDelete, setConfirmDelete] = useState(false)
  const domainRef = useRef<HTMLInputElement>(null)
  const focusNew = useRef(false)

  const selected = sites.find(s => s.id === selectedId) ?? null
  const broken = sites.filter(s => Object.keys(validate(s, sites)).length > 0).length

  useEffect(() => {
    if (!focusNew.current) return
    focusNew.current = false
    domainRef.current?.focus()
  }, [selectedId])

  // modifica dal modulo o dalla tabella: aggiorna i siti e riscrive il testo
  const commit = (next: Site[]) => {
    setSites(next)
    setText(toCaddyfile(next))
    setTextErrors([])
  }

  // modifica dal testo: se è leggibile aggiorna i siti, altrimenti resta sull'ultima versione valida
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
    const id = crypto.randomUUID()
    // dominio segnaposto locale: il blocco compare subito nel testo, da rinominare nel dettaglio
    commit([...sites, defaultSite(type, id, `nuovo-${sites.length + 1}.localhost`)])
    // resta nella vista corrente: il blocco compare nel testo e nella tabella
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
    <section aria-label="Domini e SSL" className="flex min-h-0 flex-col gap-3">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <div role="group" aria-label="Vista" className="inline-flex rounded-md border border-slate-200 bg-white p-0.5">
            {VIEWS.map(v => (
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
        <p className="text-xs text-slate-500" role="status" aria-live="polite">
          {textErrors.length > 0
            ? `Testo con ${textErrors.length} errori: il modulo mostra l'ultima versione valida`
            : broken > 0 ? `${broken} siti con errori` : `${sites.length} siti · Caddy non ancora aggiornato`}
        </p>
      </header>

      {view === 'sites' && (
        // su schermi grandi: tabella e dettaglio affiancati, ciascuno con scorrimento proprio, senza scorrere la pagina
        <div className="grid min-h-0 gap-4 xl:h-[calc(100dvh-11rem)] xl:grid-cols-[minmax(0,1fr)_400px]">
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
              <p className="text-xs text-slate-500">Nessun sito selezionato. Aggiungine uno con i pulsanti in alto.</p>
            )}
          </div>
        </div>
      )}

      {view === 'text' && (
        <section aria-labelledby="caddy-title" className="flex flex-col gap-2 rounded-md border border-slate-200 bg-white p-4">
          <h2 id="caddy-title" className="text-sm font-semibold text-slate-900">Caddyfile</h2>
          <CaddyEditor value={text} onChange={onText} invalid={textErrors.length > 0} describedBy="caddy-status" />
          <div id="caddy-status" role="status" aria-live="polite" className="text-xs">
            {textErrors.length > 0 ? (
              <ul className="list-disc pl-5 text-red-700">
                {textErrors.map((e, i) => <li key={i}>{e}</li>)}
              </ul>
            ) : (
              <p className="text-green-700">Testo leggibile · {sites.length} siti</p>
            )}
          </div>
          <p className="text-xs text-slate-500">
            Anteprima: queste modifiche non sono ancora inviate a Caddy. Le direttive che il modulo non conosce restano nel testo così come sono.
          </p>
        </section>
      )}

      <ConfirmDialog
        open={confirmDelete}
        title={`Eliminare ${selected?.domain.trim() || 'questo sito'}?`}
        description="Il sito sparisce dalla configurazione alla prossima applicazione. Il servizio di destinazione non viene fermato."
        confirmLabel="Elimina sito"
        onConfirm={removeSelected}
        onCancel={() => setConfirmDelete(false)}
      />
    </section>
  )
}
