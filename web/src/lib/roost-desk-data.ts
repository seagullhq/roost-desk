import { ArrowDownToLine, Activity, Container, Database, Folder, Globe, Settings, ShieldCheck } from 'lucide-react'

export type Environment = 'Production' | 'Staging' | 'Preview'
export type Status = 'running' | 'building' | 'stopped'

// git e immagine hanno deploy; template e statici no
export type SourceType = 'git' | 'image' | 'template' | 'static'

export type Resource = {
  id: string
  name: string
  kind: 'app' | 'database' | 'cache'
  sourceType?: SourceType
  status: Status
  environment: Environment
  project: string
  domain: string
  source: string
  port: string
  ram: string
  cpu: string
}

export const environments: Environment[] = ['Production', 'Staging', 'Preview']

// dati dimostrativi, nessun server reale
export const initialResources: Resource[] = [
  { id: 'web', name: 'northstar-web', kind: 'app', status: 'running', environment: 'Production', project: 'Northstar', domain: 'northstar.io', source: 'github.com/northstar/web', port: '3000', ram: '212 MB', cpu: '1.8%' },
  { id: 'api', name: 'northstar-api', kind: 'app', status: 'running', environment: 'Production', project: 'Northstar', domain: 'api.northstar.io', source: 'github.com/northstar/api', port: '8080', ram: '148 MB', cpu: '0.9%' },
  { id: 'docs', name: 'docs-website', kind: 'app', status: 'stopped', environment: 'Production', project: 'Documentazione', domain: 'docs.northstar.io', source: 'github.com/northstar/docs', port: '4321', ram: '—', cpu: '—' },
  { id: 'pg', name: 'postgres-main', kind: 'database', status: 'running', environment: 'Production', project: 'Northstar', domain: 'interno', source: 'postgres:16', port: '5432', ram: '512 MB', cpu: '0.4%' },
  { id: 'wp', name: 'wp-corporate', kind: 'app', sourceType: 'template', status: 'running', environment: 'Production', project: 'Siti', domain: 'corporate.northstar.io', source: 'WordPress 6.9 · template', port: '80', ram: '180 MB', cpu: '0.5%' },
  { id: 'redis', name: 'redis-cache', kind: 'cache', status: 'running', environment: 'Production', project: 'Northstar', domain: 'interno', source: 'redis:7', port: '6379', ram: '64 MB', cpu: '0.1%' },
  { id: 'web-staging', name: 'northstar-web', kind: 'app', status: 'running', environment: 'Staging', project: 'Northstar', domain: 'staging.northstar.io', source: 'github.com/northstar/web@develop', port: '3000', ram: '180 MB', cpu: '0.6%' },
]

// stato di un deploy: live = attivo ora, previous = attivo prima (rollback possibile)
export type DeployStatus = 'queued' | 'building' | 'live' | 'failed' | 'previous'

export type Deploy = {
  id: string
  commit: string
  message: string
  branch: string
  author: string
  ago: string
  // epoch in ms: ordina il feed tra app diverse
  ts: number
  status: DeployStatus
  // solo per building: avanzamento 0-100
  progress?: number
}

// cronologia dimostrativa per ogni app (il più recente in testa)
const minAgo = (m: number) => Date.now() - m * 60_000
export const initialDeploys: Record<string, Deploy[]> = {
  web: [
    { id: 'web-3', commit: 'a41f9c2', message: 'Aggiorna hero e footer', branch: 'main', author: 'Luca', ago: '14 min fa', ts: minAgo(14), status: 'live' },
    { id: 'web-2', commit: 'c09b7e1', message: 'Fix layout mobile', branch: 'main', author: 'Sara', ago: '2 h fa', ts: minAgo(120), status: 'previous' },
    { id: 'web-1', commit: '7e2d4a0', message: 'Nuova pagina prezzi', branch: 'main', author: 'Luca', ago: 'ieri', ts: minAgo(1440), status: 'previous' },
  ],
  api: [
    { id: 'api-2', commit: 'b71de04', message: 'Rate limit per token', branch: 'main', author: 'Marco', ago: '3 h fa', ts: minAgo(180), status: 'live' },
    { id: 'api-1', commit: '51fa0c9', message: 'Migrazione auth', branch: 'main', author: 'Marco', ago: '2 gg fa', ts: minAgo(2880), status: 'previous' },
  ],
  docs: [
    { id: 'docs-1', commit: '0c4e8f3', message: 'Sezione deploy', branch: 'main', author: 'Sara', ago: '5 gg fa', ts: minAgo(7200), status: 'previous' },
  ],
  'web-staging': [
    { id: 'stg-1', commit: 'f83a1d6', message: 'Test della nuova home', branch: 'develop', author: 'Luca', ago: '40 min fa', ts: minAgo(40), status: 'live' },
  ],
}

// certificati dimostrativi: giorni alla scadenza
export const certificates = [
  { domain: 'northstar.io', days: 62 },
  { domain: 'api.northstar.io', days: 9 },
  { domain: 'docs.northstar.io', days: 81 },
]

// metriche di sistema dimostrative (nessun server reale)
export const serverStats = {
  cpu: { value: '24.6%', foot: '4 vCPU · AMD EPYC' },
  ram: { value: '3.2 / 8 GB', foot: '40% utilizzata' },
  disk: { value: '42.8 / 160 GB', foot: 'SSD NVMe · 26.8%' },
}

export const navigation = [
  { id: 'projects', label: 'Dashboard', icon: Globe, child: false },
  { id: 'services', label: 'Servizi', icon: Container, child: false },
  { id: 'network', label: 'Domini & SSL', icon: ShieldCheck, child: true },
  { id: 'databases', label: 'Database', icon: Database, child: false },
  { id: 'files', label: 'File & Volumi', icon: Folder, child: false },
  { id: 'backups', label: 'Backup & Snapshot', icon: ArrowDownToLine, child: false },
  { id: 'monitoring', label: 'Monitoraggio & Log', icon: Activity, child: false },
  { id: 'settings', label: 'Impostazioni Server', icon: Settings, child: false },
] as const
export type Section = (typeof navigation)[number]['id']
