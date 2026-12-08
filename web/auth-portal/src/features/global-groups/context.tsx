import { createContext, useContext, type ReactNode } from 'react'
import { useGlobalGroupsModel } from './model'

export type GlobalGroupsModel = ReturnType<typeof useGlobalGroupsModel>

const GlobalGroupsCtx = createContext<GlobalGroupsModel | null>(null)

/** Composes the global-groups model once and exposes it to the sub-views. */
export function GlobalGroupsProvider({ children }: { children: ReactNode }) {
  const model = useGlobalGroupsModel()
  return <GlobalGroupsCtx.Provider value={model}>{children}</GlobalGroupsCtx.Provider>
}

export function useGlobalGroups() {
  const value = useContext(GlobalGroupsCtx)
  if (!value) throw new Error('useGlobalGroups must be used inside <GlobalGroupsProvider>')
  return value
}
