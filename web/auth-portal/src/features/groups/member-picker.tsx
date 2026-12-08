import { useEffect } from 'react'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { Input } from '../../components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../../components/ui/select'
import { Switch } from '../../components/ui/switch'
import { MiniButton, PillButton, SearchField } from '../../admin/ui'
import { useGroups } from './context'

/** Extracted from the Groups view; reads the shared model from context. */
export function AddMembersDialog() {
  const {
    candidates,
    setCandidates,
    memberQuery,
    setMemberQuery,
    memberDialogOpen,
    setMemberDialogOpen,
    sources,
    filterPrefix,
    setFilterPrefix,
    filterFrom,
    setFilterFrom,
    filterTo,
    setFilterTo,
    filterSource,
    setFilterSource,
    filterPlatformOnly,
    setFilterPlatformOnly,
    filterCount,
    setFilterCount,
    activeGroup,
    previewFilter,
    addByFilter,
    addMember,
    memberIds
  } = useGroups()

  // The preview count belongs to one filter. Editing any field invalidates it,
  // so "Add all" can never apply a set the user did not preview.
  useEffect(() => {
    setFilterCount(null)
  }, [filterPrefix, filterFrom, filterTo, filterSource, filterPlatformOnly, setFilterCount])

  // The API rejects an unconstrained platform filter (422): require a condition
  // before Preview can be pressed at all.
  const hasFilter = Boolean(filterPrefix.trim() || filterFrom.trim() || filterTo.trim() || filterSource || filterPlatformOnly)

  return (
    <>
      <Dialog open={memberDialogOpen} onOpenChange={(open) => { setMemberDialogOpen(open); if (!open) { setMemberQuery(''); setCandidates([]) } }}>
        <DialogContent className="max-w-[440px] p-5">
          <DialogTitle>Add members</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Search people in this platform and add them to {activeGroup?.name}. Members inherit the roles bound to this group.
          </p>
          <div className="mt-3">
            <SearchField nested value={memberQuery} onChange={setMemberQuery} placeholder="Search by name, username or email" />
          </div>
          <div className="mt-3 space-y-2 rounded-[10px] bg-white/[0.03] p-2.5 ring-1 ring-white/[0.05]">
            <div className="text-[11px] text-[#8e8e93]">Add by filter</div>
            <div className="flex gap-2">
              <Input data-kind="dark" value={filterPrefix} onChange={(e) => setFilterPrefix(e.target.value)} placeholder="ID prefix" className="h-8 text-[12px]" />
              <Input data-kind="dark" value={filterFrom} onChange={(e) => setFilterFrom(e.target.value)} placeholder="ID from" className="h-8 text-[12px]" />
              <Input data-kind="dark" value={filterTo} onChange={(e) => setFilterTo(e.target.value)} placeholder="ID to" className="h-8 text-[12px]" />
            </div>
            <Select value={filterSource || 'none'} onValueChange={(v) => setFilterSource(v === 'none' ? '' : v)}>
              <SelectTrigger className="w-full"><SelectValue placeholder="Member of group (any)" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="none">Any group</SelectItem>
                {sources.map((g) => (
                  <SelectItem key={g.id} value={g.id}>{g.name}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            <label className="flex items-center justify-between text-[11px] text-[#8e8e93]">
              Only people already in this platform
              <Switch checked={filterPlatformOnly} onCheckedChange={setFilterPlatformOnly} aria-label="Only platform members" />
            </label>
            <div className="flex items-center gap-2">
              <MiniButton disabled={!hasFilter} onClick={() => void previewFilter()}>Preview</MiniButton>
              {!hasFilter && <span className="text-[11px] text-[#6e6e73]">Set a condition first</span>}
              {filterCount !== null && <span className="text-[11px] text-[#8e8e93]">{filterCount} match{filterCount === 1 ? '' : 'es'}</span>}
              <MiniButton className="ml-auto" disabled={filterCount === null || filterCount === 0} onClick={() => void addByFilter()}>
                Add all
              </MiniButton>
            </div>
          </div>
          <div className="mt-2 max-h-[300px] overflow-y-auto rounded-[10px] bg-white/[0.03]">
            {candidates.length === 0 ? (
              <p className="px-3 py-4 text-center text-[12px] text-[#6e6e73]">Type at least two characters</p>
            ) : candidates.map((u) => (
              <div key={u.id} className="flex items-center gap-2.5 border-t border-white/[0.05] px-3 py-2 first:border-t-0">
                <span className="grid h-6 w-6 place-items-center rounded-full bg-white/[0.08] text-[10px]">{u.display_name.slice(0, 1)}</span>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[13px]">{u.display_name}</div>
                  <div className="truncate text-[11px] text-[#8e8e93]">@{u.username}{u.email ? ` · ${u.email}` : ''}</div>
                </div>
                <PillButton disabled={memberIds.has(u.id)} onClick={() => void addMember(u)}>
                  {memberIds.has(u.id) ? 'In group' : 'Add'}
                </PillButton>
              </div>
            ))}
          </div>
          <div className="mt-5 flex justify-end [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => { setMemberDialogOpen(false); setMemberQuery(''); setCandidates([]) }}>Done</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
