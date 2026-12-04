import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, Status, type Message } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { useApi } from '@/lib/use-api'
import { day, request } from './api'

type Unused = { name: string; names: string[]; notAfter: number }

// certificates of certbot that nothing uses, as those of an earlier version of the panel
export function CertbotCard() {
  const { data, error, reload } = useApi<Unused[]>('/api/certbot')
  const [message, setMessage] = useState<Message>(null)
  const [deleting, setDeleting] = useState<Unused | null>(null)
  const [deleteError, setDeleteError] = useState('')
  const [busy, setBusy] = useState(false)
  const list = Array.isArray(data) ? data : []

  const remove = async () => {
    if (!deleting) return
    setBusy(true)
    try {
      await request('DELETE', `/api/certbot/${encodeURIComponent(deleting.name)}`)
      setDeleting(null)
      setMessage({ ok: true, text: 'Certificate deleted.' })
      reload()
    } catch (e) {
      setDeleteError((e as Error).message)
    }
    setBusy(false)
  }

  // nothing to clean up: no card
  if (!error && list.length === 0 && !message) return null

  return (
    <Card title="Unused certbot certificates" description="Certbot keeps renewing these, but no site and no web server configuration found on the server names them.">
      {error && (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-xs text-red-700">{error}</p>
          <Button size="sm" variant="outline" onClick={reload}>Retry</Button>
        </div>
      )}
      <ul aria-label="Unused certbot certificates" className="divide-y divide-slate-100">
        {list.map(c => (
          <li key={c.name} className="flex flex-wrap items-center justify-between gap-2 py-2 text-xs">
            <div className="min-w-0">
              <p className="font-medium break-all text-slate-900">{c.name}</p>
              <p className="break-all text-slate-600">{c.names.join(', ')}{c.notAfter > 0 && ` · expires ${day(c.notAfter)}`}</p>
            </div>
            <Button size="sm" variant="outline" disabled={busy} className="text-red-700" aria-label={`Delete ${c.name}`}
              onClick={() => { setDeleteError(''); setDeleting(c) }}>Delete</Button>
          </li>
        ))}
      </ul>
      <Status message={message} />
      <ConfirmDialog
        open={deleting !== null}
        title={`Delete the certificate ${deleting?.name ?? ''}?`}
        description="Certbot removes the certificate, its key and its renewal. Check that nothing outside the web server configurations uses it. This can't be undone."
        confirmLabel="Delete certificate"
        danger
        busy={busy}
        error={deleteError}
        onConfirm={remove}
        onCancel={() => setDeleting(null)}
      />
    </Card>
  )
}
