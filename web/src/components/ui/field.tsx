import { useId, type InputHTMLAttributes } from 'react'
import { focusRing } from './focus'

export const inputClass = `min-h-11 w-full min-w-0 rounded-md border border-slate-200 bg-white px-2 text-base md:min-h-8 md:text-xs ${focusRing}`

type Props = InputHTMLAttributes<HTMLInputElement> & { label: string; hint?: string }

export function TextField({ label, hint, ...props }: Props) {
  const id = useId()
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-xs font-medium text-slate-700">{label}</label>
      <input id={id} required aria-describedby={hint ? `${id}-hint` : undefined} className={inputClass} {...props} />
      {hint && <p id={`${id}-hint`} className="text-xs text-slate-500">{hint}</p>}
    </div>
  )
}
