import { Link, useRoute } from 'wouter'
import { SoftwareCard } from '@/features/services/software-card'
import { General } from '@/features/settings/general'
import { Users } from '@/features/settings/users'
import { useSession } from '@/lib/auth'
import { focusRing } from '@/components/ui/focus'

export default function Settings() {
  const me = useSession()
  const [, params] = useRoute('/settings/:section')
  const section = params?.section ?? 'general'
  if (!me) return <p className="text-xs text-slate-500">Log in to manage the server.</p>

  const sections = [
    { id: 'general', label: 'General', href: '/settings' },
    { id: 'software', label: 'Software', href: '/settings/software' },
    // the server refuses the list of users to everyone else
    ...(me.role === 'admin' ? [{ id: 'users', label: 'Users', href: '/settings/users' }] : []),
  ]

  return (
    <div className="flex flex-col gap-4 md:flex-row md:items-start md:gap-6">
      {/* links, not tabs: each section has its own address. A row on narrow screens */}
      {/* stays in view while the section scrolls. On narrow screens it covers the
          padding of <main> too, so nothing shows above it */}
      <nav aria-label="Server settings" className="sticky -top-6 z-10 shrink-0 bg-slate-50 py-2 md:top-0 md:w-44 md:py-0">
        <ul className="flex flex-wrap gap-1 md:flex-col">
          {sections.map(s => (
            <li key={s.id}>
              <Link href={s.href} aria-current={section === s.id ? 'page' : undefined}
                className={`flex min-h-11 items-center rounded-md px-3 text-sm md:min-h-9 ${section === s.id ? 'bg-indigo-50 font-medium text-indigo-700' : 'text-slate-700 hover:bg-slate-100'} ${focusRing}`}>
                {s.label}
              </Link>
            </li>
          ))}
        </ul>
      </nav>
      <div className="flex min-w-0 flex-1 flex-col gap-4">
        {section === 'general' ? <General />
          : section === 'software' ? <SoftwareCard />
            : section === 'users' && me.role === 'admin' ? <Users me={me} />
              : <p className="text-sm text-slate-600">This section doesn't exist. <Link href="/settings" className={`rounded text-indigo-700 underline ${focusRing}`}>Go to General</Link></p>}
      </div>
    </div>
  )
}
