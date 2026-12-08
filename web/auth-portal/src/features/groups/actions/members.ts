import { toast } from 'sonner'
import { api, type AdminUser, type LegacyMemberFilter, type UserBinding } from '../../../admin/api'
import { ruleErrorMessage } from '../../../admin/api/errors'

import type { CoreModel } from '../context'

/** Member roster, batch removal, member-level role grants and filter-driven adds. */
export function useMemberActions(core: CoreModel) {
  const {
    setSelectedIds, setAnchorId, setBatchRemoveOpen, setRemovingMembers,
    setMemberPermOpen, setMemberPermLoading, setMemberPermSaving, memberPermScope,
    setMemberPermScope, memberPermStates, setMemberPermStates, memberPermHave,
    setMemberPermHave, setMembers, memberSet, setMemberTick, filterPrefix,
    filterFrom, filterTo, filterSource, filterPlatformOnly, setFilterCount,
    platformId, roles, activeGroup, selectedMemberIds
  } = core

  const openMemberPermissions = async () => {
    if (!activeGroup || selectedMemberIds.size === 0) return
    const scopeType = 'GLOBAL'
    const scopeId: string | null = null
    setMemberPermScope({ type: scopeType, id: scopeId })
    setMemberPermOpen(true)
    setMemberPermLoading(true)
    try {
      const page = await api.userBindings(platformId, [...selectedMemberIds])
      const have = new Map<string, Set<string>>()
      for (const b of page.items as UserBinding[]) {
        if (b.status !== 'active' || b.scope_type !== scopeType) continue
        if ((b.scope_id ?? null) !== scopeId) continue
        const set = have.get(b.role_id) ?? new Set<string>()
        set.add(b.user_id)
        have.set(b.role_id, set)
      }
      const states = new Map<string, 'all' | 'some' | 'none'>()
      for (const r of roles) {
        const n = have.get(r.id)?.size ?? 0
        states.set(r.id, n === 0 ? 'none' : n === selectedMemberIds.size ? 'all' : 'some')
      }
      setMemberPermHave(have)
      setMemberPermStates(states)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not load member permissions')
      setMemberPermOpen(false)
    } finally {
      setMemberPermLoading(false)
    }
  }

  const applyMemberPermissions = async () => {
    if (!activeGroup || selectedMemberIds.size === 0) return
    setMemberPermSaving(true)
    try {
      // Every role's delta in parallel: one wave instead of N round trips.
      const work: Promise<unknown>[] = []
      for (const r of roles) {
        const state = memberPermStates.get(r.id)
        const have = memberPermHave.get(r.id) ?? new Set<string>()
        if (state === 'all') {
          const missing = [...selectedMemberIds].filter((id) => !have.has(id))
          if (missing.length) {
            work.push(api.grantUserBindings(platformId, {
              user_ids: missing, role_id: r.id,
              scope_type: memberPermScope.type, scope_id: memberPermScope.id,
            }))
          }
        } else if (state === 'none') {
          const present = [...have]
          if (present.length) {
            work.push(api.revokeUserBindings(platformId, {
              user_ids: present, role_id: r.id,
              scope_type: memberPermScope.type, scope_id: memberPermScope.id,
            }))
          }
        }
      }
      await Promise.all(work)
      toast.success(work.length === 0 ? 'Nothing to change' : 'Member permissions updated')
      setMemberPermOpen(false)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not update member permissions')
    } finally {
      setMemberPermSaving(false)
    }
  }

  const removeSelectedMembers = async () => {
    if (!activeGroup || selectedMemberIds.size === 0) return
    setRemovingMembers(true)
    try {
      await Promise.all([...selectedMemberIds].map((userID) => api.removeMember(platformId, activeGroup.id, userID)))
      toast.success('Members removed')
      const page = await api.allGroupMembers(platformId, activeGroup.id)
      memberSet(activeGroup.id, page.items)
      setMemberTick((n) => n + 1)
      setMembers(page.items)
      setSelectedIds(new Set())
      setAnchorId(null)
      setBatchRemoveOpen(false)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not remove the members')
    } finally {
      setRemovingMembers(false)
    }
  }

  const buildMemberFilter = (): LegacyMemberFilter => {
    const f: LegacyMemberFilter = {}
    if (filterPrefix.trim()) f.employee_id_prefix = filterPrefix.trim()
    if (filterFrom.trim()) f.employee_id_from = filterFrom.trim()
    if (filterTo.trim()) f.employee_id_to = filterTo.trim()
    if (filterSource) f.source_group_id = filterSource
    if (filterPlatformOnly && platformId) f.platform_id = platformId
    return f
  }

  const previewFilter = async () => {
    if (!platformId) return
    try {
      const page = await api.previewMemberFilter(platformId, buildMemberFilter())
      setFilterCount(page.total)
    } catch (err) {
      toast.error(ruleErrorMessage(err, 'Could not preview members'))
    }
  }

  const addByFilter = async () => {
    if (!activeGroup) return
    try {
      const res = await api.applyMemberFilter(platformId, activeGroup.id, buildMemberFilter())
      toast.success(res.added === 0 ? 'No new members matched' : `Added ${res.added} member${res.added === 1 ? '' : 's'}`)
      setFilterCount(null)
      const p = await api.allGroupMembers(platformId, activeGroup.id)
      memberSet(activeGroup.id, p.items)
      setMemberTick((n) => n + 1)
      setMembers(p.items)
    } catch (err) {
      toast.error(ruleErrorMessage(err, 'Could not add members'))
    }
  }

  const addMember = async (u: AdminUser) => {
    if (!activeGroup) return
    try {
      await api.addMember(platformId, activeGroup.id, u.id)
      toast.success(`${u.display_name} added`)
      const p = await api.allGroupMembers(platformId, activeGroup.id)
      memberSet(activeGroup.id, p.items)
      setMemberTick((n) => n + 1)
      setMembers(p.items)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not add member')
    }
  }

  return {
    openMemberPermissions,
    applyMemberPermissions,
    removeSelectedMembers,
    buildMemberFilter,
    previewFilter,
    addByFilter,
    addMember,
  }
}
