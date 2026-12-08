import { getJSON, authorizedFetch } from './client'
import type {
  AdminUser,
  FilterTemplate,
  Group,
  GroupInclusion,
  GroupMember,
  GroupMemberFilter,
  MemberFilterInput,
  Page,
} from './types'

/** groups endpoints — merged into `api` by index.ts. */
export const groupsApi = {
  exportGroups: async (platformId: string) => {
    const res = await authorizedFetch(`/api/v1/platform-admin/${platformId}/groups/export`)
    if (!res.ok) throw new Error(`Export failed (${res.status})`)
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `groups-${new Date().toISOString().slice(0, 10)}.csv`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  },

  duplicateGroup: (platformId: string, groupId: string, body: { code: string; name: string }) =>
    getJSON<Group>(`/platform-admin/${platformId}/groups/${groupId}/duplicate`, { method: 'POST', body: JSON.stringify(body) }),

  moveGroup: (platformId: string, groupId: string, parentGroupId: string | null) =>
    getJSON<Group>(`/platform-admin/${platformId}/groups/${groupId}/move`, {
      method: 'POST',
      body: JSON.stringify({ parent_group_id: parentGroupId }),
    }),

  groups: (platformId: string, q = '') =>
    getJSON<Page<Group>>(`/platform-admin/${platformId}/groups?q=${encodeURIComponent(q)}&limit=100`),
  /** CSV export with the same filters; the server sets the filename. */

  updateGroup: (platformId: string, groupId: string, body: { name?: string; description?: string; is_public?: boolean; member_filter?: MemberFilterInput; clear_member_filter?: boolean }) =>
    getJSON<Group>(`/platform-admin/${platformId}/groups/${groupId}`, { method: 'PATCH', body: JSON.stringify(body) }),

  createGroup: (platformId: string, body: {
    code: string; name: string; description?: string; parent_group_id?: string
    is_public?: boolean
    inclusions?: { source_group_id: string; mode: 'LIVE' | 'FROZEN' }[]
    member_filter?: MemberFilterInput
  }) => getJSON<Group>(`/platform-admin/${platformId}/groups`, { method: 'POST', body: JSON.stringify(body) }),

  groupSources: (platformId: string, q = '') =>
    getJSON<Page<Group>>(`/platform-admin/${platformId}/group-sources?q=${encodeURIComponent(q)}&limit=200`),

  groupSourceMembers: (platformId: string, sourceGroupId: string, q = '') =>
    getJSON<Page<GroupMember>>(`/platform-admin/${platformId}/group-sources/${sourceGroupId}/members?q=${encodeURIComponent(q)}&limit=200`),

  groupInclusions: (platformId: string, groupId: string) =>
    getJSON<{ items: GroupInclusion[] }>(`/platform-admin/${platformId}/groups/${groupId}/inclusions`),

  createGroupInclusion: (platformId: string, groupId: string, body: { source_group_id: string; mode: 'LIVE' | 'FROZEN' }) =>
    getJSON<GroupInclusion>(`/platform-admin/${platformId}/groups/${groupId}/inclusions`, { method: 'POST', body: JSON.stringify(body) }),

  freezeInclusion: (platformId: string, groupId: string, inclusionId: string) =>
    getJSON(`/platform-admin/${platformId}/groups/${groupId}/inclusions/${inclusionId}/freeze`, { method: 'POST' }),

  resumeInclusion: (platformId: string, groupId: string, inclusionId: string) =>
    getJSON(`/platform-admin/${platformId}/groups/${groupId}/inclusions/${inclusionId}/resume`, { method: 'POST' }),

  deleteInclusion: (platformId: string, groupId: string, inclusionId: string) =>
    getJSON<void>(`/platform-admin/${platformId}/groups/${groupId}/inclusions/${inclusionId}`, { method: 'DELETE' }),

  previewMemberFilter: (platformId: string, filter: GroupMemberFilter) =>
    getJSON<Page<AdminUser>>(`/platform-admin/${platformId}/groups/member-filter/preview?limit=100`, { method: 'POST', body: JSON.stringify(filter) }),

  applyMemberFilter: (platformId: string, groupId: string, filter: GroupMemberFilter) =>
    getJSON<{ added: number }>(`/platform-admin/${platformId}/groups/${groupId}/members/filter`, { method: 'POST', body: JSON.stringify(filter) }),

  memberFilterDiff: (platformId: string, groupId: string, filter: GroupMemberFilter) =>
    getJSON<{ added: AdminUser[]; removed: AdminUser[]; added_total: number; removed_total: number }>(`/platform-admin/${platformId}/groups/${groupId}/member-filter/diff`, { method: 'POST', body: JSON.stringify(filter) }),

  adminMemberFilterDiff: (groupId: string, filter: GroupMemberFilter) =>
    getJSON<{ added: AdminUser[]; removed: AdminUser[]; added_total: number; removed_total: number }>(`/groups/${groupId}/member-filter/diff`, { method: 'POST', body: JSON.stringify(filter) }),

  memberFilterImpact: (platformId: string, groupId: string, filter: GroupMemberFilter) =>
    getJSON<{ added: number; removed: number }>(`/platform-admin/${platformId}/groups/${groupId}/member-filter/impact`, { method: 'POST', body: JSON.stringify(filter) }),

  groupFilterTemplates: (platformId?: string) =>
    getJSON<{ items: FilterTemplate[] }>(`/group-filter-templates${platformId ? `?platform_id=${encodeURIComponent(platformId)}` : ''}`),

  platformCreateFilterTemplate: (platformId: string, name: string, member_filter: MemberFilterInput) =>
    getJSON<FilterTemplate>(`/platform-admin/${platformId}/filter-templates`, { method: 'POST', body: JSON.stringify({ name, member_filter }) }),

  platformDeleteFilterTemplate: (platformId: string, id: string) =>
    getJSON<void>(`/platform-admin/${platformId}/filter-templates/${id}`, { method: 'DELETE' }),

  adminCreateFilterTemplate: (name: string, member_filter: MemberFilterInput) =>
    getJSON<FilterTemplate>('/group-filter-templates', { method: 'POST', body: JSON.stringify({ name, member_filter }) }),

  adminDeleteFilterTemplate: (id: string) => getJSON<void>(`/group-filter-templates/${id}`, { method: 'DELETE' }),

  adminRenameFilterTemplate: (id: string, name: string) =>
    getJSON<void>(`/group-filter-templates/${id}`, { method: 'PATCH', body: JSON.stringify({ name }) }),

  platformRenameFilterTemplate: (platformId: string, id: string, name: string) =>
    getJSON<void>(`/platform-admin/${platformId}/filter-templates/${id}`, { method: 'PATCH', body: JSON.stringify({ name }) }),

  adminGlobalGroups: (q = '') =>
    getJSON<Page<Group>>(`/groups?group_type=GLOBAL&q=${encodeURIComponent(q)}&limit=200`),

  adminCreateGlobalGroup: (body: {
    code: string; name: string; description?: string; parent_group_id?: string
    inclusions?: { source_group_id: string; mode: 'LIVE' | 'FROZEN' }[]
    member_filter?: MemberFilterInput
  }) => getJSON<Group>(`/groups`, { method: 'POST', body: JSON.stringify({ ...body, group_type: 'GLOBAL' }) }),

  adminPreviewMemberFilter: (filter: GroupMemberFilter) =>
    getJSON<Page<AdminUser>>(`/groups/member-filter/preview?limit=100`, { method: 'POST', body: JSON.stringify(filter) }),

  adminApplyMemberFilter: (groupId: string, filter: GroupMemberFilter) =>
    getJSON<{ added: number }>(`/groups/${groupId}/members/filter`, { method: 'POST', body: JSON.stringify(filter) }),

  adminMemberFilterImpact: (groupId: string, filter: GroupMemberFilter) =>
    getJSON<{ added: number; removed: number }>(`/groups/${groupId}/member-filter/impact`, { method: 'POST', body: JSON.stringify(filter) }),

  adminGroupMembers: (groupId: string, q = '') =>
    getJSON<Page<GroupMember>>(`/groups/${groupId}/members?q=${encodeURIComponent(q)}&limit=200`),

  adminAddGroupMember: (groupId: string, userId: string) =>
    getJSON<GroupMember>(`/groups/${groupId}/members`, { method: 'POST', body: JSON.stringify({ user_id: userId }) }),

  adminRemoveGroupMember: (groupId: string, userId: string) =>
    getJSON<void>(`/groups/${groupId}/members/${userId}`, { method: 'DELETE' }),

  adminGroupInclusions: (groupId: string) => getJSON<{ items: GroupInclusion[] }>(`/groups/${groupId}/inclusions`),

  adminUpdateGlobalGroup: (groupId: string, body: { name?: string; description?: string; is_public?: boolean; member_filter?: MemberFilterInput; clear_member_filter?: boolean }) =>
    getJSON<Group>(`/groups/${groupId}`, { method: 'PATCH', body: JSON.stringify(body) }),

  adminDeleteGlobalGroup: (groupId: string) =>
    getJSON<{ status: string }>(`/groups/${groupId}`, { method: 'DELETE' }),

  adminDisableGroup: (groupId: string) =>
    getJSON<void>(`/groups/${groupId}/disable`, { method: 'POST' }),

  adminEnableGroup: (groupId: string) =>
    getJSON<void>(`/groups/${groupId}/enable`, { method: 'POST' }),

  adminGroupSources: (q = '') => getJSON<Page<Group>>(`/group-sources?q=${encodeURIComponent(q)}&limit=200`),

  adminCreateInclusion: (groupId: string, body: { source_group_id: string; mode: 'LIVE' | 'FROZEN' }) =>
    getJSON<GroupInclusion>(`/groups/${groupId}/inclusions`, { method: 'POST', body: JSON.stringify(body) }),

  adminInclusionAction: (groupId: string, inclusionId: string, action: 'freeze' | 'resume') =>
    getJSON(`/groups/${groupId}/inclusions/${inclusionId}/${action}`, { method: 'POST' }),

  adminDeleteInclusion: (groupId: string, inclusionId: string) =>
    getJSON<void>(`/groups/${groupId}/inclusions/${inclusionId}`, { method: 'DELETE' }),

  deleteGroup: (platformId: string, groupId: string) =>
    getJSON<{ status: string }>(`/platform-admin/${platformId}/groups/${groupId}`, { method: 'DELETE' }),

  disableGroup: (platformId: string, groupId: string) =>
    getJSON<void>(`/platform-admin/${platformId}/groups/${groupId}/disable`, { method: 'POST' }),

  enableGroup: (platformId: string, groupId: string) =>
    getJSON<void>(`/platform-admin/${platformId}/groups/${groupId}/enable`, { method: 'POST' }),

  groupMembers: (platformId: string, groupId: string, q = '', offset = 0) =>
    getJSON<Page<GroupMember>>(
      `/platform-admin/${platformId}/groups/${groupId}/members?q=${encodeURIComponent(q)}&limit=200&offset=${offset}`,
    ),
  /** Every member of a group, not just the first page. */

  allGroupMembers: async (platformId: string, groupId: string, q = '') => {
    const items: GroupMember[] = []
    let total = 0
    for (let page = 0; page < 10; page++) {
      const res = await getJSON<Page<GroupMember>>(
        `/platform-admin/${platformId}/groups/${groupId}/members?q=${encodeURIComponent(q)}&limit=200&offset=${items.length}`,
      )
      total = res.total
      items.push(...(res.items ?? []))
      if (items.length >= total || !res.items?.length) break
    }
    return { items, total }
  },

  addMember: (platformId: string, groupId: string, userId: string) =>
    getJSON<void>(`/platform-admin/${platformId}/groups/${groupId}/members`, { method: 'POST', body: JSON.stringify({ user_id: userId }) }),

  removeMember: (platformId: string, groupId: string, userId: string) =>
    getJSON<void>(`/platform-admin/${platformId}/groups/${groupId}/members/${userId}`, { method: 'DELETE' }),
}
