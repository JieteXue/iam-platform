import { useEffect } from 'react'
import { toast } from 'sonner'
import type { Dispatch, SetStateAction } from 'react'
import { api, type Group, type GroupInclusion, type LegacyMemberFilter } from '../../../admin/api'
import { ruleErrorMessage } from '../../../admin/api/errors'
import { isEmptyFilter, normalizeLegacy as normalizeFilter, type FilterGroup } from '../../../admin/filter/types'

export interface RulesDeps {
  filterPrefix: string
  filterFrom: string
  filterTo: string
  filterSource: string
  setDraftFilter: Dispatch<SetStateAction<FilterGroup>>
  setDraftPreview: Dispatch<SetStateAction<{ count: number | null; names: string[] }>>
  setFreezeArm: Dispatch<SetStateAction<boolean>>
  setSaveArm: Dispatch<SetStateAction<boolean>>
  setDynamicOpen: Dispatch<SetStateAction<boolean>>
  setFilterCount: Dispatch<SetStateAction<number | null>>
  setBusy: Dispatch<SetStateAction<boolean>>
  setSourceOpen: Dispatch<SetStateAction<boolean>>
  setSourceId: Dispatch<SetStateAction<string>>
  setInclusions: Dispatch<SetStateAction<GroupInclusion[] | null>>
  previewGroup: Group | null
  activeGroup: Group | null
  draftFilter: FilterGroup
  draftImpact: { added: number; removed: number } | null
  saveArm: boolean
  sourceId: string
  sourceMode: 'LIVE' | 'FROZEN'
  reloadMembers: (id: string) => Promise<void>
  loadGroups: () => Promise<void>
}

/** Smart-filter rules, membership-by-filter and inclusion writes for global groups. */
export function createRules(deps: RulesDeps) {
  const { filterPrefix, filterFrom, filterTo, filterSource, setDraftFilter, setDraftPreview, setFreezeArm, setSaveArm, setDynamicOpen, setFilterCount, setBusy, setSourceOpen, setSourceId, setInclusions, previewGroup, activeGroup, draftFilter, draftImpact, saveArm, sourceId, sourceMode, reloadMembers, loadGroups } = deps
  const filterBody = (): LegacyMemberFilter => {
    const f: LegacyMemberFilter = {}
    if (filterPrefix.trim()) f.employee_id_prefix = filterPrefix.trim()
    if (filterFrom.trim()) f.employee_id_from = filterFrom.trim()
    if (filterTo.trim()) f.employee_id_to = filterTo.trim()
    if (filterSource) f.source_group_id = filterSource
    return f
  }

  const openDynamic = (g: Group) => {
    setDraftFilter(normalizeFilter(g.member_filter))
    setDraftPreview({ count: null, names: [] })
    setFreezeArm(false)
    setSaveArm(false)
    setDynamicOpen(true)
  }
  const saveDynamic = async (clear: boolean) => {
    if (!previewGroup) return
    // Empty draft = no rule; "Turn off" is the explicit removal path.
    if (!clear && isEmptyFilter(draftFilter)) return
    try {
      if (clear || isEmptyFilter(draftFilter)) {
        await api.adminUpdateGlobalGroup(previewGroup.id, { clear_member_filter: true })
        toast.success('Smart filter removed')
      } else {
        await api.adminUpdateGlobalGroup(previewGroup.id, { member_filter: draftFilter })
        toast.success('Smart filter saved')
      }
      setDynamicOpen(false)
      await loadGroups()
    } catch (err) {
      toast.error(ruleErrorMessage(err, 'Could not save the smart filter'))
    }
  }

  const requestSave = () => {
    if (isEmptyFilter(draftFilter)) return
    if (draftImpact && draftImpact.removed > 0 && !saveArm) { setSaveArm(true); return }
    void saveDynamic(false)
  }

  const freezeToStatic = async () => {
    if (!previewGroup || isEmptyFilter(draftFilter)) return
    try {
      const applied = await api.adminApplyMemberFilter(previewGroup.id, draftFilter)
      await api.adminUpdateGlobalGroup(previewGroup.id, { clear_member_filter: true })
      toast.success(`Froze ${applied.added} ${applied.added === 1 ? 'member' : 'members'} · rule removed`)
      setFreezeArm(false)
      setDynamicOpen(false)
      await loadGroups()
    } catch (err) {
      toast.error(ruleErrorMessage(err, 'Could not freeze the group'))
    }
  }

  const previewFilter = async () => {
    try { const page = await api.adminPreviewMemberFilter(filterBody()); setFilterCount(page.total) }
    catch (err) { toast.error(ruleErrorMessage(err, 'Could not preview')) }
  }
  const addByFilter = async () => {
    const target = previewGroup ?? activeGroup
    if (!target) return
    setBusy(true)
    try {
      const res = await api.adminApplyMemberFilter(target.id, filterBody())
      toast.success(res.added === 0 ? 'No new members matched' : `Added ${res.added} member${res.added === 1 ? '' : 's'}`)
      setFilterCount(null)
      await reloadMembers(target.id)
    } catch (err) { toast.error(ruleErrorMessage(err, 'Could not add members')) }
    finally { setBusy(false) }
  }
  const addSource = async () => {
    const target = previewGroup ?? activeGroup
    if (!target || !sourceId) return
    setBusy(true)
    try {
      await api.adminCreateInclusion(target.id, { source_group_id: sourceId, mode: sourceMode })
      toast.success('Included group added')
      setSourceOpen(false); setSourceId('')
      const p = await api.adminGroupInclusions(target.id)
      setInclusions(p.items ?? [])
      await reloadMembers(target.id)
    } catch (err) { toast.error(ruleErrorMessage(err, 'Could not include the group')) }
    finally { setBusy(false) }
  }
  const sourceAction = async (inc: GroupInclusion, action: 'freeze' | 'resume' | 'delete') => {
    if (!previewGroup) return
    try {
      if (action === 'delete') await api.adminDeleteInclusion(previewGroup.id, inc.id)
      else await api.adminInclusionAction(previewGroup.id, inc.id, action)
      toast.success(action === 'delete' ? 'Inclusion removed' : action === 'freeze' ? 'Snapshot frozen' : 'Following live again')
      const p = await api.adminGroupInclusions(previewGroup.id)
      setInclusions(p.items ?? [])
      await reloadMembers(previewGroup.id)
    } catch (err) { toast.error(err instanceof Error ? err.message : 'Could not update the inclusion') }
  }
  return { filterBody, openDynamic, saveDynamic, requestSave, freezeToStatic, previewFilter, addByFilter, addSource, sourceAction }
}

