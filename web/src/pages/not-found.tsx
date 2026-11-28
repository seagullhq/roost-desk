import { Link } from 'wouter'

export default function NotFound() {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-20">
      <p className="text-sm text-slate-500">Page not found</p>
      <Link href="/" className="text-sm font-medium text-indigo-600 underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600">
        Back to dashboard
      </Link>
    </div>
  )
}
