import { useId } from 'react'
import { inputClass } from '@/components/ui/field'

export type Compression = 'zstd' | 'gzip' | 'none'

export function CompressionSelect({ value, onChange }: { value: Compression; onChange: (c: Compression) => void }) {
  const id = useId()
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-xs font-medium text-slate-700">Compression</label>
      <select id={id} className={inputClass} value={value} onChange={e => onChange(e.target.value as Compression)}>
        <option value="zstd">zstd (fast, recommended)</option>
        <option value="gzip">gzip</option>
        <option value="none">None</option>
      </select>
    </div>
  )
}
