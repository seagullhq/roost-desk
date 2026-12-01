import { useState, type ReactNode } from 'react'
import { useSession } from '@/lib/auth'
import { useApi } from '@/lib/use-api'
import { installEngine, type EngineState } from './api'
import { BrandIcon } from '@/components/ui/brand-icon'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'

const names = { docker: 'Docker', podman: 'Podman', caddy: 'Caddy', nginx: 'nginx', apache: 'Apache', traefik: 'Traefik', postfix: 'Postfix', ufw: 'UFW', git: 'Git' }

export type InstallTarget = keyof typeof names

// confirmation and request of an installation, shared by this card and the software list
export function useInstaller(onStarted: () => void) {
  const [choice, choose] = useState<InstallTarget | null>(null)
  const [failed, setFailed] = useState('')

  const install = () => {
    const target = choice!
    choose(null)
    setFailed('')
    installEngine(target).then(onStarted, (e: Error) => setFailed(e.message))
  }

  const dialog = (
    <ConfirmDialog
      open={choice !== null}
      title={`Install ${choice ? names[choice] : ''}?`}
      description={`${choice === 'docker' ? 'Only Docker is installed, not Podman. ' : choice === 'podman' ? 'Only Podman is installed, not Docker. ' : ''}Packages are installed on the server with apt, as root${choice === 'git' ? '' : choice === 'ufw' ? '. The firewall stays disabled until you enable it from the Firewall page' : ', and their services are enabled'}.`}
      confirmLabel="Install"
      onConfirm={install}
      onCancel={() => choose(null)}
    />
  )
  return { choose, failed, dialog }
}

// hidden while an engine, a web server and Git are ready; otherwise explains what is missing
export function EngineCard({ ready = null }: { ready?: ReactNode }) {
  const admin = useSession()?.role === 'admin'
  const { data, error, reload } = useApi<EngineState>('/api/engine', 3000)
  const { choose, failed, dialog } = useInstaller(reload)

  if (error) return <p role="alert" className="mb-3 text-xs text-red-700">Container engine status unavailable: {error}</p>
  if (!data) return null
  if (data.engine && data.proxy && data.git) return ready

  return (
    <section aria-label="Container engine" className="mb-3 flex flex-col gap-2 rounded-md border border-amber-300 bg-amber-50 p-3 text-xs text-amber-900">
      {!data.supported ? (
        <p>Services run only on a Linux server: nothing can be created on this system.</p>
      ) : data.installing ? (
        <p role="status">Installing… this can take a few minutes.</p>
      ) : (
        <>
          {!data.engine && (
            <fieldset className="flex flex-col gap-2">
              <legend className="mb-1 font-semibold">1. Container engine: choose only one</legend>
              <p>Docker <strong>or</strong> Podman, with Compose. Installing one means the other is not installed.</p>
              {admin && (
                <div className="flex flex-wrap items-center gap-2">
                  <Button size="md" variant="outline" onClick={() => choose('docker')}><BrandIcon brand="docker" />Install Docker</Button>
                  <span className="font-semibold uppercase">or</span>
                  <Button size="md" variant="outline" onClick={() => choose('podman')}><BrandIcon brand="podman" />Install Podman</Button>
                </div>
              )}
            </fieldset>
          )}
          {!data.proxy && (
            <fieldset className="flex flex-col gap-2">
              <legend className="mb-1 font-semibold">{data.engine ? '' : '2. '}Web server: choose only one</legend>
              <p>Caddy, nginx, Apache <strong>or</strong> Traefik routes the domains. Caddy and Traefik handle HTTPS by themselves; nginx and Apache use certbot.</p>
              {admin && (
                <div className="flex flex-wrap items-center gap-2">
                  {(['caddy', 'traefik', 'nginx', 'apache'] as const).map(w => (
                    <Button key={w} size="md" variant="outline" onClick={() => choose(w)}><BrandIcon brand={w} />Install {names[w]}</Button>
                  ))}
                </div>
              )}
            </fieldset>
          )}
          {!data.git && (
            <fieldset className="flex flex-col gap-2">
              <legend className="mb-1 font-semibold">{!data.engine && !data.proxy ? '3. ' : ''}Git</legend>
              <p>Git is not installed. It is needed for services from a repository.</p>
              {admin && (
                <div className="flex">
                  <Button size="md" variant="outline" onClick={() => choose('git')}><BrandIcon brand="git" />Install Git</Button>
                </div>
              )}
            </fieldset>
          )}
          {!admin && <p>Ask an administrator to install it.</p>}
        </>
      )}
      {(failed || data.error) && <p role="alert" className="text-red-700">{failed || data.error}</p>}
      {data.log && <pre tabIndex={0} className="scroll-thin max-h-48 overflow-auto whitespace-pre-wrap break-words rounded bg-white p-2 text-slate-900">{data.log}</pre>}
      {dialog}
    </section>
  )
}
