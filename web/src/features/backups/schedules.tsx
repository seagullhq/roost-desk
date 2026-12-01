import { useState, type FormEvent } from 'react'
import { useApp } from '@/lib/app-context'
import { failure, sessionExpired } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass } from '@/components/ui/field'
import { CompressionSelect, type Compression } from './compression'
import { defaultFrequency, describe, fromCron, toCron, frequencyProblem, type Frequency } from './frequency'
import { FrequencyFields, Labelled } from './frequency-fields'

type Schedule = { id: number; kind: 'snapshot' | 'backup'; service: string; cron: string; keep: number; enabled: boolean; compression: Compression; next: number; lastRun: number; error: string }
type Data = { timezone: string; zone: string; offset: number; items: Schedule[] }
// id 0: a new schedule
type Draft = { id: number; kind: Schedule['kind']; service: string; keep: string; enabled: boolean; compression: Compression; frequency: Frequency }

const newDraft: Draft = { id: 0, kind: 'backup', service: '', keep: '7', enabled: true, compression: 'zstd', frequency: defaultFrequency }

async function send(method: string, url: string, body: unknown) {
  const res = await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}

const save = (s: Omit<Schedule, 'id' | 'next' | 'lastRun' | 'error'>, id: number) =>
  send(id ? 'PUT' : 'POST', id ? `/api/schedules/${id}` : '/api/schedules', s)

export function Schedules() {
  const { data, error, reload } = useApi<Data>('/api/schedules', 10_000)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [removing, setRemoving] = useState<Schedule | null>(null)
  const [failed, setFailed] = useState('')

  const run = async (op: () => Promise<void>) => {
    setFailed('')
    try {
      await op()
      return true
    } catch (e) {
      setFailed((e as Error).message)
      return false
    } finally {
      reload()
    }
  }
  // in the zone of the panel if one is chosen, else in that of the browser
  const when = (unix: number) => new Date(unix * 1000).toLocaleString(undefined, data?.timezone ? { timeZone: data.timezone } : undefined)
  const zone = data ? `${data.timezone || data.zone}, UTC${data.offset < 0 ? '−' : '+'}${Math.abs(data.offset) / 3600}` : ''

  return (
    <Card title="Schedules" description={`Snapshots and backups created automatically. Times are in the time zone of the panel${zone && ` (${zone})`}, set in Server Settings. Services are stopped while they are copied.`}
      actions={!draft && <Button size="md" variant="primary" disabled={!data} onClick={() => setDraft(newDraft)}>New schedule</Button>}>
      {(failed || error) && <p role="alert" className="text-xs text-red-700">{failed || error}</p>}
      {draft && <ScheduleForm draft={draft} setDraft={setDraft} onCancel={() => setDraft(null)} onSave={async s => { if (await run(() => save(s, draft.id))) setDraft(null) }} />}
      {!data ? <p role="status" className="text-xs text-slate-500">Loading…</p>
        : data.items.length === 0 ? <p className="text-xs text-slate-500">No schedules.</p> : (
          <ul className="divide-y divide-slate-100">
            {data.items.map(s => {
              const name = `${s.kind === 'backup' ? 'Backup' : `Snapshot of ${s.service}`}: ${describe(s.cron)}`
              return (
                <li key={s.id} className="flex flex-wrap items-center gap-3 py-2 text-xs">
                  <div className="min-w-0 flex-1">
                    <p className="font-medium break-words text-slate-900">{name}</p>
                    <p className="text-slate-500">
                      {s.keep ? `Keeps the last ${s.keep}` : 'Keeps all copies'} · {s.compression}
                      {' · '}{!s.enabled ? 'Paused' : s.next ? `Next: ${when(s.next)}` : 'Next run being planned'}
                      {s.lastRun > 0 && ` · Last: ${when(s.lastRun)}`}
                    </p>
                    {s.error && <p className="break-words text-red-700">Last run failed: {s.error}</p>}
                  </div>
                  <Button size="sm" variant="outline" aria-label={`${s.enabled ? 'Pause' : 'Resume'} ${name}`} onClick={() => run(() => save({ ...s, enabled: !s.enabled }, s.id))}>{s.enabled ? 'Pause' : 'Resume'}</Button>
                  <Button size="sm" variant="outline" aria-label={`Edit ${name}`} onClick={() => setDraft({ ...s, keep: String(s.keep), frequency: fromCron(s.cron) })}>Edit</Button>
                  <Button size="sm" variant="outline" className="text-red-700" aria-label={`Delete ${name}`} onClick={() => setRemoving(s)}>Delete</Button>
                </li>
              )
            })}
          </ul>
        )}
      <ConfirmDialog
        open={!!removing}
        danger
        title="Delete the schedule?"
        description="No more copies are created by it. Those already made stay on the server."
        confirmLabel="Delete schedule"
        onCancel={() => setRemoving(null)}
        onConfirm={() => {
          const id = removing?.id
          setRemoving(null)
          run(() => send('DELETE', `/api/schedules/${id}`, {}))
        }}
      />
    </Card>
  )
}

