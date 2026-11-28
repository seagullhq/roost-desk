import { useEffect, useId, useRef, useState } from 'react'
import { Link } from 'wouter'
import { LogOut, UserRound } from 'lucide-react'
import { logout, type User } from '@/lib/auth'
import { Button } from '@/components/ui/button'
import { focusRing } from '@/components/ui/focus'

const itemClass = `flex min-h-11 w-full items-center gap-2 rounded px-2 text-left text-xs text-slate-700 hover:bg-slate-100 md:min-h-8 ${focusRing}`

// profile button with a small disclosure panel: closes on outside click, Escape or navigation
export function UserMenu({ user }: { user: User }) {
  const [open, setOpen] = useState(false)
  const panelId = useId()
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const outside = (e: Event) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false)
    }
    const escape = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpen(false)
      root.current?.querySelector('button')?.focus()
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])

  return (
    <div ref={root} className="relative">
      <Button onClick={() => setOpen(v => !v)} aria-expanded={open} aria-controls={panelId} aria-label={`Profile of ${user.name}`} title={user.name}>
        <span aria-hidden="true" className="flex size-7 items-center justify-center rounded-full bg-indigo-100 text-xs font-semibold text-indigo-700 uppercase">
          {user.name.charAt(0)}
        </span>
      </Button>
      {open && (
        <div id={panelId} className="absolute top-full right-0 z-50 mt-1 w-52 rounded-md border border-slate-200 bg-white p-1 shadow-lg">
          <div className="border-b border-slate-100 px-2 py-1.5">
            <p className="truncate text-sm font-medium text-slate-900">{user.name}</p>
            <p className="text-xs text-slate-500">{user.role === 'admin' ? 'Administrator' : 'User'}</p>
          </div>
          <Link href="/profile" onClick={() => setOpen(false)} className={`mt-1 ${itemClass}`}>
            <UserRound size={14} aria-hidden="true" /> My profile
          </Link>
          <button type="button" onClick={() => { logout() }} className={itemClass}>
            <LogOut size={14} aria-hidden="true" /> Log out
          </button>
        </div>
      )}
    </div>
  )
}
