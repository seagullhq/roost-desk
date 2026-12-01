import { useId, useState, type FormEvent, type ReactNode } from 'react'
import { Link } from 'wouter'
import { failure, sessionExpired, useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { inputClass, TextField } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import { Labelled } from '@/features/backups/frequency-fields'
import { DnsGuide } from '@/features/email/dns-help'
import { DnsRecords } from '@/features/email/dns-records'
import { PostfixSteps, PostfixTroubleshooting } from '@/features/email/postfix-help'
import { relays } from '@/features/email/relays'

type Provider = 'postfix' | 'smtp' | 'resend'
type Settings = { provider: Provider; domain: string; from: string; hostname: string; mode: 'direct' | 'relay'; relay: string; port: number; user: string; password: string; services: boolean; alertTo: string }
type DnsRecord = { name: string; value: string }
type Data = { installed: boolean; configured: boolean; settings: Settings | null; hasPassword: boolean; records: DnsRecord[]; serviceHost: string; queue: string }
type Check = { name: string; ok: boolean; detail: string }

const empty: Settings = { provider: 'postfix', domain: '', from: '', hostname: '', mode: 'relay', relay: '', port: 587, user: '', password: '', services: false, alertTo: '' }

const providers: { id: Provider; name: string; detail: string }[] = [
  { id: 'postfix', name: 'Postfix', detail: 'Mail server on this machine' },
  { id: 'smtp', name: 'SMTP server', detail: 'Account of a mail provider' },
  { id: 'resend', name: 'Resend', detail: 'HTTPS API with an API key' },
]

async function send(method: string, url: string, body: unknown) {
  const res = await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
  return res
}

export default function Email() {
  if (useSession()?.role !== 'admin') return <p className="text-sm text-slate-600">Email is managed by administrators only.</p>
  return <Manage />
}

function Manage() {
  const { data, error, reload } = useApi<Data>('/api/mail', 10_000)
  if (error) return <p role="alert" className="text-sm text-red-700">{error}</p>
  if (!data) return <p role="status" className="text-xs text-slate-500">Loading…</p>
  return (
    <div className="flex w-full max-w-3xl flex-col gap-4">
      <Form data={data} onSaved={reload} />
      {data.configured && <Test serviceHost={data.serviceHost} services={!!data.settings?.services} />}
      {data.configured && data.settings?.provider === 'postfix' && <>
        <DnsCheck />
        <Card title="Queue" description="Messages waiting to be delivered, with the reason.">
          <pre tabIndex={0} className="scroll-thin max-h-64 overflow-auto rounded bg-slate-50 p-2 text-xs">{data.queue || 'Not available.'}</pre>
        </Card>
        <PostfixTroubleshooting />
      </>}
    </div>
  )
}

function Form({ data, onSaved }: { data: Data; onSaved: () => void }) {
  // null: the saved values are shown
  const [typed, setTyped] = useState<Settings | null>(null)
  const [status, setStatus] = useState({ error: false, text: '' })
  const [busy, setBusy] = useState(false)
  // without saved settings, start from what can be used now
  const v = typed ?? data.settings ?? { ...empty, provider: data.installed ? 'postfix' : 'smtp' }
  const postfix = v.provider === 'postfix'
  const missing = postfix && !data.installed
  const relay = relays.find(r => r.host === v.relay)
  const domain = v.domain.trim().toLowerCase()
  const dkim = data.records.find(r => r.name === `roost._domainkey.${domain}`)?.value
  const active = data.configured && providers.find(p => p.id === data.settings?.provider)
  // the saved password belongs to the saved provider
  const saved = data.hasPassword && data.settings?.provider === v.provider ? 'Saved: empty keeps it' : ''
  const set = (p: Partial<Settings>) => {
    setTyped({ ...v, ...p })
    setStatus({ error: false, text: '' })
  }
  const input = (label: string, key: 'domain' | 'from' | 'hostname' | 'relay' | 'user' | 'password' | 'alertTo', placeholder = '', type = 'text', hint?: string) => (
    <TextField label={label} hint={hint} required={false} type={type} autoComplete={type === 'password' ? 'new-password' : 'off'} autoCapitalize="none"
      value={v[key]} placeholder={placeholder} onChange={e => set({ [key]: e.target.value })} />
  )

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await send('PUT', '/api/mail', v)
      setTyped(null)
      setStatus({ error: false, text: 'Saved and applied.' })
      onSaved()
    } catch (err) {
      setStatus({ error: true, text: (err as Error).message })
    }
    setBusy(false)
  }

  return (<>
    {postfix && <PostfixSteps installed={data.installed} saved={data.configured && data.settings?.provider === 'postfix'} />}
    <Card title="Sending"description="The panel only sends mail: there are no mailboxes."
      actions={<Badge tone={active ? 'success' : 'neutral'}>{active ? `Active: ${active.name}` : 'Not configured'}</Badge>}>
      <form onSubmit={save} noValidate className="flex flex-col gap-4">
        <fieldset className="grid gap-2 sm:grid-cols-3">
          <legend className="mb-1 text-xs font-medium text-slate-700">Send with</legend>
          {providers.map(p => (
            <label key={p.id} className={`flex cursor-pointer items-start gap-2 rounded-md border p-3 ${v.provider === p.id ? 'border-indigo-600 bg-indigo-50' : 'border-slate-200 hover:bg-slate-50'}`}>
              {/* a password typed for another provider is dropped */}
              <input type="radio" name="provider" className={`mt-0.5 accent-indigo-600 ${focusRing}`} checked={v.provider === p.id} onChange={() => set({ provider: p.id, password: '' })} />
              <span className="flex min-w-0 flex-col items-start gap-0.5">
                <span className="text-sm font-medium text-slate-900">{p.name}</span>
                <span className="text-xs text-slate-600">{p.detail}</span>
                {p.id === 'postfix' && !data.installed && <Badge tone="warning">Not installed</Badge>}
              </span>
            </label>
          ))}
        </fieldset>
        {missing ? (
          <p className="rounded-md bg-amber-100 p-3 text-xs text-amber-800">
            Postfix is not installed. <Link href="/settings/software" className={`rounded font-medium underline ${focusRing}`}>Install it from Server Settings</Link>, or choose another way to send.
          </p>
        ) : <>
          <Section title="Sender">
            {postfix && input('Domain', 'domain', 'example.com', 'text', 'The part after the @ of the sender. You must be able to edit its DNS.')}
            {input('Sender address', 'from', 'panel@example.com', 'email', postfix ? 'An address of that domain. It needs no mailbox to send.' : undefined)}
            {postfix && input('Server name', 'hostname', 'mail.example.com', 'text', 'Name Postfix presents to other servers. Empty: the domain.')}
          </Section>
          <Section title={postfix ? 'Delivery' : 'Account'}>
            {postfix && (
              <div className="sm:col-span-2">
                <Labelled label="Delivery mode">
                  {id => (
                    <select id={id} className={inputClass} value={v.mode} onChange={e => set({ mode: e.target.value as Settings['mode'] })}>
                      <option value="relay">Through a relay (recommended)</option>
                      <option value="direct">Direct from this server</option>
                    </select>
                  )}
                </Labelled>
              </div>
            )}
            {postfix && v.mode === 'relay' && (
              <div className="flex min-w-0 flex-col gap-1 sm:col-span-2">
                <Labelled label="Fill in for a known provider (optional)">
                  {id => (
                    <select id={id} className={inputClass} value={relay?.name ?? ''} onChange={e => {
                      const r = relays.find(r => r.name === e.target.value)
                      // another account: the typed password is dropped
                      if (r) set({ relay: r.host, port: r.port, user: r.user, password: '' })
                    }}>
                      <option value="">Other</option>
                      {relays.map(r => <option key={r.name}>{r.name}</option>)}
                    </select>
                  )}
                </Labelled>
                {relay && <p className="text-xs text-slate-600">{relay.note}</p>}
              </div>
            )}
            {(v.provider === 'smtp' || (postfix && v.mode === 'relay')) && <>
              {input(postfix ? 'Relay host' : 'SMTP server', 'relay', 'smtp.provider.com')}
              <TextField label="Port" hint="587, or 465 for TLS." required={false} inputMode="numeric" value={v.port || ''} onChange={e => set({ port: Number(e.target.value.replace(/\D/g, '')) })} />
              {input('User', 'user')}
              {input('Password', 'password', saved, 'password')}
            </>}
            {v.provider === 'resend' && input('API key', 'password', saved || 're_…', 'password', 'The sender domain must be verified in your Resend account.')}
            {postfix && v.mode === 'direct' && <p className="rounded-md bg-amber-100 p-3 text-xs text-amber-800 sm:col-span-2">Direct delivery needs outgoing port 25, a reverse DNS name set at your provider and a clean IP address, or messages end up as spam.</p>}
          </Section>
          {postfix && (
            <Section title="DNS">
              <div className="flex min-w-0 flex-col gap-3 sm:col-span-2">
                <p className="text-xs text-slate-600">Create these records at the DNS provider of your domain. Without them messages are refused or end up as spam.{!domain && ' Enter the domain above to see the real names.'}</p>
                <DnsRecords domain={domain || 'example.com'} direct={v.mode === 'direct'} dkim={dkim} />
                <DnsGuide domain={domain || 'example.com'} hostname={v.hostname.trim() || domain || 'example.com'} direct={v.mode === 'direct'} />
              </div>
            </Section>
          )}
          <Section title="Options">
            {input('Send failures to', 'alertTo', 'you@example.com', 'email', 'Optional: empty sends no alerts.')}
            {postfix && (
              <label className="flex items-start gap-2 text-xs text-slate-700 sm:col-span-2">
                <input type="checkbox" className={`mt-0.5 accent-indigo-600 ${focusRing}`} checked={v.services} onChange={e => set({ services: e.target.checked })} />
                Let the services send mail (every container on the network of the services, without a password)
              </label>
            )}
          </Section>
        </>}
        <div className="flex flex-wrap items-center justify-end gap-3 border-t border-slate-100 pt-4">
          {status.text && <p role={status.error ? 'alert' : 'status'} className={`mr-auto min-w-0 text-xs break-words ${status.error ? 'text-red-700' : 'text-green-700'}`}>{status.text}</p>}
          <Button type="submit" size="md" variant="primary" disabled={busy || missing}>{busy ? 'Applying…' : 'Save and apply'}</Button>
        </div>
      </form>
    </Card>
  </>)
}

