import { Card } from '@/components/ui/card'
import { useSession } from '@/lib/auth'
import { useEffect, useState, type ReactNode } from 'react'
import { Circle, CircleCheck } from 'lucide-react'
import { useApi } from '@/lib/use-api'
import { switchWebServer, type EngineState } from './api'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { useInstaller, type InstallTarget } from './engine-card'
import { Badge, type Tone } from '@/components/ui/badge'
import { BrandIcon, type Brand } from '@/components/ui/brand-icon'
import { Button } from '@/components/ui/button'

type Software = { name: string; installed: boolean; version: string; compose: string; service: string }

function state(s: Software): { text: string; tone: Tone } {
  if (!s.installed) return { text: 'Not installed', tone: 'neutral' }
  if (s.service === 'failed') return { text: 'Failed', tone: 'danger' }
  // Podman has no daemon, so a stopped unit doesn't stop it
  if (s.service && s.service !== 'active' && s.name !== 'Podman') return { text: `Service ${s.service}`, tone: 'warning' }
  return { text: 'Installed', tone: 'success' }
}

const productName = (id: string) => id.charAt(0).toUpperCase() + id.slice(1)
const isEngine = (s: Software) => s.name === 'Docker' || s.name === 'Podman'
const isProxy = (s: Software) => ['Caddy', 'nginx', 'Apache', 'Traefik'].includes(s.name)
const listClass = 'divide-y divide-slate-100 rounded-md border border-slate-200'

