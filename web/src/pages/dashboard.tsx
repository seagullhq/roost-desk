import { useApp } from '@/lib/app-context'
import { useServerStats } from '@/features/dashboard/server-stats'
import { ActivityFeed, type FeedItem } from '@/features/dashboard/activity-feed'
import { ServerMetrics } from '@/features/dashboard/server-metrics'
import { ServerRail, ServerStatsSection } from '@/features/dashboard/server-rail'
import { PinnedList } from '@/features/services/pinned-list'

export default function Dashboard() {
  const { resources } = useApp()
  const stats = useServerStats()
  const running = resources.filter(r => r.status === 'running').length
  // services that need attention or have an operation running
  const feed: FeedItem[] = resources.flatMap(r => (r.status === 'failed' || r.status === 'building'
    ? [{ id: r.id, app: r.name, text: r.project || 'Uncategorized', status: r.status, ago: 'now', ts: Date.now() }]
    : []))

  return (
    <div className="xl:grid xl:grid-cols-[minmax(0,1fr)_288px] xl:items-start xl:gap-6">
      <div className="min-w-0">
        <ServerMetrics stats={stats} running={running} total={resources.length} className="xl:hidden" />
        <PinnedList />
      </div>
      <ServerRail>
        <ServerStatsSection stats={stats} running={running} total={resources.length} />
        <ActivityFeed items={feed} />
      </ServerRail>
    </div>
  )
}
