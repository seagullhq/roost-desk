import { ArrowDownToLine, Activity, Clock, Container, Database, Folder, Globe, Mail, Settings, ShieldCheck, SquareTerminal, BrickWall } from 'lucide-react'

export const navigation = [
  { id: 'projects', path: '/', label: 'Dashboard', icon: Globe, child: false },
  { id: 'services', path: '/services', label: 'Services', icon: Container, child: false },
  { id: 'databases', path: '/databases', label: 'Database', icon: Database, child: true },
  { id: 'cron', path: '/cron', label: 'Cron Jobs', icon: Clock, child: true },
  { id: 'network', path: '/domains', label: 'Domains & SSL', icon: ShieldCheck, child: true },
  { id: 'files', path: '/files', label: 'Files', icon: Folder, child: false },
  { id: 'settings', path: '/settings', label: 'Server Settings', icon: Settings, child: false },
  { id: 'firewall', path: '/firewall', label: 'Firewall', icon: BrickWall, child: true },
  { id: 'email', path: '/email', label: 'Email', icon: Mail, child: true },
  { id: 'terminal', path: '/terminal', label: 'Terminal', icon: SquareTerminal, child: true },
  { id: 'backups', path: '/backups', label: 'Backups & Snapshots', icon: ArrowDownToLine, child: true },
  { id: 'monitoring', path: '/monitoring', label: 'Monitoring & Logs', icon: Activity, child: true },
] as const
export type Section = (typeof navigation)[number]['id']
