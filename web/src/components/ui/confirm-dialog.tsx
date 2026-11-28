import { Button } from './button'
import { Dialog } from './dialog'

type Props = {
  open: boolean
  title: string
  description: string
  confirmLabel: string
  onConfirm: () => void
  onCancel: () => void
}

// confirmation for actions that change the server (deploy, rollback)
export function ConfirmDialog({ open, title, description, confirmLabel, onConfirm, onCancel }: Props) {
  return (
    <Dialog
      open={open}
      onClose={onCancel}
      aria-labelledby="confirm-title"
      aria-describedby="confirm-desc"
      className="m-auto w-[min(28rem,calc(100%-2rem))] max-w-none rounded-xl border border-slate-200 bg-white p-5 text-left shadow-xl backdrop:bg-slate-900/40"
    >
      <h2 id="confirm-title" className="text-base font-semibold text-slate-900">{title}</h2>
      <p id="confirm-desc" className="mt-2 text-sm text-slate-600">{description}</p>
      <div className="mt-5 flex justify-end gap-2">
        <Button variant="outline" size="md" onClick={onCancel}>Cancel</Button>
        <Button variant="primary" size="md" onClick={onConfirm} autoFocus>{confirmLabel}</Button>
      </div>
    </Dialog>
  )
}
