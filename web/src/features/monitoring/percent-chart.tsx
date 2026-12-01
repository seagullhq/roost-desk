import { useState, type PointerEvent } from 'react'
import type { Sample } from './monitoring'
import { focusRing } from '@/components/ui/focus'

const WINDOW_MS = 3600 * 1000
const time = (iso: string) => new Date(iso).toLocaleTimeString()

type Props = { title: string; samples: Sample[]; metric: 'cpu' | 'ram'; interval: number }

// single series over the last hour on a fixed 0-100% scale; gaps stay gaps
export function PercentChart({ title, samples, metric, interval }: Props) {
  const [hover, setHover] = useState<number | null>(null)
  const last = samples.at(-1)
  const end = last ? Date.parse(last.time) : 0
  const x = (s: Sample) => 100 - ((end - Date.parse(s.time)) / WINDOW_MS) * 100
  const y = (s: Sample) => 100 - Math.min(100, Math.max(0, s[metric]))

  const path = samples.map((s, i) => {
    const gap = i === 0 || Date.parse(s.time) - Date.parse(samples[i - 1].time) > interval * 2500
    // a zero-length segment makes an isolated sample visible
    return `${gap ? 'M' : 'L'}${x(s)} ${y(s)}${gap ? 'h0' : ''}`
  }).join(' ')

  const point = hover === null ? last : samples[Math.min(hover, samples.length - 1)]

  const move = (e: PointerEvent<HTMLDivElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    const at = ((e.clientX - box.left) / box.width) * 100
    let nearest = 0
    samples.forEach((s, i) => { if (Math.abs(x(s) - at) < Math.abs(x(samples[nearest]) - at)) nearest = i })
    setHover(nearest)
  }

  const step = (delta: number) => setHover(h => Math.min(samples.length - 1, Math.max(0, (h ?? samples.length - 1) + delta)))

  return (
    <figure className="flex min-w-0 flex-col gap-2 rounded-md border border-slate-200 bg-white p-4">
      <figcaption className="flex flex-wrap items-baseline justify-between gap-2">
        <span className="text-sm font-semibold text-slate-900">{title}</span>
        <span className="text-xs tabular-nums text-slate-600">
          {point ? `${point[metric].toFixed(1)}% · ${time(point.time)}` : 'No data yet'}
        </span>
      </figcaption>
      <div className="flex gap-2">
        <div aria-hidden="true" className="flex h-32 flex-col justify-between text-right text-[10px] leading-none tabular-nums text-slate-500">
          <span>100%</span><span>50%</span><span>0%</span>
        </div>
        <div
          role="img"
          tabIndex={0}
          aria-label={`${title}, last hour. Use the left and right arrow keys to read the values.`}
          onPointerMove={samples.length ? move : undefined}
          onPointerLeave={() => setHover(null)}
          onBlur={() => setHover(null)}
          onKeyDown={e => {
            if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
            e.preventDefault()
            step(e.key === 'ArrowLeft' ? -1 : 1)
          }}
          className={`relative h-32 min-w-0 flex-1 touch-pan-y ${focusRing}`}
        >
          <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true" className="size-full overflow-visible">
            {[0, 50, 100].map(v => <line key={v} x1="0" x2="100" y1={v} y2={v} className="stroke-slate-200" strokeWidth="1" vectorEffect="non-scaling-stroke" />)}
            {hover !== null && point && <line x1={x(point)} x2={x(point)} y1="0" y2="100" className="stroke-slate-400" strokeWidth="1" vectorEffect="non-scaling-stroke" />}
            <path d={path} fill="none" stroke="#2a78d6" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
          </svg>
          {point && (
            <span aria-hidden="true" className="absolute size-2 -translate-1/2 rounded-full bg-[#2a78d6] ring-2 ring-white" style={{ left: `${x(point)}%`, top: `${y(point)}%` }} />
          )}
        </div>
      </div>
      <div aria-hidden="true" className="flex justify-between pl-9 text-[10px] text-slate-500">
        <span>60 min ago</span><span>latest</span>
      </div>
      <p className="sr-only" aria-live="polite">{hover !== null && point ? `${point[metric].toFixed(1)}% at ${time(point.time)}` : ''}</p>
    </figure>
  )
}
