import { useId, type ReactNode } from 'react'
import { inputClass } from '@/components/ui/field'
import { toCron, weekdays, type Frequency } from './frequency'

// the controls that choose when something runs; minutes offers the shortest intervals
export function FrequencyFields({ value: f, onChange, minutes }: { value: Frequency; onChange: (f: Frequency) => void; minutes?: boolean }) {
  const set = (p: Partial<Frequency>) => onChange({ ...f, ...p })
  const select = (label: string, value: string, change: (v: string) => void, options: ReactNode) => (
    <Labelled label={label}>
      {id => <select id={id} className={inputClass} value={value} onChange={e => change(e.target.value)}>{options}</select>}
    </Labelled>
  )

  return (
    <>
      {/* the expression starts from the frequency chosen until now */}
      {select('Frequency', f.every, every => set({ every: every as Frequency['every'], cron: toCron(f) }), <>
        {(minutes || f.every === 'minutes') && <option value="minutes">Every few minutes</option>}
        <option value="hours">Every few hours</option>
        <option value="day">Daily</option>
        <option value="week">Weekly</option>
        <option value="month">Monthly</option>
        <option value="custom">Custom (cron)</option>
      </>)}
      {f.every === 'minutes' && select('Minutes between runs', f.minutes, v => set({ minutes: v }),
        ['1', '5', '10', '15', '30'].map(m => <option key={m}>{m}</option>))}
      {f.every === 'hours' && select('Hours between runs', f.hours, v => set({ hours: v }),
        ['1', '2', '3', '4', '6', '8', '12'].map(h => <option key={h}>{h}</option>))}
      {f.every === 'week' && select('Day of the week', f.weekday, v => set({ weekday: v }),
        weekdays.map((d, i) => <option key={d} value={i}>{d}</option>))}
      {f.every === 'month' && select('Day of the month', f.day, v => set({ day: v }),
        Array.from({ length: 31 }, (_, i) => <option key={i}>{i + 1}</option>))}
      {(f.every === 'day' || f.every === 'week' || f.every === 'month') && (
        <Labelled label="Time">
          {id => <input id={id} type="time" className={inputClass} value={f.time} onChange={e => set({ time: e.target.value })} />}
        </Labelled>
      )}
      {f.every === 'custom' && (
        <Labelled label="Cron: minute hour day month weekday">
          {id => <input id={id} className={`${inputClass} font-mono`} value={f.cron} onChange={e => set({ cron: e.target.value })} placeholder="0 3 * * 1-5" />}
        </Labelled>
      )}
    </>
  )
}

export function Labelled({ label, children }: { label: string; children: (id: string) => ReactNode }) {
  const id = useId()
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-xs font-medium text-slate-700">{label}</label>
      {children(id)}
    </div>
  )
}
