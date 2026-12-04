import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode, type Ref } from 'react'
import { Link, useLocation, useSearch } from 'wouter'
import { ArrowLeft, Container as ContainerIcon, FileText, Hexagon, type LucideIcon } from 'lucide-react'
import { useApp } from '@/lib/app-context'
import { defaultFile, defaultPort, emptyDraft, fromSpec, suggestName, templateOf, toSpec, validateDraft, type Draft } from '@/features/services/new-service'
import { choiceOf, choices, ServiceCatalog, type Choice } from '@/features/services/service-catalog'
import { useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { createService, inspectRepo, updateService, type EngineState, type Inspection, type ServiceDetail } from '@/features/services/api'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { RepoFile } from '@/features/services/repo-file'
import { inputClass } from '@/components/ui/field'
import { focusRing } from '@/components/ui/focus'

const linkClass = `inline-flex min-h-11 items-center gap-2 rounded text-sm md:min-h-8 ${focusRing}`

// first the catalog, then the form of the chosen entry. The choice is in the address,
// so the browser's back button returns to the catalog; what was typed is kept
export default function NewService() {
  const [, navigate] = useLocation()
  const search = useSearch()
  const choice = choices.find(c => c.id === new URLSearchParams(search).get('use'))
  // "Add service" of a project passes its name
  const [draft, setDraft] = useState<Draft>(() => ({ ...emptyDraft, project: new URLSearchParams(search).get('project') ?? '' }))
  const heading = useRef<HTMLHeadingElement>(null)
  const moved = useRef(false)

  // after a step change the focus goes to the new title
  useEffect(() => {
    if (moved.current) heading.current?.focus()
    moved.current = true
  }, [choice?.id])

  const choose = (c: Choice) => {
    // a database has no domain: drop one typed for another choice
    setDraft(d => ({ ...d, ...c.draft, ...(c.group === 'Databases' ? { domain: '' } : {}) }))
    navigate(`/services/new?use=${c.id}`)
  }

  return (
    <Page back="/services" backLabel="Services" title="New service" headingRef={heading}>
      {choice
        ? <ServiceForm key={choice.id} choice={choice} draft={draft} setDraft={setDraft} />
        : <ServiceCatalog onChoose={choose} />}
    </Page>
  )
}

export function EditService({ params }: { params: { id: string } }) {
  // read once: a refresh must not overwrite what is being typed
  const { data, error, reload } = useApi<ServiceDetail>(`/api/services/${encodeURIComponent(params.id)}`)
  return (
    <Page back={`/services/${params.id}`} backLabel={data?.name ?? 'Service'} title={data ? `Edit ${data.name}` : 'Edit service'}>
      {error ? (
        <div className="flex items-center gap-3">
          <p role="alert" className="text-xs text-red-700">{error}</p>
          <Button size="md" variant="outline" onClick={reload}>Retry</Button>
        </div>
      ) : !data ? (
        <p role="status" className="text-xs text-slate-500">Loading…</p>
      ) : <ExistingForm key={data.id} existing={data} />}
    </Page>
  )
}

function ExistingForm({ existing }: { existing: ServiceDetail }) {
  const [draft, setDraft] = useState<Draft>(() => fromSpec(existing))
  return <ServiceForm choice={choiceOf(draft)} draft={draft} setDraft={setDraft} existing={existing} />
}

function Page({ back, backLabel, title, headingRef, children }: { back: string; backLabel: string; title: string; headingRef?: Ref<HTMLHeadingElement>; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-4">
      <Link href={back} className={`${linkClass} self-start text-slate-500 hover:text-slate-900`}>
        <ArrowLeft size={14} aria-hidden="true" /> {backLabel}
      </Link>
      <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-semibold tracking-tight text-slate-900 focus:outline-none">{title}</h1>
      {children}
    </div>
  )
}

type FormProps = { choice: Choice; draft: Draft; setDraft: (update: (d: Draft) => Draft) => void; existing?: ServiceDetail }
type TextKey = 'name' | 'domain' | 'expose' | 'folder' | 'image' | 'port' | 'repo' | 'branch' | 'gitFile' | 'start' | 'before' | 'persist'

function ServiceForm({ choice, draft, setDraft, existing }: FormProps) {
  const app = useApp()
  // an existing service doesn't conflict with itself
  const resources = app.resources.filter(r => r.id !== existing?.id)
  const admin = useSession()?.role === 'admin'
  const engine = useApi<EngineState>('/api/engine', 3000).data
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState('')
  const [submitted, setSubmitted] = useState(false)
  // the name follows the source until the user types one
  const [named, setNamed] = useState(!!existing || draft.name !== '')
  const [, navigate] = useLocation()
  const form = useRef<HTMLFormElement>(null)

  // the content waiting for the warning to be accepted
  const [unlocking, setUnlocking] = useState('')
  // what the repository builds, read before the service exists
  const [inspection, setInspection] = useState<Inspection | null>(null)
  const [analysing, setAnalysing] = useState(false)
  const [analysisMessage, setAnalysisMessage] = useState('')
  const [editing, setEditing] = useState<'build' | 'start' | 'before' | null>(null)
  // another repository or branch: the analysis no longer describes the source
  useEffect(() => {
    setInspection(null)
    setAnalysisMessage('')
  }, [draft.repo, draft.branch])
  const analyse = async () => {
    setAnalysing(true)
    setInspection(null)
    setEditing(null)
    setAnalysisMessage('')
    try {
      const result = await inspectRepo(draft.repo.trim(), draft.branch.trim())
      setInspection(result)
      // every build the server reports has its own message: no guessing for the others
      const messages: Record<Inspection['build'], string> = {
        node: `Node.js project: Node.js ${result.node}.`,
        dockerfile: `Dockerfile found: ${result.file}.`,
        compose: `Compose file found: ${result.file}.`,
        '': 'No Dockerfile, Compose file or Node.js project found.',
      }
      setAnalysisMessage(messages[result.build])
    } catch (e) {
      setAnalysisMessage(e instanceof Error ? e.message : 'The repository could not be analysed.')
    } finally {
      setAnalysing(false)
    }
  }
  // the deployed file belongs to the saved source: an edit is dropped if that changes
  const sameFile = !!existing && existing.type === 'git' && draft.repo.trim() === existing.repo && draft.branch.trim() === existing.branch
    && draft.gitBuild === (existing.build || 'dockerfile') && (draft.gitFile.trim() || defaultFile(draft)) === (existing.file || 'Dockerfile')

  const effective = { ...draft, name: named ? draft.name : suggestName(draft, resources), gitContent: sameFile ? draft.gitContent : '' }
  // errors show after the first attempt, then follow the typing
  const errors = submitted ? validateDraft(effective, resources) : {}
  const set = (p: Partial<Draft>) => setDraft(d => ({ ...d, ...p }))
  const bind = (key: TextKey) => ({
    value: effective[key],
    onChange: (e: { target: { value: string } }) => {
      if (key === 'name') setNamed(e.target.value !== '')
      set({ [key]: e.target.value })
    },
  })

  const database = draft.type === 'template' && templateOf(draft)?.kind !== 'app'
  const compose = draft.type === 'docker' && draft.dockerMode === 'compose'
  const repoCompose = draft.type === 'git' && draft.gitBuild === 'compose'
  const ownCompose = compose || repoCompose
  const domain = draft.domain.trim()
  // a Compose file publishes a port only for its domain
  const askPort = (draft.type === 'git' || draft.type === 'docker') && (!ownCompose || domain !== '')
  const port = draft.type === 'template' ? templateOf(draft)?.port : draft.port || defaultPort(draft)

  // why the service can't be saved, shown next to the button
  const blocked = !admin ? 'Only administrators can create or change services.'
    : !engine ? 'Checking the software of the server…'
      : !engine.engine || !engine.proxy ? 'A container engine and a web server are required.'
        : draft.type === 'git' && !engine.git ? 'Git is required to deploy a repository.'
          : existing?.status === 'building' ? 'Wait for the running deploy to finish.'
            : ''
  const needsSoftware = admin && !!engine && (!engine.engine || !engine.proxy || (draft.type === 'git' && !engine.git))

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    setFailed('')
    if (Object.keys(validateDraft(effective, resources)).length > 0) {
      // after the errors are drawn, go to the first one
      requestAnimationFrame(() => form.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus())
      return
    }
    setBusy(true)
    const spec = toSpec(effective)
    const saved = existing ? updateService(existing.id, spec).then(() => ({ id: existing.id })) : createService(spec)
    saved.then(
      ({ id }) => {
        app.reload()
        navigate(`/services/${id}`)
      },
      (err: Error) => {
        setFailed(err.message)
        setBusy(false)
      },
    )
  }

  const count = Object.keys(errors).length

  return (
    <>
    <form ref={form} onSubmit={submit} noValidate aria-label={existing ? `Edit ${existing.name}` : `New ${choice.name}`} className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3 rounded-lg border border-slate-200 bg-white p-4">
        {choice.icon}
        <div className="min-w-0 flex-1">
          <p className="text-sm font-semibold text-slate-900">{choice.name}</p>
          <p className="text-xs text-slate-600">{choice.description}</p>
        </div>
        {existing
          ? <p className="basis-full text-xs text-slate-500">Type, template and name can't be changed. Saving deploys the service again.</p>
          : <Link href="/services/new" className={`${linkClass} font-medium text-indigo-600 underline`}>Change type</Link>}
      </div>

      {draft.type !== 'template' && (
        <Section title="Source">
          {draft.type === 'git' && (<>
            <Field label="Repository URL" error={errors.repo} hint="Private repositories need an SSH key of root on the server.">
              {p => <input {...p} {...bind('repo')} placeholder="https://github.com/owner/repo" autoCapitalize="none" />}
            </Field>
            <Field label="Branch" error={errors.branch}>{p => <input {...p} {...bind('branch')} autoCapitalize="none" />}</Field>
            <div className="flex flex-wrap items-center gap-3">
              <Button size="md" variant="outline" disabled={analysing || !draft.repo.trim() || !draft.branch.trim()} onClick={analyse}>
                {analysing ? 'Analysing…' : 'Analyse repository'}
              </Button>
              {/* announced without moving the focus */}
              <p role="status" aria-live="polite" className="text-sm text-slate-600">{analysisMessage}</p>
            </div>
            <BuildMode inspection={inspection} />
            <div className="flex flex-col divide-y divide-slate-200 rounded-md border border-slate-200 bg-white">
              {!inspection && <p className="p-3 text-sm text-slate-600">Nothing is saved until you create the service.</p>}
              {inspection?.build === 'node' && (<>
                <Detected label="Build" value={`Node.js ${draft.nodeVersion || inspection.node}`}
                  editing={editing === 'build'} onEdit={() => setEditing(editing === 'build' ? null : 'build')}>
                  <select aria-label="Node.js version" className={inputClass} value={draft.nodeVersion} onChange={e => set({ nodeVersion: e.target.value })}>
                    <option value="">Detected from the project ({inspection.node})</option>
                    <option value="26">Node.js 26</option>
                    <option value="24">Node.js 24</option>
                    <option value="22">Node.js 22</option>
                  </select>
                </Detected>
                <Detected label="Start" value={draft.start || inspection.start}
                  editing={editing === 'start'} onEdit={() => setEditing(editing === 'start' ? null : 'start')}>
                  <input aria-label="Start command" {...bind('start')} placeholder={inspection.start} autoCapitalize="none" className={inputClass} />
                </Detected>
                <Detected label="Before start" value={draft.before || inspection.before || 'nothing'}
                  editing={editing === 'before'} onEdit={() => setEditing(editing === 'before' ? null : 'before')}>
                  <input aria-label="Command before start" {...bind('before')} placeholder={inspection.before || 'none'} autoCapitalize="none" className={inputClass} />
                </Detected>
              </>)}
            </div>
            {errors.nodeVersion && <p className="text-sm text-red-700">{errors.nodeVersion}</p>}
            {errors.start && <p className="text-sm text-red-700">{errors.start}</p>}
            {errors.before && <p className="text-sm text-red-700">{errors.before}</p>}
            <Field label="Persistent folder (optional)" error={errors.persist} hint="A folder inside the container that survives deploys, such as /app/storage. Empty keeps nothing between deploys.">
              {p => <input {...p} {...bind('persist')} placeholder="/app/storage" autoCapitalize="none" />}
            </Field>
            <details className="rounded-md border border-slate-200 p-3">
              <summary className="cursor-pointer text-sm font-semibold text-slate-700">Advanced settings</summary>
              <div className="mt-3 flex flex-col gap-3">
                <Field label="Dockerfile or Compose path (optional)" error={errors.gitFile}
                  hint={`Empty looks for Dockerfile, then a Compose file.${repoCompose ? ' A Compose file runs with limited rights: no privileged mode, host network or devices. Keep data in named volumes.' : ''}`}>
                  {p => <input {...p} {...bind('gitFile')} placeholder="Dockerfile" autoCapitalize="none" />}
                </Field>
              </div>
            </details>
            {existing && sameFile && (
              <RepoFile id={existing.id} edited={draft.gitContent} saved={!!existing.content} error={errors.gitContent}
                // the first change asks for confirmation
                onEdit={content => (draft.gitContent ? set({ gitContent: content }) : setUnlocking(content))}
                onReset={() => set({ gitContent: '' })} />
            )}
          </>)}
          {draft.type === 'docker' && !compose && (
            <Field label="Image" error={errors.image} hint="From Docker Hub, or with the registry in front.">
              {p => <input {...p} {...bind('image')} placeholder="nginx:alpine" autoCapitalize="none" />}
            </Field>
          )}
          {compose && (
            <Field label="Compose file" error={errors.compose}>
              {p => <textarea {...p} rows={14} spellCheck={false} value={draft.compose} onChange={e => set({ compose: e.target.value })} className={`${p.className} py-2 font-mono`} />}
            </Field>
          )}
          {draft.type === 'static' && (
            <Field label="Folder on the server" error={errors.folder} hint="Served read-only. It must already exist.">
              {p => <input {...p} {...bind('folder')} autoCapitalize="none" />}
            </Field>
          )}
        </Section>
      )}

      {(draft.type === 'git' || draft.type === 'docker') && (
        <Section title="Environment">
          <Field label="Environment variables (optional)" error={errors.env}
            hint={ownCompose
              ? `One NAME=value per line. Saved as .env next to the Compose file${repoCompose ? ', replacing the one of the repository' : ''}: use \${NAME} or env_file in your file to pass them to a container.`
              : draft.type === 'git' ? `One NAME=value per line, passed to the app as written, without quotes.${draft.env.includes('NEXT_PUBLIC_') ? ' NEXT_PUBLIC_ variables go into the browser bundle at build time: deploy again after changing them.' : ''}`
              : 'One NAME=value per line, passed to the container as written, without quotes. Not available while the image is built.'}>
            {p => <textarea {...p} rows={6} spellCheck={false} autoCapitalize="none" value={draft.env} onChange={e => set({ env: e.target.value })} placeholder="POSTGRES_USER=app" className={`${p.className} py-2 font-mono`} />}
          </Field>
        </Section>
      )}

      <Section title="Service">
        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Name" error={errors.name} hint={existing || named ? undefined : 'Suggested from the source: change it if you like.'}>
            {p => <input {...p} {...bind('name')} disabled={!!existing} placeholder="my-service" autoCapitalize="none" />}
          </Field>
          {/* an existing service is moved from the list, without deploying */}
          {!existing && (
            <Field label="Category (optional)" hint="Create categories from the list of services.">
              {p => (
                <select {...p} value={draft.project} onChange={e => set({ project: e.target.value })}>
                  <option value="">Uncategorized</option>
                  {app.projects.map(project => <option key={project.id}>{project.name}</option>)}
                </select>
              )}
            </Field>
          )}
        </div>
      </Section>

      <Section title="Network">
        {!database && (
          <Field label={draft.type === 'static' ? 'Domain' : 'Domain (optional)'} error={errors.domain} hint={existing
            ? 'Point its DNS to this server: the web server serves it over HTTPS. If you remove it and the service has other domains, one of them becomes the main one.'
            : 'Point its DNS to this server: the web server serves it over HTTPS.'}>
            {p => <input {...p} {...bind('domain')} placeholder="app.yourdomain.com" autoCapitalize="none" />}
          </Field>
        )}
        {(ownCompose || draft.type === 'git') && domain !== '' && (
          <Field label="Service that receives the domain" error={errors.expose} hint="A name under “services:” in your file.">
            {p => <input {...p} {...bind('expose')} autoCapitalize="none" />}
          </Field>
        )}
        {askPort && (
          <Field label="Application port (optional)" error={errors.port} hint={`The port the app listens on inside the container. Empty uses ${defaultPort(draft)}.`}>
            {p => <input {...p} {...bind('port')} inputMode="numeric" placeholder={defaultPort(draft)} className={`${p.className} md:max-w-40`} />}
          </Field>
        )}
        <p className="rounded-md bg-slate-50 px-3 py-2 text-xs text-slate-700">
          {domain && !database ? <>Public address: <strong className="break-all">https://{domain.toLowerCase()}</strong></>
            : ownCompose ? 'No domain: nothing is published, unless your file publishes ports.'
              : <>Internal only. Other services reach it at <code className="break-all">rd-{existing?.id ?? (effective.name || 'name')}:{port}</code></>}
        </p>
      </Section>

      <div className="flex flex-col gap-2 border-t border-slate-200 pt-4">
        {count > 0 && <p role="alert" className="text-xs text-red-700">{count === 1 ? 'Fix the highlighted field.' : `Fix the ${count} highlighted fields.`}</p>}
        {failed && <p role="alert" className="text-xs text-red-700">The server refused the request: {failed}</p>}
        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" size="md" variant="primary" disabled={busy || blocked !== ''} aria-describedby={blocked ? 'blocked' : undefined} className="px-4">
            {busy ? 'Saving…' : existing ? 'Save and redeploy' : 'Create service'}
          </Button>
          <Link href={existing ? `/services/${existing.id}` : '/services'} className={`${linkClass} px-2 text-slate-600 hover:text-slate-900`}>Cancel</Link>
          {blocked && (
            <p id="blocked" className="text-xs text-amber-800">
              {blocked}{needsSoftware && <> <Link href="/settings/software" className={`rounded font-medium underline ${focusRing}`}>Open Server Settings</Link></>}
            </p>
          )}
        </div>
      </div>
    </form>
    {/* outside the form: its own submit must not save the service */}
    <ConfirmDialog
      open={unlocking !== ''}
      title="Edit the file of the repository?"
      description="Your version is saved on the server and replaces the file of the repository at every deploy. Later changes in the repository to this file are ignored until you go back to its version. A wrong file can stop the service, and a Compose file has full control of the server."
      confirmLabel="Edit file"
      onCancel={() => setUnlocking('')}
      onConfirm={() => {
        set({ gitContent: unlocking })
        setUnlocking('')
      }}
    />
    </>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3 rounded-lg border border-slate-200 bg-white p-4">
      <h2 id={id} className="text-sm font-semibold text-slate-900">{title}</h2>
      {children}
    </section>
  )
}

