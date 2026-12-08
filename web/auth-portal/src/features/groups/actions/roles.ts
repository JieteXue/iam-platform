import { toast } from 'sonner'
import { api, type Binding } from '../../../admin/api'

import type { CoreModel } from '../context'

/** Role bindings shown for the open group and its ancestors, plus grant/revoke. */
export function useRoleActions(core: CoreModel) {
  const {
    setBindingOpen, bindingRole, setBindingRole, bindingScope, setBindingScope,
    bindingOrg, setBindingOrg, setBindingSaving, queryClient, platformId, bindings,
    activeGroup, ancestorGroups
  } = core

  const groupBindings = activeGroup ? bindings.filter((b) => b.group_id === activeGroup.id && b.status === 'active') : []
  const inheritedBindings = activeGroup
    ? ancestorGroups(activeGroup).flatMap((from) =>
        bindings.filter((b) => b.group_id === from.id && b.status === 'active').map((b) => ({ b, from })),
      )
    : []
  const scopeLabel = (b: Binding) =>
    b.scope_type === 'GLOBAL' ? 'Platform' : b.scope_type.toLowerCase()

  const openBinding = () => {
    if (!activeGroup) return
    setBindingRole('')
    setBindingScope('GLOBAL')
    setBindingOrg('')
    setBindingOpen(true)
  }

  const grantBinding = async () => {
    if (!activeGroup || !bindingRole) return
    setBindingSaving(true)
    try {
      await api.bindGroup(platformId, {
        group_id: activeGroup.id,
        role_id: bindingRole,
        scope_type: bindingScope,
        scope_id: bindingScope === 'GLOBAL' ? null : bindingOrg || null,
      })
      toast.success('Permission granted')
      await queryClient.invalidateQueries({ queryKey: ['bindings', platformId] })
      setBindingOpen(false)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not grant the permission')
    } finally {
      setBindingSaving(false)
    }
  }

  const revokeBinding = async (b: Binding) => {
    try {
      await api.revokeBinding(platformId, b.id)
      toast.success('Permission revoked')
      await queryClient.invalidateQueries({ queryKey: ['bindings', platformId] })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not revoke the permission')
    }
  }

  return {
    groupBindings,
    inheritedBindings,
    scopeLabel,
    openBinding,
    grantBinding,
    revokeBinding,
  }
}
