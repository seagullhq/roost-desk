import { useId, useState, type FormEvent } from 'react'
import { failure, sessionExpired } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { inputClass } from '@/components/ui/field'

const zones = ['UTC', ...Intl.supportedValuesOf('timeZone').filter(z => z !== 'UTC')]

export function Timezone() {
  const { data, error, reload } = useApi<{ timezone: string }>('/api/settings/timezone')
  // null: the saved value is shown
  const [chosen, setChosen] = useState<string | null>(null)
  const [status, setStatus] = useState({ error: false, text: '' })
  const [busy, setBusy] = useState(false)
  const id = useId()
  const value = chosen ?? data?.timezone ?? ''

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      const res = await fetch('/api/settings/timezone', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ timezone: value }) })
      if (res.status === 401) sessionExpired()
      if (!res.ok) throw await failure(res)
      setStatus({ error: false, text: 'Saved.' })
    } catch (err) {
      setStatus({ error: true, text: (err as Error).message })
    }
    setBusy(false)
  }

  return (
    <Card title="Time zone" description="Used by the schedules of backups and snapshots. The clock of the server doesn't change.">
      {error ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-xs text-red-700">{error}</p>
          <Button size="sm" variant="outline" onClick={reload}>Retry</Button>
        </div>
      ) : (
        <form onSubmit={save} className="flex flex-wrap items-end gap-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={id} className="text-xs font-medium text-slate-700">Time zone</label>
            <select id={id} className={inputClass} disabled={!data} value={value}
              onChange={e => { setChosen(e.target.value); setStatus({ error: false, text: '' }) }}>
              <option value="">Same as the server</option>
              {/* a saved zone the browser doesn't list stays selectable */}
              {value && !zones.includes(value) && <option>{value}</option>}
              {zones.map(z => <option key={z}>{z}</option>)}
            </select>
          </div>
          <Button type="submit" size="md" variant="primary" disabled={!data || busy}>Save</Button>
          {status.text && <p role={status.error ? 'alert' : 'status'} className={`text-xs ${status.error ? 'text-red-700' : 'text-slate-600'}`}>{status.text}</p>}
        </form>
      )}
    </Card>
  )
}
