import { Link } from 'wouter'
import { Database } from 'lucide-react'
import type { Resource } from '@/types/resource'
import { Badge } from '@/components/ui/badge'
import { BrandIcon, type Brand } from '@/components/ui/brand-icon'
import { focusRing } from '@/components/ui/focus'
import { canOpen, OpenDatabase } from '@/features/databases/open-database'
import { useSession } from '@/lib/auth'

const brands: Brand[] = ['mariadb', 'postgres', 'redis']

// database servers that run inside other services, such as the one of WordPress
export function InnerDatabases({ resources }: { resources: Resource[] }) {
  const admin = useSession()?.role === 'admin'
  const databases = resources.flatMap(r => (r.databases ?? []).map(c => ({ service: r, ...c })))
  if (databases.length === 0) return null
  return (
    <section aria-label="Databases inside services" className="flex flex-col gap-2">
      <h2 className="text-sm font-semibold text-slate-900">Inside services</h2>
      <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200 bg-white">
        {databases.map(d => {
          // "docker.io/library/postgres:17" is a postgres
          const image = d.image.split('/').pop()!.split(/[:@]/)[0]
          const brand = brands.find(b => b === image)
          return (
            <li key={`${d.service.id} ${d.name}`} className="flex flex-wrap items-center gap-3 px-3 py-3">
              {brand ? <BrandIcon brand={brand} size={24} /> : <Database size={24} aria-hidden="true" className="shrink-0 text-slate-600" />}
              <div className="min-w-48 flex-1">
                <p className="truncate text-sm font-semibold text-slate-900">{d.name}</p>
                <p className="truncate text-xs text-slate-600" title={d.image}>Image · {d.image}</p>
              </div>
              <Badge tone={d.state === 'running' ? 'success' : d.state === 'restarting' ? 'warning' : 'neutral'}>
                {d.state === 'running' ? 'Running' : d.state === 'restarting' ? 'Working' : 'Stopped'}
              </Badge>
              {admin && canOpen(d.image) && <OpenDatabase service={d.service.id} container={d.name} name={`${d.name} of ${d.service.name}`} />}
              <Link href={`/services/${d.service.id}`} aria-label={`Open ${d.service.name}, the service of ${d.name}`}
                className={`inline-flex min-h-11 min-w-40 items-center justify-end rounded text-xs font-medium text-indigo-700 hover:underline md:min-h-8 ${focusRing}`}>
                in {d.service.name}
              </Link>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
