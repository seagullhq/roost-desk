import { useState } from 'react'
import { useSession } from '../../lib/auth'
import { useApi } from '../../lib/monitoring'
import { installEngine, type EngineState } from '../../lib/services'
import { Button } from '../ui/button'
import { ConfirmDialog } from '../ui/confirm-dialog'

const names = { docker: 'Docker', podman: 'Podman', caddy: 'Caddy' }

// hidden while an engine and Caddy are ready; otherwise explains what is missing
export function EngineCard() {
  const admin = useSession()?.role === 'admin'
  const { data, error, reload } = useApi<EngineState>('/api/engine', 3000)
  const [choice, setChoice] = useState<keyof typeof names | null>(null)
  const [failed, setFailed] = useState('')

  if (error) return <p role="alert" className="mb-3 text-xs text-red-700">Container engine status unavailable: {error}</p>
  if (!data || (data.engine && data.caddy)) return null

  const install = () => {
    const engine = choice!
    setChoice(null)
    setFailed('')
    installEngine(engine).then(reload, (e: Error) => setFailed(e.message))
  }

  return (
    <section aria-label="Container engine" className="mb-3 flex flex-col gap-2 rounded-md border border-amber-300 bg-amber-50 p-3 text-xs text-amber-900">
      {!data.supported ? (
        <p>Services run only on a Linux server: nothing can be created on this system.</p>
      ) : data.installing ? (
        <p role="status">Installing… this can take a few minutes.</p>
      ) : (
        <>
          {!data.engine && <p>No container engine is ready: Docker or Podman with Compose is required.</p>}
          {!data.caddy && <p>Caddy is not installed. It is mandatory: install it to create and deploy services.</p>}
          {!data.engine && !data.caddy && <p>Caddy is installed together with the engine.</p>}
          {admin ? (
            <div className="flex flex-wrap gap-2">
              {!data.engine && (<>
                <Button size="md" variant="primary" onClick={() => setChoice('docker')}>Install Docker</Button>
                <Button size="md" variant="outline" onClick={() => setChoice('podman')}>Install Podman</Button>
              </>)}
              {!data.caddy && <Button size="md" variant="primary" onClick={() => setChoice('caddy')}>Install Caddy</Button>}
            </div>
          ) : <p>Ask an administrator to install it.</p>}
        </>
      )}
      {(failed || data.error) && <p role="alert" className="text-red-700">{failed || data.error}</p>}
      {data.log && <pre tabIndex={0} className="scroll-thin max-h-48 overflow-auto rounded bg-white p-2 text-slate-900">{data.log}</pre>}
      <ConfirmDialog
        open={choice !== null}
        title={`Install ${choice ? names[choice] : ''}?`}
        description={`Packages are installed on the server with apt, as root, and their services are enabled.${choice !== 'caddy' && !data.caddy ? ' Caddy is installed too.' : ''}`}
        confirmLabel="Install"
        onConfirm={install}
        onCancel={() => setChoice(null)}
      />
    </section>
  )
}
