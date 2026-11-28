import { ArrowDownToLine, Activity, Clock, Container, Database, Folder, Globe, Settings, ShieldCheck } from 'lucide-react'

export const navigation = [
  { id: 'projects', path: '/', label: 'Dashboard', icon: Globe, child: false },
  { id: 'services', path: '/services', label: 'Services', icon: Container, child: false },
  { id: 'databases', path: '/databases', label: 'Database', icon: Database, child: true },
  { id: 'cron', path: '/cron', label: 'Cron Jobs', icon: Clock, child: true },
  { id: 'network', path: '/domains', label: 'Domains & SSL', icon: ShieldCheck, child: true },
  { id: 'files', path: '/files', label: 'Files', icon: Folder, child: false },
  { id: 'backups', path: '/backups', label: 'Backups & Snapshots', icon: ArrowDownToLine, child: false },
  { id: 'monitoring', path: '/monitoring', label: 'Monitoring & Logs', icon: Activity, child: false },
  { id: 'settings', path: '/settings', label: 'Server Settings', icon: Settings, child: false },
] as const
export type Section = (typeof navigation)[number]['id']
