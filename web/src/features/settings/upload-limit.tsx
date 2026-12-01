import { useId, useState, type FormEvent } from 'react'
import { failure, sessionExpired } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { inputClass } from '@/components/ui/field'

export function UploadLimit() {
  const { data, error, reload } = useApi<{ maxMb: number }>('/api/settings/upload')
  // null: the saved value is shown
  const [typed, setTyped] = useState<string | null>(null)
  const [status, setStatus] = useState({ error: false, text: '' })
  const [busy, setBusy] = useState(false)
  const id = useId()
  const value = typed ?? String(data?.maxMb ?? '')

  const save = async (e: FormEvent) => {
    e.preventDefault()
    const maxMb = Number(value)
    if (!/^\d+$/.test(value) || maxMb > 1048576) {
      setStatus({ error: true, text: 'Enter a whole number from 0 to 1048576.' })
      return
    }
    setBusy(true)
    try {
      const res = await fetch('/api/settings/upload', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ maxMb }) })
      if (res.status === 401) sessionExpired()
      if (!res.ok) throw await failure(res)
      setStatus({ error: false, text: 'Saved.' })
    } catch (err) {
      setStatus({ error: true, text: (err as Error).message })
    }
    setBusy(false)
  }

  return (
    <Card title="Uploads" description="Largest file that can be uploaded to a Compose service. 0 means no limit, up to the free space of the disk.">
      {error ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-xs text-red-700">{error}</p>
          <Button size="sm" variant="outline" onClick={reload}>Retry</Button>
        </div>
      ) : (
        <form onSubmit={save} noValidate className="flex flex-wrap items-end gap-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={id} className="text-xs font-medium text-slate-700">Maximum upload size (MB)</label>
            <input id={id} className={`${inputClass} max-w-40`} inputMode="numeric" disabled={!data} value={value}
              onChange={e => { setTyped(e.target.value); setStatus({ error: false, text: '' }) }} />
          </div>
          <Button type="submit" size="md" variant="primary" disabled={!data || busy}>Save</Button>
          {status.text && <p role={status.error ? 'alert' : 'status'} className={`text-xs ${status.error ? 'text-red-700' : 'text-slate-600'}`}>{status.text}</p>}
        </form>
      )}
    </Card>
  )
}
