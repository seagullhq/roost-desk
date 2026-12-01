import { useState, type ReactNode } from 'react'
import { Container, FileCode, FileText, GitBranch } from 'lucide-react'
import { BrandIcon, type Brand } from '@/components/ui/brand-icon'
import { focusRing } from '@/components/ui/focus'
import { inputClass } from '@/components/ui/field'
import { templates, type Draft } from './new-service'

export type Group = 'Your code' | 'Apps' | 'Databases'
export type Choice = { id: string; group: Group; name: string; description: string; icon: ReactNode; draft: Partial<Draft> }

const lucide = (Icon: typeof Container) => <Icon size={24} aria-hidden="true" className="shrink-0 text-slate-600" />

export const choices: Choice[] = [
  { id: 'git', group: 'Your code', name: 'Git repository', description: 'Dockerfile, Compose file or Node.js, found in the repository', icon: lucide(GitBranch), draft: { type: 'git' } },
  { id: 'image', group: 'Your code', name: 'Docker image', description: 'One container from an image', icon: lucide(Container), draft: { type: 'docker', dockerMode: 'image' } },
  { id: 'compose', group: 'Your code', name: 'Docker Compose', description: 'Several containers from your file', icon: lucide(FileText), draft: { type: 'docker', dockerMode: 'compose' } },
  { id: 'static', group: 'Your code', name: 'Static site', description: 'Files served from a folder', icon: lucide(FileCode), draft: { type: 'static' } },
  ...templates.map((t): Choice => ({
    id: t.id, group: t.kind === 'app' ? 'Apps' : 'Databases', name: t.name, description: t.description,
    icon: <BrandIcon brand={t.id as Brand} size={24} />, draft: { type: 'template', template: t.id },
  })),
]

// the entry of an existing service
export const choiceOf = (d: Draft) =>
  choices.find(c => c.id === (d.type === 'template' ? d.template : d.type === 'docker' ? d.dockerMode : d.type)) ?? choices[0]

const groups: Group[] = ['Your code', 'Apps', 'Databases']

export function ServiceCatalog({ onChoose }: { onChoose: (c: Choice) => void }) {
  const [search, setSearch] = useState('')
  const query = search.trim().toLowerCase()
  const found = choices.filter(c => `${c.name} ${c.description} ${c.group}`.toLowerCase().includes(query))

  return (
    <div className="flex flex-col gap-5">
      <input type="search" aria-label="Search what to deploy" placeholder="Search: git, wordpress, database…" value={search}
        onChange={e => setSearch(e.target.value)} className={inputClass} />
      <p role="status" className={found.length ? 'sr-only' : 'py-6 text-center text-slate-500'}>
        {found.length ? `${found.length} choices` : 'Nothing matches the search.'}
      </p>
      {groups.map(group => {
        const items = found.filter(c => c.group === group)
        if (items.length === 0) return null
        return (
          <section key={group} aria-label={group} className="flex flex-col gap-2">
            <h2 className="text-sm font-semibold text-slate-700">{group}</h2>
            <ul className="grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-2">
              {items.map(c => (
                <li key={c.id}>
                  <button type="button" onClick={() => onChoose(c)}
                    className={`flex h-full w-full items-center gap-3 rounded-lg border border-slate-200 bg-white p-3 text-left transition-colors hover:border-indigo-400 hover:bg-indigo-50 motion-reduce:transition-none ${focusRing}`}>
                    {c.icon}
                    <span className="min-w-0">
                      <span className="block text-sm font-semibold text-slate-900">{c.name}</span>
                      <span className="block text-xs text-slate-600">{c.description}</span>
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </section>
        )
      })}
    </div>
  )
}
