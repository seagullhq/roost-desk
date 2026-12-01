import { useEffect, useState, type FormEvent } from 'react'
import { Link } from 'wouter'
import { Button } from '@/components/ui/button'
import { TextField } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'
import { call, targetName, type Hint } from './api'

type Props = { service: string; container: string; notice: string; onLogin: (token: string) => void }

export function Login({ service, container, notice, onLogin }: Props) {
  const [hint, setHint] = useState<Hint | null>(null)
  const [user, setUser] = useState('')
  const [database, setDatabase] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    call<Hint>('GET', `/api/databases/${encodeURIComponent(service)}/${encodeURIComponent(container)}`).then(
      h => { setHint(h); setUser(h.user); setDatabase(h.database) },
      (e: Error) => setError(e.message),
    )
  }, [service, container])

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    call<{ token: string }>('POST', '/api/database/session', '', { service, container, user, password, database }).then(
      r => onLogin(r.token),
      (err: Error) => { setError(err.message); setBusy(false) },
    )
  }

  return (
    <div className="flex flex-1 items-start justify-center p-4 pt-16">
      <form onSubmit={submit} aria-label="Database sign in" className="flex w-full max-w-sm flex-col gap-3 rounded-lg border border-slate-200 bg-white p-5">
        <h1 className="text-base font-semibold text-slate-900">Sign in to {targetName({ service, container })}</h1>
        <p className="text-xs text-slate-600">{hint ? `${hint.engineName}. ` : ''}Use a user of the database, not your panel account. The database decides what that user can read and change.</p>
        {notice && <p className="rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800">{notice}</p>}
        <TextField label="User" value={user} onChange={e => setUser(e.target.value)} autoComplete="off" autoCapitalize="none" />
        <TextField label="Password" type="password" value={password} onChange={e => setPassword(e.target.value)} autoComplete="off" hint="Passwords of templates are on the page of the service." />
        <TextField label="Database" required={hint?.engine === 'postgres'} value={database} onChange={e => setDatabase(e.target.value)} autoComplete="off" autoCapitalize="none"
          hint={hint?.engine === 'mysql' ? 'Empty shows every database of the user.' : undefined} />
        {error && <p role="alert" className="break-words text-xs text-red-700">{error}</p>}
        <Button type="submit" size="md" variant="primary" disabled={busy || !hint}>{busy ? 'Signing in…' : 'Sign in'}</Button>
        <Link href="/db" className={`self-center rounded text-xs text-indigo-700 underline ${focusRing}`}>Other databases</Link>
      </form>
    </div>
  )
}
