import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { api, type Group, type GroupInclusion } from '../../../admin/api'
import { ruleErrorMessage } from '../../../admin/api/errors'
import { emptyFilter, isEmptyFilter, normalizeLegacy as normalizeFilter, type FilterGroup } from '../../../admin/filter/types'

import type { CoreModel } from '../context'

/** Group lifecycle (create/rename/move/duplicate/delete), smart filters and inclusions. */
export function useGroupActions(core: CoreModel) {
  const {
    path, setPath, setFocusCol, preview, setPreview, creating, setCreating, name,
    setName, code, setCode, groupParentId, setGroupParentId, deleteTarget,
    setDeleteTarget, moveTarget, setMoveTarget, moveParent, setMoveParent,
    duplicateTarget, setDuplicateTarget, dupCode, dupName, setDeleting, groupEditor,
    setGroupEditor, groupNameInput, setGroupNameInput, setSaving, saving, setMembers,
    memberSet, setMemberTick, isPublic, setIsPublic, createSourceId,
    setCreateSourceId, createMode, setCreateMode, createMemberMode,
    setCreateMemberMode, createFilter, setCreateFilter, setCreatePreview,
    setInclusions, setSourceOpen, sourceId, setSourceId, sourceMode, platformId, load,
    activeGroup, previewGroup
  } = core

  const toggle = async (g: Group, on: boolean) => {
    try {
      if (on) await api.enableGroup(platformId, g.id)
      else await api.disableGroup(platformId, g.id)
      toast.success(on ? 'Group enabled' : 'Group disabled')
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Action failed')
    }
  }

  const togglePublic = async (g: Group, on: boolean) => {
    try {
      await api.updateGroup(platformId, g.id, { is_public: on } as { is_public?: boolean })
      toast.success(on ? 'Group is now public' : 'Group is now private')
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not change visibility')
    }
  }

  const openGroupCreate = () => {
    const parentGroup = previewGroup ?? activeGroup
    setGroupParentId(parentGroup?.id ?? '')
    setIsPublic(false)
    setCreateSourceId('')
    setCreateMode('SNAPSHOT')
    setCreateMemberMode('static')
    setCreateFilter(emptyFilter())
    setCreating(true)
  }

  const duplicateGroup = async () => {
    if (!duplicateTarget) return
    setSaving(true)
    try {
      await api.duplicateGroup(platformId, duplicateTarget.id, { code: dupCode.trim(), name: dupName.trim() })
      toast.success('Group duplicated')
      setDuplicateTarget(null)
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not duplicate the group')
    } finally {
      setSaving(false)
    }
  }

  const moveGroup = async () => {
    if (!moveTarget) return
    setSaving(true)
    try {
      await api.moveGroup(platformId, moveTarget.id, moveParent || null)
      toast.success('Group moved')
      setMoveTarget(null)
      setMoveParent('')
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not move the group')
    } finally {
      setSaving(false)
    }
  }

  const deleteGroup = async () => {
    if (!deleteTarget) return
    const target = deleteTarget
    setDeleting(true)
    try {
      await api.deleteGroup(platformId, target.id)
      toast.success('Group deleted')
      setDeleteTarget(null)
      await load()
      const last = path[path.length - 1]
      if (last?.kind === 'group' && last.id === target.id) {
        const nextPath = path.slice(0, -1)
        setPath(nextPath)
        setFocusCol(Math.max(0, path.length - 2))
        const parent = nextPath[nextPath.length - 1]
        setPreview(parent ? { kind: parent.kind, id: parent.id } : null)
      } else if (preview?.kind === 'group' && preview.id === target.id) {
        setPreview(null)
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not delete the group')
    } finally {
      setDeleting(false)
    }
  }

  const [dynamicOpen, setDynamicOpen] = useState(false)
  const [draftFilter, setDraftFilter] = useState<FilterGroup>(emptyFilter())
  const [draftPreview, setDraftPreview] = useState<{ count: number | null; names: string[] }>({ count: null, names: [] })
  const [freezeArm, setFreezeArm] = useState(false)
  const [draftImpact, setDraftImpact] = useState<{ added: number; removed: number } | null>(null)
  const [saveArm, setSaveArm] = useState(false)

  const openDynamic = (g: Group) => {
    setDraftFilter(normalizeFilter(g.member_filter))
    setDraftPreview({ count: null, names: [] })
    setFreezeArm(false)
    setSaveArm(false)
    setDynamicOpen(true)
  }

  const saveDynamic = async (clear: boolean) => {
    if (!previewGroup) return
    // An empty draft is not a rule: "Turn off" is the explicit way to clear it.
    if (!clear && isEmptyFilter(draftFilter)) return
    try {
      if (clear || isEmptyFilter(draftFilter)) {
        await api.updateGroup(platformId, previewGroup.id, { clear_member_filter: true })
        toast.success('Smart filter removed')
      } else {
        await api.updateGroup(platformId, previewGroup.id, { member_filter: draftFilter })
        toast.success('Smart filter saved')
      }
      setDynamicOpen(false)
      await load()
    } catch (err) {
      toast.error(ruleErrorMessage(err, 'Could not save the smart filter'))
    }
  }

    useEffect(() => {
    if (!dynamicOpen || !platformId || !previewGroup || isEmptyFilter(draftFilter)) { setDraftImpact(null); return }
    const t = window.setTimeout(() => {
      api.memberFilterImpact(platformId, previewGroup.id, draftFilter).then(setDraftImpact).catch(() => setDraftImpact(null))
    }, 400)
    return () => window.clearTimeout(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dynamicOpen, draftFilter, previewGroup?.id, platformId])

  useEffect(() => {
    if (!dynamicOpen || !platformId) return
    if (isEmptyFilter(draftFilter)) { setDraftPreview({ count: 0, names: [] }); return }
    const t = window.setTimeout(() => {
      api.previewMemberFilter(platformId, draftFilter)
        .then((p) => setDraftPreview({ count: p.total, names: p.items.slice(0, 6).map((u) => u.display_name || u.username) }))
        .catch(() => setDraftPreview({ count: null, names: [] }))
    }, 350)
    return () => window.clearTimeout(t)
  }, [dynamicOpen, draftFilter, platformId])

  useEffect(() => {
    if (!creating || createMemberMode === 'static' || !platformId || isEmptyFilter(createFilter)) { setCreatePreview({ count: 0, names: [] }); return }
    const t = window.setTimeout(() => {
      api.previewMemberFilter(platformId, createFilter)
        .then((p) => setCreatePreview({ count: p.total, names: p.items.slice(0, 6).map((u) => u.display_name || u.username) }))
        .catch(() => setCreatePreview({ count: null, names: [] }))
    }, 400)
    return () => window.clearTimeout(t)
  }, [creating, createMemberMode, createFilter, platformId])

  const requestSave = () => {
    if (isEmptyFilter(draftFilter)) return
    if (draftImpact && draftImpact.removed > 0 && !saveArm) { setSaveArm(true); return }
    void saveDynamic(false)
  }

  const freezeToStatic = async () => {
    if (!previewGroup || isEmptyFilter(draftFilter)) return
    try {
      const applied = await api.applyMemberFilter(platformId, previewGroup.id, draftFilter)
      await api.updateGroup(platformId, previewGroup.id, { clear_member_filter: true })
      toast.success(`Froze ${applied.added} ${applied.added === 1 ? 'member' : 'members'} · rule removed`)
      setFreezeArm(false)
      setDynamicOpen(false)
      await load()
    } catch (err) {
      toast.error(ruleErrorMessage(err, 'Could not freeze the group'))
    }
  }

  const reloadInclusions = async (groupId: string) => {
    try {
      const page = await api.groupInclusions(platformId, groupId)
      setInclusions(page.items ?? [])
    } catch {
      setInclusions([])
    }
  }

  const addInclusion = async () => {
    if (!previewGroup || !sourceId) return
    try {
      await api.createGroupInclusion(platformId, previewGroup.id, { source_group_id: sourceId, mode: sourceMode })
      toast.success('Included group added')
      setSourceOpen(false)
      setSourceId('')
      await reloadInclusions(previewGroup.id)
      const p = await api.allGroupMembers(platformId, previewGroup.id)
      memberSet(previewGroup.id, p.items)
      setMemberTick((n) => n + 1)
      if (activeGroup?.id === previewGroup.id) setMembers(p.items)
    } catch (err) {
      // 403 here means the source is no longer visible to this platform.
      toast.error(ruleErrorMessage(err, 'Could not include the group'))
    }
  }

  const inclusionAction = async (inc: GroupInclusion, action: 'freeze' | 'resume' | 'delete') => {
    if (!previewGroup) return
    try {
      if (action === 'freeze') await api.freezeInclusion(platformId, previewGroup.id, inc.id)
      if (action === 'resume') await api.resumeInclusion(platformId, previewGroup.id, inc.id)
      if (action === 'delete') await api.deleteInclusion(platformId, previewGroup.id, inc.id)
      toast.success(action === 'delete' ? 'Inclusion removed' : action === 'freeze' ? 'Included group frozen' : 'Inclusion resumed')
      await reloadInclusions(previewGroup.id)
      const p = await api.allGroupMembers(platformId, previewGroup.id)
      memberSet(previewGroup.id, p.items)
      setMemberTick((n) => n + 1)
      if (activeGroup?.id === previewGroup.id) setMembers(p.items)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not update the inclusion')
    }
  }

  const create = async () => {
    if (!name.trim() || !code.trim() || saving) return
    setSaving(true)
    try {
      const group = await api.createGroup(platformId, {
        code: code.trim(),
        name: name.trim(),
        parent_group_id: groupParentId || undefined,
        is_public: isPublic,
        inclusions: createSourceId ? [{
          source_group_id: createSourceId,
          mode: createMode === 'LIVE' ? 'LIVE' : 'FROZEN',
        }] : undefined,
        member_filter: createMemberMode === 'live' && !isEmptyFilter(createFilter) ? createFilter : undefined,
      })
      if (createMemberMode === 'snapshot' && !isEmptyFilter(createFilter)) {
        const applied = await api.applyMemberFilter(platformId, group.id, createFilter)
        toast.success(`Group created · ${applied.added} ${applied.added === 1 ? 'member' : 'members'} copied`)
      } else if (createMemberMode === 'live' && !isEmptyFilter(createFilter)) {
        toast.success('Group created · live rule enabled')
      } else {
        toast.success('Group created')
      }
      setCreating(false)
      setName('')
      setCode('')
      setIsPublic(false)
      setCreateSourceId('')
      setCreateMode('SNAPSHOT')
      setCreateMemberMode('static')
      setCreateFilter(emptyFilter())
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not create group')
    } finally {
      setSaving(false)
    }
  }

  const openSelectedEditor = () => {
    if (previewGroup) {
      setGroupNameInput(previewGroup.name)
      setIsPublic(Boolean(previewGroup.is_public))
      setGroupEditor(previewGroup)
    }
  }

  const saveGroupName = async () => {
    if (!groupEditor || !groupNameInput.trim() || saving) return
    setSaving(true)
    try {
      await api.updateGroup(platformId, groupEditor.id, { name: groupNameInput.trim(), is_public: isPublic } as { name?: string; is_public?: boolean })
      toast.success('Group renamed')
      await load()
      setGroupEditor(null)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not rename the group')
    } finally {
      setSaving(false)
    }
  }

  return {
    toggle,
    togglePublic,
    openGroupCreate,
    duplicateGroup,
    moveGroup,
    deleteGroup,
    dynamicOpen,
    setDynamicOpen,
    draftFilter,
    setDraftFilter,
    draftPreview,
    setDraftPreview,
    freezeArm,
    setFreezeArm,
    draftImpact,
    setDraftImpact,
    saveArm,
    setSaveArm,
    openDynamic,
    saveDynamic,
    requestSave,
    freezeToStatic,
    reloadInclusions,
    addInclusion,
    inclusionAction,
    create,
    openSelectedEditor,
    saveGroupName,
  }
}
