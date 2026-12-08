import type { Platform } from '../../../admin/api'
import { useGroupsData } from './groups'
import { useFinderTree } from './tree'

export type GroupsData = ReturnType<typeof useGroupsData>

/** Composes the data layer with Finder navigation into one model. */
export function useGroupsCore(platforms: Platform[]) {
  const data = useGroupsData(platforms)
  const tree = useFinderTree(data)
  return { ...data, ...tree, platforms }
}
