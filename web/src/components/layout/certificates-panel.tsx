import { certificates } from '../../lib/roost-desk-data'

// certificati: silenziosi finché tutto è valido, elencati solo se in scadenza (entro 14 giorni)
export function CertificatesPanel() {
  const soon = certificates.filter(c => c.days < 14)
  const nextDays = Math.min(...certificates.map(c => c.days))

  return (
    <section aria-labelledby="certs-title">
      <h2 id="certs-title" className="mb-2 text-sm font-semibold text-slate-700">Certificati</h2>
      {soon.length === 0 ? (
        <p className="text-xs text-slate-500">Tutti validi · prossima scadenza tra {nextDays} giorni</p>
      ) : (
        <ul className="flex flex-col gap-2 text-sm">
          {soon.map(c => (
            <li key={c.domain} className="flex flex-wrap items-baseline justify-between gap-x-2">
              <span className="min-w-0 break-all text-slate-900">{c.domain}</span>
              <span className="shrink-0 font-medium text-amber-800">Scade tra {c.days} giorni</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
