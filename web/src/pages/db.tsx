import { useCallback, useEffect, useState } from 'react'
import { Link, useRoute } from 'wouter'
import { Database, LogOut } from 'lucide-react'
import { useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'
import { ThemeButton } from '@/components/layout/theme-button'
import { call, dbHref, DbError, readToken, targetName, writeToken, type About, type Target } from '@/features/databases/api'
import { Login } from '@/features/databases/login'
import { Workspace } from '@/features/databases/workspace'

// The database manager: a page of its own, without the menu of the panel. It needs
// the panel session of an administrator, then the credentials of a database.
export default function DatabaseManager() {
  const [match, params] = useRoute('/db/:service/:container')
  const admin = useSession()?.role === 'admin'
  useEffect(() => { document.title = 'Database · roost-desk' }, [])

  if (!admin) return <Shell><p className="p-6 text-center text-sm text-slate-600">The database manager is for administrators of the panel.</p></Shell>
  if (!match) return <Shell><Targets /></Shell>
  const service = decodeURIComponent(params.service!), container = decodeURIComponent(params.container!)
  return <Connection key={`${service}/${container}`} service={service} container={container} />
}

function Shell({ children, about, onLogout }: { children: React.ReactNode; about?: About; onLogout?: () => void }) {
  return (
    <div className="flex h-dvh flex-col bg-slate-50 text-sm text-slate-800">
      <header className="flex min-h-14 flex-wrap items-center gap-3 border-b border-slate-200 bg-white px-4">
        <Link href="/db" className={`flex items-center gap-2 rounded font-semibold text-slate-900 ${focusRing}`}>
          <Database size={18} aria-hidden="true" className="text-indigo-600" /> roost-desk <span className="font-normal text-slate-600">Database</span>
        </Link>
        {about && <>
          <Badge tone="neutral">{about.engine}</Badge>
          <span className="min-w-0 truncate text-xs text-slate-600">{targetName(about)}{about.database && ` / ${about.database}`}</span>
        </>}
        <span className="flex-1" />
        {about && <span className="text-xs text-slate-700">{about.user}</span>}
        <ThemeButton />
        {onLogout && <Button size="md" variant="outline" onClick={onLogout}><LogOut size={14} aria-hidden="true" /> Log out</Button>}
      </header>
      <main className="flex min-h-0 flex-1 flex-col">{children}</main>
    </div>
  )
}

function Targets() {
  const { data, error, reload } = useApi<Target[]>('/api/databases', 10_000)
  return (
    <div className="mx-auto flex w-full max-w-2xl flex-col gap-3 overflow-auto p-6">
      <h1 className="text-base font-semibold text-slate-900">Databases</h1>
      <p className="text-xs text-slate-600">PostgreSQL, MariaDB and MySQL running inside the services of this server.</p>
      {error ? <><p role="alert" className="text-xs text-red-700">{error}</p><Button size="md" variant="outline" onClick={reload}>Retry</Button></>
        : !data ? <p role="status" className="text-xs text-slate-600">Loading…</p>
        : data.length === 0 ? <p className="rounded-lg border border-dashed border-slate-300 px-4 py-10 text-center text-slate-600">No database found. Create one from New service and deploy it.</p>
        : (
          <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200 bg-white">
            {data.map(t => (
              <li key={`${t.service}/${t.container}`} className="flex flex-wrap items-center gap-3 px-3 py-3">
                <div className="min-w-48 flex-1">
                  <p className="font-semibold text-slate-900">{targetName(t)}</p>
                  <p className="truncate text-xs text-slate-600">{t.image}</p>
                </div>
                <Badge tone={t.running ? 'success' : 'neutral'}>{t.running ? 'Running' : 'Stopped'}</Badge>
                {t.running ? <Link href={dbHref(t)} aria-label={`Open ${targetName(t)}`} className={`inline-flex min-h-11 items-center rounded-md bg-indigo-600 px-3 text-white hover:bg-indigo-500 md:min-h-8 ${focusRing}`}>Open</Link>
                  : <span className="text-xs text-slate-600">Start the service first</span>}
              </li>
            ))}
          </ul>
        )}
    </div>
  )
}

function Connection({ service, container }: { service: string; container: string }) {
  const name = `${service}/${container}`
  const [token, setToken] = useState(() => readToken(name))
  const [about, setAbout] = useState<About | null>(null)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')

  const drop = useCallback((why: string) => {
    writeToken(name, '')
    setToken('')
    setAbout(null)
    setNotice(why)
  }, [name])
  // true if the error says that the database session is over
  const ended = useCallback((e: Error) => {
    if (!(e instanceof DbError && e.status === 409)) return false
    drop('The database session ended. Sign in again.')
    return true
  }, [drop])

  useEffect(() => {
    if (!token) return
    call<About>('GET', '/api/database/session', token).then(
      // a token saved for another database of the same address is not reused
      a => (a.service === service && a.container === container ? setAbout(a) : drop('')),
      (e: Error) => { if (!ended(e)) setError(e.message) },
    )
  }, [token])

  if (!token) return <Shell><Login service={service} container={container} notice={notice} onLogin={t => { writeToken(name, t); setNotice(''); setToken(t) }} /></Shell>
  if (!about) return <Shell>{error ? <p role="alert" className="p-6 text-center text-red-700">{error}</p> : <p role="status" className="p-6 text-center text-slate-600">Loading…</p>}</Shell>
  const logout = () => {
    call('DELETE', '/api/database/session', token).catch(() => { /* it expires by itself */ })
    drop('')
  }
  return <Shell about={about} onLogout={logout}><Workspace token={token} about={about} onEnded={ended} /></Shell>
}
