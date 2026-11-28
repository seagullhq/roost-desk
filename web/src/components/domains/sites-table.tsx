import { certStatus, destinationText, validate, type Site, type SiteType } from '../../lib/sites'
import { focusRing } from '../ui/focus'

const TYPE_LABEL: Record<SiteType, string> = { service: 'Servizio', static: 'Statico', php: 'PHP' }

// Dot + testo: lo stato si legge anche senza colore (WCAG 1.4.1)
const DOT = { success: 'bg-emerald-500', warning: 'bg-amber-600', neutral: 'bg-slate-300' } as const

type Props = {
  sites: Site[]
  selectedId: string | null
  onSelect: (id: string) => void
  filter: string
  onFilter: (v: string) => void
}

export function SitesTable({ sites, selectedId, onSelect, filter, onFilter }: Props) {
  const q = filter.trim().toLowerCase()
  const visible = sites.filter(s =>
    q === '' || `${s.domain} ${destinationText(s)} ${TYPE_LABEL[s.type]}`.toLowerCase().includes(q),
  )

  return (
    <div className="flex min-h-0 flex-col gap-2">
      <label className="sr-only" htmlFor="sites-filter">Filtra siti</label>
      <input
        id="sites-filter"
        type="search"
        value={filter}
        onChange={e => onFilter(e.target.value)}
        placeholder="Filtra per dominio, destinazione o tipo"
        className={`min-h-11 w-full rounded-md border border-slate-200 bg-white px-3 text-base md:min-h-8 md:text-xs ${focusRing}`}
      />

      {visible.length === 0 ? (
        <p className="rounded-md border border-dashed border-slate-300 p-4 text-xs text-slate-500">
          {sites.length === 0 ? 'Nessun sito. Aggiungine uno con i pulsanti in alto.' : 'Nessun sito corrisponde al filtro.'}
        </p>
      ) : (
        <table className="w-full table-fixed border-collapse text-xs">
          <caption className="sr-only">Siti configurati</caption>
          <thead>
            <tr className="border-b border-slate-200 text-left text-slate-500">
              <th scope="col" className="w-[36%] px-2 py-2 font-medium">Dominio</th>
              <th scope="col" className="w-[24%] px-2 py-2 font-medium">Stato</th>
              <th scope="col" className="w-[28%] px-2 py-2 font-medium">Destinazione</th>
              <th scope="col" className="w-[12%] px-2 py-2 font-medium">Tipo</th>
            </tr>
          </thead>
          <tbody>
            {visible.map(s => {
              const active = s.id === selectedId
              const broken = Object.keys(validate(s, sites)).length > 0
              const status = certStatus(s.domain)
              return (
                <tr
                  key={s.id}
                  className={`h-10 border-b border-slate-100 ${active ? 'bg-indigo-50' : 'hover:bg-slate-50'}`}
                >
                  <th scope="row" className="px-2 py-1 text-left font-normal">
                    <button
                      type="button"
                      aria-current={active ? 'true' : undefined}
                      onClick={() => onSelect(s.id)}
                      className={`block w-full truncate rounded text-left font-medium ${active ? 'text-indigo-800' : 'text-slate-900'} ${focusRing}`}
                    >
                      {s.domain.trim() || <span className="text-slate-500">Dominio da impostare</span>}
                      {broken && <span className="ml-2 font-normal text-red-700">· errore</span>}
                    </button>
                  </th>
                  <td className="px-2 py-1">
                    <span className="inline-flex items-center gap-1.5 text-slate-700">
                      <span aria-hidden="true" className={`size-2 rounded-full ${DOT[status.tone]}`} />
                      {status.text}
                    </span>
                  </td>
                  <td className="truncate px-2 py-1 font-mono text-[11px] text-slate-600" title={destinationText(s)}>
                    {destinationText(s)}
                  </td>
                  <td className="px-2 py-1 text-slate-600">{TYPE_LABEL[s.type]}</td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}
    </div>
  )
}
