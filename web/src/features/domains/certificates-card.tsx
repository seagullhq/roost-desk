import { useId, useState, type FormEvent } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, Status, type Message } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass, TextField } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import { day, request, type Certificate } from './api'

type Props = { certificates: Certificate[] | null; error: string; reload: () => void }

// certificates held by the panel: uploaded ones and those requested through the DNS
export function CertificatesCard({ certificates, error, reload }: Props) {
  const [message, setMessage] = useState<Message>(null)
  const [busy, setBusy] = useState(false)
  const [deleting, setDeleting] = useState<Certificate | null>(null)
  const [deleteError, setDeleteError] = useState('')
  const [pem, setPem] = useState({ certificate: '', key: '' })
  const [dns, setDns] = useState({ domains: '', token: '' })

  const send = async (url: string, body: unknown, done: string) => {
    setBusy(true)
    setMessage(null)
    try {
      await request('POST', url, body)
      setMessage({ ok: true, text: done })
      reload()
      return true
    } catch (e) {
      setMessage({ ok: false, text: (e as Error).message })
      return false
    } finally {
      setBusy(false)
    }
  }

  const upload = async (e: FormEvent) => {
    e.preventDefault()
    if (!pem.certificate.trim() || !pem.key.trim()) return setMessage({ ok: false, text: 'Paste both the certificate chain and the private key.' })
    // the key leaves the page once the server holds it
    if (await send('/api/certificates', pem, 'Certificate uploaded.')) setPem({ certificate: '', key: '' })
  }

  const ask = async (e: FormEvent) => {
    e.preventDefault()
    const domains = dns.domains.split(/[\s,]+/).filter(Boolean)
    if (domains.length === 0 || !dns.token.trim()) return setMessage({ ok: false, text: 'Enter the domains and the API token.' })
    const body = { domains, provider: 'cloudflare', token: dns.token.trim() }
    if (await send('/api/certificates/dns', body, 'Certificate requested: the list shows when it is issued.')) setDns({ domains: '', token: '' })
  }

  const remove = async () => {
    if (!deleting) return
    setBusy(true)
    try {
      await request('DELETE', `/api/certificates/${deleting.id}`)
      setDeleting(null)
      setMessage({ ok: true, text: 'Certificate deleted.' })
      reload()
    } catch (e) {
      setDeleteError((e as Error).message)
    }
    setBusy(false)
  }

  return (
    <Card title="Certificates" description="Your own certificates and those requested through the DNS. Automatic certificates of the web server are not listed here.">
      {error ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-xs text-red-700">{error}</p>
          <Button size="sm" variant="outline" onClick={reload}>Retry</Button>
        </div>
      ) : !certificates ? (
        <p role="status" className="text-xs text-slate-500">Loading…</p>
      ) : certificates.length === 0 ? (
        <p className="text-xs text-slate-500">No certificates.</p>
      ) : (
        <ul aria-label="Certificates" className="divide-y divide-slate-100">
          {certificates.map(c => {
            const name = c.names.join(', ')
            return (
              <li key={c.id} className="flex flex-wrap items-center justify-between gap-2 py-2 text-xs">
                <div className="min-w-0">
                  <p className="font-medium break-all text-slate-900">{name} <Badge tone="neutral">{c.source === 'dns' ? 'DNS' : 'Uploaded'}</Badge></p>
                  <p className="text-slate-600">{c.issuer || 'Not issued yet'}{c.notAfter > 0 && ` · expires ${day(c.notAfter)}`}</p>
                  {c.error && <p className="break-words text-red-700">Last error: {c.error}</p>}
                </div>
                <div className="flex gap-2">
                  {c.source === 'dns' && (
                    <Button size="sm" variant="outline" disabled={busy} aria-label={`Renew ${name}`}
                      onClick={() => send(`/api/certificates/${c.id}/renew`, {}, 'Renewal requested.')}>Renew</Button>
                  )}
                  <Button size="sm" variant="outline" disabled={busy} className="text-red-700" aria-label={`Delete ${name}`}
                    onClick={() => { setDeleteError(''); setDeleting(c) }}>Delete</Button>
                </div>
              </li>
            )
          })}
        </ul>
      )}
      <Status message={message} />

      <details className="border-t border-slate-100 pt-3">
        <summary className={`cursor-pointer rounded text-sm font-medium text-slate-700 ${focusRing}`}>Upload a certificate</summary>
        <form onSubmit={upload} noValidate className="mt-3 flex flex-col items-start gap-3">
          <Pem label="Certificate chain (PEM)" value={pem.certificate} onChange={certificate => setPem(p => ({ ...p, certificate }))} />
          <Pem label="Private key (PEM)" value={pem.key} onChange={key => setPem(p => ({ ...p, key }))} />
          <Button type="submit" size="md" variant="primary" disabled={busy}>Upload</Button>
        </form>
      </details>

      <details className="border-t border-slate-100 pt-3">
        <summary className={`cursor-pointer rounded text-sm font-medium text-slate-700 ${focusRing}`}>Request through DNS (Cloudflare)</summary>
        <form onSubmit={ask} noValidate className="mt-3 flex max-w-md flex-col items-start gap-3">
          <div className="w-full">
            <TextField label="Domains" hint="Separated by spaces or commas. Wildcards such as *.example.com are allowed." value={dns.domains}
              autoCapitalize="none" onChange={e => setDns(d => ({ ...d, domains: e.target.value }))} />
          </div>
          <div className="w-full">
            <TextField label="Cloudflare API token" hint="Needs the permissions Zone Read and DNS Edit on the zone. It is stored on the server and never shown again." type="password"
              autoComplete="off" value={dns.token} onChange={e => setDns(d => ({ ...d, token: e.target.value }))} />
          </div>
          <Button type="submit" size="md" variant="primary" disabled={busy}>Request certificate</Button>
        </form>
      </details>

      <ConfirmDialog
        open={deleting !== null}
        title={`Delete the certificate of ${deleting?.names.join(', ') ?? ''}?`}
        description="The certificate and its key are removed from the server."
        confirmLabel="Delete certificate"
        danger
        busy={busy}
        error={deleteError}
        onConfirm={remove}
        onCancel={() => setDeleting(null)}
      />
    </Card>
  )
}

function Pem({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  const id = useId()
  return (
    <div className="flex w-full flex-col gap-1">
      <label htmlFor={id} className="text-xs font-medium text-slate-700">{label}</label>
      <textarea id={id} rows={5} value={value} onChange={e => onChange(e.target.value)} spellCheck={false} autoComplete="off"
        className={`${inputClass} py-2 font-mono`} />
    </div>
  )
}
