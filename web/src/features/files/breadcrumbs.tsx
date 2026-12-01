import { Link } from 'wouter'
import { ChevronRight } from 'lucide-react'
import { filesHref } from '@/lib/files-href'
import { focusRing } from '@/components/ui/focus'
import type { Listing } from './files'

const link = `inline-flex min-h-11 items-center rounded text-indigo-700 hover:underline md:min-h-8 ${focusRing}`

// never above the allowed folder: "Files" is the list of them
export function Breadcrumbs({ listing }: { listing: Listing }) {
  const parts = listing.path.slice(listing.root.length).split('/').filter(Boolean)
  const crumbs = [
    { name: 'Files', path: '' },
    { name: listing.rootName, path: listing.root },
    ...parts.map((name, i) => ({ name, path: [listing.root.replace(/\/$/, ''), ...parts.slice(0, i + 1)].join('/') })),
  ]
  return (
    <nav aria-label="Folder path" className="min-w-0 flex-1">
      <ol className="flex flex-wrap items-center gap-x-1 text-sm">
        {crumbs.map((c, i) => (
          <li key={c.path} className="flex min-w-0 items-center gap-1">
            {i > 0 && <ChevronRight size={14} aria-hidden="true" className="shrink-0 text-slate-400" />}
            {i < crumbs.length - 1
              ? <Link href={filesHref(c.path)} className={link}>{c.name}</Link>
              : <span aria-current="page" title={listing.path} className="break-all font-semibold text-slate-900">{c.name}</span>}
          </li>
        ))}
      </ol>
    </nav>
  )
}
