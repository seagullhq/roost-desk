import { Database } from 'lucide-react'
import { cn } from '@/lib/cn'
import { focusRing } from '@/components/ui/focus'
import { dbHref } from './api'

// images the database manager can open
const images = ['postgres', 'postgis', 'pgvector', 'timescaledb', 'mysql', 'mariadb', 'percona', 'percona-server']

// "docker.io/library/postgres:17" is a postgres
export const canOpen = (image: string) => images.includes(image.split('/').pop()!.split(/[:@]/)[0])

type Props = {
  service: string
  container: string
  // name read by screen readers: the database
  name: string
  // only the icon, among the buttons of a row
  compact?: boolean
}

// opens the sign in page of a database, in a new tab: it is a page of its own
export function OpenDatabase({ service, container, name, compact }: Props) {
  return (
    <a href={dbHref({ service, container })} target="_blank" aria-label={`Open database ${name} (opens in a new tab)`} title="Open database"
      className={cn('inline-flex min-h-11 shrink-0 items-center justify-center gap-2 rounded-md border border-slate-200 bg-white text-xs text-slate-600 hover:bg-slate-50 hover:text-slate-900 md:min-h-8',
        compact ? 'min-w-11 md:min-w-8' : 'px-3', focusRing)}>
      <Database size={14} aria-hidden="true" />{!compact && 'Open database'}
    </a>
  )
}
