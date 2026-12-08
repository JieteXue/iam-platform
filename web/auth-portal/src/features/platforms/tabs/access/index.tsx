import { useRef, useState } from 'react'
import { toast } from 'sonner'
import { api, type Binding, type Permission, type PlatformSummary, type Role } from '../../../../admin/api'
import { Dialog, DialogContent, DialogTitle } from '../../../../components/ui/dialog'
import { Input } from '../../../../components/ui/input'
import { PillButton } from '../../../../admin/ui'
import { AddButton, Segmented } from '../../../../admin/ui'
import { NewRoleDialog, RoleEditorDialog, RolesSection } from './roles'
import { NewPermissionDialog, PermissionsSection } from './permissions'

/** Access tab: roles, permissions and the editors that maintain them. */
export function TabAccess({ platformId, summary, bindings, onRefresh }: {
  platformId: string
  summary: PlatformSummary
  bindings: Binding[]
  onRefresh: () => Promise<void>
}) {
  const [accessTab, setAccessTab] = useState<'roles' | 'permissions'>('roles')
  const [roleSel, setRoleSel] = useState<Set<string>>(new Set())
  const [permSel, setPermSel] = useState<Set<string>>(new Set())
  const [bulkBusy, setBulkBusy] = useState(false)

  const [roleEditor, setRoleEditor] = useState<Role | null>(null)
  const [rolePerms, setRolePerms] = useState<Set<string>>(new Set())
  const rolePermCache = useRef(new Map<string, string[]>())
  const [rolePermsLoading, setRolePermsLoading] = useState(false)
  const [permQuery, setPermQuery] = useState('')
  const [permListQuery, setPermListQuery] = useState('')
  const [roleSaving, setRoleSaving] = useState(false)

  const [newRoleOpen, setNewRoleOpen] = useState(false)
  const [newRoleCode, setNewRoleCode] = useState('')
  const [newRoleName, setNewRoleName] = useState('')
  const [newRoleDesc, setNewRoleDesc] = useState('')
  const [duplicatePerms, setDuplicatePerms] = useState<string[] | null>(null)

  const [newPermOpen, setNewPermOpen] = useState(false)
  const [newPermCode, setNewPermCode] = useState('')
  const [newPermName, setNewPermName] = useState('')
  const [newPermResource, setNewPermResource] = useState('')
  const [newPermAction, setNewPermAction] = useState('')

  const [busy, setBusy] = useState(false)

  // Rename / delete flows for roles and permissions.
  const [permEdit, setPermEdit] = useState<Permission | null>(null)
  const [permEditName, setPermEditName] = useState('')
  const [permDelete, setPermDelete] = useState<Permission | null>(null)
  const [roleRename, setRoleRename] = useState<Role | null>(null)
  const [roleRenameName, setRoleRenameName] = useState('')
  const [roleRenameDesc, setRoleRenameDesc] = useState('')
  const [roleDelete, setRoleDelete] = useState<Role | null>(null)
  const [editBusy, setEditBusy] = useState(false)

  const permissions = summary.permissions
  const visiblePermissions = permissions.filter((p) => `${p.name} ${p.code} ${p.resource_type} ${p.action}`.toLowerCase().includes(permQuery.trim().toLowerCase()))
  const listedPermissions = permissions.filter((p) => `${p.name} ${p.code} ${p.resource_type} ${p.action}`.toLowerCase().includes(permListQuery.trim().toLowerCase()))

  const refreshAccess = async () => {
    await onRefresh()
    setRoleSel(new Set())
    setPermSel(new Set())
  }

  const bulkToggle = async (kind: 'roles' | 'permissions', enable: boolean) => {
    const ids = kind === 'roles' ? [...roleSel] : [...permSel]
    if (ids.length === 0) return
    setBulkBusy(true)
    try {
      await Promise.all(ids.map((id) => {
        if (kind === 'roles') return enable ? api.enableRole(platformId, id) : api.disableRole(platformId, id)
        return enable ? api.enablePermission(platformId, id) : api.disablePermission(platformId, id)
      }))
      toast.success(`${ids.length} ${kind === 'roles' ? 'role' : 'permission'}${ids.length === 1 ? '' : 's'} ${enable ? 'enabled' : 'disabled'}`)
      await refreshAccess()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not update the selection')
    } finally {
      setBulkBusy(false)
    }
  }

  const openRole = async (r: Role) => {
    setRoleEditor(r)
    setPermQuery('')
    setRolePerms(new Set())
    const cached = rolePermCache.current.get(r.id)
    if (cached) {
      setRolePerms(new Set(cached))
      setRolePermsLoading(false)
      return
    }
    setRolePermsLoading(true)
    try {
      const page = await api.rolePermissions(platformId, r.id)
      const ids = (page.items ?? []).map((p) => p.id)
      rolePermCache.current.set(r.id, ids)
      setRolePerms(new Set(ids))
    } catch {
      setRolePerms(new Set())
    } finally {
      setRolePermsLoading(false)
    }
  }

  const saveRolePermissions = async () => {
    if (!roleEditor) return
    setRoleSaving(true)
    try {
      await api.setRolePermissions(platformId, roleEditor.id, [...rolePerms])
      rolePermCache.current.set(roleEditor.id, [...rolePerms])
      toast.success('Role permissions saved')
      setRoleEditor(null)
      await onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not save the permissions')
    } finally {
      setRoleSaving(false)
    }
  }

  const toggleRoleStatus = async (on: boolean) => {
    if (!roleEditor) return
    try {
      const updated = on ? await api.enableRole(platformId, roleEditor.id) : await api.disableRole(platformId, roleEditor.id)
      setRoleEditor({ ...roleEditor, status: updated?.status ?? (on ? 'active' : 'disabled') })
      toast.success(on ? 'Role enabled' : 'Role disabled')
      await onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not update the role')
    }
  }

  const openPermEdit = (p: Permission) => {
    setPermEdit(p)
    setPermEditName(p.name)
  }

  const savePermissionName = async () => {
    if (!permEdit || !permEditName.trim()) return
    setEditBusy(true)
    try {
      await api.updatePermission(platformId, permEdit.id, { name: permEditName.trim() })
      toast.success('Permission renamed')
      setPermEdit(null)
      await onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not rename the permission')
    } finally {
      setEditBusy(false)
    }
  }

  const removePermission = async () => {
    if (!permDelete) return
    setEditBusy(true)
    try {
      await api.deletePermission(platformId, permDelete.id)
      toast.success('Permission deleted')
      setPermDelete(null)
      setPermSel((prev) => {
        const next = new Set(prev)
        next.delete(permDelete.id)
        return next
      })
      await onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not delete the permission')
    } finally {
      setEditBusy(false)
    }
  }

  const duplicateRole = (r: Role) => {
    const perms = roleEditor?.id === r.id ? [...rolePerms] : (rolePermCache.current.get(r.id) ?? [])
    setDuplicatePerms(perms)
    setNewRoleCode(`${r.code}_copy`)
    setNewRoleName(`${r.name} copy`)
    setNewRoleDesc(r.description ?? '')
    setRoleEditor(null)
    setNewRoleOpen(true)
  }

  const openRoleRename = (r: Role) => {
    setRoleRename(r)
    setRoleRenameName(r.name)
    setRoleRenameDesc(r.description ?? '')
  }

  const saveRoleName = async () => {
    if (!roleRename || !roleRenameName.trim()) return
    setEditBusy(true)
    try {
      const updated = await api.updateRole(platformId, roleRename.id, {
        name: roleRenameName.trim(),
        description: roleRenameDesc.trim(),
      })
      toast.success('Role renamed')
      if (roleEditor?.id === updated.id) setRoleEditor({ ...roleEditor, ...updated })
      setRoleRename(null)
      await onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not rename the role')
    } finally {
      setEditBusy(false)
    }
  }

  const removeRole = async () => {
    if (!roleDelete) return
    setEditBusy(true)
    try {
      await api.deleteRole(platformId, roleDelete.id)
      toast.success('Role deleted')
      if (roleEditor?.id === roleDelete.id) setRoleEditor(null)
      setRoleDelete(null)
      await onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not delete the role')
    } finally {
      setEditBusy(false)
    }
  }

  const createRole = async () => {
    if (!newRoleCode.trim() || !newRoleName.trim()) return
    setBusy(true)
    try {
      await api.createRole(platformId, {
        code: newRoleCode.trim(),
        name: newRoleName.trim(),
        description: newRoleDesc.trim() || undefined,
      })
      toast.success('Role created')
      setNewRoleOpen(false)
      setNewRoleCode('')
      setNewRoleName('')
      setNewRoleDesc('')
      await onRefresh()
    } catch (err) {
      setDuplicatePerms(null)
      toast.error(err instanceof Error ? err.message : 'Could not create the role')
    } finally {
      setBusy(false)
    }
  }

  const createPermission = async () => {
    if (!newPermCode.trim() || !newPermName.trim()) return
    setBusy(true)
    try {
      await api.createPermission(platformId, {
        code: newPermCode.trim(),
        name: newPermName.trim(),
        resource_type: newPermResource.trim() || 'resource',
        action: newPermAction.trim() || 'read',
      })
      rolePermCache.current.clear()
      toast.success('Permission created')
      setNewPermOpen(false)
      setNewPermCode('')
      setNewPermName('')
      setNewPermResource('')
      setNewPermAction('')
      await onRefresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not create the permission')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <section className="space-y-4">
        <div className="flex items-center justify-between">
          <Segmented
            value={accessTab}
            onChange={(v) => {
              if (v === accessTab) return
              if (roleSel.size || permSel.size) toast('Selection cleared')
              setRoleSel(new Set())
              setPermSel(new Set())
              setAccessTab(v as 'roles' | 'permissions')
            }}
            options={[['roles', 'Roles'], ['permissions', 'Permissions']]}
          />
          <AddButton
            label={accessTab === 'roles' ? 'New role' : 'New permission'}
            onClick={() => { if (accessTab === 'roles') setNewRoleOpen(true); else setNewPermOpen(true) }}
          />
        </div>
        {accessTab === 'roles' && (
          <RolesSection
            roles={summary.roles}
            selected={roleSel}
            setSelected={setRoleSel}
            busy={bulkBusy}
            onBulk={(enable) => void bulkToggle('roles', enable)}
            onOpen={(r) => void openRole(r)}
          />
        )}

        {accessTab === 'permissions' && (
          <PermissionsSection
            permissions={permissions}
            listed={listedPermissions}
            query={permListQuery}
            onQuery={setPermListQuery}
            selected={permSel}
            setSelected={setPermSel}
            busy={bulkBusy}
            onBulk={(enable) => void bulkToggle('permissions', enable)}
            onEdit={openPermEdit}
            onDelete={setPermDelete}
          />
        )}
      </section>

      <RoleEditorDialog
        roleEditor={roleEditor}
        setRoleEditor={setRoleEditor}
        rolePerms={rolePerms}
        setRolePerms={setRolePerms}
        rolePermsLoading={rolePermsLoading}
        permQuery={permQuery}
        setPermQuery={setPermQuery}
        visiblePermissions={visiblePermissions}
        roleSaving={roleSaving}
        bindings={bindings}
        saveRolePermissions={() => void saveRolePermissions()}
        toggleRoleStatus={(on) => void toggleRoleStatus(on)}
        onRename={openRoleRename}
        onDelete={(r) => setRoleDelete(r)}
        onDuplicate={duplicateRole}
      />
      <NewRoleDialog
        newRoleOpen={newRoleOpen}
        setNewRoleOpen={setNewRoleOpen}
        duplicatePerms={duplicatePerms}
        setDuplicatePerms={setDuplicatePerms}
        newRoleName={newRoleName}
        setNewRoleName={setNewRoleName}
        newRoleCode={newRoleCode}
        setNewRoleCode={setNewRoleCode}
        newRoleDesc={newRoleDesc}
        setNewRoleDesc={setNewRoleDesc}
        busy={busy}
        createRole={() => void createRole()}
      />
      <Dialog open={Boolean(permEdit)} onOpenChange={(open) => { if (!open) setPermEdit(null) }}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Rename permission</DialogTitle>
          <p className="mt-1 font-mono text-[11px] text-[#8e8e93]">{permEdit?.code}</p>
          <div className="mt-3">
            <Input value={permEditName} onChange={(e) => setPermEditName(e.target.value)} placeholder="Name" autoFocus
              className="glass glass-field glass-inner h-10 text-[14px]" />
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setPermEdit(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={editBusy || !permEditName.trim()} onClick={() => void savePermissionName()}>Save</PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(roleRename)} onOpenChange={(open) => { if (!open) setRoleRename(null) }}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Rename role</DialogTitle>
          <p className="mt-1 font-mono text-[11px] text-[#8e8e93]">{roleRename?.code}</p>
          <div className="mt-3 space-y-3">
            <Input value={roleRenameName} onChange={(e) => setRoleRenameName(e.target.value)} placeholder="Name" autoFocus
              className="glass glass-field glass-inner h-10 text-[14px]" />
            <Input value={roleRenameDesc} onChange={(e) => setRoleRenameDesc(e.target.value)} placeholder="Description (optional)"
              className="glass glass-field glass-inner h-10 text-[14px]" />
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setRoleRename(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={editBusy || !roleRenameName.trim()} onClick={() => void saveRoleName()}>Save</PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(roleDelete)} onOpenChange={(open) => { if (!open) setRoleDelete(null) }}>
        <DialogContent className="max-w-[400px] p-5">
          <DialogTitle>Delete role</DialogTitle>
          <p className="mt-1 text-[12px] leading-relaxed text-[#8e8e93]">
            {roleDelete?.binding_count ? `“${roleDelete.name}” is held by ${roleDelete.binding_count} principal(s); revoke those bindings first.` : `“${roleDelete?.name}” will be removed permanently.`}
          </p>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setRoleDelete(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" destructive disabled={editBusy} onClick={() => void removeRole()}>Delete role</PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(permDelete)} onOpenChange={(open) => { if (!open) setPermDelete(null) }}>
        <DialogContent className="max-w-[400px] p-5">
          <DialogTitle>Delete permission</DialogTitle>
          <p className="mt-1 text-[12px] leading-relaxed text-[#8e8e93]">
            “{permDelete?.name}” ({permDelete?.code}) will be removed. A permission still granted by a role cannot be deleted.
          </p>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setPermDelete(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" destructive disabled={editBusy} onClick={() => void removePermission()}>Delete permission</PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <NewPermissionDialog
        newPermOpen={newPermOpen}
        setNewPermOpen={setNewPermOpen}
        newPermName={newPermName}
        setNewPermName={setNewPermName}
        newPermCode={newPermCode}
        setNewPermCode={setNewPermCode}
        newPermResource={newPermResource}
        setNewPermResource={setNewPermResource}
        newPermAction={newPermAction}
        setNewPermAction={setNewPermAction}
        busy={busy}
        createPermission={() => void createPermission()}
      />
    </>
  )
}
