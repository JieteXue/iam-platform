import { useEffect, useRef, useState } from 'react'
import { type ImperativePanelHandle } from 'react-resizable-panels'
import { api, type AdminUser, type Group, type GroupInclusion } from '../../../admin/api'
import { useFinderSelection } from '../../../admin/finder'
import { emptyFilter, type FilterGroup } from '../../../admin/filter/types'
import { useIsMobile } from '../../../admin/ui'
import { useGlobalGroupsData, useMemberCache } from './loading'
import { createFinderNav } from './nav'
import { createMutations } from './mutations'
import { createRules, useRulePreviews } from './rules'

/**
 * State, data and Finder navigation for the global-groups view.
 * Views read it through GlobalGroupsProvider; there are no props to thread.
 */
export function useGlobalGroupsModel() {
  const mobile = useIsMobile()
  const { q, setQ, debouncedQ, groupsQuery, sourcesQuery, groups, sources } = useGlobalGroupsData()
  const [path, setPath] = useState<string[]>([])
  const [focusCol, setFocusCol] = useState(0)
  const [preview, setPreview] = useState<{ kind: 'group' | 'member'; id: string } | null>(null)
  const { selectedIds, anchorId, setSelectedIds, setAnchorId, setFromMarquee, selectAll: selectAllRows, selectSingle: selectSingleRow, selectRange: selectRangeRows, toggleItem: toggleRow, clear: clearSelection } = useFinderSelection()
  const [memberFilter, setMemberFilter] = useState('')
  const [memberSource, setMemberSource] = useState<'all' | 'direct' | 'included' | 'rule'>('all')
  const [inclusions, setInclusions] = useState<GroupInclusion[] | null>(null)
  const { queryClient, memberKey, memberGet, memberHas, memberSet, allMemberValues, memberLoading, setMemberTick, ensureMembers, reloadMembers } = useMemberCache()
  const columnsRef = useRef<HTMLDivElement>(null)
  const typeahead = useRef({ buf: '', at: 0 })
  const previewPanel = useRef<ImperativePanelHandle>(null)
  const [infoOpen, setInfoOpen] = useState(false)

  const [creating, setCreating] = useState(false)
  const [createMemberMode, setCreateMemberMode] = useState<'static' | 'live' | 'snapshot'>('static')
  const [createFilter, setCreateFilter] = useState<FilterGroup>(emptyFilter())
  const [createPreview, setCreatePreview] = useState<{ count: number | null; names: string[] }>({ count: null, names: [] })
  const [name, setName] = useState('')
  const [code, setCode] = useState('')
  const [parentId, setParentId] = useState('')
  const [createSourceId, setCreateSourceId] = useState('')
  const [createMode, setCreateMode] = useState<'LIVE' | 'FROZEN'>('LIVE')
  const [sourceOpen, setSourceOpen] = useState(false)
  const [sourceId, setSourceId] = useState('')
  const [sourceMode, setSourceMode] = useState<'LIVE' | 'FROZEN'>('LIVE')
  const [memberOpen, setMemberOpen] = useState(false)
  const [memberQuery, setMemberQuery] = useState('')
  const [candidates, setCandidates] = useState<AdminUser[]>([])
  const [filterPrefix, setFilterPrefix] = useState('')
  const [filterFrom, setFilterFrom] = useState('')
  const [filterTo, setFilterTo] = useState('')
  const [filterSource, setFilterSource] = useState('')
  const [filterCount, setFilterCount] = useState<number | null>(null)
  const [dynamicOpen, setDynamicOpen] = useState(false)
  const [draftFilter, setDraftFilter] = useState<FilterGroup>(emptyFilter())
  const [draftPreview, setDraftPreview] = useState<{ count: number | null; names: string[] }>({ count: null, names: [] })
  const [freezeArm, setFreezeArm] = useState(false)
  const [draftImpact, setDraftImpact] = useState<{ added: number; removed: number } | null>(null)
  const [saveArm, setSaveArm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [editing, setEditing] = useState<Group | null>(null)
  const [editName, setEditName] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<Group | null>(null)
  const [deleting, setDeleting] = useState(false)

  const previewGroup = preview?.kind === 'group' ? (groups ?? []).find((g) => g.id === preview.id) ?? null : null
  const previewMember = preview?.kind === 'member'
    ? allMemberValues().find((m) => m.user_id === preview.id) ?? null
    : null
  const activeGroup = path.length ? (groups ?? []).find((g) => g.id === path[path.length - 1]) ?? null : null

  const { groupMatches, itemsIn, selectItem, choose, enterColumn, goUp, membersIn, goBackColumn } = createFinderNav({
    q, groups, path, setPath, focusCol, setFocusCol, preview, setPreview, setSelectedIds, setAnchorId,
    selectSingleRow, anchorId, memberGet, memberSource, memberFilter, mobile, setInfoOpen,
  })

  const { loadGroups, create, saveRename, removeGroup, setGroupEnabled, addMember, removeMember } = createMutations({
    queryClient, code, name, parentId, createSourceId, createMode, createMemberMode, createFilter, setCreating,
    setName, setCode, setParentId, setCreateSourceId, editing, editName, setEditing, deleteTarget, setDeleting,
    setDeleteTarget, setPreview, setSelectedIds, setAnchorId, setPath, previewGroup, activeGroup, setMemberQuery,
    setCandidates, reloadMembers, busy, setBusy,
  })

  const { filterBody, openDynamic, saveDynamic, requestSave, freezeToStatic, previewFilter, addByFilter, addSource, sourceAction } = createRules({
    filterPrefix, filterFrom, filterTo, filterSource, setDraftFilter, setDraftPreview, setFreezeArm, setSaveArm,
    setDynamicOpen, setFilterCount, setBusy, setSourceOpen, setSourceId, setInclusions, previewGroup, activeGroup,
    draftFilter, draftImpact, saveArm, sourceId, sourceMode, reloadMembers, loadGroups,
  })
  useRulePreviews({ dynamicOpen, previewGroup, draftFilter, setDraftImpact, setDraftPreview, creating, createMemberMode, createFilter, setCreatePreview })

  useEffect(() => {
    for (const id of path) ensureMembers(id)
    if (previewGroup) ensureMembers(previewGroup.id)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [path, previewGroup?.id])
  // Sources are visibility-scoped server side; refetch whenever a picker opens.
  useEffect(() => {
    if (sourceOpen || creating) void queryClient.invalidateQueries({ queryKey: ['group-sources'] })
  }, [sourceOpen, creating, queryClient])
  useEffect(() => {
    if (!previewGroup) { setInclusions(null); return }
    api.adminGroupInclusions(previewGroup.id).then((p) => setInclusions(p.items ?? [])).catch(() => setInclusions([]))
  }, [previewGroup?.id])
  useEffect(() => {
    if (memberQuery.trim().length < 2) { setCandidates([]); return }
    const timer = window.setTimeout(() => {
      api.users(memberQuery.trim(), '').then((p) => setCandidates(p.items.slice(0, 6))).catch(() => setCandidates([]))
    }, 200)
    return () => window.clearTimeout(timer)
  }, [memberQuery])

  useEffect(() => {
    const el = columnsRef.current
    if (!el) return
    const toEnd = () => el.scrollTo({ left: el.scrollWidth, behavior: 'smooth' })
    toEnd()
    const raf = window.requestAnimationFrame(toEnd)
    return () => window.cancelAnimationFrame(raf)
  }, [path.length])

  useEffect(() => {
    const root = columnsRef.current
    if (!root) return
    const row = root.querySelector<HTMLElement>(`[data-col="${focusCol}"] [data-selected="1"]`)
    row?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [path, focusCol, preview?.id])

  return {
    mobile, q, setQ, debouncedQ,
    groupsQuery, sourcesQuery, groups, sources,
    path, setPath, focusCol, setFocusCol,
    preview, setPreview, selectedIds, anchorId,
    setSelectedIds, setAnchorId, setFromMarquee, selectAllRows,
    selectSingleRow, selectRangeRows, toggleRow, clearSelection,
    memberFilter, setMemberFilter, memberSource, setMemberSource,
    inclusions, setInclusions, queryClient, memberKey,
    memberGet, memberHas, memberSet, allMemberValues,
    memberLoading, setMemberTick, columnsRef, typeahead,
    previewPanel, infoOpen, setInfoOpen, creating,
    setCreating, createMemberMode, setCreateMemberMode, createFilter,
    setCreateFilter, createPreview, setCreatePreview, name,
    setName, code, setCode, parentId,
    setParentId, createSourceId, setCreateSourceId, createMode,
    setCreateMode, sourceOpen, setSourceOpen, sourceId,
    setSourceId, sourceMode, setSourceMode, memberOpen,
    setMemberOpen, memberQuery, setMemberQuery, candidates,
    setCandidates, filterPrefix, setFilterPrefix, filterFrom,
    setFilterFrom, filterTo, setFilterTo, filterSource,
    setFilterSource, filterCount, setFilterCount, dynamicOpen,
    setDynamicOpen, draftFilter, setDraftFilter, draftPreview,
    setDraftPreview, freezeArm, setFreezeArm, draftImpact,
    setDraftImpact, saveArm, setSaveArm, busy,
    setBusy, editing, setEditing, editName,
    setEditName, deleteTarget, setDeleteTarget, deleting,
    setDeleting, previewGroup, previewMember, activeGroup,
    loadGroups, ensureMembers, reloadMembers, groupMatches,
    itemsIn, selectItem, choose, enterColumn,
    goUp, create, saveRename, removeGroup,
    setGroupEnabled, addMember, removeMember, filterBody,
    openDynamic, saveDynamic, requestSave, freezeToStatic,
    previewFilter, addByFilter, addSource, sourceAction,
    membersIn, goBackColumn
  }
}
