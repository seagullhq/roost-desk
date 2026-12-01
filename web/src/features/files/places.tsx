import { Link } from 'wouter'
import { ChevronRight, Folder } from 'lucide-react'
import { filesHref } from '@/lib/files-href'
import { focusRing } from '@/components/ui/focus'
import type { Entry } from './files'

type Place = { href: string; name: string; detail: string }

function PlaceList({ title, places }: { title: string; places: Place[] }) {
  return (
    <section aria-label={title} className="flex flex-col gap-2">
      <h2 className="text-sm font-semibold text-slate-900">{title}</h2>
      <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200 bg-white">
        {places.map(p => (
          <li key={p.href}>
            <Link href={p.href} className={`flex min-h-12 items-center gap-3 px-3 py-1 hover:bg-slate-50 ${focusRing}`}>
              <Folder size={18} aria-hidden="true" className="shrink-0 fill-indigo-50 text-indigo-600" />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium text-slate-900">{p.name}</span>
                <span className="block truncate text-xs text-slate-600">{p.detail}</span>
              </span>
              <ChevronRight size={16} aria-hidden="true" className="shrink-0 text-slate-400" />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}

// the name of a volume without the one of its service, which the server puts first
const label = (e: Entry) => e.name.slice(e.service!.length + 3)

export function volumesOf(entries: Entry[], service: string) {
  return entries.filter(e => e.service === service)
}

// the start of the file browser: folders of the server, then one row for each service
export function Places({ entries }: { entries: Entry[] }) {
  const folders = entries.filter(e => !e.service).map(e => ({ href: filesHref(e.path), name: e.name, detail: e.path }))
  const services = [...new Set(entries.flatMap(e => e.service ?? []))].map(name => {
    const volumes = volumesOf(entries, name)
    return {
      // a single volume opens at once
      href: volumes.length === 1 ? filesHref(volumes[0].path) : `/files?service=${encodeURIComponent(name)}`,
      name,
      detail: volumes.map(label).join(', '),
    }
  })
  return (
    <>
      {folders.length > 0 && <PlaceList title="Server folders" places={folders} />}
      {services.length > 0 && <PlaceList title="Services" places={services} />}
    </>
  )
}

export function ServiceVolumes({ name, entries }: { name: string; entries: Entry[] }) {
  return <PlaceList title={`Files of ${name}`} places={entries.map(e => ({ href: filesHref(e.path), name: label(e), detail: e.path }))} />
}
