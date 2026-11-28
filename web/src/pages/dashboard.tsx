import { useApp } from '../lib/app-context'
import { ActivityFeed, type FeedItem } from '../components/layout/activity-feed'
import { CertificatesPanel } from '../components/layout/certificates-panel'
import { ServerMetrics } from '../components/layout/server-metrics'
import { ServerRail, ServerStatsSection } from '../components/layout/server-rail'
import { ResourceList } from '../components/resources/resource-list'

export default function Dashboard() {
  const { resources, deploys } = useApp()
  const running = resources.filter(r => r.status === 'running').length
  const feed: FeedItem[] = resources.flatMap(r => (deploys[r.id] ?? []).map(d => ({
    id: d.id, app: r.name, text: d.message, status: d.status, ago: d.ago, ts: d.ts,
  })))

  return (
    <div className="xl:grid xl:grid-cols-[minmax(0,1fr)_288px] xl:items-start xl:gap-6">
      <div className="min-w-0">
        <ServerMetrics running={running} total={resources.length} className="xl:hidden" />
        <ResourceList />
      </div>
      <ServerRail>
        <ServerStatsSection running={running} total={resources.length} />
        <ActivityFeed items={feed} />
        <CertificatesPanel />
      </ServerRail>
    </div>
  )
}
