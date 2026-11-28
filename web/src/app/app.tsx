import { Route, Switch } from 'wouter'
import { AppLayout } from './app-layout'
import Dashboard from '@/pages/dashboard'
import Services from '@/pages/services'
import Service from '@/pages/service'
import NewService, { EditService } from '@/pages/new-service'
import Domains from '@/pages/domains'
import Databases from '@/pages/databases'
import Files from '@/pages/files'
import Backups from '@/pages/backups'
import Cron from '@/pages/cron'
import Monitoring from '@/pages/monitoring'
import Settings from '@/pages/settings'
import Profile from '@/pages/profile'
import NotFound from '@/pages/not-found'

export default function App() {
  return (
    <AppLayout>
      <Switch>
        <Route path="/" component={Dashboard} />
        <Route path="/services" component={Services} />
        <Route path="/services/new" component={NewService} />
        <Route path="/services/:id/edit" component={EditService} />
        <Route path="/services/:id" component={Service} />
        <Route path="/domains" component={Domains} />
        <Route path="/databases" component={Databases} />
        <Route path="/files" component={Files} />
        <Route path="/backups" component={Backups} />
        <Route path="/cron" component={Cron} />
        <Route path="/monitoring" component={Monitoring} />
        <Route path="/settings/:section?" component={Settings} />
        <Route path="/profile" component={Profile} />
        <Route component={NotFound} />
      </Switch>
    </AppLayout>
  )
}
