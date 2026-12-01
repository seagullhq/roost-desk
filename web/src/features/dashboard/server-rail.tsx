import type { ReactNode } from 'react'
import { Box, Cpu, Globe, HardDrive, MemoryStick } from 'lucide-react'
import type { StatsView } from './server-stats'

// right panel from xl (sticky). Below xl the modules go after the content, in the same order.
export function ServerRail({ children }: { children: ReactNode }) {
  return (
    <aside aria-label="Side panel" className="scroll-thin mt-6 space-y-6 xl:mt-0 xl:sticky xl:top-0 xl:max-h-[calc(100dvh-8rem)] xl:self-start xl:overflow-y-auto">
      {children}
    </aside>
  )
}

// server card: from xl only (below, the top strip already shows it)
export function ServerStatsSection({ stats: serverStats, running, total }: { stats: StatsView; running: number; total: number }) {
  const rows = [
    { icon: Cpu, label: 'CPU', value: serverStats.cpu.value, foot: serverStats.cpu.foot },
    { icon: MemoryStick, label: 'RAM', value: serverStats.ram.value, foot: serverStats.ram.foot },
    { icon: HardDrive, label: 'Disk', value: serverStats.disk.value, foot: serverStats.disk.foot },
    { icon: Box, label: 'Active services', value: `${running} / ${total}`, foot: 'running' },
    { icon: Globe, label: 'Time zone', value: serverStats.timezone.value, foot: serverStats.timezone.foot },
  ]
  return (
    <section aria-labelledby="server-title" className="hidden xl:block">
      <h2 id="server-title" className="mb-2 text-sm font-semibold text-slate-700">Server</h2>
      <dl className="divide-y divide-slate-200 rounded-lg border border-slate-200 bg-white">
        {rows.map(r => (
          <div key={r.label} className="flex items-start gap-3 px-3 py-2.5">
            <r.icon size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-slate-500" />
            <div className="min-w-0 flex-1">
              <dt className="text-xs text-slate-500">{r.label}</dt>
              <dd className="text-sm font-medium tabular-nums text-slate-900">{r.value}</dd>
              <p className="text-xs text-slate-500">{r.foot}</p>
            </div>
          </div>
        ))}
      </dl>
    </section>
  )
}
