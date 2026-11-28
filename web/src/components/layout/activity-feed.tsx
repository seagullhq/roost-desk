import { useState } from 'react'
import type { DeployStatus } from '../../lib/roost-desk-data'

export type FeedItem = { id: string; app: string; text: string; status: DeployStatus; ago: string; ts: number }

const statusLabel: Record<DeployStatus, string> = { live: 'Live', building: 'In build', queued: 'In coda', failed: 'Fallito', previous: 'Sostituito' }
const statusText: Record<DeployStatus, string> = {
  live: 'text-green-700', building: 'text-amber-800', queued: 'text-slate-600', failed: 'text-red-700', previous: 'text-slate-500',
}
const statusDot: Record<DeployStatus, string> = {
  live: 'bg-green-600', building: 'bg-amber-600', queued: 'bg-slate-400', failed: 'bg-red-600', previous: 'bg-slate-300',
}

const PAGE = 5

// feed dei deploy: fallimenti in cima, poi i più recenti. Tre eventi, poi "Mostra altri" a passi di cinque.
export function ActivityFeed({ items }: { items: FeedItem[] }) {
  const [count, setCount] = useState(3)
  const sorted = [...items].sort((a, b) => (a.status === 'failed' ? -1 : 0) - (b.status === 'failed' ? -1 : 0) || b.ts - a.ts)
  const visible = sorted.slice(0, count)

  return (
    <section aria-labelledby="feed-title">
      <h2 id="feed-title" tabIndex={-1} className="mb-2 text-sm font-semibold text-slate-700 focus:outline-none">Attività</h2>
      {sorted.length === 0 ? (
        <p className="text-xs text-slate-500">Nessun deploy recente.</p>
      ) : (
        <ol className="flex min-w-0 flex-col gap-3">
          {visible.map(i => (
            <li key={i.id} className="flex min-w-0 gap-3 text-sm">
              <span aria-hidden="true" className={`mt-1.5 size-2 shrink-0 rounded-full ${statusDot[i.status]}`} />
              <div className="min-w-0 flex-1">
                <p className="break-words font-medium text-slate-900">{i.app}</p>
                <p className="line-clamp-2 break-words text-slate-600">{i.text}</p>
                <p className="mt-0.5 flex flex-wrap items-center gap-x-2 text-xs text-slate-500">
                  <span className={`font-medium ${statusText[i.status]}`}>{statusLabel[i.status]}</span>
                  <time dateTime={new Date(i.ts).toISOString()}>{i.ago}</time>
                </p>
              </div>
            </li>
          ))}
        </ol>
      )}
      {count < sorted.length && (
        <button
          type="button"
          onClick={() => setCount(c => c + PAGE)}
          className="mt-2 flex min-h-11 w-full items-center justify-center rounded-md text-sm font-medium text-indigo-600 hover:bg-indigo-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 md:min-h-8"
        >
          Mostra altri ({sorted.length - count})
        </button>
      )}
    </section>
  )
}
