import { useEffect, useRef, type DialogHTMLAttributes } from 'react'

type Props = Omit<DialogHTMLAttributes<HTMLDialogElement>, 'open'> & {
  open: boolean
  onClose: () => void
  // closes on backdrop click
  backdropClose?: boolean
}

// native <dialog>: showModal handles focus, inert backdrop, Esc (cancel event) and focus return
export function Dialog({ open, onClose, backdropClose = true, children, ...props }: Props) {
  const ref = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (open && !d.open) d.showModal()
    if (!open && d.open) d.close()
  }, [open])

  return (
    <dialog
      ref={ref}
      onClose={onClose}
      onClick={e => { if (backdropClose && e.target === e.currentTarget) onClose() }}
      {...props}
    >
      {children}
    </dialog>
  )
}
