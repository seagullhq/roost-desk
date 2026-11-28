import type { HTMLAttributes } from 'react'
import { cn } from '../../lib/cn'

type Props = HTMLAttributes<HTMLElement> & {
  // visibile solo con puntatore fine (desktop): su touch la scorciatoia non serve
  fineOnly?: boolean
}

export function Kbd({ fineOnly = false, className, ...props }: Props) {
  return (
    <kbd
      className={cn(
        'pointer-events-none h-5 min-w-5 items-center justify-center gap-1 rounded-sm border border-slate-200 bg-slate-100 px-1 font-sans text-xs font-medium text-slate-600 select-none',
        fineOnly ? 'hidden pointer-fine:inline-flex' : 'inline-flex',
        className,
      )}
      {...props}
    />
  )
}