export interface RulePreviewDeps {
  dynamicOpen: boolean
  previewGroup: Group | null
  draftFilter: FilterGroup
  setDraftImpact: Dispatch<SetStateAction<{ added: number; removed: number } | null>>
  setDraftPreview: Dispatch<SetStateAction<{ count: number | null; names: string[] }>>
  creating: boolean
  createMemberMode: 'static' | 'live' | 'snapshot'
  createFilter: FilterGroup
  setCreatePreview: Dispatch<SetStateAction<{ count: number | null; names: string[] }>>
}

/** Debounced rule previews for the smart-filter and create dialogs. */
export function useRulePreviews(deps: RulePreviewDeps) {
  const { dynamicOpen, previewGroup, draftFilter, setDraftImpact, setDraftPreview, creating, createMemberMode, createFilter, setCreatePreview } = deps
    useEffect(() => {
    if (!dynamicOpen || !previewGroup || isEmptyFilter(draftFilter)) { setDraftImpact(null); return }
    const t = window.setTimeout(() => {
      api.adminMemberFilterImpact(previewGroup.id, draftFilter).then(setDraftImpact).catch(() => setDraftImpact(null))
    }, 400)
    return () => window.clearTimeout(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dynamicOpen, draftFilter, previewGroup?.id])

  useEffect(() => {
    if (!dynamicOpen) return
    if (isEmptyFilter(draftFilter)) { setDraftPreview({ count: 0, names: [] }); return }
    const t = window.setTimeout(() => {
      api.adminPreviewMemberFilter(draftFilter)
        .then((p) => setDraftPreview({ count: p.total, names: p.items.slice(0, 6).map((u) => u.display_name || u.username) }))
        .catch(() => setDraftPreview({ count: null, names: [] }))
    }, 350)
    return () => window.clearTimeout(t)
  }, [dynamicOpen, draftFilter])

  useEffect(() => {
    if (!creating || createMemberMode === 'static' || isEmptyFilter(createFilter)) { setCreatePreview({ count: 0, names: [] }); return }
    const t = window.setTimeout(() => {
      api.adminPreviewMemberFilter(createFilter)
        .then((p) => setCreatePreview({ count: p.total, names: p.items.slice(0, 6).map((u) => u.display_name || u.username) }))
        .catch(() => setCreatePreview({ count: null, names: [] }))
    }, 400)
    return () => window.clearTimeout(t)
  }, [creating, createMemberMode, createFilter])
}
