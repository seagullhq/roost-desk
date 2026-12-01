import { createContext, useContext } from 'react'
import type { Project, Resource } from '@/types/resource'
import type { ResourceAction } from '@/types/resource'

// state shared by the pages; owned by AppLayout so it survives navigation
export type AppState = {
  resources: Resource[]
  projects: Project[]
  // true until the first answer of the server
  loading: boolean
  loadError: string
  reload: () => void
  run: (r: Resource, act: ResourceAction) => void
  // resolves to true once the server accepted the deletion
  remove: (r: Resource) => Promise<boolean>
  requestDeploy: (r: Resource) => void
  // adds or removes a service from the dashboard of the current user
  pin: (r: Resource, pinned: boolean) => void
  pinProject: (p: Project, pinned: boolean) => void
  setMain: (r: Resource, container: string) => void
}

export const AppContext = createContext<AppState | null>(null)

export function useApp() {
  const state = useContext(AppContext)
  if (!state) throw new Error('useApp must be used inside AppLayout')
  return state
}
