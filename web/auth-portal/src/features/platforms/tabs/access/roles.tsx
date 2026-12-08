import type { Binding, Permission, Role } from '../../../../admin/api'
import { Checkbox } from '../../../../components/ui/checkbox'
import { Dialog, DialogContent, DialogTitle } from '../../../../components/ui/dialog'
import { Input } from '../../../../components/ui/input'
import { Switch } from '../../../../components/ui/switch'
import { Card, Chevron, Empty, Icon, Loading, MiniButton, PillButton, Row, SearchField } from '../../../../admin/ui'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../../../../components/ui/dropdown-menu'

export function BulkBar({ ids, selected, setSelected, onToggle, busy }: {
  ids: string[]
  selected: Set<string>
  setSelected: (next: Set<string>) => void
  onToggle: (enable: boolean) => void
  busy: boolean
}) {
  const all = ids.length > 0 && ids.every((id) => selected.has(id))
  return (
    <>
      <div className="flex h-7 items-center px-1">
        <button
          onClick={() => setSelected(all ? new Set() : new Set(ids))}
          className="flex items-center gap-2 rounded-[7px] px-2 py-1 text-[12px] text-[#8e8e93] transition-colors hover:bg-white/[0.05] hover:text-white"
        >
          <span className="pointer-events-none"><Checkbox checked={all} /></span>
          Select all
        </button>
      </div>
      {selected.size > 0 && (
        <div className="pointer-events-none fixed inset-x-0 bottom-6 z-40 flex justify-center">
          <div className="bulk-bar pointer-events-auto flex items-center gap-2 rounded-full px-2 py-1.5 backdrop-blur-2xl">
            <span className="px-2 text-[12px] text-[#d1d1d6]">{selected.size} selected</span>
            <MiniButton disabled={busy} onClick={() => onToggle(true)}>Enable</MiniButton>
            <MiniButton danger disabled={busy} onClick={() => onToggle(false)}>Disable</MiniButton>
            <MiniButton disabled={busy} onClick={() => setSelected(new Set())}>Clear</MiniButton>
          </div>
        </div>
      )}
    </>
  )
}

/** The Roles list: select rows for bulk actions, click a row to edit its permissions. */
export function RolesSection({
  roles, selected, setSelected, busy, onBulk, onOpen,
}: {
  roles: Role[]
  selected: Set<string>
  setSelected: (updater: (prev: Set<string>) => Set<string>) => void
  busy: boolean
  onBulk: (enable: boolean) => void
  onOpen: (r: Role) => void
}) {
  return (
    <>
            <BulkBar
              ids={roles.map((r) => r.id)}
              selected={selected}
              setSelected={(next) => setSelected(() => next)}
              busy={busy}
              onToggle={(enable) => void onBulk(enable)}
            />
            <Card>
              {roles.length === 0 ? <Empty icon="grid" title="No roles">A role bundles permissions; create one to start.</Empty> : roles.map((r: Role) => (
                <Row key={r.id} onClick={() => onOpen(r)} className={selected.has(r.id) ? 'row-selected' : undefined}>
                  <span
                    onClick={(ev) => {
                      ev.stopPropagation()
                      setSelected((prev) => {
                        const next = new Set(prev)
                        if (next.has(r.id)) next.delete(r.id)
                        else next.add(r.id)
                        return next
                      })
                    }}
                    className="grid h-7 w-5 place-items-center"
                  >
                    <Checkbox checked={selected.has(r.id)} />
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-[14px]">{r.name}</span>
                      {r.status === 'disabled' && <span className="text-[11px] text-[#ff6961]">disabled</span>}
                    </div>
                    <div className="font-mono text-[11px] text-[#8e8e93]">{r.code}{r.description ? ` · ${r.description}` : ''}</div>
                  </div>
                  {r.is_super_admin ? (
                    <span className="shrink-0 rounded-full bg-[#0a84ff]/15 px-2 py-[1px] text-[10px] text-[#64b5ff]">super admin</span>
                  ) : (
                    <span className="shrink-0 text-[11px] text-[#8e8e93]">
                      {r.permission_count ?? 0} perm · {r.binding_count ?? 0} held
                    </span>
                  )}
                  <Chevron />
                </Row>
              ))}
            </Card>
    </>
  )
}

