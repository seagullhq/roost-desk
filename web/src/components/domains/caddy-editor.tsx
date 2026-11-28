import { Fragment, useRef, type UIEvent } from 'react'
import { focusRing } from '../ui/focus'

// Editor del Caddyfile: un textarea trasparente sopra un <pre> colorato con le stesse metriche.
// Il textarea è l'unico elemento letto dagli screen reader; il <pre> è decorativo (aria-hidden).
const TOKEN = /(#.*$)|("[^"]*")|(@[\w-]+)|(\{[^{}\s]*\})|([{}*])/g

function tokens(text: string): React.ReactNode[] {
  const out: React.ReactNode[] = []
  let last = 0
  for (const m of text.matchAll(TOKEN)) {
    const at = m.index ?? 0
    if (at > last) out.push(text.slice(last, at))
    const [full, comment, str, matcher, placeholder, brace] = m
    const cls = comment ? 'italic text-slate-500'
      : str ? 'text-emerald-700'
      : matcher ? 'text-violet-700'
      : placeholder ? 'text-amber-800'
      : brace ? 'text-slate-600'
      : ''
    out.push(<span key={at} className={cls}>{full}</span>)
    last = at + full.length
  }
  if (last < text.length) out.push(text.slice(last))
  return out
}

function Line({ text }: { text: string }) {
  // riga di dominio: testo senza rientro che termina con "{"
  if (/^\S.*\{$/.test(text)) {
    return <span className="font-semibold text-slate-900">{tokens(text)}</span>
  }
  const indent = text.match(/^\s*/)?.[0] ?? ''
  const body = text.slice(indent.length)
  // prima parola di una riga: la direttiva
  const first = body.match(/^[^\s{}#"@]+/)?.[0] ?? ''
  return (
    <>
      {indent}
      {first && <span className="font-medium text-indigo-700">{first}</span>}
      {tokens(body.slice(first.length))}
    </>
  )
}

type Props = {
  value: string
  onChange: (v: string) => void
  invalid: boolean
  describedBy: string
}

export function CaddyEditor({ value, onChange, invalid, describedBy }: Props) {
  const preRef = useRef<HTMLPreElement>(null)
  const lines = value.split('\n')

  // lo scorrimento del textarea segue il <pre> colorato, altrimenti i colori non coincidono
  const sync = (e: UIEvent<HTMLTextAreaElement>) => {
    if (!preRef.current) return
    preRef.current.scrollTop = e.currentTarget.scrollTop
    preRef.current.scrollLeft = e.currentTarget.scrollLeft
  }

  const metrics = 'm-0 whitespace-pre p-3 font-mono text-xs leading-5 tab-size-[4]'

  return (
    <div className={`relative overflow-hidden rounded-md border bg-white ${invalid ? 'border-red-400' : 'border-slate-200'}`}>
      <pre
        ref={preRef}
        aria-hidden="true"
        className={`${metrics} pointer-events-none absolute inset-0 overflow-hidden text-slate-800`}
      >
        {lines.map((l, i) => (
          <Fragment key={i}>
            <Line text={l} />
            {'\n'}
          </Fragment>
        ))}
      </pre>
      <textarea
        aria-label="Caddyfile"
        aria-invalid={invalid}
        aria-describedby={describedBy}
        value={value}
        onChange={e => onChange(e.target.value)}
        onScroll={sync}
        spellCheck={false}
        autoCapitalize="none"
        autoComplete="off"
        wrap="off"
        rows={Math.max(12, lines.length + 1)}
        className={`${metrics} relative block w-full resize-y bg-transparent text-transparent caret-slate-900 outline-none ${focusRing}`}
      />
    </div>
  )
}
