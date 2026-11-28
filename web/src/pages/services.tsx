import { Link } from 'wouter'
import { Plus } from 'lucide-react'
import { ResourceList } from '../components/resources/resource-list'
import { useSession } from '../lib/auth'
import { focusRing } from '../components/ui/focus'

export default function Services() {
  const admin = useSession()?.role === 'admin'
  return (
    <>
      {admin && <div className="mb-3 flex justify-end">
        <Link href="/services/new" className={`inline-flex min-h-11 items-center gap-2 rounded-md bg-indigo-600 px-3 text-sm text-white hover:bg-indigo-500 md:min-h-8 ${focusRing}`}>
          <Plus size={14} aria-hidden="true" /> New service
        </Link>
      </div>}
      <ResourceList />
    </>
  )
}
