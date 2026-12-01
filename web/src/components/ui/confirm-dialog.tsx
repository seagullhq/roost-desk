import { useId, type FormEvent, type ReactNode } from 'react'
import { Button } from './button'
import { Dialog } from './dialog'

type Props = {
  open: boolean
  title: string
  description: string
  confirmLabel: string
  onConfirm: () => void
  onCancel: () => void
  // extra fields, e.g. a password to confirm: Enter submits and required ones are checked
  children?: ReactNode
  // red confirm button, for actions that delete
  danger?: boolean
  // keep the dialog open with these while the request runs or after it fails
  busy?: boolean
  error?: string
}

// confirmation for actions that change the server (deploy, delete, install)
export function ConfirmDialog({ open, title, description, confirmLabel, onConfirm, onCancel, children, danger, busy, error }: Props) {
  // unique: several dialogs can be mounted in the same page
  const id = useId()
  const submit = (e: FormEvent) => {
    e.preventDefault()
    onConfirm()
  }
  return (
    <Dialog
      open={open}
      onClose={onCancel}
      aria-labelledby={`${id}-title`}
      aria-describedby={`${id}-desc`}
      // no padding here: a click on it would count as a click on the backdrop
      className="m-auto w-[min(28rem,calc(100%-2rem))] max-w-none rounded-xl border border-slate-200 bg-white p-0 text-left shadow-xl backdrop:bg-slate-900/40"
    >
      <form onSubmit={submit} className="p-5">
        <h2 id={`${id}-title`} className="text-base font-semibold text-slate-900">{title}</h2>
        <p id={`${id}-desc`} className="mt-2 text-sm text-slate-600">{description}</p>
        {/* mounted only while open: hidden required fields must not exist */}
        {open && children && <div className="mt-3 flex flex-col gap-3">{children}</div>}
        {error && <p role="alert" className="mt-3 text-xs text-red-700">{error}</p>}
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="outline" size="md" onClick={onCancel}>Cancel</Button>
          <Button type="submit" variant={danger ? 'danger' : 'primary'} size="md" disabled={busy}>{confirmLabel}</Button>
        </div>
      </form>
    </Dialog>
  )
}
