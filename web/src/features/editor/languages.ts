import type { Extension } from '@codemirror/state'
import type { StreamParser } from '@codemirror/language'

type Language = { name: string; load: () => Promise<Extension> }

const legacy = async <T>(mode: Promise<T>, pick: (m: T) => StreamParser<unknown>) => {
  const [{ StreamLanguage }, m] = await Promise.all([import('@codemirror/language'), mode])
  return StreamLanguage.define(pick(m))
}

// each grammar is downloaded when a file of that kind is opened
const languages: [RegExp, Language][] = [
  [/\.(html?|vue|svelte)$/, { name: 'HTML', load: () => import('@codemirror/lang-html').then(m => m.html()) }],
  [/\.(css|scss|less)$/, { name: 'CSS', load: () => import('@codemirror/lang-css').then(m => m.css()) }],
  [/\.([cm]?[jt]sx?)$/, { name: 'JavaScript', load: () => import('@codemirror/lang-javascript').then(m => m.javascript({ jsx: true, typescript: true })) }],
  [/\.(php\d?|phtml)$/, { name: 'PHP', load: () => import('@codemirror/lang-php').then(m => m.php()) }],
  [/\.ya?ml$/, { name: 'YAML', load: () => import('@codemirror/lang-yaml').then(m => m.yaml()) }],
  [/\.(json|lock)$/, { name: 'JSON', load: () => import('@codemirror/lang-json').then(m => m.json()) }],
  [/\.(md|markdown)$/, { name: 'Markdown', load: () => import('@codemirror/lang-markdown').then(m => m.markdown()) }],
  [/\.py$/, { name: 'Python', load: () => import('@codemirror/lang-python').then(m => m.python()) }],
  [/\.go$/, { name: 'Go', load: () => import('@codemirror/lang-go').then(m => m.go()) }],
  [/\.sql$/, { name: 'SQL', load: () => import('@codemirror/lang-sql').then(m => m.sql()) }],
  [/(\.(sh|bash|zsh)|^\.(bashrc|profile))$/, { name: 'Shell', load: () => legacy(import('@codemirror/legacy-modes/mode/shell'), m => m.shell) }],
  [/(nginx.*\.conf|\.nginx)$/, { name: 'nginx', load: () => legacy(import('@codemirror/legacy-modes/mode/nginx'), m => m.nginx) }],
  [/\.toml$/, { name: 'TOML', load: () => legacy(import('@codemirror/legacy-modes/mode/toml'), m => m.toml) }],
  [/^(dockerfile|containerfile)(\..*)?$/, { name: 'Dockerfile', load: () => legacy(import('@codemirror/legacy-modes/mode/dockerfile'), m => m.dockerFile) }],
  [/(\.(ini|conf|cnf|properties|service)|^\.env(\..*)?|\.env|^\.htaccess)$/, { name: 'Config', load: () => legacy(import('@codemirror/legacy-modes/mode/properties'), m => m.properties) }],
]

export function languageOf(path: string): Language | undefined {
  const name = path.slice(path.lastIndexOf('/') + 1).toLowerCase()
  return languages.find(([pattern]) => pattern.test(name))?.[1]
}
