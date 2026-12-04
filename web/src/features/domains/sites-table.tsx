import { destinationText, validate, type Draft, type SiteType } from './sites'
import { STATE, type DomainStatus } from './api'
import { Badge } from '@/components/ui/badge'
import { focusRing } from '@/components/ui/focus'

const TYPE_LABEL: Record<SiteType, string> = { service: 'Service', static: 'Static', php: 'PHP' }

type Props = {
  sites: Draft[]
  // by saved domain; empty until the server answers
  status: Map<string, DomainStatus>
  unsaved: (s: Draft) => boolean
  selectedId: string | null
  onSelect: (id: string) => void
  filter: string
  onFilter: (v: string) => void
}

export function SitesTable({ sites, status, unsaved, selectedId, onSelect, filter, onFilter }: Props) {
  const q = filter.trim().toLowerCase()
  const visible = sites.filter(s =>
    q === '' || `${s.domain} ${destinationText(s)} ${TYPE_LABEL[s.kind]}`.toLowerCase().includes(q),
  )

  return (
    <div className="flex min-h-0 flex-col gap-2">
      <label className="sr-only" htmlFor="sites-filter">Filter sites</label>
      <input
        id="sites-filter"
        type="search"
        value={filter}
        onChange={e => onFilter(e.target.value)}
        placeholder="Filter by domain, destination or type"
        className={`min-h-11 w-full rounded-md border border-slate-200 bg-white px-3 text-base md:min-h-8 md:text-xs ${focusRing}`}
      />

      {visible.length === 0 ? (
        <p className="rounded-md border border-dashed border-slate-300 p-4 text-xs text-slate-500">
          {sites.length === 0 ? 'No sites. Add one with the buttons above.' : 'No site matches the filter.'}
        </p>
      ) : (
        <table className="w-full table-fixed border-collapse text-xs">
          <caption className="sr-only">Configured sites</caption>
          <thead>
            <tr className="border-b border-slate-200 text-left text-slate-500">
              <th scope="col" className="w-[36%] px-2 py-2 font-medium">Domain</th>
              <th scope="col" className="w-[30%] px-2 py-2 font-medium">Destination</th>
              <th scope="col" className="w-[14%] px-2 py-2 font-medium">Type</th>
              <th scope="col" className="w-[20%] px-2 py-2 font-medium">Status</th>
            </tr>
          </thead>
          <tbody>
            {visible.map(s => {
              const active = s.id === selectedId
              const broken = Object.keys(validate(s, sites)).length > 0
              const state = s.orig === null ? undefined : status.get(s.orig.toLowerCase())?.state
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
                      {s.domain.trim() || <span className="text-slate-500">Domain not set</span>}
                      {broken && <span className="ml-2 font-normal text-red-700">· error</span>}
                      {unsaved(s) && <span className="ml-2 font-normal text-amber-700">· unsaved</span>}
                    </button>
                  </th>
                  <td className="truncate px-2 py-1 font-mono text-[11px] text-slate-600" title={destinationText(s)}>
                    {destinationText(s)}
                  </td>
                  <td className="px-2 py-1 text-slate-600">{TYPE_LABEL[s.kind]}</td>
                  <td className="px-2 py-1">
                    {state ? <Badge tone={STATE[state].tone} className="max-w-full truncate" title={STATE[state].label}>{STATE[state].label}</Badge> : <span className="text-slate-500">—</span>}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}
    </div>
  )
}
