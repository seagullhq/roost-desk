import { useId, useState, type FormEvent } from 'react'
import { failure, sessionExpired } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { inputClass } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'

export function Certificates() {
  const { data, error, reload } = useApi<{ email: string; staging: boolean }>('/api/settings/certificates')
  // null: the saved value is shown
  const [typed, setTyped] = useState<string | null>(null)
  const [status, setStatus] = useState({ error: false, text: '' })
  const [busy, setBusy] = useState(false)
  const [toggled, setToggled] = useState<boolean | null>(null)
  const id = useId()
  const value = typed ?? data?.email ?? ''
  const staging = toggled ?? data?.staging ?? false

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      const res = await fetch('/api/settings/certificates', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email: value, staging }) })
      if (res.status === 401) sessionExpired()
      if (!res.ok) throw await failure(res)
      setStatus({ error: false, text: 'Saved.' })
    } catch (err) {
      setStatus({ error: true, text: (err as Error).message })
    }
    setBusy(false)
  }

  return (
    <Card title="HTTPS certificates" description="For nginx and Apache: certbot requests a Let's Encrypt certificate for each domain with this email. For Traefik: this email opens its Let's Encrypt account. Caddy receives it too. Saving it accepts the Let's Encrypt terms of service.">
      {error ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-xs text-red-700">{error}</p>
          <Button size="sm" variant="outline" onClick={reload}>Retry</Button>
        </div>
      ) : (
        <form onSubmit={save} noValidate className="flex flex-wrap items-end gap-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={id} className="text-xs font-medium text-slate-700">Certificate email</label>
            <input id={id} type="email" className={`${inputClass} w-72 max-w-full`} disabled={!data} value={value}
              onChange={e => { setTyped(e.target.value); setStatus({ error: false, text: '' }) }} />
          </div>
          <label className="flex min-h-11 items-center gap-2 text-xs text-slate-700 md:min-h-8">
            <input type="checkbox" className={`size-4 ${focusRing}`} disabled={!data} checked={staging}
              onChange={e => { setToggled(e.target.checked); setStatus({ error: false, text: '' }) }} />
            Staging: test certificates that browsers don't trust (Caddy, certbot, Traefik)
          </label>
          <Button type="submit" size="md" variant="primary" disabled={!data || busy}>Save</Button>
          {status.text && <p role={status.error ? 'alert' : 'status'} className={`text-xs ${status.error ? 'text-red-700' : 'text-slate-600'}`}>{status.text}</p>}
        </form>
      )}
    </Card>
  )
}
