import { toast } from 'sonner'
import type { Dispatch, SetStateAction } from 'react'
import { type QueryClient } from '@tanstack/react-query'
import { api, type AdminUser, type Group, type GroupMember } from '../../../admin/api'
import { isEmptyFilter, type FilterGroup } from '../../../admin/filter/types'

export interface MutationDeps {
  queryClient: QueryClient
  code: string
  name: string
  parentId: string
  createSourceId: string
  createMode: 'LIVE' | 'FROZEN'
  createMemberMode: 'static' | 'live' | 'snapshot'
  createFilter: FilterGroup
  setCreating: Dispatch<SetStateAction<boolean>>
  setName: Dispatch<SetStateAction<string>>
  setCode: Dispatch<SetStateAction<string>>
  setParentId: Dispatch<SetStateAction<string>>
  setCreateSourceId: Dispatch<SetStateAction<string>>
  editing: Group | null
  editName: string
  setEditing: Dispatch<SetStateAction<Group | null>>
  deleteTarget: Group | null
  setDeleting: Dispatch<SetStateAction<boolean>>
  setDeleteTarget: Dispatch<SetStateAction<Group | null>>
  setPreview: Dispatch<SetStateAction<{ kind: 'group' | 'member'; id: string } | null>>
  setSelectedIds: (ids: Set<string>) => void
  setAnchorId: (id: string | null) => void
  setPath: Dispatch<SetStateAction<string[]>>
  previewGroup: Group | null
  activeGroup: Group | null
  setMemberQuery: Dispatch<SetStateAction<string>>
  setCandidates: Dispatch<SetStateAction<AdminUser[]>>
  reloadMembers: (id: string) => Promise<void>
  busy: boolean
  setBusy: Dispatch<SetStateAction<boolean>>
}

/** Group create / rename / delete / membership writes for global groups. */
export function createMutations(deps: MutationDeps) {
  const { queryClient, code, name, parentId, createSourceId, createMode, createMemberMode, createFilter, setCreating, setName, setCode, setParentId, setCreateSourceId, editing, editName, setEditing, deleteTarget, setDeleting, setDeleteTarget, setPreview, setSelectedIds, setAnchorId, setPath, previewGroup, activeGroup, setMemberQuery, setCandidates, reloadMembers, busy, setBusy } = deps
  const loadGroups = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['global-groups'] }),
      queryClient.invalidateQueries({ queryKey: ['group-sources'] }),
    ])
  }

  const create = async () => {
    if (!name.trim() || !code.trim() || busy) return
    setBusy(true)
    try {
      const group = await api.adminCreateGlobalGroup({
        code: code.trim(), name: name.trim(), parent_group_id: parentId || undefined,
        inclusions: createSourceId ? [{ source_group_id: createSourceId, mode: createMode }] : undefined,
        member_filter: createMemberMode === 'live' && !isEmptyFilter(createFilter) ? createFilter : undefined,
      })
      if (createMemberMode === 'snapshot' && !isEmptyFilter(createFilter)) {
        const applied = await api.adminApplyMemberFilter(group.id, createFilter)
        toast.success(`Global group created · ${applied.added} ${applied.added === 1 ? 'member' : 'members'} copied`)
      } else if (createMemberMode === 'live' && !isEmptyFilter(createFilter)) {
        toast.success('Global group created · live rule enabled')
      } else {
        toast.success('Global group created')
      }
      setCreating(false); setName(''); setCode(''); setParentId(''); setCreateSourceId('')
      await loadGroups()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not create the group')
    } finally {
      setBusy(false)
    }
  }

  const saveRename = async () => {
    if (!editing || busy) return
    setBusy(true)
    try {
      await api.adminUpdateGlobalGroup(editing.id, { name: editName.trim() })
      toast.success('Group renamed')
      setEditing(null)
      await loadGroups()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not rename the group')
    } finally {
      setBusy(false)
    }
  }

  const removeGroup = async () => {
    if (!deleteTarget) return
    const target = deleteTarget
    setDeleting(true)
    try {
      await api.adminDeleteGlobalGroup(target.id)
      toast.success('Group deleted')
      setDeleteTarget(null)
      setPreview(null)
      setSelectedIds(new Set())
      setAnchorId(null)
      setPath((p) => {
        const i = p.indexOf(target.id)
        return i === -1 ? p : p.slice(0, i)
      })
      await loadGroups()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not delete the group')
    } finally {
      setDeleting(false)
    }
  }

  const setGroupEnabled = async (g: Group, on: boolean) => {
    try {
      await (on ? api.adminEnableGroup(g.id) : api.adminDisableGroup(g.id))
      toast.success(on ? 'Group enabled' : 'Group disabled')
      await loadGroups()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not change the group status')
    }
  }

  const addMember = async (u: AdminUser) => {
    const target = previewGroup ?? activeGroup
    if (!target) return
    try {
      await api.adminAddGroupMember(target.id, u.id)
      toast.success(`${u.display_name} added`)
      setMemberQuery(''); setCandidates([])
      await reloadMembers(target.id)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not add the member')
    }
  }

  const removeMember = async (m: GroupMember) => {
    const target = previewGroup ?? activeGroup
    if (!target) return
    try {
      await api.adminRemoveGroupMember(target.id, m.user_id)
      toast.success('Member removed')
      await reloadMembers(target.id)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not remove the member')
    }
  }
  return { loadGroups, create, saveRename, removeGroup, setGroupEnabled, addMember, removeMember }
}