type ControlProps = { id: string; className: string; 'aria-invalid': boolean; 'aria-describedby': string | undefined }

// the three ways a repository can be built, as cards: the one found is highlighted
const buildModes: { id: 'dockerfile' | 'compose' | 'node'; label: string; icon: LucideIcon; hint: string }[] = [
  { id: 'dockerfile', label: 'Dockerfile', icon: ContainerIcon, hint: 'Builds the image from a Dockerfile in the repository.' },
  { id: 'compose', label: 'Docker Compose', icon: FileText, hint: 'Runs the services of a Compose file in the repository.' },
  { id: 'node', label: 'Node.js', icon: Hexagon, hint: 'Installs, builds and starts a project with package.json.' },
]

function BuildMode({ inspection }: { inspection: Inspection | null }) {
  const found = inspection?.build ?? ''
  const explain = (id: string) => {
    if (id === 'dockerfile') return `Found ${inspection?.file}. A Dockerfile takes precedence over the other options.`
    if (id === 'compose') return `Found ${inspection?.file}. Its services run as written, and host access is refused.`
    return `Found package.json. Node.js ${inspection?.node}: install, build, then start.`
  }
  return (
    <section aria-labelledby="build-mode-title" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 id="build-mode-title" className="text-sm font-semibold text-slate-700">How the repository is built</h3>
        {!inspection && <p className="text-xs text-slate-500">Analyse the repository to see which one it uses.</p>}
      </div>
      <ul className="grid gap-3 sm:grid-cols-3">
        {buildModes.map(mode => {
          const on = mode.id === found
          const Icon = mode.icon
          return (
            <li key={mode.id}>
              <div aria-current={on ? 'true' : undefined}
                className={`flex h-full items-start gap-3 rounded-lg border p-3 transition-colors motion-reduce:transition-none ${on
                  ? 'border-indigo-500 bg-indigo-50 ring-1 ring-indigo-500'
                  : 'border-slate-200 bg-white text-slate-500'}`}>
                <Icon size={22} aria-hidden="true" className={`mt-0.5 shrink-0 ${on ? 'text-indigo-700' : 'text-slate-400'}`} />
                <div className="min-w-0">
                  <p className={`flex flex-wrap items-center gap-2 text-sm font-semibold ${on ? 'text-slate-900' : ''}`}>
                    {mode.label}
                    {on && <span className="rounded-full bg-indigo-600 px-2 py-0.5 text-xs font-medium text-white">Detected</span>}
                  </p>
                  <p className="mt-1 text-xs text-slate-600">{on ? explain(mode.id) : mode.hint}</p>
                </div>
              </div>
            </li>
          )
        })}
      </ul>
    </section>
  )
}

