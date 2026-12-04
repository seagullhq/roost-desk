import { useId, type ReactNode } from 'react'

export type Message = { ok: boolean; text: string } | null

type Props = { title: string; description?: string; actions?: ReactNode; children: ReactNode }

// a titled panel: the title names the region for screen readers
export function Card({ title, description, actions, children }: Props) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="flex min-w-0 flex-col gap-4 rounded-2xl border border-slate-200 bg-white shadow-sm p-4 md:p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          {/* focusable: focus comes back here when the control that had it disappears */}
          <h2 id={id} tabIndex={-1} className="rounded text-base font-semibold text-slate-900 focus:outline-none">{title}</h2>
          {description && <p className="mt-0.5 text-xs text-slate-600">{description}</p>}
        </div>
        {actions}
      </div>
      {children}
    </section>
  )
}

// always mounted, so screen readers announce each new text
export function Status({ message }: { message: Message }) {
  return (
    <p role="status" className={`text-xs empty:hidden ${message?.ok ? 'text-green-700' : 'text-red-700'}`}>{message?.text}</p>
  )
}
