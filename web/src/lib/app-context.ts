import { createContext, useContext } from 'react'
import type { Environment, Resource } from './roost-desk-data'
import type { ResourceAction } from '../components/resources/resource-row'

// state shared by the pages; owned by AppLayout so it survives navigation
export type AppState = {
  resources: Resource[]
  // true until the first answer of the server
  loading: boolean
  loadError: string
  reload: () => void
  environment: Environment
  setEnvironment: (e: Environment) => void
  run: (r: Resource, act: ResourceAction) => void
  // resolves to true once the server accepted the deletion
  remove: (r: Resource) => Promise<boolean>
  requestDeploy: (r: Resource) => void
}

export const AppContext = createContext<AppState | null>(null)

export function useApp() {
  const state = useContext(AppContext)
  if (!state) throw new Error('useApp must be used inside AppLayout')
  return state
}
