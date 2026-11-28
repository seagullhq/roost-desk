import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { Trash2 } from 'lucide-react'
import { changePassword, createUser, deleteUser, getUsers, MIN_PASSWORD, sessionExpired, useSession, type User } from '../lib/auth'
import { Badge } from '../components/ui/badge'
import { Button } from '../components/ui/button'
import { ConfirmDialog } from '../components/ui/confirm-dialog'
import { inputClass, TextField } from '../components/ui/field'
import { SoftwareCard } from '../components/settings/software-card'

export default function Settings() {
  const me = useSession()
  if (!me) return <p className="text-xs text-slate-500">Log in to manage the account.</p>
  return (
    <div className="grid max-w-3xl gap-4">
      <SoftwareCard />
      <PasswordCard />
      {me.role === 'admin' && <UsersCard me={me} />}
    </div>
  )
}

type Message = { ok: boolean; text: string } | null

function Card({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title} className="flex flex-col gap-3 rounded-md border border-slate-200 bg-white p-4">
      <h2 className="text-sm font-semibold text-slate-900">{title}</h2>
      {children}
    </section>
  )
}

function Status({ message }: { message: Message }) {
  return <p role="status" className={`text-xs ${message?.ok ? 'text-green-700' : 'text-red-700'}`}>{message?.text}</p>
}

function PasswordCard() {
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [message, setMessage] = useState<Message>(null)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    changePassword(current, password).then(
      () => {
        setCurrent('')
        setPassword('')
        setMessage({ ok: true, text: 'Password changed. Other sessions were closed.' })
      },
      (err: Error) => { setMessage({ ok: false, text: err.message }); sessionExpired() },
    )
  }

  return (
    <Card title="Your password">
      <form onSubmit={submit} className="grid max-w-sm gap-3">
        <TextField label="Current password" type="password" value={current} onChange={e => setCurrent(e.target.value)} autoComplete="current-password" />
        <TextField label="New password" type="password" value={password} onChange={e => setPassword(e.target.value)} autoComplete="new-password" minLength={MIN_PASSWORD} hint={`At least ${MIN_PASSWORD} characters.`} />
        <Button type="submit" size="md" variant="primary">Change password</Button>
      </form>
      <Status message={message} />
    </Card>
  )
}

function UsersCard({ me }: { me: User }) {
  const [users, setUsers] = useState<User[]>([])
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<User['role']>('user')
  const [message, setMessage] = useState<Message>(null)
  const [removing, setRemoving] = useState<string | null>(null)

  const fail = (err: Error) => {
    setMessage({ ok: false, text: err.message })
    sessionExpired()
  }
  const load = useCallback(() => {
    getUsers().then(setUsers, (err: Error) => setMessage({ ok: false, text: err.message }))
  }, [])
  useEffect(load, [load])

  const add = (e: FormEvent) => {
    e.preventDefault()
    createUser(name, password, role).then(() => {
      setMessage({ ok: true, text: `User ${name} created.` })
      setName('')
      setPassword('')
      load()
    }, fail)
  }

  const remove = () => {
    const target = removing!
    setRemoving(null)
    deleteUser(target).then(() => {
      setMessage({ ok: true, text: `User ${target} deleted.` })
      load()
    }, fail)
  }

  return (
    <Card title="Users">
      <ul className="divide-y divide-slate-100 rounded-md border border-slate-200">
        {users.map(u => (
          <li key={u.name} className="flex min-h-11 items-center gap-2 px-3 text-xs">
            <span className="min-w-0 flex-1 break-all text-slate-900">{u.name}{u.name === me.name && ' (you)'}</span>
            <Badge tone={u.role === 'admin' ? 'warning' : 'neutral'}>{u.role}</Badge>
            <Button aria-label={`Delete ${u.name}`} disabled={u.name === me.name} onClick={() => setRemoving(u.name)}>
              <Trash2 size={14} aria-hidden="true" />
            </Button>
          </li>
        ))}
      </ul>
      <form onSubmit={add} aria-label="New user" className="grid max-w-sm gap-3">
        <TextField label="User name" value={name} onChange={e => setName(e.target.value)} autoComplete="off" autoCapitalize="none" pattern="[a-z0-9._\-]{1,32}" />
        <TextField label="Password" type="password" value={password} onChange={e => setPassword(e.target.value)} autoComplete="new-password" minLength={MIN_PASSWORD} />
        <label className="flex flex-col gap-1 text-xs font-medium text-slate-700">
          Role
          <select value={role} onChange={e => setRole(e.target.value as User['role'])} className={inputClass}>
            <option value="user">user</option>
            <option value="admin">admin</option>
          </select>
        </label>
        <Button type="submit" size="md" variant="primary">Add user</Button>
      </form>
      <Status message={message} />
      <ConfirmDialog
        open={removing !== null}
        title={`Delete ${removing}?`}
        description="The user loses access immediately. This can't be undone."
        confirmLabel="Delete user"
        onConfirm={remove}
        onCancel={() => setRemoving(null)}
      />
    </Card>
  )
}
