import { useState } from 'react'
import type { Project, Resource } from '@/types/resource'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { inputClass, TextField } from '@/components/ui/field'
import { createProject, deleteProject, moveService, renameProject } from './api'

// the change being asked about; null: no dialog
export type ProjectChange =
  | { kind: 'create' }
  | { kind: 'rename'; project: Project }
  | { kind: 'delete'; project: Project; services: number }
  | { kind: 'move'; service: Resource }

type Props = { change: ProjectChange; projects: Project[]; onClose: () => void; onDone: (message: string) => void }

// mounted for one change at a time: its fields start fresh. On failure it stays open
export function ProjectDialog({ change, projects, onClose, onDone }: Props) {
  const [name, setName] = useState(change.kind === 'rename' ? change.project.name : '')
  const [target, setTarget] = useState(change.kind === 'move' ? change.service.projectId ?? 0 : 0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const view = {
    create: {
      title: 'New category', description: 'A folder to group services.', confirm: 'Create category',
      run: () => createProject(name), done: `Category ${name.trim()} created.`,
    },
    rename: {
      title: `Rename ${change.kind === 'rename' ? change.project.name : ''}`, description: 'Services are not changed or deployed again.', confirm: 'Rename',
      run: () => renameProject((change as { project: Project }).project.id, name), done: `Category renamed to ${name.trim()}.`,
    },
    delete: {
      title: `Delete ${change.kind === 'delete' ? change.project.name : ''}?`,
      description: change.kind === 'delete' && change.services > 0
        ? `${change.services === 1 ? 'Its service moves' : `Its ${change.services} services move`} to Uncategorized. Nothing is stopped or deleted.`
        : 'The category is empty.',
      confirm: 'Delete category',
      run: () => deleteProject((change as { project: Project }).project.id), done: 'Category deleted.',
    },
    move: {
      title: `Move ${change.kind === 'move' ? change.service.name : ''}`, description: 'Only the folder changes: the service keeps running as it is.', confirm: 'Move',
      run: () => moveService((change as { service: Resource }).service.id, target),
      done: `Moved to ${projects.find(p => p.id === target)?.name ?? 'Uncategorized'}.`,
    },
  }[change.kind]

  return (
    <ConfirmDialog open title={view.title} description={view.description} confirmLabel={view.confirm}
      danger={change.kind === 'delete'} busy={busy} error={error} onCancel={onClose}
      onConfirm={() => {
        setBusy(true)
        setError('')
        view.run().then(() => onDone(view.done), (e: Error) => { setError(e.message); setBusy(false) })
      }}>
      {change.kind === 'create' || change.kind === 'rename' ? (
        <TextField label="Category name" value={name} onChange={e => setName(e.target.value)} maxLength={60} autoComplete="off" />
      ) : change.kind === 'move' ? (
        <label className="flex flex-col gap-1 text-xs font-medium text-slate-700">
          Category
          <select value={target} onChange={e => setTarget(Number(e.target.value))} className={inputClass}>
            <option value={0}>Uncategorized</option>
            {projects.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        </label>
      ) : null}
    </ConfirmDialog>
  )
}
