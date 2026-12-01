import { useId, useState } from 'react'
import { Box, ChevronDown, Cpu, Globe, HardDrive, MemoryStick } from 'lucide-react'
import type { StatsView } from './server-stats'
import { cn } from '@/lib/cn'

type Props = { stats: StatsView; running: number; total: number; className?: string }

// compact strip below xl: one summary line, details on demand
export function ServerMetrics({ stats: serverStats, running, total, className }: Props) {
  const [open, setOpen] = useState(false)
  const detailsId = useId()
  const summary = `CPU ${serverStats.cpu.value} · RAM ${serverStats.ram.value.replace(' ', '')} · Disk ${serverStats.disk.value.replace(' ', '')} · ${running}/${total} active`

  return (
    <section aria-label="Server metrics" className={cn('mb-5 rounded-lg border border-slate-200 bg-white px-4 py-2', className)}>
      <button
        type="button"
        aria-expanded={open}
        aria-controls={detailsId}
        onClick={() => setOpen(v => !v)}
        className="flex min-h-11 w-full items-center gap-3 rounded text-left text-[13px] text-slate-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 md:min-h-8"
      >
        <span className="min-w-0 flex-1 leading-snug tabular-nums">{summary}</span>
        <ChevronDown size={16} aria-hidden="true" className={`size-4 shrink-0 text-slate-500 transition-transform motion-reduce:transition-none ${open ? 'rotate-180' : ''}`} />
      </button>
      {open && (
        <div id={detailsId} className="mt-2 grid grid-cols-2 gap-x-6 gap-y-2 border-t border-slate-200 pt-2 text-[13px] md:grid-cols-5">
          <Item icon={Cpu} label="CPU" value={serverStats.cpu.value} foot={serverStats.cpu.foot} />
          <Item icon={MemoryStick} label="RAM" value={serverStats.ram.value} foot={serverStats.ram.foot} />
          <Item icon={HardDrive} label="Disk" value={serverStats.disk.value} foot={serverStats.disk.foot} />
          <Item icon={Box} label="Active services" value={`${running} / ${total}`} foot="running" />
          <Item icon={Globe} label="Time zone" value={serverStats.timezone.value} foot={serverStats.timezone.foot} />
        </div>
      )}
    </section>
  )
}

function Item({ icon: Icon, label, value, foot }: { icon: typeof Cpu; label: string; value: string; foot: string }) {
  return (
    <div className="flex min-w-0 items-start gap-2">
      <Icon size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-slate-500" />
      <div className="min-w-0">
        <div className="text-slate-500">{label}</div>
        <div className="font-medium tabular-nums text-slate-900">{value}</div>
        <div className="text-xs text-slate-500">{foot}</div>
      </div>
    </div>
  )
}
