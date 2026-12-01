import { useSession } from '@/lib/auth'
import { Shell } from '@/features/terminal/shell'

export default function TerminalPage() {
  if (useSession()?.role !== 'admin') return <p className="text-sm text-slate-600">The terminal is for administrators only.</p>
  return <Shell />
}