// a titled group of fields, in two columns when there is room
function Section({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <div role="group" aria-labelledby={id} className="grid min-w-0 items-start gap-3 border-t border-slate-100 pt-4 sm:grid-cols-2">
      <h3 id={id} className="text-sm font-semibold text-slate-900 sm:col-span-2">{title}</h3>
      {children}
    </div>
  )
}

function DnsCheck() {
  const [checks, setChecks] = useState<Check[] | null>(null)
  const [status, setStatus] = useState({ busy: false, error: '' })
  const check = async () => {
    setStatus({ busy: true, error: '' })
    try {
      setChecks(await (await send('POST', '/api/mail/check', {})).json() as Check[])
      setStatus({ busy: false, error: '' })
    } catch (e) {
      setStatus({ busy: false, error: (e as Error).message })
    }
  }
  return (
    <Card title="DNS check" description="Verifies the records of the saved settings. Changes can take a while to appear."
      actions={<Button size="md" variant="outline" disabled={status.busy} onClick={check}>{status.busy ? 'Checking…' : 'Check now'}</Button>}>
      {status.error && <p role="alert" className="text-xs text-red-700">{status.error}</p>}
      {checks && (
        <ul aria-label="Check results" className="flex flex-col gap-1 border-t border-slate-100 pt-3 text-xs">
          {checks.map(c => (
            <li key={c.name} className="flex flex-wrap items-center gap-2">
              <Badge tone={c.ok ? 'success' : 'danger'}>{c.ok ? 'OK' : 'Problem'}</Badge>
              <span className="font-medium">{c.name}</span>
              <span className="min-w-0 break-all text-slate-600">{c.detail}</span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}

function Test({ services, serviceHost }: { services: boolean; serviceHost: string }) {
  const [to, setTo] = useState('')
  const [status, setStatus] = useState({ error: false, text: '' })
  const test = async (e: FormEvent) => {
    e.preventDefault()
    try {
      await send('POST', '/api/mail/test', { to: to.trim() })
      setStatus({ error: false, text: 'Message accepted. Check the mailbox, also the spam folder.' })
    } catch (err) {
      setStatus({ error: true, text: (err as Error).message })
    }
  }
  return (
    <Card title="Test and use">
      <form onSubmit={test} noValidate className="flex flex-wrap items-end gap-3">
        <div className="min-w-0 flex-1 basis-60">
          <TextField label="Send a test message to" type="email" placeholder="you@example.com" value={to} onChange={e => setTo(e.target.value)} />
        </div>
        <Button type="submit" size="md" variant="outline">Send test</Button>
      </form>
      {status.text && <p role={status.error ? 'alert' : 'status'} className={`text-xs break-words ${status.error ? 'text-red-700' : 'text-green-700'}`}>{status.text}</p>}
      {services && (
        <p className="rounded-md bg-slate-50 p-3 text-xs text-slate-700">
          In your services use the SMTP server <code className="select-all">{serviceHost || 'unavailable'}</code>, port <code>25</code>, without user or password, and a sender of your domain.
        </p>
      )}
    </Card>
  )
}