export function SoftwareCard() {
  const admin = useSession()?.role === 'admin'
  const { data, error, reload } = useApi<Software[]>('/api/software', 10_000)
  const engine = useApi<EngineState>('/api/engine', 3000)
  const server = engine.data
  const { choose, failed, dialog } = useInstaller(engine.reload)
  const installing = server?.installing
  useEffect(() => { if (installing === false) reload() }, [installing, reload])
  const canInstall = admin && server?.supported && !server.installing
  // the web server waiting for confirmation, and the switch that was requested
  const [target, setTarget] = useState('')
  const [switching, setSwitching] = useState({ name: '', error: '' })
  const pending = switching.name !== '' && server?.proxy !== switching.name.toLowerCase()
  const confirmSwitch = () => {
    const name = target
    setTarget('')
    setSwitching({ name, error: '' })
    switchWebServer(name.toLowerCase()).then(engine.reload, (e: Error) => setSwitching({ name: '', error: e.message }))
  }
  // required: one container engine and a web server. Git only serves services from a repository
  const ready = server ? Number(!!server.engine) + Number(!!server.proxy) : null

  const row = (s: Software, required: boolean) => {
    // one engine only: with one ready, the other is not offered. Web servers can be
    // installed together: one of them is in use
    const unneeded = !s.installed && isEngine(s) && !!server?.engine
    const active = isProxy(s) && server?.proxy === s.name.toLowerCase()
    // another one of its group is ready: not required anymore
    const spare = !s.installed && isProxy(s) && !!server?.proxy
    const missing = required && !s.installed && !unneeded && !spare
    const Icon = s.installed ? CircleCheck : Circle
    return (
      <li key={s.name} className="grid grid-cols-[1fr_auto] items-center gap-x-3 gap-y-1 px-3 py-3 md:grid-cols-[9rem_8rem_1fr_auto]">
        <span className="flex items-center gap-2 text-sm font-semibold text-slate-900">
          {/* shape and the badge text carry the state, not the color alone */}
          <Icon size={16} aria-hidden="true" className={`shrink-0 ${s.installed ? 'text-green-600' : missing ? 'text-amber-600' : 'text-slate-400'} ${unneeded ? 'invisible' : ''}`} />
          <BrandIcon brand={s.name.toLowerCase() as Brand} />{s.name}
        </span>
        <span className="justify-self-end md:justify-self-start"><Badge tone={missing ? 'warning' : state(s).tone}>{state(s).text}</Badge></span>
        <span className="col-span-2 min-w-0 break-words text-xs text-slate-600 md:col-span-1">
          {unneeded ? `Not needed: ${productName(server!.engine)} is in use` : s.version}
          {s.installed && isProxy(s) && <span className="block">{active ? 'In use for the domains' : 'Not in use'}</span>}
          {s.installed && isEngine(s) && <span className="block">Compose: {s.compose || 'not available'}</span>}
          {s.service && <span className="block text-slate-500">{s.name === 'Podman' ? 'Restart at boot' : 'Service'}: {s.service}</span>}
        </span>
        <span className="col-span-2 justify-self-start empty:hidden md:col-span-1 md:justify-self-end">
          {!unneeded && !s.installed && canInstall && (
            <Button size="md" variant={missing ? 'primary' : 'outline'} aria-label={`Install ${s.name}`} onClick={() => choose(s.name.toLowerCase() as InstallTarget)}>Install</Button>
          )}
          {s.installed && isProxy(s) && !active && canInstall && (
            <Button size="md" variant="outline" disabled={pending} aria-label={`Use ${s.name}`} onClick={() => setTarget(s.name)}>Use this</Button>
          )}
        </span>
      </li>
    )
  }

  // why there are no install buttons, instead of letting them just vanish
  const reason = server && !server.supported ? 'Software is managed only on a Linux server.'
    : !admin ? 'Ask an administrator to install what is missing.' : ''

  return (
    <Card title="Installed software" description="One container engine and one web server are required. Each is installed only when you choose it. Several web servers can be installed, and one is used at a time."
      actions={<Button size="md" variant="outline" onClick={() => { reload(); engine.reload() }}>Refresh</Button>}>
      {reason && <p className="text-xs text-slate-600">{reason}</p>}
      <p role="status" className="text-xs text-slate-600 empty:hidden">{server?.installing ? 'Installing… this can take a few minutes.' : ''}</p>
      {(failed || engine.error || server?.error) && <p role="alert" className="text-xs text-red-700">{failed || engine.error || server?.error}</p>}
      {pending && <p role="status" className="text-xs text-slate-600">Switching to {switching.name}… the result appears in the notifications.</p>}
      {switching.error && <p role="alert" className="text-xs text-red-700">{switching.error}</p>}
      {error ? (
        <p role="alert" className="text-xs text-red-700">{error}</p>
      ) : !data ? (
        <p role="status" className="text-xs text-slate-500">Loading…</p>
      ) : (
        <>
          <Group title={ready === null ? 'Required' : `Required · ${ready} of 2 ready`}>
            <p className="text-xs text-slate-600">{server?.engine ? 'Container engine' : 'Container engine: choose one'}</p>
            <ul aria-label="Container engine" className={listClass}>{data.filter(isEngine).map(s => row(s, true))}</ul>
            <p className="text-xs text-slate-600">{server?.proxy ? 'Web server' : 'Web server: choose one'}</p>
            <ul aria-label="Web server" className={listClass}>{data.filter(isProxy).map(s => row(s, true))}</ul>
          </Group>
          <Group title="Optional">
            <ul className={listClass}>{data.filter(s => !isEngine(s) && !isProxy(s)).map(s => row(s, false))}</ul>
          </Group>
        </>
      )}
      {server?.log && <pre tabIndex={0} role="region" aria-label="Installation log" className="scroll-thin max-h-48 overflow-auto whitespace-pre-wrap break-words rounded bg-slate-50 p-2 text-xs text-slate-900">{server.log}</pre>}
      {dialog}
      <ConfirmDialog
        open={target !== ''}
        title={`Switch to ${target}?`}
        description={`The other web servers are stopped and disabled, and ${target} takes the domains of the services. Sites you configured yourself in the other web server stop answering. The domains are unreachable for a moment, and stay on HTTP until they have a certificate.`}
        confirmLabel="Switch"
        onCancel={() => setTarget('')}
        onConfirm={confirmSwitch}
      />
    </Card>
  )
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-xs font-semibold text-slate-900">{title}</h3>
      {children}
    </div>
  )
}
