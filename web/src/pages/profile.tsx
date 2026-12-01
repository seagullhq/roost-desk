import { useState, type FormEvent } from 'react'
import { changePassword, logoutAll, MIN_PASSWORD, sessionExpired, useSession } from '@/lib/auth'
import { Card, Status, type Message } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { TextField } from '@/components/ui/field'

// the account of the signed-in user; the server is configured in Server Settings
export default function Profile() {
  const me = useSession()
  if (!me) return <p className="text-xs text-slate-500">Log in to manage the account.</p>
  return (
    <div className="grid max-w-3xl grid-cols-1 gap-4 text-sm">
      <Card title="Account">
        <p className="flex items-center gap-2 text-xs">
          <span className="min-w-0 break-all text-slate-900">{me.name}</span>
          <Badge tone="neutral">{me.role === 'admin' ? 'Administrator' : 'User'}</Badge>
        </p>
      </Card>
      <PasswordCard />
      <SessionsCard />
    </div>
  )
}

function PasswordCard() {
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [signOutOthers, setSignOutOthers] = useState(true)
  const [message, setMessage] = useState<Message>(null)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    changePassword(current, password, signOutOthers).then(
      () => {
        setCurrent('')
        setPassword('')
        setMessage({ ok: true, text: signOutOthers ? 'Password changed. Other sessions were closed.' : 'Password changed. Other sessions are still open.' })
      },
      (err: Error) => { setMessage({ ok: false, text: err.message }); sessionExpired() },
    )
  }

  return (
    <Card title="Your password">
      <form onSubmit={submit} className="grid max-w-sm gap-3">
        <TextField label="Current password" type="password" value={current} onChange={e => setCurrent(e.target.value)} autoComplete="current-password" />
        <TextField label="New password" type="password" value={password} onChange={e => setPassword(e.target.value)} autoComplete="new-password" minLength={MIN_PASSWORD} hint={`At least ${MIN_PASSWORD} characters.`} />
        <label className="flex min-h-11 items-center gap-2 text-xs text-slate-700 md:min-h-8">
          <input type="checkbox" checked={signOutOthers} onChange={e => setSignOutOthers(e.target.checked)} />
          Sign out of other devices
        </label>
        <Button type="submit" size="md" variant="primary" className="justify-self-start px-4">Change password</Button>
      </form>
      <Status message={message} />
    </Card>
  )
}

function SessionsCard() {
  const [asking, setAsking] = useState(false)
  const [message, setMessage] = useState<Message>(null)

  return (
    <Card title="Sessions">
      <p className="text-xs text-slate-600">Close every session of your account, on this and any other device. Use it if a device is lost or you suspect someone else has access.</p>
      <div><Button size="md" variant="outline" onClick={() => setAsking(true)}>Sign out everywhere</Button></div>
      <Status message={message} />
      <ConfirmDialog
        open={asking}
        title="Sign out everywhere?"
        description="You will need to log in again on every device, this one included."
        confirmLabel="Sign out everywhere"
        onConfirm={() => {
          setAsking(false)
          logoutAll().catch((e: Error) => setMessage({ ok: false, text: e.message }))
        }}
        onCancel={() => setAsking(false)}
      />
    </Card>
  )
}
