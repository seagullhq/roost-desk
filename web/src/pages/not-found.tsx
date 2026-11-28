import { Link } from 'wouter'

export default function NotFound() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-3 bg-slate-50 text-slate-800">
      <p className="text-sm text-slate-500">Pagina non trovata</p>
      <Link href="/" className="text-sm font-medium text-indigo-600 underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600">
        Torna alla dashboard
      </Link>
    </div>
  )
}
