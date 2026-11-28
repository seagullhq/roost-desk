import { createContext, useContext } from 'react'
import type { Deploy, Environment, Resource } from './roost-desk-data'
import type { ResourceAction } from '../components/resources/resource-row'

// state shared by the pages; owned by AppLayout so it survives navigation
export type AppState = {
  resources: Resource[]
  deploys: Record<string, Deploy[]>
  environment: Environment
  setEnvironment: (e: Environment) => void
  run: (r: Resource, act: ResourceAction) => void
  requestDeploy: (r: Resource) => void
  requestRollback: (r: Resource, d: Deploy) => void
}

export const AppContext = createContext<AppState | null>(null)

export function useApp() {
  const state = useContext(AppContext)
  if (!state) throw new Error('useApp must be used inside AppLayout')
  return state
}
