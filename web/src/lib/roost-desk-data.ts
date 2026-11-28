import { ArrowDownToLine, Activity, Container, Database, Folder, Globe, Settings, ShieldCheck } from 'lucide-react'

export type Environment = 'Production' | 'Staging' | 'Preview'
export type Status = 'running' | 'building' | 'stopped' | 'failed'

// git, image and compose have deploys; template and static don't
export type SourceType = 'git' | 'image' | 'compose' | 'template' | 'static'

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

// sample services for the tests: the panel reads the real ones from the server
export const initialResources: Resource[] = [
  { id: 'web', name: 'northstar-web', kind: 'app', status: 'running', environment: 'Production', project: 'Northstar', domain: 'northstar.io', source: 'github.com/northstar/web', port: '3000', ram: '212 MB', cpu: '1.8%' },
  { id: 'api', name: 'northstar-api', kind: 'app', status: 'running', environment: 'Production', project: 'Northstar', domain: 'api.northstar.io', source: 'github.com/northstar/api', port: '8080', ram: '148 MB', cpu: '0.9%' },
  { id: 'docs', name: 'docs-website', kind: 'app', status: 'stopped', environment: 'Production', project: 'Documentation', domain: 'docs.northstar.io', source: 'github.com/northstar/docs', port: '4321', ram: '—', cpu: '—' },
  { id: 'pg', name: 'postgres-main', kind: 'database', status: 'running', environment: 'Production', project: 'Northstar', domain: 'internal', source: 'postgres:16', port: '5432', ram: '512 MB', cpu: '0.4%' },
  { id: 'wp', name: 'wp-corporate', kind: 'app', sourceType: 'template', status: 'running', environment: 'Production', project: 'Sites', domain: 'corporate.northstar.io', source: 'WordPress 6.9 · template', port: '80', ram: '180 MB', cpu: '0.5%' },
  { id: 'redis', name: 'redis-cache', kind: 'cache', status: 'running', environment: 'Production', project: 'Northstar', domain: 'internal', source: 'redis:7', port: '6379', ram: '64 MB', cpu: '0.1%' },
  { id: 'web-staging', name: 'northstar-web', kind: 'app', status: 'running', environment: 'Staging', project: 'Northstar', domain: 'staging.northstar.io', source: 'github.com/northstar/web@develop', port: '3000', ram: '180 MB', cpu: '0.6%' },
]

export type DeployStatus = 'building' | 'failed'

// demo certificates: days until expiry
export const certificates = [
  { domain: 'northstar.io', days: 62 },
  { domain: 'api.northstar.io', days: 9 },
  { domain: 'docs.northstar.io', days: 81 },
]

export const navigation = [
  { id: 'projects', path: '/', label: 'Dashboard', icon: Globe, child: false },
  { id: 'services', path: '/services', label: 'Services', icon: Container, child: false },
  { id: 'network', path: '/domains', label: 'Domains & SSL', icon: ShieldCheck, child: true },
  { id: 'databases', path: '/databases', label: 'Database', icon: Database, child: false },
  { id: 'files', path: '/files', label: 'Files & Volumes', icon: Folder, child: false },
  { id: 'backups', path: '/backups', label: 'Backups & Snapshots', icon: ArrowDownToLine, child: false },
  { id: 'monitoring', path: '/monitoring', label: 'Monitoring & Logs', icon: Activity, child: false },
  { id: 'settings', path: '/settings', label: 'Server Settings', icon: Settings, child: false },
] as const
export type Section = (typeof navigation)[number]['id']
