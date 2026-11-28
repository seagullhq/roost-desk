import { ArrowDownToLine, Activity, Container, Database, Folder, Globe, Settings, ShieldCheck } from 'lucide-react'

export type Environment = 'Production' | 'Staging' | 'Preview'
export type Status = 'running' | 'building' | 'stopped'

// git and image have deploys; template and static don't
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

// demo data, no real server
export const initialResources: Resource[] = [
  { id: 'web', name: 'northstar-web', kind: 'app', status: 'running', environment: 'Production', project: 'Northstar', domain: 'northstar.io', source: 'github.com/northstar/web', port: '3000', ram: '212 MB', cpu: '1.8%' },
  { id: 'api', name: 'northstar-api', kind: 'app', status: 'running', environment: 'Production', project: 'Northstar', domain: 'api.northstar.io', source: 'github.com/northstar/api', port: '8080', ram: '148 MB', cpu: '0.9%' },
  { id: 'docs', name: 'docs-website', kind: 'app', status: 'stopped', environment: 'Production', project: 'Documentation', domain: 'docs.northstar.io', source: 'github.com/northstar/docs', port: '4321', ram: '—', cpu: '—' },
  { id: 'pg', name: 'postgres-main', kind: 'database', status: 'running', environment: 'Production', project: 'Northstar', domain: 'internal', source: 'postgres:16', port: '5432', ram: '512 MB', cpu: '0.4%' },
  { id: 'wp', name: 'wp-corporate', kind: 'app', sourceType: 'template', status: 'running', environment: 'Production', project: 'Sites', domain: 'corporate.northstar.io', source: 'WordPress 6.9 · template', port: '80', ram: '180 MB', cpu: '0.5%' },
  { id: 'redis', name: 'redis-cache', kind: 'cache', status: 'running', environment: 'Production', project: 'Northstar', domain: 'internal', source: 'redis:7', port: '6379', ram: '64 MB', cpu: '0.1%' },
  { id: 'web-staging', name: 'northstar-web', kind: 'app', status: 'running', environment: 'Staging', project: 'Northstar', domain: 'staging.northstar.io', source: 'github.com/northstar/web@develop', port: '3000', ram: '180 MB', cpu: '0.6%' },
]

// deploy status: live = active now, previous = active before (rollback possible)
export type DeployStatus = 'queued' | 'building' | 'live' | 'failed' | 'previous'

export type Deploy = {
  id: string
  commit: string
  message: string
  branch: string
  author: string
  ago: string
  // epoch in ms: sorts the feed across apps
  ts: number
  status: DeployStatus
  // building only: progress 0-100
  progress?: number
}

// demo history for each app (most recent first)
const minAgo = (m: number) => Date.now() - m * 60_000
export const initialDeploys: Record<string, Deploy[]> = {
  web: [
    { id: 'web-3', commit: 'a41f9c2', message: 'Update hero and footer', branch: 'main', author: 'Luca', ago: '14 min ago', ts: minAgo(14), status: 'live' },
    { id: 'web-2', commit: 'c09b7e1', message: 'Fix mobile layout', branch: 'main', author: 'Sara', ago: '2 h ago', ts: minAgo(120), status: 'previous' },
    { id: 'web-1', commit: '7e2d4a0', message: 'New pricing page', branch: 'main', author: 'Luca', ago: 'yesterday', ts: minAgo(1440), status: 'previous' },
  ],
  api: [
    { id: 'api-2', commit: 'b71de04', message: 'Rate limit per token', branch: 'main', author: 'Marco', ago: '3 h ago', ts: minAgo(180), status: 'live' },
    { id: 'api-1', commit: '51fa0c9', message: 'Auth migration', branch: 'main', author: 'Marco', ago: '2 days ago', ts: minAgo(2880), status: 'previous' },
  ],
  docs: [
    { id: 'docs-1', commit: '0c4e8f3', message: 'Deploy section', branch: 'main', author: 'Sara', ago: '5 days ago', ts: minAgo(7200), status: 'previous' },
  ],
  'web-staging': [
    { id: 'stg-1', commit: 'f83a1d6', message: 'Test the new home page', branch: 'develop', author: 'Luca', ago: '40 min ago', ts: minAgo(40), status: 'live' },
  ],
}

// demo certificates: days until expiry
export const certificates = [
  { domain: 'northstar.io', days: 62 },
  { domain: 'api.northstar.io', days: 9 },
  { domain: 'docs.northstar.io', days: 81 },
]

// demo system metrics (no real server)
export const serverStats = {
  cpu: { value: '24.6%', foot: '4 vCPU · AMD EPYC' },
  ram: { value: '3.2 / 8 GB', foot: '40% used' },
  disk: { value: '42.8 / 160 GB', foot: 'SSD NVMe · 26.8%' },
}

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
