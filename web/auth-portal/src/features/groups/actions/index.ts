import type { CoreModel } from '../context'
import { useMemberActions } from './members'
import { useRoleActions } from './roles'
import { useGroupActions } from './visibility'

/** Every mutating workflow of the Groups view; reads and writes the core state. */
export function useGroupsActions(core: CoreModel) {
  const members = useMemberActions(core)
  const roleActions = useRoleActions(core)
  const groups = useGroupActions(core)
  return { ...members, ...roleActions, ...groups }
}
