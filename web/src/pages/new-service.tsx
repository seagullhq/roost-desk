import { useId, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useLocation } from 'wouter'
import { ArrowLeft, Container, FileCode, GitBranch, LayoutTemplate } from 'lucide-react'
import { useApp } from '../lib/app-context'
import { environments } from '../lib/roost-desk-data'
import { emptyDraft, fromSpec, templates, toSpec, validateDraft, type Draft, type ServiceType } from '../lib/new-service'
import { useSession } from '../lib/auth'
import { useApi } from '../lib/monitoring'
import { createService, updateService, type EngineState, type ServiceDetail } from '../lib/services'
import { Button } from '../components/ui/button'
import { inputClass } from '../components/ui/field'
import { focusRing } from '../components/ui/focus'

const types: { id: ServiceType; label: string; description: string; icon: typeof Container }[] = [
  { id: 'git', label: 'Git repository', description: 'Build and deploy from a branch', icon: GitBranch },
  { id: 'docker', label: 'Docker', description: 'An image or a raw Compose file', icon: Container },
  { id: 'template', label: 'Template', description: 'Preconfigured applications and databases', icon: LayoutTemplate },
  { id: 'static', label: 'Static site', description: 'Files served from a folder', icon: FileCode },
]

const card = 'flex flex-col gap-3 rounded-md border border-slate-200 bg-white p-4'
const choice = 'flex cursor-pointer items-start gap-2 rounded-md border border-slate-200 p-3 has-checked:border-indigo-600 has-checked:bg-indigo-50 has-focus-visible:outline-2 has-focus-visible:outline-indigo-600'

export default function NewService() {
  return <ServiceForm />
}

export function EditService({ params }: { params: { id: string } }) {
  // read once: a refresh must not overwrite what is being typed
  const { data, error } = useApi<ServiceDetail>(`/api/services/${encodeURIComponent(params.id)}`)
  if (error) return <p role="alert" className="text-xs text-red-700">{error}</p>
  if (!data) return <p role="status" className="text-xs text-slate-500">Loading…</p>
  return <ServiceForm key={data.id} existing={data} />
}

