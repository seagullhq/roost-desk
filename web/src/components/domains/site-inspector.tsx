import type { ReactNode, RefObject } from 'react'
import { Trash2 } from 'lucide-react'
import type { Resource } from '../../lib/roost-desk-data'
import { certStatus, validate, type FieldErrors, type Site, type SiteType } from '../../lib/sites'
import { Badge } from '../ui/badge'
import { Button } from '../ui/button'
import { focusRing } from '../ui/focus'

const inputClass = `min-h-11 md:min-h-8 w-full min-w-0 rounded-md border bg-white px-2 text-base md:text-xs ${focusRing}`
const borderFor = (err?: string) => (err ? 'border-red-400' : 'border-slate-200')

type Props = {
  site: Site
  sites: Site[]
  resources: Resource[]
  domainRef: RefObject<HTMLInputElement | null>
  onPatch: (p: Partial<Site>) => void
  onChangeType: (t: SiteType) => void
  onDelete: () => void
}

// Pannello di dettaglio del sito selezionato: tutti i campi del tipo, senza scorrimento della pagina
export function SiteInspector({ site, sites, resources, domainRef, onPatch, onChangeType, onDelete }: Props) {
  const errors: FieldErrors = validate(site, sites)
  const cert = certStatus(site.domain)
  const targets = resources.filter(r => r.port)

  return (
    <form aria-labelledby="site-title" onSubmit={e => e.preventDefault()} className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="site-title" tabIndex={-1} className="min-w-0 truncate text-sm font-semibold text-slate-900">
          {site.domain.trim() || 'Nuovo sito'}
        </h2>
        {site.domain.trim() && <Badge tone={cert.tone}>{cert.text}</Badge>}
      </div>

      <div className="grid gap-4">
        <Field label="Dominio" id="f-domain" error={errors.domain}>
          <input
            id="f-domain"
            ref={domainRef}
            value={site.domain}
            placeholder="app.tuodominio.it"
            onChange={e => onPatch({ domain: e.target.value.trim() })}
            aria-invalid={!!errors.domain}
            aria-describedby={errors.domain ? 'e-domain' : undefined}
            className={`${inputClass} ${borderFor(errors.domain)}`}
          />
        </Field>

        <Field label="Tipo di sito" id="f-type">
          <select id="f-type" value={site.type} onChange={e => onChangeType(e.target.value as SiteType)} className={`${inputClass} border-slate-200`}>
            <option value="service">Servizio (container o app)</option>
            <option value="static">Statico (file HTML)</option>
            <option value="php">PHP (WordPress e simili)</option>
          </select>
        </Field>

        {site.type === 'service' && (<>
          <Field label="Destinazione" id="f-upstream" error={errors.upstream}>
            <select
              id="f-upstream"
              value={site.upstream}
              onChange={e => onPatch({ upstream: e.target.value })}
              aria-invalid={!!errors.upstream}
              aria-describedby={errors.upstream ? 'e-upstream' : undefined}
              className={`${inputClass} ${borderFor(errors.upstream)}`}
            >
              <option value="">Scegli un servizio</option>
              {targets.map(t => (
                <option key={t.id} value={`${t.id}:${t.port}`}>{t.name} · porta {t.port}</option>
              ))}
            </select>
          </Field>
          <Field label="Percorso di controllo (opzionale)" id="f-health" error={errors.healthUri}>
            <input
              id="f-health"
              value={site.healthUri}
              placeholder="/health"
              onChange={e => onPatch({ healthUri: e.target.value.trim() })}
              aria-invalid={!!errors.healthUri}
              aria-describedby={errors.healthUri ? 'e-health' : undefined}
              className={`${inputClass} ${borderFor(errors.healthUri)}`}
            />
          </Field>
        </>)}

        {(site.type === 'static' || site.type === 'php') && (
          <Field label="Cartella sul server" id="f-root" error={errors.root}>
            <input
              id="f-root"
              value={site.root}
              placeholder="/srv/sito"
              onChange={e => onPatch({ root: e.target.value.trim() })}
              aria-invalid={!!errors.root}
              aria-describedby={errors.root ? 'e-root' : undefined}
              className={`${inputClass} ${borderFor(errors.root)}`}
            />
          </Field>
        )}

        {site.type === 'php' && (
          <Field label="php-fpm" id="f-php" error={errors.phpUpstream}>
            <input
              id="f-php"
              value={site.phpUpstream}
              placeholder="127.0.0.1:9000"
              onChange={e => onPatch({ phpUpstream: e.target.value.trim() })}
              aria-invalid={!!errors.phpUpstream}
              aria-describedby={errors.phpUpstream ? 'e-php' : undefined}
              className={`${inputClass} ${borderFor(errors.phpUpstream)}`}
            />
          </Field>
        )}
      </div>

      <fieldset className="flex flex-col gap-2 border-t border-slate-100 pt-3">
        <legend className="mb-1 text-xs font-medium text-slate-700">Opzioni</legend>
        <Check id="o-sec" checked={site.securityHeaders} onChange={v => onPatch({ securityHeaders: v })}>
          Intestazioni di sicurezza (HSTS, nosniff, X-Frame-Options) e nascondi la versione del server
        </Check>
        {site.type === 'static' && (
          <Check id="o-spa" checked={site.spa} onChange={v => onPatch({ spa: v })}>
            Applicazione a pagina singola: ogni percorso sconosciuto risponde con index.html
          </Check>
        )}
        {site.type === 'php' && (
          <Check id="o-xml" checked={site.blockXmlrpc} onChange={v => onPatch({ blockXmlrpc: v })}>
            Blocca xmlrpc.php (vettore di attacco comune di WordPress)
          </Check>
        )}
      </fieldset>

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3">
        <p className="text-xs text-slate-500">La compressione (zstd, gzip) è sempre attiva.</p>
        <Button size="md" onClick={onDelete} className={`min-h-11 px-3 text-xs text-red-700 md:min-h-8 ${focusRing}`}>
          <Trash2 size={14} aria-hidden="true" /> Elimina sito
        </Button>
      </div>
    </form>
  )
}

function Field({ label, id, error, children }: { label: string; id: string; error?: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-xs font-medium text-slate-700">{label}</label>
      {children}
      {error && <p id={`e-${id.replace('f-', '')}`} className="text-xs text-red-700">{error}</p>}
    </div>
  )
}

function Check({ id, checked, onChange, children }: { id: string; checked: boolean; onChange: (v: boolean) => void; children: ReactNode }) {
  return (
    <label htmlFor={id} className="flex items-start gap-2 text-xs text-slate-700">
      <input id={id} type="checkbox" checked={checked} onChange={e => onChange(e.target.checked)} className={`mt-0.5 size-4 ${focusRing}`} />
      <span>{children}</span>
    </label>
  )
}
