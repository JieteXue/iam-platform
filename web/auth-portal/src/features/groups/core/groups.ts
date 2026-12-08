import { useCallback, useEffect, useRef, useState } from 'react'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ImperativePanelHandle } from 'react-resizable-panels'
import { api, type AdminUser, type Platform, type Group, type GroupInclusion, type GroupMember } from '../../../admin/api'
import { useFinderSelection } from '../../../admin/finder'
import { emptyFilter, type FilterGroup } from '../../../admin/filter/types'
import { type FinderNode, type Preview } from '../../../admin/shared'
import { useIsMobile } from '../../../admin/ui'
import { useDebounced } from '../../../admin/hooks'

/**
 * State, data and derivation for the platform Groups view: the only place that
 * owns React state. actions.ts mutates it; tree.ts adds Finder navigation.
 */
export function useGroupsData(platforms: Platform[]) {
  const mobile = useIsMobile()
  const [path, setPath] = useState<FinderNode[]>([])
  const [focusCol, setFocusCol] = useState(0)
  const [preview, setPreview] = useState<Preview>(null)
  const [infoOpen, setInfoOpen] = useState(false)
  const [q, setQ] = useState('')
  const [creating, setCreating] = useState(false)
  const [name, setName] = useState('')
  const [code, setCode] = useState('')
  const [groupParentId, setGroupParentId] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<Group | null>(null)
  const [moveTarget, setMoveTarget] = useState<Group | null>(null)
  const [moveParent, setMoveParent] = useState('')
  const [duplicateTarget, setDuplicateTarget] = useState<Group | null>(null)
  const [dupCode, setDupCode] = useState('')
  const [dupName, setDupName] = useState('')
  const [deleting, setDeleting] = useState(false)
  const { selectedIds, anchorId, setSelectedIds, setAnchorId, setFromMarquee, selectAll: selectAllRows, selectSingle: selectSingleRow, selectRange: selectRangeRows, toggleItem: toggleRow, clear: clearSelection } = useFinderSelection()
  const [batchRemoveOpen, setBatchRemoveOpen] = useState(false)
  const [removingMembers, setRemovingMembers] = useState(false)
  const [memberPermOpen, setMemberPermOpen] = useState(false)
  const [memberPermLoading, setMemberPermLoading] = useState(false)
  const [memberPermSaving, setMemberPermSaving] = useState(false)
  const [memberPermScope, setMemberPermScope] = useState<{ type: string; id: string | null }>({ type: 'GLOBAL', id: null })
  const [memberPermStates, setMemberPermStates] = useState<Map<string, 'all' | 'some' | 'none'>>(new Map())
  const [memberPermHave, setMemberPermHave] = useState<Map<string, Set<string>>>(new Map())
  const [groupEditor, setGroupEditor] = useState<Group | null>(null)
  const [groupNameInput, setGroupNameInput] = useState('')
  const [saving, setSaving] = useState(false)
  const [bindingOpen, setBindingOpen] = useState(false)
  const [bindingRole, setBindingRole] = useState('')
  const [bindingScope, setBindingScope] = useState('GLOBAL')
  const [bindingOrg, setBindingOrg] = useState('')
  const [bindingSaving, setBindingSaving] = useState(false)
  const [members, setMembers] = useState<GroupMember[] | null>(null)
  const [memberFilter, setMemberFilter] = useState('')
  const [memberSource, setMemberSource] = useState<'all' | 'direct' | 'included' | 'rule'>('all')
  const [memberTotal, setMemberTotal] = useState(0)
  const [previewMembers, setPreviewMembers] = useState<GroupMember[] | null>(null)
  const queryClient = useQueryClient()
  const memberKey = (id: string) => ['group-members', platformId, id] as const
  const memberGet = (id: string) => queryClient.getQueryData<GroupMember[]>(memberKey(id)) ?? []
  const memberHas = (id: string) => queryClient.getQueryData(memberKey(id)) !== undefined
  const memberSet = (id: string, items: GroupMember[]) => queryClient.setQueryData(memberKey(id), items)

  const memberLoading = useRef(new Set<string>())
  const [, setMemberTick] = useState(0)
  const [candidates, setCandidates] = useState<AdminUser[]>([])
  const [memberQuery, setMemberQuery] = useState('')
  const [memberDialogOpen, setMemberDialogOpen] = useState(false)
  const [isPublic, setIsPublic] = useState(false)
  const [createSourceId, setCreateSourceId] = useState('')
  const [createMode, setCreateMode] = useState<'SNAPSHOT' | 'LIVE'>('SNAPSHOT')
  const [createMemberMode, setCreateMemberMode] = useState<'static' | 'live' | 'snapshot'>('static')
  const [createFilter, setCreateFilter] = useState<FilterGroup>(emptyFilter())
  const [createPreview, setCreatePreview] = useState<{ count: number | null; names: string[] }>({ count: null, names: [] })
  const [sources, setSources] = useState<Group[]>([])
  const [inclusions, setInclusions] = useState<GroupInclusion[] | null>(null)
  const [sourceOpen, setSourceOpen] = useState(false)
  const [sourceId, setSourceId] = useState('')
  const [sourceMode, setSourceMode] = useState<'LIVE' | 'FROZEN'>('LIVE')
  const [filterPrefix, setFilterPrefix] = useState('')
  const [filterFrom, setFilterFrom] = useState('')
  const [filterTo, setFilterTo] = useState('')
  const [filterSource, setFilterSource] = useState('')
  const [filterPlatformOnly, setFilterPlatformOnly] = useState(false)
  const [filterCount, setFilterCount] = useState<number | null>(null)

  const previewPanel = useRef<ImperativePanelHandle>(null)
  const typeahead = useRef({ buf: '', at: 0 })

  const platformId = path[0]?.kind === 'platform' ? path[0].id : ''
  const debouncedQ = useDebounced(q, 200)
  const groupsQuery = useQuery({
    queryKey: ['groups', platformId, debouncedQ],
    queryFn: () => api.groups(platformId, debouncedQ),
    enabled: Boolean(platformId),
    placeholderData: keepPreviousData,
  })
  const bindingsQuery = useQuery({
    queryKey: ['bindings', platformId],
    queryFn: () => api.bindings(platformId),
    enabled: Boolean(platformId),
  })
  const rolesQuery = useQuery({
    queryKey: ['roles', platformId],
    queryFn: () => api.roles(platformId),
    enabled: Boolean(platformId),
  })
  const groups = groupsQuery.data?.items ?? []
  const bindings = bindingsQuery.data?.items ?? []
  const roles = rolesQuery.data?.items ?? []
  const finderError = groupsQuery.isError
    ? (groupsQuery.error instanceof Error ? groupsQuery.error.message : 'Groups could not be loaded')
    : ''

  // withAccess=false keeps typing in the search box cheap: bindings and roles
  // only change when something is granted, not on every keystroke.
  const load = async (withAccess = true) => {
    if (!platformId) return
    await queryClient.invalidateQueries({ queryKey: ['groups', platformId] })
    if (withAccess) {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['bindings', platformId] }),
        queryClient.invalidateQueries({ queryKey: ['roles', platformId] }),
      ])
    }
  }

  // Inclusion sources are visibility-scoped server side; refresh them whenever a
  // picker opens so a group that was just published (or made private) is right.
  const refreshSources = useCallback(() => {
    if (!platformId) return
    api.groupSources(platformId).then((p) => setSources(p.items ?? [])).catch(() => setSources([]))
  }, [platformId])
  useEffect(() => {
    refreshSources()
  }, [refreshSources])
  useEffect(() => {
    if (sourceOpen || creating) refreshSources()
  }, [sourceOpen, creating, refreshSources])

  const previewGroupID = preview?.kind === 'group' ? preview.id : ''
  useEffect(() => {
    if (!platformId || !previewGroupID) {
      setInclusions(null)
      return
    }
    api.groupInclusions(platformId, previewGroupID).then((p) => setInclusions(p.items ?? [])).catch(() => setInclusions([]))
  }, [platformId, previewGroupID])

  // Picking another platform or changing the search resets the drill-down,
  // keeping the platform as the first column (Finder keeps the volume).
  useEffect(() => {
    const first = path[0]
    const next: FinderNode[] = first?.kind === 'platform' ? [{ kind: 'platform', id: first.id }] : []
    setPath(next)
    setPreview(next[0] ? { kind: next[0].kind, id: next[0].id } : null)
    setFocusCol(0)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q])

  // A platform can disappear when permissions change.
  useEffect(() => {
    const current = path[0]
    if (current?.kind === 'platform' && platforms.length && !platforms.some((p) => p.id === current.id)) {
      setPath([])
      setPreview(null)
      setFocusCol(0)
    }
  }, [platforms, path])

  const groupName = (id: string) => groups.find((g) => g.id === id)?.name ?? ''
  const platformName = platforms.find((p) => p.id === platformId)?.name ?? ''
  const lastName = path[path.length - 1]
  const activeGroup = lastName?.kind === 'group' ? groups.find((g) => g.id === lastName.id) ?? null : null
  const previewGroup = preview?.kind === 'group' ? groups.find((g) => g.id === preview.id) ?? null : null
  const previewMember = preview?.kind === 'member' ? members?.find((m) => m.user_id === preview.id) ?? null : null
  const previewPlatform = preview?.kind === 'platform'
    ? platforms.find((p) => p.id === preview.id) ?? null
    : platforms.find((p) => p.id === platformId) ?? null

  useEffect(() => {
    // Member-only state resets when the open folder changes. The column
    // selection is owned by choose()/keyboard handling and must survive a path
    // truncation, otherwise clicking a file loses its highlight immediately.
    setBatchRemoveOpen(false)
    setMemberPermOpen(false)
    setMemberDialogOpen(false)
    setMemberQuery('')
    setCandidates([])
    setMemberFilter('')
  }, [activeGroup?.id])

  // The preview (arrow keys) can point at a group that is not open; load its
  // roster lazily and keep it, so the member count is never another group's.
  useEffect(() => {
    const id = previewGroup?.id
    if (!id) {
      setPreviewMembers(null)
      return
    }
    if (memberHas(id)) {
      setPreviewMembers(memberGet(id))
      return
    }
    let alive = true
    setPreviewMembers(null)
    api.allGroupMembers(platformId, id)
      .then((p) => {
        memberSet(id, p.items)
        if (alive) setPreviewMembers(p.items)
      })
      .catch(() => alive && setPreviewMembers([]))
    return () => {
      alive = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [platformId, previewGroup?.id])

  useEffect(() => {
    if (!activeGroup) {
      setMembers(null)
      return
    }
    const filter = memberFilter.trim()
    if (filter) {
      // Filtering inside the open folder is a server query; the global search
      // box still belongs to group names.
      let alive = true
      const timer = window.setTimeout(() => {
        api.groupMembers(platformId, activeGroup.id, filter)
          .then((p) => { if (alive) setMembers(p.items ?? []) })
          .catch(() => { if (alive) setMembers([]) })
      }, 200)
      return () => { alive = false; window.clearTimeout(timer) }
    }
    // A late response for the group we just left must not paint its roster in
    // the column of the group we just opened (that showed the wrong people).
    let alive = true
    const groupID = activeGroup.id
    const cached = memberHas(groupID) ? memberGet(groupID) : null
    if (cached) {
      setMembers(cached)
      setMemberTotal(cached.length)
    } else {
      setMembers(null)
    }
    api.allGroupMembers(platformId, groupID).then((p) => {
      if (!alive) return
      memberSet(groupID, p.items)
      setMembers(p.items)
      setMemberTotal(p.total)
    }).catch(() => { if (alive) setMembers([]) })
    return () => { alive = false }
  }, [activeGroup, platformId, memberFilter])

  useEffect(() => {
    if (!memberQuery.trim() || memberQuery.trim().length < 2) {
      setCandidates([])
      return
    }
    const timer = window.setTimeout(() => {
      api.platformUsers(platformId, memberQuery.trim()).then((p) => setCandidates(p.items.slice(0, 5))).catch(() => setCandidates([]))
    }, 200)
    return () => window.clearTimeout(timer)
  }, [memberQuery, platformId])

  const topGroups = (parentID: string | null) => groups.filter((g) => (g.parent_group_id ?? null) === parentID && g.status !== 'deleted')

  /** Flatten a scope's groups so children follow their parent, indented. */
  const flattenGroups = (list: Group[]) => {
    const ids = new Set(list.map((g) => g.id))
    const out: { group: Group; depth: number }[] = []
    const seen = new Set<string>()
    const walk = (parentID: string | null, depth: number) => {
      list
        .filter((g) => (g.parent_group_id && ids.has(g.parent_group_id) ? g.parent_group_id : null) === parentID && !seen.has(g.id))
        .sort((a, b) => a.name.localeCompare(b.name))
        .forEach((g) => {
          seen.add(g.id)
          out.push({ group: g, depth })
          walk(g.id, depth + 1)
        })
    }
    walk(null, 0)
    list.filter((g) => !seen.has(g.id)).forEach((g) => out.push({ group: g, depth: 0 }))
    return out
  }

  const ancestorGroups = (g: Group) => {
    const out: Group[] = []
    const seen = new Set([g.id])
    let current = g
    while (current.parent_group_id) {
      const parent = groups.find((x) => x.id === current.parent_group_id && !seen.has(x.id))
      if (!parent) break
      out.push(parent)
      seen.add(parent.id)
      current = parent
    }
    return out
  }

  return {
    mobile, path, setPath, focusCol, setFocusCol, preview, setPreview, infoOpen,
    setInfoOpen, q, setQ, creating, setCreating, name, setName, code, setCode,
    groupParentId, setGroupParentId, deleteTarget, setDeleteTarget, moveTarget,
    setMoveTarget, moveParent, setMoveParent, duplicateTarget, setDuplicateTarget,
    dupCode, setDupCode, dupName, setDupName, deleting, setDeleting, selectedIds,
    anchorId, setSelectedIds, setAnchorId, setFromMarquee, selectAllRows,
    selectSingleRow, selectRangeRows, toggleRow, clearSelection, batchRemoveOpen,
    setBatchRemoveOpen, removingMembers, setRemovingMembers, memberPermOpen,
    setMemberPermOpen, memberPermLoading, setMemberPermLoading, memberPermSaving,
    setMemberPermSaving, memberPermScope, setMemberPermScope, memberPermStates,
    setMemberPermStates, memberPermHave, setMemberPermHave, groupEditor,
    setGroupEditor, groupNameInput, setGroupNameInput, saving, setSaving,
    bindingOpen, setBindingOpen, bindingRole, setBindingRole, bindingScope,
    setBindingScope, bindingOrg, setBindingOrg, bindingSaving, setBindingSaving,
    members, setMembers, memberFilter, setMemberFilter, memberSource,
    setMemberSource, memberTotal, setMemberTotal, previewMembers, setPreviewMembers,
    queryClient, memberKey, memberGet, memberHas, memberSet, memberLoading,
    setMemberTick, candidates, setCandidates, memberQuery, setMemberQuery,
    memberDialogOpen, setMemberDialogOpen, isPublic, setIsPublic, createSourceId,
    setCreateSourceId, createMode, setCreateMode, createMemberMode,
    setCreateMemberMode, createFilter, setCreateFilter, createPreview,
    setCreatePreview, sources, setSources, refreshSources, inclusions, setInclusions, sourceOpen,
    setSourceOpen, sourceId, setSourceId, sourceMode, setSourceMode, filterPrefix,
    setFilterPrefix, filterFrom, setFilterFrom, filterTo, setFilterTo, filterSource,
    setFilterSource, filterPlatformOnly, setFilterPlatformOnly, filterCount,
    setFilterCount, previewPanel, typeahead, platformId, debouncedQ, groupsQuery,
    bindingsQuery, rolesQuery, groups, bindings, roles, finderError, load,
    previewGroupID, groupName, platformName, lastName, activeGroup, previewGroup,
    previewMember, previewPlatform, topGroups, flattenGroups, ancestorGroups,
    platforms,
  }
}
