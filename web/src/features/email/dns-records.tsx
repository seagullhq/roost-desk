import { Badge } from '@/components/ui/badge'
import { dnsRecords, hostField, purpose } from './dns'

// the records to create, with what each one is for
export function DnsRecords({ domain, direct, dkim }: { domain: string; direct: boolean; dkim?: string }) {
  return (
    <dl className="divide-y divide-slate-100 text-xs">
      {dnsRecords(domain, direct, dkim).map(r => {
        const about = purpose(r.name)
        return (
          <div key={r.name} className="flex flex-col gap-2 py-3 first:pt-0">
            <dt>
              <span className="block text-sm font-medium text-slate-900">{about.title}</span>
              <span className="text-slate-600">{about.text}</span>
            </dt>
            <dd className="grid gap-x-3 gap-y-1 sm:grid-cols-[4rem_1fr]">
              <span className="text-slate-500">Type</span><span><Badge>TXT</Badge></span>
              <span className="text-slate-500">Name</span>
              <span className="min-w-0 break-all"><code className="select-all">{hostField(r.name, domain)}</code> <span className="text-slate-500">(full name: <code className="select-all">{r.name}</code>)</span></span>
              <span className="text-slate-500">Value</span>
              {r.value ? <code className="block min-w-0 rounded bg-slate-50 p-2 break-all select-all">{r.value}</code> : <span className="text-slate-500 italic">{r.pending}</span>}
            </dd>
            <dd className="text-slate-600">
              <p>{r.note}</p>
              <ul className="mt-1 list-disc pl-4">{about.tips.map(t => <li key={t}>{t}</li>)}</ul>
            </dd>
          </div>
        )
      })}
    </dl>
  )
}
