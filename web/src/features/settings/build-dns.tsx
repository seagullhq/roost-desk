import { useId, useState, type FormEvent } from 'react'
import { failure, sessionExpired } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { inputClass } from '@/components/ui/field'

type BuildDns = { servers: string[] }

export function BuildDns() {
  const { data, error, reload } = useApi<BuildDns>('/api/settings/build-dns')
  // null: the saved value is shown
  const [chosen, setChosen] = useState<string | null>(null)
  const [status, setStatus] = useState({ error: false, text: '' })
  const [busy, setBusy] = useState(false)
  const id = useId()
  const value = chosen ?? (data?.servers ?? []).join(', ')

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      // empty: the automatic choice; the server checks the addresses
      const servers = value.split(/[\s,]+/).filter(Boolean)
      const res = await fetch('/api/settings/build-dns', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ servers }) })
      if (res.status === 401) sessionExpired()
      if (!res.ok) throw await failure(res)
      setChosen(null)
      setStatus({ error: false, text: 'Saved. Builds started from now on use these servers.' })
      reload()
    } catch (err) {
      setStatus({ error: true, text: (err as Error).message })
    }
    setBusy(false)
  }

  return (
    <Card title="Build DNS" description="Optional name servers for the RUN steps of a build, for Podman. Empty leaves the choice to Podman, which is right for most servers.">
      {error ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-xs text-red-700">{error}</p>
          <Button size="sm" variant="outline" onClick={reload}>Retry</Button>
        </div>
      ) : (
        <form onSubmit={save} className="flex flex-col gap-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={id} className="text-xs font-medium text-slate-700">Servers, separated by commas (up to 3)</label>
            <input id={id} className={inputClass} disabled={!data} value={value} placeholder="1.1.1.1, 8.8.8.8"
              autoCapitalize="none" spellCheck={false}
              onChange={e => { setChosen(e.target.value); setStatus({ error: false, text: '' }) }} />
          </div>
          <p className="text-xs text-slate-600">Docker keeps its DNS in the daemon configuration (<span className="font-mono">dns</span> in <span className="font-mono">/etc/docker/daemon.json</span>): this card doesn't change it.</p>
          <div className="flex flex-wrap items-center gap-3">
            <Button type="submit" size="md" variant="primary" disabled={!data || busy}>Save</Button>
            {status.text && <p role={status.error ? 'alert' : 'status'} className={`text-xs ${status.error ? 'text-red-700' : 'text-slate-600'}`}>{status.text}</p>}
          </div>
        </form>
      )}
    </Card>
  )
}
