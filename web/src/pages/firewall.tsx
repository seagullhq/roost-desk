import { useState, type FormEvent } from 'react'
import { Link } from 'wouter'
import { failure, sessionExpired, useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass, TextField } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import { Labelled } from '@/features/backups/frequency-fields'

type Listener = { port: number; proto: string; address: string; process: string; docker: boolean; local: boolean }
type Data = {
  installed: boolean; active: boolean; pending: boolean
  rules: { rule: string; protected: boolean }[]
  protected: { port: number; name: string }[]
  listening: Listener[]
  system: { name: string; installed: boolean; active: boolean; detail: string }[]
}

async function send(method: string, url: string, body: unknown) {
  const res = await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}

export default function Firewall() {
  if (useSession()?.role !== 'admin') return <p className="text-sm text-slate-600">The firewall is managed by administrators only.</p>
  return <Manage />
}

function Manage() {
  const { data, error, reload } = useApi<Data>('/api/firewall', 5_000)
  const [status, setStatus] = useState({ busy: false, error: '' })
  const [asking, setAsking] = useState<{ title: string; text: string; label: string; run: () => void } | null>(null)

  const change = async (method: string, url: string, body: unknown) => {
    setStatus({ busy: true, error: '' })
    try {
      await send(method, url, body)
      setStatus({ busy: false, error: '' })
      reload()
      return true
    } catch (e) {
      setStatus({ busy: false, error: (e as Error).message })
      return false
    }
  }

  // a failed refresh keeps the page: while confirming, the buttons must stay
  if (!data) return error ? <p role="alert" className="text-sm text-red-700">{error}</p> : <p role="status" className="text-xs text-slate-500">Loading…</p>
  const keep = data.protected.map(p => `${p.port} (${p.name})`).join(', ')
  const toggle = () => setAsking(data.active
    ? { title: 'Disable the firewall?', text: 'Every port that has something listening becomes reachable again. The rules are kept.', label: 'Disable', run: () => change('POST', '/api/firewall/enabled', { enabled: false }) }
    : { title: 'Enable the firewall?', text: `Ports ${keep}, 80 and 443 are opened, and every other incoming connection without a rule is refused. Confirm within 90 seconds, or the firewall is disabled again.`, label: 'Enable', run: () => change('POST', '/api/firewall/enabled', { enabled: true }) })

  return (
    <div className="flex w-full max-w-4xl flex-col gap-4">
      {error && <p role="alert" className="text-xs text-red-700">{error}</p>}
      <Card title="Firewall" description="Incoming connections to the server, managed with UFW."
        actions={data.installed && (
          <div className="flex items-center gap-2">
            <Badge tone={data.active ? 'success' : 'warning'}>{data.active ? 'Enabled' : 'Disabled'}</Badge>
            <Button size="md" variant={data.active ? 'outline' : 'primary'} disabled={status.busy} onClick={toggle}>{data.active ? 'Disable' : 'Enable'}</Button>
          </div>
        )}>
        {!data.installed && (
          <p className="rounded-md bg-amber-100 p-3 text-xs text-amber-800">
            UFW is not installed. <Link href="/settings/software" className={`rounded font-medium underline ${focusRing}`}>Install it from Server Settings</Link>.
          </p>
        )}
        {data.pending && (
          <div role="alert" className="flex flex-col items-start gap-2 rounded-md bg-amber-100 p-3 text-xs text-amber-800">
            <p>Open a <strong>new</strong> SSH session and reload the panel. If both work, confirm. Without a confirmation within 90 seconds from enabling, the firewall is disabled again.</p>
            <Button size="md" variant="primary" disabled={status.busy} onClick={() => change('POST', '/api/firewall/confirm', {})}>Keep the firewall enabled</Button>
          </div>
        )}
        <p className="text-xs text-slate-600">
          <strong>Ports published by Docker ignore these rules.</strong> To keep one private, don't publish it, or publish it on <code>127.0.0.1</code>. Containers that reach the server itself, for example to send mail, need a rule.
        </p>
        {status.error && <p role="alert" className="text-xs break-words text-red-700">{status.error}</p>}
      </Card>

      <System list={data.system} />

      {data.installed && <>
        <AddRule busy={status.busy} onAdd={rule => change('POST', '/api/firewall/rules', rule)} />
        <Card title="Rules" description={data.active ? 'The first rule that matches a connection decides.' : 'Applied when the firewall is enabled.'}>
          {data.rules.length === 0 ? <p className="text-xs text-slate-500">No rules.</p> : (
            <ul className="divide-y divide-slate-100">
              {data.rules.map(r => (
                <li key={r.rule} className="flex flex-wrap items-center gap-3 py-2">
                  <Badge tone={r.rule.startsWith('allow') ? 'success' : r.rule.startsWith('limit') ? 'warning' : 'danger'}>{r.rule.split(' ')[0]}</Badge>
                  <code className="min-w-0 flex-1 text-xs break-all text-slate-900">{r.rule.slice(r.rule.indexOf(' ') + 1)}</code>
                  {r.protected ? <span className="text-xs text-slate-500">Keeps SSH or the panel reachable</span> : (
                    <Button size="md" variant="outline" disabled={status.busy} aria-label={`Remove rule ${r.rule}`}
                      onClick={() => setAsking({ title: 'Remove this rule?', text: r.rule, label: 'Remove', run: () => change('DELETE', '/api/firewall/rules', { rule: r.rule }) })}>Remove</Button>
                  )}
                </li>
              ))}
            </ul>
          )}
        </Card>
      </>}

      <Listening list={data.listening} />

      <ConfirmDialog open={asking !== null} title={asking?.title ?? ''} description={asking?.text ?? ''} confirmLabel={asking?.label ?? ''}
        onCancel={() => setAsking(null)} onConfirm={() => { asking?.run(); setAsking(null) }} />
    </div>
  )
}

