

import type { CoreModel, ActionModel } from './context'

/** Read-only view-model projected from the core state and the action state. */
export function useGroupsDerived(model: CoreModel & ActionModel) {
  const {
    path,

    memberPermStates,
    members,
    platformId,
    groups,
    roles,
    groupName,
    platformName,
    itemsIn
  } = model
  const memberIds = new Set((members ?? []).map((m) => m.user_id))
  // The platform select is the "volume"; the path bar starts there and skips
  // the platform's own scope row.
  const crumb = platformId
    ? [platformName, ...path.slice(1).map((n) => groupName(n.id))]
    : ['Platforms']
  const footerItems = itemsIn(path.length).length
  const memberCount = members?.length ?? 0
  const allRolesOn = roles.length > 0 && roles.every((r) => memberPermStates.get(r.id) === 'all')
  const anyRolesOn = roles.some((r) => {
    const st = memberPermStates.get(r.id)
    return st === 'all' || st === 'some'
  })
  const footerCount = !platformId
    ? `${footerItems} ${footerItems === 1 ? 'platform' : 'platforms'}`
    : `${footerItems} ${footerItems === 1 ? 'item' : 'items'}`
  const parentNode = path.length > 1 ? path[path.length - 2] : null
  const parentName = parentNode
    ? (parentNode.kind === 'group' ? groups.find((g) => g.id === parentNode.id)?.name : platformName) ?? ''
    : ''
  return {
    memberIds, crumb, footerItems, memberCount,
    allRolesOn, anyRolesOn, footerCount, parentNode,
    parentName
  }
}
