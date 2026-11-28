import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { getSession, login, MIN_PASSWORD, SESSION_EVENT, SessionContext, setup, type SessionState } from '../lib/auth'
import { Button } from './ui/button'
import { TextField } from './ui/field'

// shows the setup on first run, the login without a session, otherwise the panel
export function AuthGate({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<SessionState | null>(null)
  const [error, setError] = useState('')

  const refresh = useCallback(() => {
    getSession().then(
      s => { setSession(s); setError('') },
      (e: Error) => setError(e.message),
    )
  }, [])

  useEffect(() => {
    refresh()
    window.addEventListener(SESSION_EVENT, refresh)
    return () => window.removeEventListener(SESSION_EVENT, refresh)
  }, [refresh])

  if (session?.user) return <SessionContext.Provider value={session.user}>{children}</SessionContext.Provider>

  return (
    <main className="flex min-h-dvh items-center justify-center bg-slate-50 p-4">
      <div className="flex w-full max-w-sm flex-col gap-4 rounded-lg border border-slate-200 bg-white p-5">
        {error ? (
          <>
            <p role="alert" className="text-xs text-red-700">The server is not reachable: {error}</p>
            <Button size="md" variant="outline" onClick={refresh}>Retry</Button>
          </>
        ) : !session ? (
          <p role="status" className="text-xs text-slate-500">Loading…</p>
        ) : session.setupRequired ? (
          <SetupForm onDone={refresh} />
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
