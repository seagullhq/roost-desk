import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import type { Resource } from '@/types/resource'
import { useApp } from '@/lib/app-context'
import { failure, sessionExpired } from '@/lib/auth'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { inputClass } from '@/components/ui/field'

// password, then the terminal. With a service only its containers are offered
export function Shell({ service: fixed }: { service?: Resource }) {
  const { resources } = useApp()
  const offered = fixed ? [fixed] : resources
  const [target, setTarget] = useState(fixed ? `${fixed.id}/` : '')
  const stopped = !!fixed && fixed.status !== 'running'
  const [password, setPassword] = useState('')
  const [session, setSession] = useState('')
  const [status, setStatus] = useState({ error: false, text: '' })
  const [busy, setBusy] = useState(false)
  const select = useId()
  const secret = useId()

  const connect = async (e: FormEvent) => {
    e.preventDefault()
    if (!password) {
      setStatus({ error: true, text: 'Enter your password.' })
      return
    }
    setBusy(true)
    setStatus({ error: false, text: '' })
    // names can't contain a slash
    const [service, container = ''] = target.split('/')
    try {
      const res = await fetch('/api/terminal', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ password, service, container }) })
      if (res.status === 401) sessionExpired()
      if (!res.ok) throw await failure(res)
      setSession(((await res.json()) as { ticket: string }).ticket)
      setPassword('')
    } catch (err) {
      setStatus({ error: true, text: (err as Error).message })
    }
    setBusy(false)
  }

  return (
    <div className="flex flex-col gap-4">
      <Card title={fixed ? 'Terminal' : 'Shell'} description={`${fixed ? 'A shell inside a running container of this service.' : 'On the server as root, or inside a running service.'} It closes after 15 minutes without input, or when you leave this page.`}>
        {session ? (
          <div><Button size="md" variant="outline" onClick={() => { setSession(''); setStatus({ error: false, text: 'Disconnected.' }) }}>Disconnect</Button></div>
        ) : (
          <form onSubmit={connect} noValidate className="flex flex-wrap items-end gap-3">
            <div className="flex flex-col gap-1">
              <label htmlFor={select} className="text-xs font-medium text-slate-700">Connect to</label>
              <select id={select} className={inputClass} value={target} onChange={e => setTarget(e.target.value)}>
                {!fixed && <option value="">Server (as root)</option>}
                {offered.map(r => (
                  <optgroup key={r.id} label={r.name}>
                    {r.main !== '' && <option value={`${r.id}/`}>{r.name} (main)</option>}
                    {(r.containers ?? []).map(c => <option key={c.name} value={`${r.id}/${c.name}`}>{r.name} › {c.name}</option>)}
                  </optgroup>
                ))}
              </select>
            </div>
            <div className="flex flex-col gap-1">
              <label htmlFor={secret} className="text-xs font-medium text-slate-700">Your password</label>
              <input id={secret} type="password" autoComplete="current-password" className={inputClass} value={password} onChange={e => setPassword(e.target.value)} />
            </div>
            <Button type="submit" size="md" variant="primary" disabled={busy || stopped}>Connect</Button>
            {stopped && <p className="text-xs text-slate-600">Start the service to open a terminal.</p>}
          </form>
        )}
        {status.text && <p role={status.error ? 'alert' : 'status'} className={`text-xs ${status.error ? 'text-red-700' : 'text-slate-600'}`}>{status.text}</p>}
      </Card>
      {session && (
        <Screen key={session} ticket={session} onClose={reason => {
          setSession('')
          setStatus({ error: false, text: `Disconnected: ${reason}.` })
        }} />
      )}
    </div>
  )
}

function Screen({ ticket, onClose }: { ticket: string; onClose: (reason: string) => void }) {
  const element = useRef<HTMLDivElement>(null)
  const [error, setError] = useState('')
  // read when the connection closes, without opening it again
  const closed = useRef(onClose)
  useEffect(() => { closed.current = onClose })

  useEffect(() => {
    let detach: (() => void) | undefined
    let left = false
    // loaded only when a terminal is opened
    import('@/features/terminal/terminal-view').then(
      ({ attach }) => {
        if (!left && element.current) detach = attach(element.current, ticket, reason => closed.current(reason))
      },
      () => setError('The terminal could not be loaded: reload the page.'),
    )
    return () => {
      left = true
      detach?.()
    }
  }, [ticket])

  return (
    <section aria-label="Terminal" className="rounded-lg bg-black p-2">
      {error && <p role="alert" className="text-xs text-red-300">{error}</p>}
      <div ref={element} className="h-[60vh] min-h-64" />
    </section>
  )
}
