import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { Checkbox } from '../../components/ui/checkbox'
import { Empty, Loading, PillButton } from '../../admin/ui'
import { useGroups } from './context'

/** Extracted from the Groups view; reads the shared model from context. */
export function BatchRemoveDialog() {
  const {
    batchRemoveOpen,
    setBatchRemoveOpen,
    removingMembers,
    activeGroup,
    selectedMemberIds,
    removeSelectedMembers
  } = useGroups()

  return (
    <>
      <Dialog open={batchRemoveOpen} onOpenChange={setBatchRemoveOpen}>
        <DialogContent className="max-w-[440px] p-5">
          <DialogTitle>Remove members?</DialogTitle>
          <p className="mt-2 text-[12px] leading-relaxed text-[#a1a1a6]">
            {selectedMemberIds.size} {selectedMemberIds.size === 1 ? 'member' : 'members'} will leave {activeGroup?.name}.
            They lose the permissions inherited from this group; direct user bindings stay.
          </p>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setBatchRemoveOpen(false)}>Cancel</PillButton>
            <PillButton className="glass-inner" destructive disabled={removingMembers} onClick={() => void removeSelectedMembers()}>
              {removingMembers ? 'Removing…' : 'Remove'}
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted from the Groups view; reads the shared model from context. */
export function MemberPermissionsDialog() {
  const {
    memberPermOpen,
    setMemberPermOpen,
    memberPermLoading,
    memberPermSaving,
    memberPermStates,
    setMemberPermStates,
    roles,
    selectedMemberIds,
    applyMemberPermissions,
    allRolesOn,
    anyRolesOn
  } = useGroups()

  return (
    <>
      <Dialog open={memberPermOpen} onOpenChange={setMemberPermOpen}>
        <DialogContent className="max-w-[500px] p-5">
          <DialogTitle>Member permissions</DialogTitle>
          <p className="mt-1 text-[11px] text-[#8e8e93]">
            {selectedMemberIds.size} selected · whole platform · this platform only
          </p>

          {memberPermLoading ? <Loading /> : (
            <>
              <div className="mt-3 flex items-center gap-2 rounded-[9px] bg-white/[0.04] px-3 py-2">
                <Checkbox
                  checked={allRolesOn ? true : anyRolesOn ? 'indeterminate' : false}
                  onCheckedChange={(v) => setMemberPermStates(new Map(roles.map((r) => [r.id, v ? 'all' : 'none'] as [string, 'all' | 'none'])))}
                  aria-label="Select all roles"
                />
                <span className="text-[12px] text-[#f2f2f7]">Select all roles</span>
                <span className="ml-auto text-[11px] text-[#6e6e73]">{roles.length} roles</span>
              </div>

              <div className="mt-2 max-h-[320px] overflow-y-auto rounded-[10px] bg-white/[0.03]">
                {roles.length === 0 ? <Empty>No roles</Empty> : roles.map((r) => {
                  const st = memberPermStates.get(r.id)
                  return (
                    <div key={r.id} className="flex items-center gap-3 border-t border-white/[0.05] px-3 py-2 first:border-t-0">
                      <Checkbox
                        checked={st === 'all' ? true : st === 'some' ? 'indeterminate' : false}
                        onCheckedChange={(v) => setMemberPermStates((prev) => {
                          const next = new Map(prev)
                          next.set(r.id, v ? 'all' : 'none')
                          return next
                        })}
                        aria-label={`Toggle ${r.name}`}
                      />
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-[13px]">{r.name}</div>
                        <div className="truncate font-mono text-[11px] text-[#8e8e93]">{r.code}</div>
                      </div>
                    </div>
                  )
                })}
              </div>

              <p className="mt-2 text-[11px] leading-relaxed text-[#6e6e73]">
                Checked roles are granted to every selected member; unchecked roles are revoked, but only direct
                user→role bindings at this scope. Roles inherited from groups stay untouched (manage them in Access).
              </p>
            </>
          )}

          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setMemberPermOpen(false)}>Cancel</PillButton>
            <PillButton
              className="glass-inner"
              primary
              disabled={memberPermLoading || memberPermSaving || selectedMemberIds.size === 0}
              onClick={() => void applyMemberPermissions()}
            >
              {memberPermSaving ? 'Applying…' : 'Apply'}
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