function ServiceForm({ existing }: { existing?: ServiceDetail }) {
  const app = useApp()
  const { setEnvironment, reload } = app
  // an existing service keeps its environment and doesn't conflict with itself
  const environment = existing?.environment ?? app.environment
  const resources = app.resources.filter(r => r.id !== existing?.id)
  const locked = !!existing
  const back = existing ? `/services/${existing.id}` : '/services'
  const title = existing ? `Edit ${existing.name}` : 'New service'
  const admin = useSession()?.role === 'admin'
  const [busy, setBusy] = useState(false)
  const engine = useApi<EngineState>('/api/engine', 3000).data
  const ready = !!engine?.engine && engine.caddy
  const [failed, setFailed] = useState('')
  const [, navigate] = useLocation()
  const [draft, setDraft] = useState<Draft>(() => (existing ? fromSpec(existing) : emptyDraft))
  const [submitted, setSubmitted] = useState(false)
  // errors show after the first attempt, then follow the typing
  const errors = submitted ? validateDraft(draft, resources, environment) : {}
  const set = (p: Partial<Draft>) => setDraft(d => ({ ...d, ...p }))
  const bind = (key: 'name' | 'project' | 'domain' | 'expose' | 'folder' | 'image' | 'port' | 'repo' | 'branch') => ({
    value: draft[key],
    onChange: (e: { target: { value: string } }) => set({ [key]: e.target.value }),
  })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    if (Object.keys(validateDraft(draft, resources, environment)).length > 0) return
    setBusy(true)
    setFailed('')
    const spec = toSpec(draft, environment)
    const saved = existing ? updateService(existing.id, spec).then(() => ({ id: existing.id })) : createService(spec)
    saved.then(
      ({ id }) => {
        reload()
        navigate(`/services/${id}`)
      },
      (err: Error) => {
        setFailed(err.message)
        setBusy(false)
      },
    )
  }

  return (
    <div className="flex max-w-3xl flex-col gap-4">
      <Link href={back} className={`inline-flex items-center gap-2 self-start text-sm text-slate-500 hover:text-slate-900 ${focusRing}`}>
        <ArrowLeft size={14} aria-hidden="true" /> {existing ? existing.name : 'Services'}
      </Link>
      <h1 className="text-2xl font-semibold tracking-tight text-slate-900">{title}</h1>
      {!admin && <p role="alert" className="text-xs text-red-700">Only administrators can create or change services.</p>}

      <form onSubmit={submit} noValidate aria-label={title} className="flex flex-col gap-4">
        {existing && <p className="text-xs text-slate-600">Type, template, name and environment can't be changed. Saving deploys the service again.</p>}
        <fieldset disabled={locked} className={`${card} disabled:opacity-60`}>
          <legend className="sr-only">Service type</legend>
          <div className="grid gap-2 sm:grid-cols-2">
            {types.map(t => (
              <label key={t.id} className={choice}>
                <input type="radio" name="type" checked={draft.type === t.id} onChange={() => set({ type: t.id })} className="mt-0.5" />
                <t.icon size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-slate-500" />
                <span className="text-xs">
                  <span className="block font-semibold text-slate-900">{t.label}</span>
                  <span className="text-slate-600">{t.description}</span>
                </span>
              </label>
            ))}
          </div>
        </fieldset>

        <div className={card}>
          {draft.type === 'git' && (<>
            <Field label="Repository URL" error={errors.repo}>{p => <input {...p} {...bind('repo')} placeholder="https://github.com/owner/repo" autoCapitalize="none" />}</Field>
            <Field label="Branch" error={errors.branch}>{p => <input {...p} {...bind('branch')} autoCapitalize="none" />}</Field>
          </>)}

          {draft.type === 'docker' && (<>
            <fieldset disabled={locked} className="flex flex-wrap gap-2 disabled:opacity-60">
              <legend className="mb-1 text-xs font-medium text-slate-700">Docker source</legend>
              {([['image', 'Image'], ['compose', 'Raw Compose']] as const).map(([id, label]) => (
                <label key={id} className={`${choice} text-xs`}>
                  <input type="radio" name="docker" checked={draft.dockerMode === id} onChange={() => set({ dockerMode: id })} /> {label}
                </label>
              ))}
            </fieldset>
            {draft.dockerMode === 'image' ? (
              <Field label="Image" error={errors.image}>{p => <input {...p} {...bind('image')} placeholder="nginx:alpine" autoCapitalize="none" />}</Field>
            ) : (
              <Field label="docker-compose.yml" error={errors.compose}>
                {p => <textarea {...p} rows={14} spellCheck={false} value={draft.compose} onChange={e => set({ compose: e.target.value })} className={`${p.className} py-2 font-mono`} />}
              </Field>
            )}
            {draft.dockerMode === 'compose' && (
              <Field label="Compose service that receives the domain" error={errors.expose}>{p => <input {...p} {...bind('expose')} autoCapitalize="none" />}</Field>
            )}
          </>)}

          {draft.type === 'template' && (
            <fieldset disabled={locked} className="grid gap-2 disabled:opacity-60 sm:grid-cols-2">
              <legend className="mb-1 text-xs font-medium text-slate-700">Template</legend>
              {templates.map(t => (
                <label key={t.id} className={choice}>
                  <input type="radio" name="template" checked={draft.template === t.id} onChange={() => set({ template: t.id })} className="mt-0.5" />
                  <span className="text-xs">
                    <span className="block font-semibold text-slate-900">{t.name}</span>
                    <span className="text-slate-600">{t.description} · port {t.port}</span>
                  </span>
                </label>
              ))}
            </fieldset>
          )}

          {draft.type === 'static' && (
            <Field label="Folder on server" error={errors.folder}>{p => <input {...p} {...bind('folder')} autoCapitalize="none" />}</Field>
          )}

          {(draft.type === 'git' || draft.type === 'docker') && (
            <Field label="Application port" error={errors.port}>{p => <input {...p} {...bind('port')} inputMode="numeric" />}</Field>
          )}
        </div>

        <div className={card}>
          <Field label="Service name" error={errors.name}>{p => <input {...p} {...bind('name')} disabled={locked} placeholder="my-service" autoCapitalize="none" />}</Field>
          <Field label="Project (optional)">{p => <input {...p} {...bind('project')} placeholder="Default" />}</Field>
          <Field label={draft.type === 'static' ? 'Domain' : 'Domain (optional, empty keeps it internal)'} error={errors.domain}>
            {p => <input {...p} {...bind('domain')} placeholder="app.yourdomain.com" autoCapitalize="none" />}
          </Field>
          <Field label="Environment">
            {p => (
              <select {...p} disabled={locked} value={environment} onChange={e => setEnvironment(e.target.value as typeof environment)}>
                {environments.map(env => <option key={env}>{env}</option>)}
              </select>
            )}
          </Field>
        </div>

        {Object.keys(errors).length > 0 && <p role="alert" className="text-xs text-red-700">Fix the highlighted fields.</p>}
        {failed && <p role="alert" className="text-xs text-red-700">{failed}</p>}
        <Button type="submit" size="md" variant="primary" disabled={busy || !admin || !ready} className="self-start px-4">{existing ? 'Save and redeploy' : 'Create service'}</Button>
      </form>
    </div>
  )
}

type ControlProps = { id: string; className: string; 'aria-invalid': boolean; 'aria-describedby': string | undefined }

function Field({ label, error, children }: { label: string; error?: string; children: (p: ControlProps) => ReactNode }) {
  const id = useId()
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-xs font-medium text-slate-700">{label}</label>
      {children({ id, className: `${inputClass} ${error ? 'border-red-400' : ''}`, 'aria-invalid': !!error, 'aria-describedby': error ? `${id}-error` : undefined })}
      {error && <p id={`${id}-error`} className="text-xs text-red-700">{error}</p>}
    </div>
  )
}
