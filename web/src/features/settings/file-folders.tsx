import { useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { useApi } from '@/lib/use-api'
import { Button } from '@/components/ui/button'
import { Card, Status, type Message } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { TextField } from '@/components/ui/field'
import { addFolder, removeFolder, type Folder } from '@/features/files/files'
import { useAction } from '@/features/files/use-action'

type Open = { add: true } | { remove: Folder } | null

export function FileFolders() {
  const { data, error, reload } = useApi<Folder[]>('/api/files/roots')
  const [open, setOpen] = useState<Open>(null)
  const [name, setName] = useState('')
  const [path, setPath] = useState('')
  const [password, setPassword] = useState('')
  const [message, setMessage] = useState<Message>(null)
  const action = useAction()

  const show = (next: Open) => { action.reset(); setMessage(null); setName(''); setPath(''); setPassword(''); setOpen(next) }
  const done = (text: string) => () => { setOpen(null); setPassword(''); setMessage({ ok: true, text }); reload() }
  const removing = open && 'remove' in open ? open.remove : null
  const confirmation = <TextField label="Your password" type="password" value={password} onChange={e => setPassword(e.target.value)} autoComplete="current-password" hint="To confirm it is you." />

  return (
    <Card title="File browser folders" description="Every user can read and change the files of these folders, as root."
      actions={<Button size="md" variant="outline" onClick={() => show({ add: true })}><Plus size={14} aria-hidden="true" /> Add folder</Button>}>
      <Status message={message} />
      {error ? <p role="alert" className="text-xs text-red-700">{error}</p>
        : !data ? <p role="status" className="text-xs text-slate-500">Loading…</p>
        : (
          <ul className="divide-y divide-slate-100 text-sm">
            {data.map(f => (
              <li key={f.path} className="flex items-center gap-3 py-2">
                <div className="min-w-0 flex-1">
                  <p className="font-medium text-slate-900">{f.name}</p>
                  <p className="break-all text-xs text-slate-600">{f.path}</p>
                </div>
                {f.fixed ? <span className="shrink-0 text-xs text-slate-500">From ROOST_ROOTS</span>
                  : <Button aria-label={`Remove ${f.name}`} title="Remove" className="hover:text-red-700" onClick={() => show({ remove: f })}><Trash2 size={14} aria-hidden="true" /></Button>}
              </li>
            ))}
          </ul>
        )}
      <ConfirmDialog open={open !== null && 'add' in open} title="Add folder" description="Every user of the panel will be able to read, change and delete its files." confirmLabel="Add folder"
        busy={action.busy} error={action.error} onCancel={() => show(null)}
        onConfirm={() => action.run(addFolder(name, path, password), done(`${name} added.`))}>
        <TextField label="Name" value={name} onChange={e => setName(e.target.value)} maxLength={60} autoComplete="off" />
        <TextField label="Path on the server" value={path} onChange={e => setPath(e.target.value)} placeholder="/home/user/site" autoComplete="off" autoCapitalize="none" hint="System folders and the data of the panel are refused." />
        {confirmation}
      </ConfirmDialog>
      <ConfirmDialog open={removing !== null} title={`Remove ${removing?.name}?`} description="The folder leaves the file browser. Nothing changes on the server." confirmLabel="Remove folder"
        busy={action.busy} error={action.error} onCancel={() => show(null)}
        onConfirm={() => action.run(removeFolder(removing!.path, password), done(`${removing!.name} removed.`))}>
        {confirmation}
      </ConfirmDialog>
    </Card>
  )
}
