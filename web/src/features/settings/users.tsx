import { useCallback, useEffect, useRef, useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { createUser, deleteUser, getUsers, MIN_PASSWORD, sessionExpired, type User } from '@/lib/auth'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, Status, type Message } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass, TextField } from '@/components/ui/field'

const roleNames = { admin: 'Administrator', user: 'User' }
const emptyUser = { name: '', password: '', role: 'user' as User['role'] }

export function Users({ me }: { me: User }) {
  const [users, setUsers] = useState<User[] | null>(null)
  const [loadError, setLoadError] = useState('')
  const [message, setMessage] = useState<Message>(null)
  // the open dialog: adding, or the name of the user to delete
  const [dialog, setDialog] = useState<{ add: true } | { remove: string } | null>(null)
  const [fresh, setFresh] = useState(emptyUser)
  // asked again for each change and cleared when the dialog closes
  const [adminPassword, setAdminPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const root = useRef<HTMLDivElement>(null)

  const load = useCallback(() => {
    getUsers().then(
      u => { setUsers(u); setLoadError('') },
      (e: Error) => setLoadError(e.message),
    )
  }, [])
  useEffect(load, [load])

  const close = () => {
    setDialog(null)
    setFresh(emptyUser)
    setAdminPassword('')
    setError('')
    setBusy(false)
  }
  const open = (d: NonNullable<typeof dialog>) => {
    setMessage(null)
    setDialog(d)
  }

  // on failure the dialog stays open with what was typed
  const run = (request: Promise<unknown>, done: string) => {
    setBusy(true)
    setError('')
    request.then(
      () => {
        close()
        setMessage({ ok: true, text: done })
        load()
        // the row or button that had the focus may be gone
        requestAnimationFrame(() => root.current?.querySelector('h2')?.focus())
      },
      (e: Error) => {
        setError(e.message)
        setBusy(false)
        sessionExpired()
      },
    )
  }

  const removing = dialog && 'remove' in dialog ? dialog.remove : null
  const adding = dialog !== null && 'add' in dialog
  const confirmation = (
    <TextField label="Your password" type="password" value={adminPassword} onChange={e => setAdminPassword(e.target.value)} autoComplete="current-password" hint="To confirm it is you." />
  )

  return (
    <div ref={root}>
      <Card title="Users" description="People who can sign in to the panel. They are not Linux users."
        actions={<Button size="md" variant="primary" onClick={() => open({ add: true })}><Plus size={14} aria-hidden="true" /> Add user</Button>}>
        <Status message={message} />
        {loadError ? (
          <div className="flex flex-wrap items-center gap-3">
            <p role="alert" className="text-xs text-red-700">{loadError}</p>
            <Button size="md" variant="outline" onClick={load}>Retry</Button>
          </div>
        ) : !users ? (
          <p role="status" className="text-xs text-slate-500">Loading…</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <caption className="sr-only">Users of the panel</caption>
              <thead>
                <tr className="border-b border-slate-200 text-xs text-slate-500">
                  <th scope="col" className="py-2 pr-3 font-medium">Name</th>
                  <th scope="col" className="py-2 pr-3 font-medium">Role</th>
                  <th scope="col" className="py-2 text-right font-medium"><span className="sr-only">Actions</span></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {users.map(u => (
                  <tr key={u.name}>
                    <th scope="row" className="break-all py-2 pr-3 font-medium text-slate-900">
                      {u.name}{u.name === me.name && <span className="ml-1 font-normal text-slate-500">(you)</span>}
                    </th>
                    <td className="py-2 pr-3"><Badge tone="neutral">{roleNames[u.role]}</Badge></td>
                    <td className="py-1 text-right">
                      {u.name !== me.name && (
                        <Button aria-label={`Delete ${u.name}`} onClick={() => open({ remove: u.name })} className="hover:text-red-700">
                          <Trash2 size={16} aria-hidden="true" />
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ConfirmDialog open={adding} title="Add user" description="The new user can sign in at once." confirmLabel="Create user"
        busy={busy} error={error} onCancel={close}
        onConfirm={() => run(createUser(fresh.name, fresh.password, fresh.role, adminPassword), `User ${fresh.name} created.`)}>
        <TextField label="User name" value={fresh.name} onChange={e => setFresh({ ...fresh, name: e.target.value })} autoComplete="off" autoCapitalize="none" pattern="[a-z0-9._\-]{1,32}" hint="Lowercase letters, digits, dot, dash, underscore." />
        <TextField label="Password" type="password" value={fresh.password} onChange={e => setFresh({ ...fresh, password: e.target.value })} autoComplete="new-password" minLength={MIN_PASSWORD} hint={`At least ${MIN_PASSWORD} characters.`} />
        <label className="flex flex-col gap-1 text-xs font-medium text-slate-700">
          Role
          <select value={fresh.role} onChange={e => setFresh({ ...fresh, role: e.target.value as User['role'] })} className={inputClass}>
            <option value="user">User: sees the panel</option>
            <option value="admin">Administrator: changes the server</option>
          </select>
        </label>
        {confirmation}
      </ConfirmDialog>

      <ConfirmDialog open={removing !== null} title={`Delete ${removing}?`} description="The user loses access immediately. This can't be undone." confirmLabel="Delete user"
        danger busy={busy} error={error} onCancel={close}
        onConfirm={() => run(deleteUser(removing!, adminPassword), `User ${removing} deleted.`)}>
        {confirmation}
      </ConfirmDialog>
    </div>
  )
}
