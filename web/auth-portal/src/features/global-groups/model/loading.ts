import { useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type GroupMember } from '../../../admin/api'
import { useDebounced } from '../../../admin/hooks'

/** Debounced global-group queries shared by the model. */
export function useGlobalGroupsData() {
  const [q, setQ] = useState('')
  const debouncedQ = useDebounced(q, 200)
  const groupsQuery = useQuery({ queryKey: ['global-groups', debouncedQ], queryFn: () => api.adminGlobalGroups(debouncedQ) })
  const sourcesQuery = useQuery({ queryKey: ['group-sources'], queryFn: () => api.adminGroupSources() })
  const groups = groupsQuery.isLoading ? null : (groupsQuery.data?.items ?? [])
  const sources = (sourcesQuery.data?.items ?? []).filter((g) => g.group_type === 'GLOBAL')
  return { q, setQ, debouncedQ, groupsQuery, sourcesQuery, groups, sources }
}

/** React Query backed member cache for global groups. */
export function useMemberCache() {
  const queryClient = useQueryClient()
  const memberKey = (id: string) => ['group-members', 'global', id] as const
  const memberGet = (id: string) => queryClient.getQueryData<GroupMember[]>(memberKey(id)) ?? []
  const memberHas = (id: string) => queryClient.getQueryData(memberKey(id)) !== undefined
  const memberSet = (id: string, items: GroupMember[]) => queryClient.setQueryData(memberKey(id), items)
  const allMemberValues = () => queryClient.getQueriesData<GroupMember[]>({ queryKey: ['group-members', 'global'] }).flatMap(([, data]) => data ?? [])
  const memberLoading = useRef(new Set<string>())
  const [, setMemberTick] = useState(0)
  const ensureMembers = (id: string) => {
    if (!id || memberHas(id) || memberLoading.current.has(id)) return
    memberLoading.current.add(id)
    api.adminGroupMembers(id)
      .then((p) => memberSet(id, p.items ?? []))
      .catch(() => memberSet(id, []))
      .finally(() => { memberLoading.current.delete(id); setMemberTick((n) => n + 1) })
  }

  const reloadMembers = async (id: string) => {
    const p = await api.adminGroupMembers(id)
    memberSet(id, p.items ?? [])
    setMemberTick((n) => n + 1)
  }
  return { queryClient, memberKey, memberGet, memberHas, memberSet, allMemberValues, memberLoading, setMemberTick, ensureMembers, reloadMembers }
}
