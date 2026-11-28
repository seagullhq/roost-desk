import { useApp } from '../lib/app-context'
import { useServerStats } from '../lib/server-stats'
import { ActivityFeed, type FeedItem } from '../components/layout/activity-feed'
import { ServerMetrics } from '../components/layout/server-metrics'
import { ServerRail, ServerStatsSection } from '../components/layout/server-rail'
import { ResourceList } from '../components/resources/resource-list'

export default function Dashboard() {
  const { resources } = useApp()
  const stats = useServerStats()
  const running = resources.filter(r => r.status === 'running').length
  // services that need attention or have an operation running
  const feed: FeedItem[] = resources.flatMap(r => (r.status === 'failed' || r.status === 'building'
    ? [{ id: r.id, app: r.name, text: r.environment, status: r.status, ago: 'now', ts: Date.now() }]
    : []))

  return (
    <div className="xl:grid xl:grid-cols-[minmax(0,1fr)_288px] xl:items-start xl:gap-6">
      <div className="min-w-0">
        <ServerMetrics stats={stats} running={running} total={resources.length} className="xl:hidden" />
        <ResourceList />
      </div>
      <ServerRail>
        <ServerStatsSection stats={stats} running={running} total={resources.length} />
        <ActivityFeed items={feed} />
      </ServerRail>
    </div>
  )
}
