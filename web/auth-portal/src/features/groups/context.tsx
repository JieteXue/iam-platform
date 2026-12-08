import { createContext, useContext, type ReactNode } from 'react'
import type { Platform } from '../../admin/api'
import { useGroupsCore } from './core'
import { useGroupsActions } from './actions'
import { useGroupsDerived } from './derived'

export type CoreModel = ReturnType<typeof useGroupsCore>
export type ActionModel = ReturnType<typeof useGroupsActions>
export type DerivedModel = ReturnType<typeof useGroupsDerived>
/** Everything the Groups sub-views read: state + actions + computed view-model. */
export type GroupsModel = CoreModel & ActionModel & DerivedModel

const GroupsCtx = createContext<GroupsModel | null>(null)

/**
 * Composes the three layers once per mount: core (state/data), actions
 * (mutations) and derived (view-model). Sub-views then read `useGroups()`
 * instead of threading ~150 props through every component.
 */
export function GroupsProvider({ platforms, children }: { platforms: Platform[]; children: ReactNode }) {
  const core = useGroupsCore(platforms)
  const actions = useGroupsActions(core)
  const model = { ...core, ...actions }
  const derived = useGroupsDerived(model)
  return <GroupsCtx.Provider value={{ ...model, ...derived }}>{children}</GroupsCtx.Provider>
}

export function useGroups() {
  const value = useContext(GroupsCtx)
  if (!value) throw new Error('useGroups must be used inside <GroupsProvider>')
  return value
}
