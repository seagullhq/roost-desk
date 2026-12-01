import { InnerDatabases } from '@/features/services/inner-databases'
import { ResourceList } from '@/features/services/resource-list'
import { ExternalLink } from 'lucide-react'
import { focusRing } from '@/components/ui/focus'
import { useApp } from '@/lib/app-context'
import { useSession } from '@/lib/auth'

export default function Databases() {
  const { resources } = useApp()
  const admin = useSession()?.role === 'admin'
  // without databases of their own, the empty list would deny the ones inside services
  const alone = resources.some(r => r.kind !== 'app')
  const inside = resources.some(r => r.databases?.length)
  return (
    <div className="flex flex-col gap-4">
      {admin && (
        <a href="/db" target="_blank" className={`inline-flex min-h-11 items-center gap-2 self-end rounded-md bg-indigo-600 px-3 text-sm text-white hover:bg-indigo-500 md:min-h-8 ${focusRing}`}>
          Database manager <ExternalLink size={14} aria-hidden="true" /><span className="sr-only">(opens in a new tab)</span>
        </a>
      )}
      {(alone || !inside) && <ResourceList include={r => r.kind !== 'app'} />}
      <InnerDatabases resources={resources} />
    </div>
  )
}