const emptyRule = { action: 'allow', port: '', proto: 'tcp', from: '' }

function AddRule({ busy, onAdd }: { busy: boolean; onAdd: (rule: typeof emptyRule) => Promise<boolean> }) {
  const [rule, setRule] = useState(emptyRule)
  const set = (p: Partial<typeof emptyRule>) => setRule({ ...rule, ...p })
  const add = async (e: FormEvent) => {
    e.preventDefault()
    if (await onAdd({ ...rule, port: rule.port.trim(), from: rule.from.trim() })) setRule(emptyRule)
  }
  const select = (label: string, key: 'action' | 'proto', options: [string, string][]) => (
    <Labelled label={label}>
      {id => (
        <select id={id} className={inputClass} value={rule[key]} onChange={e => set({ [key]: e.target.value })}>
          {options.map(([value, text]) => <option key={value} value={value}>{text}</option>)}
        </select>
      )}
    </Labelled>
  )
  return (
    <Card title="Add a rule">
      <form onSubmit={add} noValidate className="grid items-start gap-3 sm:grid-cols-2">
        {select('Action', 'action', [['allow', 'Allow'], ['deny', 'Deny'], ['limit', 'Limit repeated connections']])}
        {select('Protocol', 'proto', [['tcp', 'TCP'], ['udp', 'UDP'], ['', 'TCP and UDP']])}
        <TextField label="Port" hint="One port, or a range as 8000:9000." required={false} value={rule.port} placeholder="8443" onChange={e => set({ port: e.target.value })} />
        <TextField label="From" hint="IP address or subnet. Empty: anywhere." required={false} value={rule.from} placeholder="192.168.1.0/24" onChange={e => set({ from: e.target.value })} />
        <div className="flex justify-end sm:col-span-2">
          <Button type="submit" size="md" variant="primary" disabled={busy || !rule.port.trim()}>Add rule</Button>
        </div>
      </form>
    </Card>
  )
}

function System({ list }: { list: Data['system'] }) {
  const other = list.find(s => s.name === 'firewalld')?.active
  return (
    <Card title="Firewalls of the system" description="What is found on this server. A firewall of your hosting provider can't be detected here.">
      <ul className="divide-y divide-slate-100 text-xs">
        {list.map(s => (
          <li key={s.name} className="flex flex-wrap items-center gap-3 py-2">
            <span className="w-24 font-medium text-slate-900">{s.name}</span>
            <Badge tone={s.active ? 'success' : 'neutral'}>{s.active ? 'Active' : s.installed ? 'Inactive' : 'Not installed'}</Badge>
            <span className="min-w-0 flex-1 basis-60 break-words text-slate-600">{s.detail}</span>
          </li>
        ))}
      </ul>
      <p className="text-xs text-slate-600">UFW and firewalld manage the rules of the kernel, listed by nftables and iptables. These can be active because of Docker or Podman too.</p>
      {other && <p className="rounded-md bg-amber-100 p-3 text-xs text-amber-800">firewalld is active and the panel does not manage it. UFW can be enabled only after firewalld is stopped.</p>}
    </Card>
  )
}

function Listening({ list }: { list: Listener[] }) {
  return (
    <Card title="Listening ports" description="What waits for connections on this server.">
      {list.length === 0 ? <p className="text-xs text-slate-500">Not available.</p> : (
        <ul className="divide-y divide-slate-100 text-xs">
          {list.map(l => (
            <li key={`${l.port} ${l.proto} ${l.address} ${l.process}`} className="flex flex-wrap items-center gap-3 py-2">
              <span className="w-24 font-medium tabular-nums text-slate-900">{l.port}/{l.proto}</span>
              <span className="min-w-0 flex-1 break-all text-slate-600">{l.process || 'unknown'} on {l.address}</span>
              {l.local && <Badge>This server only</Badge>}
              {l.docker && !l.local && <Badge tone="danger">Docker: ignores the rules</Badge>}
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}
