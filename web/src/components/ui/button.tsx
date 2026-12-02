import type { ButtonHTMLAttributes } from 'react'
import { cn } from '@/lib/cn'
import { focusRing } from './focus'

type Variant = 'ghost' | 'outline' | 'primary' | 'danger'
// icon: 44px on touch, 32px from md up (WCAG 2.5.5 AAA target on mobile)
type Size = 'icon' | 'md' | 'sm'

const variants: Record<Variant, string> = {
  ghost: 'border border-transparent bg-transparent text-slate-600 hover:bg-slate-100 hover:text-slate-900 rounded-lg',
  outline: 'border border-slate-200 bg-white text-slate-600 hover:bg-slate-50 hover:text-slate-900 rounded-lg',
  primary: 'border border-indigo-600 bg-indigo-600 text-white hover:bg-indigo-500 rounded-full shadow-sm',
  // for actions that delete
  danger: 'border border-red-700 bg-red-700 text-white hover:bg-red-800 rounded-full shadow-sm',
}

const sizes: Record<Size, string> = {
  icon: 'min-h-11 min-w-11 md:min-h-8 md:min-w-8',
  md: 'min-h-11 px-3 text-sm md:min-h-8',
  sm: 'h-8 px-2.5 text-xs',
}

type Props = ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: Size }

export function Button({ variant = 'ghost', size = 'icon', className, type = 'button', ...props }: Props) {
  return (
    <button
      type={type}
      className={cn(
        'inline-flex shrink-0 items-center justify-center gap-2 transition-colors disabled:pointer-events-none disabled:opacity-50',
        variants[variant],
        sizes[size],
        focusRing,
        className,
      )}
      {...props}
    />
  )
}
