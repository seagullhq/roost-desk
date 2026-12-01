import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { getSession, login, MIN_PASSWORD, SESSION_EVENT, SessionContext, setup, type SessionState } from '@/lib/auth'
import { readUser, writeUser } from './session-cache'
import { Button } from '@/components/ui/button'
import { TextField } from '@/components/ui/field'
import { EngineCard } from '@/features/services/engine-card'

// shows the setup on first run (administrator, then main services), the login without a session, otherwise the panel
export function AuthGate({ children }: { children: ReactNode }) {
  // starts from the user of the last visit, so a reload shows the panel at once; the server then confirms
  const [session, setSession] = useState<SessionState | null>(() => {
    const user = readUser()
    return user && { setupRequired: false, user }
  })
  const [error, setError] = useState('')
  // true between the creation of the administrator and the end of the services step
  const [firstRun, setFirstRun] = useState(false)

  const refresh = useCallback(() => {
    getSession().then(
      s => { writeUser(s.user); setSession(s); setError('') },
      (e: Error) => setError(e.message),
    )
  }, [])

  useEffect(() => {
    refresh()
    window.addEventListener(SESSION_EVENT, refresh)
    return () => window.removeEventListener(SESSION_EVENT, refresh)
  }, [refresh])

  if (session?.user && !firstRun) return <SessionContext.Provider value={session.user}>{children}</SessionContext.Provider>

  // first visit: an empty background until the answer arrives, nothing that flashes
  if (!session && !error) return <main aria-busy="true" className="min-h-dvh bg-slate-50" />

  return (
    <main className="flex min-h-dvh items-center justify-center bg-slate-50 p-4">
      <div className="flex w-full max-w-sm flex-col gap-4 rounded-lg border border-slate-200 bg-white p-5">
        {error ? (
          <>
            <p role="alert" className="text-xs text-red-700">The server is not reachable: {error}</p>
            <Button size="md" variant="outline" onClick={refresh}>Retry</Button>
          </>
        ) : !session ? null : session.user ? (
          <SessionContext.Provider value={session.user}>
            <ServicesStep onDone={() => setFirstRun(false)} />
          </SessionContext.Provider>
        ) : session.setupRequired ? (
          <SetupForm onDone={() => { setFirstRun(true); refresh() }} />
        ) : (
          <LoginForm onDone={refresh} />
        )}
      </div>
    </main>
  )
}

function SetupForm({ onDone }: { onDone: () => void }) {
  const [token, setToken] = useState('')
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')

  return (
    <Form
      title="Initial setup"
      submitLabel="Create administrator"
      onDone={onDone}
      onSubmit={async () => {
        if (password !== repeat) throw new Error('The two passwords are different.')
        await setup(token.trim(), name, password)
      }}
    >
      <p className="text-xs text-slate-600">
        Create the first administrator. The setup code is in the server log: <code>journalctl -u roost-desk</code>.
      </p>
      <TextField label="Setup code" value={token} onChange={e => setToken(e.target.value)} autoComplete="off" />
      <TextField label="User name" value={name} onChange={e => setName(e.target.value)} autoComplete="username" autoCapitalize="none" pattern="[a-z0-9._\-]{1,32}" hint="Lowercase letters, digits, dot, dash, underscore." />
      <TextField label="Password" type="password" value={password} onChange={e => setPassword(e.target.value)} autoComplete="new-password" minLength={MIN_PASSWORD} hint={`At least ${MIN_PASSWORD} characters.`} />
      <TextField label="Repeat password" type="password" value={repeat} onChange={e => setRepeat(e.target.value)} autoComplete="new-password" />
    </Form>
  )
}

// optional: what is skipped can be installed later from Server Settings
function ServicesStep({ onDone }: { onDone: () => void }) {
  return (
    <>
      <h1 className="text-base font-semibold text-slate-900">roost-desk · Main services</h1>
      <p className="text-xs text-slate-600">
        The panel needs one web server (Caddy, nginx, Apache or Traefik) and one container engine (Docker or Podman); Git is needed for services from a repository. Install each one now or later from Server Settings.
      </p>
      <EngineCard ready={<p role="status" className="text-xs text-emerald-700">The container engine, web server and Git are ready.</p>} />
      <Button size="md" variant="outline" onClick={onDone}>Continue to the panel</Button>
    </>
  )
}

function LoginForm({ onDone }: { onDone: () => void }) {
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')

  return (
    <Form title="Log in" submitLabel="Log in" onDone={onDone} onSubmit={() => login(name, password)}>
      <TextField label="User name" value={name} onChange={e => setName(e.target.value)} autoComplete="username" autoCapitalize="none" />
      <TextField label="Password" type="password" value={password} onChange={e => setPassword(e.target.value)} autoComplete="current-password" />
    </Form>
  )
}

type FormProps = { title: string; submitLabel: string; children: ReactNode; onSubmit: () => Promise<unknown>; onDone: () => void }

function Form({ title, submitLabel, children, onSubmit, onDone }: FormProps) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    onSubmit().then(onDone, (err: Error) => {
      setError(err.message)
      setBusy(false)
    })
  }

  return (
    <form onSubmit={submit} aria-label={title} className="flex flex-col gap-3">
      <h1 className="text-base font-semibold text-slate-900">roost-desk · {title}</h1>
      {children}
      {error && <p role="alert" className="text-xs text-red-700">{error}</p>}
      <Button type="submit" size="md" variant="primary" disabled={busy}>{submitLabel}</Button>
    </form>
  )
}
