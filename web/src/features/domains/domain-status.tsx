import { useState } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ApiError, day, domainUrl, request, STATE, type DomainStatus } from './api'

type Props = { domain: string; status: DomainStatus | undefined; error: string; onRetried: () => void }

// DNS and certificate of a saved domain. The caller gives it a key per domain: messages don't follow another one
export function DomainStatusPanel({ domain, status, error, onRetried }: Props) {
  const [busy, setBusy] = useState(false)
  // refused: the server said no because of the DNS, the user may insist
  const [result, setResult] = useState({ error: false, text: '', refused: false })

  const retry = async (force: boolean) => {
    setBusy(true)
    setResult({ error: false, text: '', refused: false })
    try {
      await request('POST', `${domainUrl(domain)}/retry`, force ? { force } : {})
      setResult({ error: false, text: 'Retry requested.', refused: false })
      onRetried()
    } catch (e) {
      setResult({ error: true, text: (e as Error).message, refused: !force && e instanceof ApiError && e.status === 409 })
    }
    setBusy(false)
  }

  const found = status?.dns.found ?? []

  return (
    <section aria-label={`Certificate of ${domain}`} className="flex flex-col gap-2 rounded-md bg-slate-50 p-3 text-xs">
      {!status ? (
        <p className="text-slate-600">{error ? `Status unavailable: ${error}` : 'Status not available yet.'}</p>
      ) : (<>
        <p><Badge tone={STATE[status.state].tone}>{STATE[status.state].label}</Badge></p>
        <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
          <dt className="text-slate-500">DNS</dt>
          <dd className="break-all text-slate-900">{status.dns.ok ? 'Points here' : 'Not ready'}{found.length > 0 && ` · ${found.join(', ')}`}</dd>
          <dt className="text-slate-500">Issuer</dt>
          <dd className="break-all text-slate-900">{status.issuer || 'None'}</dd>
          <dt className="text-slate-500">Expires</dt>
          <dd className="text-slate-900">{status.notAfter ? day(status.notAfter) : '—'}</dd>
        </dl>
        {status.dns.warning && <p className="text-amber-800">{status.dns.warning}</p>}
        {status.error && <p className="break-words text-red-700">Last error: {status.error}</p>}
      </>)}
      <div className="flex flex-wrap gap-2">
        <Button size="sm" variant="outline" disabled={busy} onClick={() => retry(false)}>Retry certificate</Button>
        {result.refused && <Button size="sm" variant="outline" disabled={busy} onClick={() => retry(true)}>Retry anyway</Button>}
      </div>
      <p role="status" className={`empty:hidden ${result.error ? 'text-red-700' : 'text-slate-600'}`}>{result.text}</p>
    </section>
  )
}