// a value found by the analysis: shown as text, changed in place when it has an editor
function Detected({ label, value, editing, onEdit, children }: {
  label: string; value: string; editing?: boolean; onEdit?: () => void; children?: ReactNode
}) {
  const id = useId()
  return (
    <div className="flex flex-col gap-2 p-3">
      <div className="flex flex-wrap items-center gap-3">
        <span id={`${id}-label`} className="w-28 shrink-0 text-sm font-semibold text-slate-700">{label}</span>
        <span className="min-w-0 flex-1 break-all font-mono text-sm text-slate-900">{value}</span>
        {children && (
          <button type="button" aria-expanded={editing} aria-controls={`${id}-editor`} onClick={onEdit}
            className={`${linkClass} text-sm font-medium text-indigo-600 underline ${focusRing}`}>
            Change<span className="sr-only"> {label.toLowerCase()}</span>
          </button>
        )}
      </div>
      {children && editing && <div id={`${id}-editor`} className="flex flex-col gap-2">{children}</div>}
    </div>
  )
}

function Field({ label, error, hint, children }: { label: string; error?: string; hint?: string; children: (p: ControlProps) => ReactNode }) {
  const id = useId()
  const note = error ?? hint
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-xs font-medium text-slate-700">{label}</label>
      {/* replaced, not appended: two border colors would be decided by the stylesheet order */}
      {children({ id, className: error ? inputClass.replace('border-slate-200', 'border-red-500') : inputClass, 'aria-invalid': !!error, 'aria-describedby': note ? `${id}-note` : undefined })}
      {note && <p id={`${id}-note`} className={`text-xs ${error ? 'text-red-700' : 'text-slate-500'}`}>{note}</p>}
    </div>
  )
}
