import { Dialog, DialogContent, DialogTitle } from '../../../components/ui/dialog'
import { Input } from '../../../components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../../../components/ui/select'
import { Switch } from '../../../components/ui/switch'
import { PillButton } from '../../../admin/ui'
import { useGroups } from '../context'

/** Extracted from the Groups view; reads the shared model from context. */
export function RenameGroupDialog() {
  const {
    groupEditor,
    setGroupEditor,
    groupNameInput,
    setGroupNameInput,
    saving,
    isPublic,
    setIsPublic,
    saveGroupName
  } = useGroups()

  return (
    <>
      <Dialog open={Boolean(groupEditor)} onOpenChange={(open) => { if (!open) setGroupEditor(null) }}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Rename group</DialogTitle>
          <div className="mt-4 space-y-1.5">
            <Input data-kind="dark" value={groupNameInput} onChange={(e) => setGroupNameInput(e.target.value)} placeholder="Name" className="glass glass-field glass-inner h-10 text-[14px]" />
            <p className="px-1 font-mono text-[11px] text-[#6e6e73]">{groupEditor?.code}</p>
            <label className="flex items-center justify-between rounded-[10px] bg-white/[0.04] px-3 py-2 text-[12px] ring-1 ring-white/[0.05]">
              Public group
              <Switch checked={isPublic} onCheckedChange={setIsPublic} aria-label="Public group" />
            </label>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setGroupEditor(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={saving || !groupNameInput.trim() || (groupNameInput === groupEditor?.name && isPublic === Boolean(groupEditor?.is_public))} onClick={() => void saveGroupName()}>Save</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted from the Groups view; reads the shared model from context. */
export function DeleteGroupDialog() {
  const {
    deleteTarget,
    setDeleteTarget,
    deleting,
    deleteGroup
  } = useGroups()

  return (
    <>
      <Dialog open={Boolean(deleteTarget)} onOpenChange={(open) => { if (!open) setDeleteTarget(null) }}>
        <DialogContent className="max-w-[440px] p-5">
          <DialogTitle>Delete group?</DialogTitle>
          <p className="mt-2 text-[12px] leading-relaxed text-[#a1a1a6]">
            {deleteTarget?.name} will be removed from the list. Its role bindings are revoked, members lose the
            inherited permissions, and child groups become top-level. The group code can be reused afterwards.
          </p>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setDeleteTarget(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" destructive disabled={deleting} onClick={() => void deleteGroup()}>
              {deleting ? 'Deleting…' : 'Delete'}
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted from the Groups view; reads the shared model from context. */
export function GrantBindingDialog() {
  const {
    bindingOpen,
    setBindingOpen,
    bindingRole,
    setBindingRole,
    bindingSaving,
    roles,
    activeGroup,
    grantBinding
  } = useGroups()

  return (
    <>
      <Dialog open={bindingOpen} onOpenChange={setBindingOpen}>
        <DialogContent className="max-w-[440px] p-5">
          <DialogTitle>Grant permission</DialogTitle>
          <div className="mt-4 space-y-3">
            <div className="space-y-1.5">
              <div className="text-[11px] text-[#8e8e93]">Role</div>
              <Select value={bindingRole} onValueChange={setBindingRole}>
                <SelectTrigger className="w-full"><SelectValue placeholder="Select a role" /></SelectTrigger>
                <SelectContent>
                  {roles.map((r) => <SelectItem key={r.id} value={r.id}>{r.name}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
            <p className="text-[11px] leading-relaxed text-[#6e6e73]">
              Applies to the whole platform.
            </p>
            <p className="text-[11px] leading-relaxed text-[#6e6e73]">
              Every member of {activeGroup?.name ?? 'this group'} inherits this role until the binding is removed.
            </p>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setBindingOpen(false)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={bindingSaving || !bindingRole} onClick={() => void grantBinding()}>
              Grant
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted from the Groups view; reads the shared model from context. */
export function DuplicateGroupDialog() {
  const {
    duplicateTarget,
    setDuplicateTarget,
    dupCode,
    setDupCode,
    dupName,
    setDupName,
    saving,
    duplicateGroup
  } = useGroups()

  return (
    <>
      <Dialog open={Boolean(duplicateTarget)} onOpenChange={(open) => { if (!open) setDuplicateTarget(null) }}>
        <DialogContent className="max-w-[440px] p-5">
          <DialogTitle>Duplicate {duplicateTarget?.name}</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Copies the members and role bindings. Child groups are not copied; the copy sits next to the original.
          </p>
          <div className="mt-3 space-y-3">
            <Input data-kind="dark" value={dupName} onChange={(e) => setDupName(e.target.value)} placeholder="Name" className="glass glass-field glass-inner h-10 text-[14px]" />
            <Input data-kind="dark" value={dupCode} onChange={(e) => setDupCode(e.target.value)} placeholder="Code (unique in platform)" className="glass glass-field glass-inner h-10 font-mono text-[14px]" />
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setDuplicateTarget(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={saving || !dupCode.trim() || !dupName.trim()} onClick={() => void duplicateGroup()}>Duplicate</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted from the Groups view; reads the shared model from context. */
export function MoveGroupDialog() {
  const {
    moveTarget,
    setMoveTarget,
    moveParent,
    setMoveParent,
    saving,
    groups,
    flattenGroups,
    moveGroup
  } = useGroups()

  return (
    <>
      <Dialog open={Boolean(moveTarget)} onOpenChange={(open) => { if (!open) setMoveTarget(null) }}>
        <DialogContent className="max-w-[440px] p-5">
          <DialogTitle>Move {moveTarget?.name}</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Child groups and members move with it, and keep inheriting the roles of the new parents.
          </p>
          <div className="mt-3 space-y-1.5">
            <div className="text-[11px] text-[#8e8e93]">New parent</div>
            <Select value={moveParent || 'none'} onValueChange={(v) => setMoveParent(v === 'none' ? '' : v)}>
              <SelectTrigger className="w-full"><SelectValue placeholder="None" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="none">None · platform root</SelectItem>
                {flattenGroups(groups)
                  .filter(({ group: g }) => {
                    if (!moveTarget) return true
                    if (g.id === moveTarget.id) return false
                    // hide descendants: they would make a cycle
                    let cur: string | undefined = g.id
                    for (let i = 0; i < 32 && cur; i++) {
                      if (cur === moveTarget.id) return false
                      cur = groups.find((x) => x.id === cur)?.parent_group_id ?? undefined
                    }
                    return true
                  })
                  .map(({ group: g, depth }) => (
                    <SelectItem key={g.id} value={g.id}>{'\u00a0\u00a0'.repeat(depth)}{g.name}</SelectItem>
                  ))}
              </SelectContent>
            </Select>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setMoveTarget(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={saving} onClick={() => void moveGroup()}>Move</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
