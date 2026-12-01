import { useState } from 'react'
import { Link } from 'wouter'
import { X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { focusRing } from '@/components/ui/focus'
import { clearNotifications, type Notification } from './api'

type Props = {
  open: boolean
  onClose: () => void
  admin: boolean
  items: Notification[]
  error: string
  onChange: () => void
}

export function NotificationsDialog({ open, onClose, admin, items, error, onChange }: Props) {
  const [failed, setFailed] = useState('')
  const clear = () => clearNotifications().then(
    () => { setFailed(''); onChange() },
    (e: Error) => setFailed(e.message),
  )

  return (
    <Dialog open={open} onClose={onClose} aria-labelledby="notifications-title"
      className="inset-y-0 right-0 left-auto m-0 h-dvh max-h-none w-96 max-w-[90vw] bg-white p-0 text-sm shadow-xl backdrop:bg-slate-900/30">
      <div className="flex h-full flex-col">
        <div className="flex items-center justify-between gap-2 border-b border-slate-200 p-3">
          <h2 id="notifications-title" className="font-semibold text-slate-900">Notifications</h2>
          <div className="flex gap-2">
            {items.length > 0 && <Button size="sm" variant="outline" onClick={clear}>Clear all</Button>}
            <Button aria-label="Close notifications" onClick={onClose}><X size={18} /></Button>
          </div>
        </div>
        {(failed || error) && <p role="alert" className="p-3 text-xs text-red-700">{failed || error}</p>}
        {!admin ? <p className="p-3 text-xs text-slate-600">Notifications are visible to administrators.</p>
          : items.length === 0 ? <p className="p-3 text-xs text-slate-500">No notifications.</p> : (
            <ul className="scroll-thin flex-1 divide-y divide-slate-100 overflow-auto">
              {items.map(n => (
                <li key={n.id} className="flex gap-3 p-3">
                  <span aria-hidden="true" className={`mt-1.5 size-2 shrink-0 rounded-full ${n.ok ? 'bg-green-600' : 'bg-red-600'}`} />
                  <div className="min-w-0 flex-1">
                    <Link href={n.link} onClick={onClose} className={`rounded font-medium break-words text-slate-900 hover:underline ${focusRing}`}>{n.title}</Link>
                    {n.detail && <p className="line-clamp-4 text-xs break-words text-red-700">{n.detail}</p>}
                    <time dateTime={new Date(n.time * 1000).toISOString()} className="text-xs text-slate-500">{new Date(n.time * 1000).toLocaleString()}</time>
                  </div>
                </li>
              ))}
            </ul>
          )}
      </div>
    </Dialog>
  )
}
