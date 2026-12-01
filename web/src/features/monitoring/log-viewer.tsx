import { useState, type FormEvent } from 'react'
import { useApi } from '@/lib/use-api'
import { type LogEntry } from './monitoring'
import { Badge, type Tone } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { inputClass } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'

const level = (p: number): { text: string; tone: Tone } =>
  p <= 3 ? { text: 'error', tone: 'danger' } : p === 4 ? { text: 'warning', tone: 'warning' } : { text: p === 7 ? 'debug' : 'info', tone: 'neutral' }

export function LogViewer() {
  const [unitInput, setUnitInput] = useState('')
  const [unit, setUnit] = useState('')
  const [priority, setPriority] = useState('')
  const [lines, setLines] = useState('200')
  const [search, setSearch] = useState('')
  const query = new URLSearchParams({ lines, ...(unit && { unit }), ...(priority && { priority }) })
  const { data, error, reload } = useApi<LogEntry[]>(`/api/logs?${query}`)

  const needle = search.toLowerCase()
  // newest first
  const shown = (data ?? []).filter(e => `${e.unit} ${e.message}`.toLowerCase().includes(needle)).reverse()

  const apply = (e: FormEvent) => {
    e.preventDefault()
    setUnit(unitInput.trim())
    reload()
  }

  return (
    <section aria-labelledby="logs-title" className="flex flex-col gap-3 rounded-md border border-slate-200 bg-white p-4">
      <h2 id="logs-title" className="text-sm font-semibold text-slate-900">System logs</h2>
      <form onSubmit={apply} className="grid gap-3 sm:grid-cols-[1fr_auto_auto_1fr_auto] sm:items-end">
        <Label text="Unit">
          <input value={unitInput} onChange={e => setUnitInput(e.target.value)} placeholder="All units, e.g. ssh.service" autoCapitalize="none" className={inputClass} />
        </Label>
        <Label text="Level">
          <select value={priority} onChange={e => setPriority(e.target.value)} className={inputClass}>
            <option value="">All</option>
            <option value="4">Warnings and errors</option>
            <option value="3">Errors</option>
          </select>
        </Label>
        <Label text="Lines">
          <select value={lines} onChange={e => setLines(e.target.value)} className={inputClass}>
            {['100', '200', '500', '1000'].map(n => <option key={n}>{n}</option>)}
          </select>
        </Label>
        <Label text="Search in the results">
          <input type="search" value={search} onChange={e => setSearch(e.target.value)} className={inputClass} />
        </Label>
        <Button type="submit" size="md" variant="outline">Refresh</Button>
      </form>

      {error ? (
        <p role="alert" className="text-xs text-red-700">{error}</p>
      ) : !data ? (
        <p role="status" className="text-xs text-slate-500">Loading…</p>
      ) : shown.length === 0 ? (
        <p className="text-xs text-slate-500">No log entries match.</p>
      ) : (
        <ul tabIndex={0} aria-label="Log entries, newest first" className={`scroll-thin max-h-[28rem] divide-y divide-slate-100 overflow-auto rounded bg-slate-50 font-mono text-xs ${focusRing}`}>
          {shown.map((e, i) => (
            <li key={i} className="flex flex-wrap items-baseline gap-x-2 gap-y-1 px-2 py-1">
              <time dateTime={e.time} className="tabular-nums text-slate-500">{new Date(e.time).toLocaleString()}</time>
              <Badge tone={level(e.priority).tone}>{level(e.priority).text}</Badge>
              <span className="font-semibold break-all text-slate-700">{e.unit}</span>
              <span className="min-w-0 basis-full break-all whitespace-pre-wrap text-slate-900">{e.message}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function Label({ text, children }: { text: string; children: React.ReactNode }) {
  return (
    <label className="flex min-w-0 flex-col gap-1 text-xs font-medium text-slate-700">
      {text}
      {children}
    </label>
  )
}