/** Edit a role's permissions, duplicate it, or flip it on and off. */
export function RoleEditorDialog({
  roleEditor, setRoleEditor, rolePerms, setRolePerms, rolePermsLoading, permQuery, setPermQuery,
  visiblePermissions, roleSaving, bindings, saveRolePermissions, toggleRoleStatus,
  onRename, onDelete, onDuplicate,
}: {
  roleEditor: Role | null
  setRoleEditor: (r: Role | null) => void
  rolePerms: Set<string>
  setRolePerms: (updater: (prev: Set<string>) => Set<string>) => void
  rolePermsLoading: boolean
  permQuery: string
  setPermQuery: (v: string) => void
  visiblePermissions: Permission[]
  roleSaving: boolean
  bindings: Binding[]
  saveRolePermissions: () => void
  toggleRoleStatus: (on: boolean) => void
  onRename: (r: Role) => void
  onDelete: (r: Role) => void
  onDuplicate: (r: Role) => void
}) {
  return (
    <>
      <Dialog open={Boolean(roleEditor)} onOpenChange={(open) => { if (!open) setRoleEditor(null) }}>
        <DialogContent className="max-w-[520px] p-5">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <DialogTitle>{roleEditor?.name}</DialogTitle>
              <p className="mt-0.5 font-mono text-[11px] text-[#8e8e93]">{roleEditor?.code}</p>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <Switch
                checked={roleEditor?.status !== 'disabled'}
                onCheckedChange={(on) => void toggleRoleStatus(on)}
                aria-label="Enable role"
              />
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <button
                    aria-label="Role actions"
                    disabled={!roleEditor}
                    className="grid h-7 w-7 place-items-center rounded-full text-[#8e8e93] transition-colors hover:bg-white/[0.08] hover:text-white disabled:opacity-40"
                  >
                    <Icon name="more" size={14} />
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem onSelect={() => roleEditor && onDuplicate(roleEditor)}>Duplicate role</DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => roleEditor && onRename(roleEditor)}>Rename role…</DropdownMenuItem>
                  <DropdownMenuItem destructive onSelect={() => roleEditor && onDelete(roleEditor)}>Delete role…</DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>

          {(() => {
            const held = bindings.filter((b) => b.role_id === roleEditor?.id)
            return (
              <div className="mt-3">
                <div className="text-[11px] text-[#8e8e93]">Held by</div>
                {held.length === 0 ? (
                  <p className="mt-1 text-[12px] text-[#6e6e73]">No group or person holds this role yet</p>
                ) : (
                  <div className="mt-1 flex flex-wrap gap-1.5">
                    {held.map((b) => (
                      <span key={b.id} className="rounded-full bg-white/[0.07] px-2 py-[2px] text-[11px] text-[#d1d1d6] ring-1 ring-white/[0.05]">
                        {b.group_name || b.group_code} · {b.scope_type === 'GLOBAL' ? 'platform' : b.scope_type.toLowerCase()}
                      </span>
                    ))}
                  </div>
                )}
              </div>
            )
          })()}

          <div className="mt-4 flex items-center gap-2">
            <SearchField nested value={permQuery} onChange={setPermQuery} placeholder="Search permissions" className="flex-1" />
            <span className="shrink-0 text-[11px] text-[#8e8e93]">{rolePerms.size} selected</span>
          </div>

          <div className="mt-3 max-h-[320px] overflow-y-auto rounded-[10px] bg-white/[0.03]">
            {rolePermsLoading ? <Loading /> : visiblePermissions.length === 0 ? <Empty>No permissions</Empty> : visiblePermissions.map((p) => (
              <div key={p.id} className="flex items-center gap-3 border-t border-white/[0.05] px-3 py-2 first:border-t-0">
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[13px]">{p.name}</div>
                  <div className="truncate font-mono text-[11px] text-[#8e8e93]">{p.code} · {p.resource_type}/{p.action}</div>
                </div>
                <Switch
                  checked={rolePerms.has(p.id)}
                  onCheckedChange={(on) => setRolePerms((prev) => {
                    const next = new Set(prev)
                    if (on) next.add(p.id)
                    else next.delete(p.id)
                    return next
                  })}
                  aria-label={`Toggle ${p.name}`}
                />
              </div>
            ))}
          </div>

          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setRoleEditor(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={roleSaving || rolePermsLoading} onClick={() => void saveRolePermissions()}>Save</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Create a role, optionally seeded with the permissions of the one being copied. */
export function NewRoleDialog({
  newRoleOpen, setNewRoleOpen, duplicatePerms, setDuplicatePerms, newRoleName, setNewRoleName,
  newRoleCode, setNewRoleCode, newRoleDesc, setNewRoleDesc, busy, createRole,
}: {
  newRoleOpen: boolean
  setNewRoleOpen: (open: boolean) => void
  duplicatePerms: string[] | null
  setDuplicatePerms: (ids: string[] | null) => void
  newRoleName: string
  setNewRoleName: (v: string) => void
  newRoleCode: string
  setNewRoleCode: (v: string) => void
  newRoleDesc: string
  setNewRoleDesc: (v: string) => void
  busy: boolean
  createRole: () => void
}) {
  return (
    <>
      <Dialog open={newRoleOpen} onOpenChange={(open) => { setNewRoleOpen(open); if (!open) setDuplicatePerms(null) }}>
        <DialogContent className="max-w-[440px] p-5">
          <DialogTitle>{duplicatePerms ? 'Duplicate role' : 'New role'}</DialogTitle>
          {duplicatePerms && (
            <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
              The new role starts with the same {duplicatePerms.length} permissions as the one you copied.
            </p>
          )}
          <div className="mt-4 space-y-3">
            <Input data-kind="dark" value={newRoleName} onChange={(e) => setNewRoleName(e.target.value)} placeholder="Name" className="glass glass-field glass-inner h-10 text-[14px]" />
            <Input data-kind="dark" value={newRoleCode} onChange={(e) => setNewRoleCode(e.target.value)} placeholder="Code (unique in platform)" className="glass glass-field glass-inner h-10 font-mono text-[14px]" />
            <Input data-kind="dark" value={newRoleDesc} onChange={(e) => setNewRoleDesc(e.target.value)} placeholder="Description (optional)" className="glass glass-field glass-inner h-10 text-[14px]" />
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => { setNewRoleOpen(false); setDuplicatePerms(null) }}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={busy || !newRoleCode.trim() || !newRoleName.trim()} onClick={() => void createRole()}>
              {duplicatePerms ? 'Create copy' : 'Create'}
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
