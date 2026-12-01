import { useState, type FormEvent } from 'react'
import { useApp } from '@/lib/app-context'
import { failure, sessionExpired, useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass } from '@/components/ui/field'
import { defaultFrequency, describe, fromCron, toCron, frequencyProblem, type Frequency } from '@/features/backups/frequency'
import { FrequencyFields, Labelled } from '@/features/backups/frequency-fields'

type Run = { id: number; started: number; finished: number; error: string; output: string }
type Job = { id: number; name: string; service: string; container: string; command: string; cron: string; timeout: number; enabled: boolean; next: number; running: boolean; last: Run | null }
type Data = { timezone: string; zone: string; items: Job[] }
type Values = Pick<Job, 'name' | 'service' | 'container' | 'command' | 'cron' | 'timeout' | 'enabled'>
// id 0: a new job
type Draft = Omit<Values, 'cron' | 'timeout'> & { id: number; timeout: string; frequency: Frequency }

const newDraft: Draft = { id: 0, name: '', service: '', container: '', command: '', timeout: '60', enabled: true, frequency: defaultFrequency }

async function send(method: string, url: string, body: unknown) {
  const res = await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (res.status === 401) sessionExpired()
  if (!res.ok) throw await failure(res)
}

const save = (v: Values, id: number) => send(id ? 'PUT' : 'POST', id ? `/api/cron/${id}` : '/api/cron', v)

const time = (unix: number, timezone: string) => new Date(unix * 1000).toLocaleString(undefined, timezone ? { timeZone: timezone } : undefined)

export default function Cron() {
  if (useSession()?.role !== 'admin') return <p className="text-sm text-slate-600">Cron jobs are for administrators only.</p>
  return <Jobs />
}

function Jobs() {
  const { data, error, reload } = useApi<Data>('/api/cron', 3000)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [confirm, setConfirm] = useState<{ job: Job; action: 'run' | 'delete' } | null>(null)
  const [history, setHistory] = useState(0)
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

  return (
    <Card title="Jobs" description={`Commands run automatically on the server, as root, or inside a service.${data ? ` Times are in the ${data.zone} time zone, set in Server Settings.` : ''}`}
      actions={!draft && <Button size="md" variant="primary" disabled={!data} onClick={() => setDraft(newDraft)}>New job</Button>}>
      {(failed || error) && <p role="alert" className="text-xs text-red-700">{failed || error}</p>}
      {draft && <JobForm key={draft.id} draft={draft} setDraft={setDraft} onCancel={() => setDraft(null)} onSave={async v => { if (await run(() => save(v, draft.id))) setDraft(null) }} />}
      {!data ? <p role="status" className="text-xs text-slate-500">Loading…</p>
        : data.items.length === 0 ? <p className="text-xs text-slate-500">No cron jobs.</p> : (
          <ul className="divide-y divide-slate-100">
            {data.items.map(j => (
              <li key={j.id} className="flex flex-col gap-2 py-3 text-xs">
                <div className="flex flex-wrap items-center gap-3">
                  <div className="min-w-0 flex-1">
                    <p className="font-medium break-words text-slate-900">{j.name}</p>
                    <p className="break-words text-slate-500">
                      {describe(j.cron)} · {!j.service ? 'Server' : j.container ? `${j.service} › ${j.container}` : j.service} · {!j.enabled ? 'Paused' : j.next ? `Next: ${time(j.next, data.timezone)}` : 'Next run being planned'}
                    </p>
                    <code className="block truncate text-slate-700">{j.command}</code>
                    {j.running ? <p role="status" className="text-indigo-700">Running…</p>
                      : j.last && <p className={`break-words ${j.last.error ? 'text-red-700' : 'text-green-700'}`}>
                        Last run {time(j.last.started, data.timezone)}: {j.last.error || 'succeeded'}
                      </p>}
                  </div>
                  <Button size="sm" variant="outline" disabled={j.running} aria-label={`Run ${j.name} now`} onClick={() => setConfirm({ job: j, action: 'run' })}>Run now</Button>
                  <Button size="sm" variant="outline" aria-expanded={history === j.id} aria-label={`History of ${j.name}`} onClick={() => setHistory(history === j.id ? 0 : j.id)}>History</Button>
                  <Button size="sm" variant="outline" aria-label={`${j.enabled ? 'Pause' : 'Resume'} ${j.name}`} onClick={() => run(() => save({ ...j, enabled: !j.enabled }, j.id))}>{j.enabled ? 'Pause' : 'Resume'}</Button>
                  <Button size="sm" variant="outline" aria-label={`Edit ${j.name}`} onClick={() => setDraft({ ...j, timeout: String(j.timeout), frequency: fromCron(j.cron) })}>Edit</Button>
                  <Button size="sm" variant="outline" className="text-red-700" aria-label={`Delete ${j.name}`} onClick={() => setConfirm({ job: j, action: 'delete' })}>Delete</Button>
                </div>
                {history === j.id && <History id={j.id} timezone={data.timezone} />}
              </li>
            ))}
          </ul>
        )}
      <ConfirmDialog
        open={!!confirm}
        danger={confirm?.action === 'delete'}
        title={confirm?.action === 'delete' ? `Delete ${confirm.job.name}?` : `Run ${confirm?.job.name} now?`}
        description={confirm?.action === 'delete' ? 'The job and its history are removed. A running command is not stopped.' : 'The command is executed immediately.'}
        confirmLabel={confirm?.action === 'delete' ? 'Delete job' : 'Run now'}
        onCancel={() => setConfirm(null)}
        onConfirm={() => {
          if (confirm) {
            const { job, action } = confirm
            run(() => (action === 'delete' ? send('DELETE', `/api/cron/${job.id}`, {}) : send('POST', `/api/cron/${job.id}/run`, {})))
          }
          setConfirm(null)
        }}
      />
    </Card>
  )
}

