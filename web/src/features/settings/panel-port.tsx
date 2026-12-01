import { useState, type FormEvent } from 'react'
import { failure, sessionExpired } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import { Labelled } from '@/features/backups/frequency-fields'

type State = { port: number; next: number; seconds: number; fixed: boolean }

// this page, on the other port
const addressOn = (port: number) => `${location.protocol}//${location.hostname}:${port}/settings`

export function PanelPort() {
  const { data, error, reload } = useApi<State>('/api/settings/port', 3000)
  // null: the saved value is shown
  const [typed, setTyped] = useState<string | null>(null)
  const [status, setStatus] = useState({ error: false, text: '' })
  const [busy, setBusy] = useState(false)
  const [asking, setAsking] = useState(false)
  const value = typed ?? String(data?.port ?? '')

  const send = async (method: string, url: string, body: unknown, done: string, then?: () => void) => {
    setBusy(true)
    try {
      const res = await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      if (res.status === 401) sessionExpired()
      if (!res.ok) throw await failure(res)
      const warning = res.status === 200 ? ((await res.json()) as { warning: string }).warning : ''
      setStatus({ error: !!warning, text: warning || done })
      setTyped(null)
      reload()
      then?.()
    } catch (err) {
      setStatus({ error: true, text: (err as Error).message })
    }
    setBusy(false)
  }

  const ask = (e: FormEvent) => {
    e.preventDefault()
    if (!/^\d+$/.test(value) || Number(value) < 1024 || Number(value) > 65535) {
      setStatus({ error: true, text: 'Enter a port from 1024 to 65535.' })
      return
    }
    setAsking(true)
  }

  const address = data?.next ? addressOn(data.next) : ''
  const onNew = !!data?.next && location.port === String(data.next)

  return (
    <Card title="Panel port" description="The port this panel answers on. The firewall rule is changed with it.">
      {/* a failed refresh keeps what is shown: the confirmation must stay */}
      {error && <p role="alert" className="text-xs text-red-700">{error}</p>}
      {data?.next ? (
        <div role="alert" className="flex flex-col items-start gap-2 rounded-md bg-amber-100 p-3 text-xs text-amber-800">
          {onNew ? <>
            <p>The panel answers on port {data.next}. Keep it? Port {data.port} stops answering.</p>
            <Button size="md" variant="primary" disabled={busy} onClick={() => send('POST', '/api/settings/port/confirm', {}, 'Port changed.')}>Keep port {data.next}</Button>
          </> : <>
            <p>
              Open <a href={address} className={`rounded font-medium break-all underline ${focusRing}`}>{address}</a> and confirm there within {data.seconds} seconds.
              Without a confirmation the panel stays on port {data.port}.
            </p>
            <Button size="md" variant="outline" disabled={busy} onClick={() => send('DELETE', '/api/settings/port', {}, 'Change cancelled.')}>Cancel the change</Button>
          </>}
        </div>
      ) : (
        <form onSubmit={ask} noValidate className="flex flex-wrap items-end gap-3">
          <Labelled label="Port">
            {id => <input id={id} className={`${inputClass} max-w-40`} inputMode="numeric" disabled={!data || data.fixed} value={value}
              onChange={e => { setTyped(e.target.value.trim()); setStatus({ error: false, text: '' }) }} />}
          </Labelled>
          <Button type="submit" size="md" variant="primary" disabled={!data || data.fixed || busy || value === String(data.port)}>Change port</Button>
        </form>
      )}
      {data?.fixed && <p className="text-xs text-slate-600">Set by <code>ROOST_PORT</code> in <code>/etc/roost-desk.env</code>: change it there, then restart the service.</p>}
      {status.text && <p role={status.error ? 'alert' : 'status'} className={`text-xs break-words ${status.error ? 'text-red-700' : 'text-slate-600'}`}>{status.text}</p>}
      <ConfirmDialog
        open={asking}
        title={`Move the panel to port ${value}?`}
        description={`With UFW, the new port is opened to everybody, and the rule that opens port ${data?.port} to everybody is removed after the confirmation. You are then taken to the new port to confirm: if the page does not load, come back to this address. Check first the firewall of your provider, other firewalls, SSH tunnels and reverse proxies that use the current port.`}
        confirmLabel="Change port"
        onCancel={() => setAsking(false)}
        onConfirm={() => {
          setAsking(false)
          const port = Number(value)
          // the old port keeps answering until the confirmation, given on the new one
          send('PUT', '/api/settings/port', { port }, '', () => location.assign(addressOn(port)))
        }}
      />
    </Card>
  )
}
