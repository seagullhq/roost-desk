import { Link } from 'wouter'
import { TriangleAlert } from 'lucide-react'
import { useApi } from '@/lib/use-api'
import type { EngineState } from './api'
import { focusRing } from '@/components/ui/focus'

// one line while something required is missing; installing happens in Server Settings
export function EngineNotice() {
  const { data } = useApi<EngineState>('/api/engine', 3000)
  if (!data || (data.engine && data.proxy)) return null

  const missing = [!data.engine && 'a container engine', !data.proxy && 'a web server'].filter(Boolean).join(' and ')
  return (
    <p className="mb-3 flex flex-wrap items-center gap-x-2 rounded-md border border-amber-300 bg-amber-50 px-3 py-1.5 text-xs text-amber-900">
      <TriangleAlert size={14} aria-hidden="true" className="shrink-0 text-amber-600" />
      {!data.supported ? 'Services run only on a Linux server.' : (
        <>
          <span>{data.installing ? 'Installation in progress.' : `Setup incomplete: ${missing} missing.`}</span>
          <Link href="/settings/software" className={`ml-auto inline-flex min-h-11 items-center rounded font-medium text-amber-900 underline md:min-h-8 ${focusRing}`}>
            Open Server Settings
          </Link>
        </>
      )}
    </p>
  )
}