type FormProps = {
  draft: Draft
  setDraft: (d: Draft) => void
  onSave: (s: Omit<Schedule, 'id' | 'next' | 'lastRun' | 'error'>) => void
  onCancel: () => void
}

function ScheduleForm({ draft, setDraft, onSave, onCancel }: FormProps) {
  const { resources } = useApp()
  const [invalid, setInvalid] = useState('')
  const f = draft.frequency
  const existing = draft.id !== 0

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const keep = Number(draft.keep)
    const problem = draft.kind === 'snapshot' && !draft.service ? 'Choose a service.'
      : frequencyProblem(f) || (!/^\d+$/.test(draft.keep) || keep > 1000 ? 'Copies to keep: a number from 0 to 1000.' : '')
    setInvalid(problem)
    if (!problem) onSave({ kind: draft.kind, service: draft.kind === 'snapshot' ? draft.service : '', cron: toCron(f), keep, enabled: draft.enabled, compression: draft.compression })
  }

  return (
    <form onSubmit={submit} noValidate aria-label={existing ? 'Edit schedule' : 'New schedule'} className="flex flex-col gap-3 rounded-md bg-slate-50 p-3">
      <div className="flex flex-wrap items-end gap-3">
        <Labelled label="Create">
          {id => (
            <select id={id} className={inputClass} disabled={existing} value={draft.kind} onChange={e => setDraft({ ...draft, kind: e.target.value as Draft['kind'] })}>
              <option value="backup">Backup</option>
              <option value="snapshot">Snapshot</option>
            </select>
          )}
        </Labelled>
        {draft.kind === 'snapshot' && (
          <Labelled label="Service">
            {id => (
              <select id={id} className={inputClass} disabled={existing} value={draft.service} onChange={e => setDraft({ ...draft, service: e.target.value })}>
                <option value="">Choose a service</option>
                {resources.map(r => <option key={r.id} value={r.id}>{r.name}</option>)}
              </select>
            )}
          </Labelled>
        )}
        <FrequencyFields value={f} onChange={frequency => setDraft({ ...draft, frequency })} />
        <Labelled label="Copies to keep (0: all)">
          {id => <input id={id} inputMode="numeric" className={`${inputClass} max-w-32`} value={draft.keep} onChange={e => setDraft({ ...draft, keep: e.target.value })} />}
        </Labelled>
        <CompressionSelect value={draft.compression} onChange={compression => setDraft({ ...draft, compression })} />
      </div>
      {f.every === 'month' && Number(f.day) > 28 && <p className="text-xs text-amber-800">Months without this day are skipped.</p>}
      <p className="text-xs text-slate-600">After each new copy, the oldest ones of this schedule beyond this number are deleted. Copies made by hand are never deleted.</p>
      {invalid && <p role="alert" className="text-xs text-red-700">{invalid}</p>}
      <div className="flex gap-2">
        <Button type="submit" size="md" variant="primary">Save schedule</Button>
        <Button size="md" variant="outline" onClick={onCancel}>Cancel</Button>
      </div>
    </form>
  )
}
