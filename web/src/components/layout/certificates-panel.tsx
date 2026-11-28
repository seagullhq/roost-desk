import { certificates } from '../../lib/roost-desk-data'

// certificates: silent while all valid, listed only when expiring (within 14 days)
export function CertificatesPanel() {
  const soon = certificates.filter(c => c.days < 14)
  const nextDays = Math.min(...certificates.map(c => c.days))

  return (
    <section aria-labelledby="certs-title">
      <h2 id="certs-title" className="mb-2 text-sm font-semibold text-slate-700">Certificates</h2>
      {soon.length === 0 ? (
        <p className="text-xs text-slate-500">All valid · next expiry in {nextDays} days</p>
      ) : (
        <ul className="flex flex-col gap-2 text-sm">
          {soon.map(c => (
            <li key={c.domain} className="flex flex-wrap items-baseline justify-between gap-x-2">
              <span className="min-w-0 break-all text-slate-900">{c.domain}</span>
              <span className="shrink-0 font-medium text-amber-800">Expires in {c.days} days</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
