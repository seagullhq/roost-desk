export type Status = 'running' | 'building' | 'stopped' | 'failed'
// git, image and compose have deploys; template and static don't
export type SourceType = 'git' | 'image' | 'compose' | 'template' | 'static'
export type Resource = {
  id: string
  name: string
  kind: 'app' | 'database' | 'cache'
  sourceType?: SourceType
  status: Status
  // name of the project; empty if ungrouped
  project: string
  projectId?: number
  // order of the personal pin; 0 or missing if not pinned
  pinned?: number
  domain: string
  source: string
  port: string
  // id of the template, for its logo
  template?: string
  // sub-services: the containers besides the main one; none before the first deploy
  containers?: Container[]
  // database servers among the containers; a database template has none, it is one
  databases?: Container[]
  // main container; empty if none is recognised
  main?: string
  // the user can choose which container is the main one
  canChooseMain?: boolean
  // why the last operation failed
  error?: string
}
// state is the one of the engine: running, exited, restarting, ...
export type Container = { name: string; state: string; image: string }
export type DeployStatus = 'building' | 'failed'
export type ResourceAction = 'start' | 'stop' | 'restart'

export type Project = { id: number; name: string; pinned?: number }