function History({ id, timezone }: { id: number; timezone: string }) {
  const { data, error } = useApi<Run[]>(`/api/cron/${id}/runs`, 3000)
  if (error) return <p role="alert" className="text-red-700">{error}</p>
  if (!data) return <p role="status" className="text-slate-500">Loading…</p>
  if (data.length === 0) return <p className="text-slate-500">Never run.</p>
  return (
    <ul className="flex flex-col gap-1 rounded-md bg-slate-50 p-2">
      {data.map(r => (
        <li key={r.id}>
          <details>
            <summary className={`cursor-pointer break-words ${r.error ? 'text-red-700' : 'text-slate-700'}`}>
              {time(r.started, timezone)} · {!r.finished ? 'running' : `${r.finished - r.started} s · ${r.error || 'succeeded'}`}
            </summary>
            <pre tabIndex={0} className="scroll-thin mt-1 max-h-64 overflow-auto rounded bg-white p-2 whitespace-pre-wrap">{r.output || (r.finished ? 'No output.' : 'The output appears when the command ends.')}</pre>
          </details>
        </li>
      ))}
    </ul>
  )
}

type FormProps = { draft: Draft; setDraft: (d: Draft) => void; onSave: (v: Values) => void; onCancel: () => void }

function JobForm({ draft, setDraft, onSave, onCancel }: FormProps) {
  const { resources } = useApp()
  const [invalid, setInvalid] = useState('')
  const set = (p: Partial<Draft>) => setDraft({ ...draft, ...p })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const timeout = Number(draft.timeout)
    const problem = !draft.name.trim() ? 'Enter a name.'
      : !draft.command.trim() ? 'Enter a command.'
        : frequencyProblem(draft.frequency) || (!/^\d+$/.test(draft.timeout) || timeout < 1 || timeout > 1440 ? 'Time limit: a number from 1 to 1440 minutes.' : '')
    setInvalid(problem)
    const { name, service, container, command, enabled, frequency } = draft
    if (!problem) onSave({ name: name.trim(), service, container: container.trim(), command, enabled, timeout, cron: toCron(frequency) })
  }

  return (
    <form onSubmit={submit} noValidate aria-label={draft.id ? 'Edit job' : 'New job'} className="flex flex-col gap-3 rounded-md bg-slate-50 p-3">
      <div className="flex flex-wrap items-end gap-3">
        <Labelled label="Name">
          {id => <input id={id} className={inputClass} value={draft.name} onChange={e => set({ name: e.target.value })} />}
        </Labelled>
        <Labelled label="Runs on">
          {id => (
            <select id={id} className={inputClass} value={draft.service ? `${draft.service}/${draft.container}` : ''}
              onChange={e => {
                // names can't contain a slash
                const [service, container = ''] = e.target.value.split('/')
                set({ service, container })
              }}>
              <option value="">Server (as root)</option>
              {resources.map(r => {
                const subs = (r.containers ?? []).map(c => c.name)
                // a saved sub-service stays selectable while its containers are not listed
                if (draft.service === r.id && draft.container && !subs.includes(draft.container)) subs.push(draft.container)
                return (
                  <optgroup key={r.id} label={r.name}>
                    {(r.main !== '' || (draft.service === r.id && !draft.container)) && <option value={`${r.id}/`}>{r.name} (main)</option>}
                    {subs.map(name => <option key={name} value={`${r.id}/${name}`}>{r.name} › {name}</option>)}
                  </optgroup>
                )
              })}
            </select>
          )}
        </Labelled>
      </div>
      <Labelled label="Command (run with sh)">
        {id => <textarea id={id} rows={4} spellCheck={false} autoCapitalize="none" className={`${inputClass} py-2 font-mono`} value={draft.command} onChange={e => set({ command: e.target.value })} />}
      </Labelled>
      <div className="flex flex-wrap items-end gap-3">
        <FrequencyFields minutes value={draft.frequency} onChange={frequency => set({ frequency })} />
        <Labelled label="Time limit (minutes)">
          {id => <input id={id} inputMode="numeric" className={`${inputClass} max-w-32`} value={draft.timeout} onChange={e => set({ timeout: e.target.value })} />}
        </Labelled>
      </div>
      <p className="text-xs text-amber-800">
        {draft.service
          ? 'The command runs inside the running container. After the time limit the panel stops waiting, but the process may continue in the container.'
          : 'The command runs on the server with full root access: a mistake can damage the system or destroy data.'}
      </p>
      {invalid && <p role="alert" className="text-xs text-red-700">{invalid}</p>}
      <div className="flex gap-2">
        <Button type="submit" size="md" variant="primary">Save job</Button>
        <Button size="md" variant="outline" onClick={onCancel}>Cancel</Button>
      </div>
    </form>
  )
}
