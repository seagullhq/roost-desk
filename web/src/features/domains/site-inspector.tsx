import type { ReactNode, RefObject } from 'react'
import { Link } from 'wouter'
import { Trash2 } from 'lucide-react'
import { filesHref } from '@/lib/files-href'
import type { Resource } from '@/types/resource'
import { abilities, validate, type Draft, type FieldErrors, type SiteType } from './sites'
import { covers, type Certificate } from './api'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'

const inputClass = `min-h-11 md:min-h-8 w-full min-w-0 rounded-md border bg-white px-2 text-base md:text-xs ${focusRing}`
const borderFor = (err?: string) => (err ? 'border-red-400' : 'border-slate-200')

type Props = {
  site: Draft
  sites: Draft[]
  resources: Resource[]
  certificates: Certificate[]
  // the web server in use; empty without one
  proxy: string
  // certificate state of the saved site
  status: ReactNode
  domainRef: RefObject<HTMLInputElement | null>
  onPatch: (p: Partial<Draft>) => void
  onChangeType: (t: SiteType) => void
  onDelete: () => void
}

// Detail panel of the selected site: all fields for the type, no page scroll
export function SiteInspector({ site, sites, resources, certificates, proxy, status, domainRef, onPatch, onChangeType, onDelete }: Props) {
  const errors: FieldErrors = validate(site, sites)
  // without a domain of its own a service publishes no port: it can't receive another one
  const targets = resources.filter(r => r.domain !== 'internal')
  // the web server in use can't write this site: it can only be deleted
  const can = abilities(proxy)
  const isFiles = site.kind !== 'service'
  const extraLines = !can.extra && site.extra.length > 0
  const healthCheck = !can.health && site.healthUri !== ''
  const locked = isFiles && !can.files
  const usable = certificates.filter(c => c.id === site.certificate || covers(c.names, site.domain.trim()))
  // the server computes the destination: the one of the main domain of the service is shown meanwhile
  const chooseService = (serviceId: string) =>
    onPatch({ serviceId, upstream: sites.find(s => s.primary && s.serviceId === serviceId)?.upstream ?? '' })

  return (
    <form aria-labelledby="site-title" onSubmit={e => e.preventDefault()} className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="site-title" tabIndex={-1} className="min-w-0 truncate text-sm font-semibold text-slate-900">
          {site.domain.trim() || 'New site'}
        </h2>
      </div>

      {status}

      {locked && (
        <p className="rounded-md bg-amber-100 p-2 text-xs text-amber-800">
          {proxy === 'traefik' ? "Traefik can't serve files: static and PHP sites" : 'Static and PHP sites'} need Caddy, nginx or Apache. This one is not served.
        </p>
      )}

      {!locked && (extraLines || healthCheck) && (
        <div className="flex flex-col items-start gap-2 rounded-md bg-amber-100 p-2 text-xs text-amber-800">
          <p>
            The web server in use doesn&apos;t support some options of this site ({[extraLines && 'extra Caddyfile lines', healthCheck && 'health check'].filter(Boolean).join(', ')}):
            the server refuses to save it with them.{isFiles && extraLines && ' Until they are removed and saved, the site is not served.'}
          </p>
          <Button size="sm" variant="outline" onClick={() => onPatch({ ...(extraLines && { extra: [] }), ...(healthCheck && { healthUri: '' }) })}>
            Remove unsupported options
          </Button>
        </div>
      )}

      <fieldset disabled={locked} className="grid min-w-0 gap-4">
        <Field label="Domain" id="f-domain" error={errors.domain}>
          <input
            id="f-domain"
            ref={domainRef}
            value={site.domain}
            readOnly={site.primary}
            placeholder="app.yourdomain.com"
            onChange={e => onPatch({ domain: e.target.value.trim() })}
            aria-invalid={!!errors.domain}
            aria-describedby={errors.domain ? 'e-domain' : undefined}
            className={`${inputClass} ${borderFor(errors.domain)}`}
          />
        </Field>

        {site.primary && (
          <p className="-mt-2 text-xs text-slate-500">
            Main domain of a service. <Link href={`/services/${site.serviceId}/edit`} className={`rounded text-indigo-700 underline ${focusRing}`}>Change it in the service form</Link>.
          </p>
        )}

        <Field label="Site type" id="f-type">
          <select id="f-type" disabled={site.primary} value={site.kind} onChange={e => onChangeType(e.target.value as SiteType)} className={`${inputClass} border-slate-200`}>
            <option value="service">Service (container or app)</option>
            {(can.files || site.kind === 'static') && <option value="static">Static (HTML files)</option>}
            {(can.files || site.kind === 'php') && <option value="php">PHP (WordPress and similar)</option>}
          </select>
        </Field>

        {site.kind === 'service' && (<>
          <Field label="Destination" id="f-serviceId" error={errors.serviceId}>
            <select
              id="f-serviceId"
              disabled={site.primary}
              value={site.serviceId}
              onChange={e => chooseService(e.target.value)}
              aria-invalid={!!errors.serviceId}
              aria-describedby={errors.serviceId ? 'e-serviceId' : undefined}
              className={`${inputClass} ${borderFor(errors.serviceId)}`}
            >
              <option value="">Choose a service</option>
              {site.serviceId && !targets.some(t => t.id === site.serviceId) && <option value={site.serviceId}>{site.serviceId}</option>}
              {targets.map(t => (
                <option key={t.id} value={t.id}>{t.name} · port {t.port}</option>
              ))}
            </select>
          </Field>
          {!site.primary && <p className="-mt-2 text-xs text-slate-500">Only services with their own domain can receive more domains.</p>}
          {site.upstream && <p className="-mt-2 font-mono text-[11px] break-all text-slate-500">{site.upstream}</p>}
          {can.health && <Field label="Health check path (optional)" id="f-health" error={errors.healthUri}>
            <input
              id="f-health"
              value={site.healthUri}
              placeholder="/health"
              onChange={e => onPatch({ healthUri: e.target.value.trim() })}
              aria-invalid={!!errors.healthUri}
              aria-describedby={errors.healthUri ? 'e-health' : undefined}
              className={`${inputClass} ${borderFor(errors.healthUri)}`}
            />
          </Field>}
        </>)}

        {(site.kind === 'static' || site.kind === 'php') && (
          <Field label="Folder on server" id="f-root" error={errors.root}>
            <input
              id="f-root"
              value={site.root}
              readOnly={site.primary}
              placeholder="/srv/site"
              onChange={e => onPatch({ root: e.target.value.trim() })}
              aria-invalid={!!errors.root}
              aria-describedby={errors.root ? 'e-root' : undefined}
              className={`${inputClass} ${borderFor(errors.root)}`}
            />
          </Field>
        )}

        {(site.kind === 'static' || site.kind === 'php') && !errors.root && (
          <Link href={filesHref(site.root.trim())} className={`self-start text-xs text-indigo-700 underline ${focusRing}`}>
            Browse folder
          </Link>
        )}

        {site.kind === 'php' && (
          <Field label="php-fpm" id="f-php" error={errors.phpUpstream}>
            <input
              id="f-php"
              value={site.phpUpstream}
              readOnly={site.primary}
              placeholder="127.0.0.1:9000"
              onChange={e => onPatch({ phpUpstream: e.target.value.trim() })}
              aria-invalid={!!errors.phpUpstream}
              aria-describedby={errors.phpUpstream ? 'e-php' : undefined}
              className={`${inputClass} ${borderFor(errors.phpUpstream)}`}
            />
          </Field>
        )}
      </fieldset>

      <fieldset disabled={locked} className="flex min-w-0 flex-col gap-3 border-t border-slate-100 pt-3">
        <legend className="mb-1 text-xs font-medium text-slate-700">HTTPS</legend>
        <Field label="Certificate" id="f-cert">
          <select id="f-cert" value={site.certificate} onChange={e => onPatch({ certificate: Number(e.target.value) })} className={`${inputClass} border-slate-200`}>
            <option value={0}>Automatic (issued by the web server)</option>
            {site.certificate !== 0 && !usable.some(c => c.id === site.certificate) && <option value={site.certificate}>Certificate {site.certificate}</option>}
            {usable.map(c => <option key={c.id} value={c.id}>{c.names.join(', ')} · {c.source === 'dns' ? 'DNS' : 'uploaded'}</option>)}
          </select>
        </Field>
        <Check id="o-https" checked={site.forceHttps} onChange={v => onPatch({ forceHttps: v })}>
          Force HTTPS: redirect HTTP once a certificate exists
        </Check>
        <Check id="o-hsts" checked={site.hsts} onChange={v => onPatch({ hsts: v })}>
          HSTS: browsers use only HTTPS for this domain (applies with a certificate)
        </Check>
        <Field label="www redirect" id="f-www">
          <select id="f-www" value={site.www} onChange={e => onPatch({ www: e.target.value as Draft['www'] })} className={`${inputClass} border-slate-200`}>
            <option value="none">None</option>
            <option value="to-www">Redirect to www</option>
            <option value="to-apex">Redirect to the domain without www</option>
          </select>
        </Field>
      </fieldset>

      <fieldset disabled={locked} className="flex flex-col gap-2 border-t border-slate-100 pt-3">
        <legend className="mb-1 text-xs font-medium text-slate-700">Options</legend>
        <Check id="o-sec" checked={site.securityHeaders} onChange={v => onPatch({ securityHeaders: v })}>
          Security headers (nosniff, X-Frame-Options, Referrer-Policy)
        </Check>
        {can.files && site.kind === 'static' && (
          <Check id="o-spa" checked={site.spa} onChange={v => onPatch({ spa: v })}>
            Single-page app: every unknown path responds with index.html
          </Check>
        )}
        {can.files && site.kind === 'php' && (
          <Check id="o-xml" checked={site.blockXmlrpc} onChange={v => onPatch({ blockXmlrpc: v })}>
            Block xmlrpc.php (common WordPress attack vector)
          </Check>
        )}
      </fieldset>

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3">
        <p className="text-xs text-slate-500">
          {site.primary ? 'To remove this domain, change the service.' : proxy === 'caddy' ? 'Compression (zstd, gzip) is always on.' : ''}
        </p>
        <Button size="md" disabled={site.primary} onClick={onDelete} className={`min-h-11 px-3 text-xs text-red-700 md:min-h-8 ${focusRing}`}>
          <Trash2 size={14} aria-hidden="true" /> Delete site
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
