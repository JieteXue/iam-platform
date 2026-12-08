import { useEffect } from 'react'
import { api } from '../../admin/api'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../../components/ui/select'
import { Input } from '../../components/ui/input'
import { DiffPanel } from '../../admin/filter/DiffPanel'
import { FilterBuilder } from '../../admin/filter/lazy'
import { MatchesPanel } from '../../admin/filter/MatchesPanel'
import { isEmptyFilter } from '../../admin/filter/types'
import { MemberModePicker } from '../../admin/filter/MemberModePicker'
import { Avatar, MiniButton, PillButton, SearchField } from '../../admin/ui'
import { useGlobalGroups } from './context'

/** Extracted global-groups dialog. */
export function CreateGlobalGroupDialog() {
  const {
    groups,
    sources,
    creating,
    setCreating,
    createMemberMode,
    setCreateMemberMode,
    createFilter,
    setCreateFilter,
    createPreview,
    name,
    setName,
    code,
    setCode,
    parentId,
    setParentId,
    createSourceId,
    setCreateSourceId,
    createMode,
    setCreateMode,
    busy,
    create
  } = useGlobalGroups()

  return (
    <>
      <Dialog open={creating} onOpenChange={setCreating}>
        <DialogContent sheet className="max-w-[640px] p-5">
          <DialogTitle>New global group</DialogTitle>
          <div className="mt-3 space-y-2">
            <Input data-kind="dark" value={name} onChange={(e) => setName(e.target.value)} placeholder="Name" className="h-10 text-[14px]" />
            <Input data-kind="dark" value={code} onChange={(e) => setCode(e.target.value)} placeholder="Code" className="h-10 font-mono text-[14px]" />
            <MemberModePicker
              mode={createMemberMode}
              onMode={setCreateMemberMode}
              filter={createFilter}
              onFilter={setCreateFilter}
              preview={createPreview}
              matchesLoad={() => api.adminPreviewMemberFilter(createFilter)}
              refs={{ groups: (groups ?? []).map((g) => ({ id: g.id, name: g.name, code: g.code })) }}
            />
            <Select value={parentId || 'none'} onValueChange={(v) => setParentId(v === 'none' ? '' : v)}>
              <SelectTrigger className="w-full"><SelectValue placeholder="Parent (none)" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="none">None · top level</SelectItem>
                {(groups ?? []).map((g) => <SelectItem key={g.id} value={g.id}>{g.name}</SelectItem>)}
              </SelectContent>
            </Select>
            <Select value={createSourceId || 'none'} onValueChange={(v) => setCreateSourceId(v === 'none' ? '' : v)}>
              <SelectTrigger className="w-full"><SelectValue placeholder="Start from global group (optional)" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="none">No source</SelectItem>
                {sources.map((g) => <SelectItem key={g.id} value={g.id}>{g.name}</SelectItem>)}
              </SelectContent>
            </Select>
            <Select value={createMode} onValueChange={(v) => setCreateMode(v as 'LIVE' | 'FROZEN')}>
              <SelectTrigger className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value="LIVE">Live</SelectItem><SelectItem value="FROZEN">Snapshot</SelectItem></SelectContent>
            </Select>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setCreating(false)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={busy || !name.trim() || !code.trim() || (createMemberMode !== 'static' && isEmptyFilter(createFilter))} onClick={() => void create()}>{busy ? 'Creating…' : 'Create'}</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted global-groups dialog. */
export function GlobalSmartFilterDialog() {
  const {
    groups,
    dynamicOpen,
    setDynamicOpen,
    draftFilter,
    setDraftFilter,
    draftPreview,
    freezeArm,
    setFreezeArm,
    draftImpact,
    saveArm,
    setSaveArm,
    previewGroup,
    saveDynamic,
    requestSave,
    freezeToStatic,
    membersIn
  } = useGlobalGroups()
  const ruleEmpty = isEmptyFilter(draftFilter)

  return (
    <>
      <Dialog open={dynamicOpen} onOpenChange={setDynamicOpen}>
        <DialogContent sheet className="max-w-[620px] p-5">
          <DialogTitle>Smart group</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Members are matched live; people who register later and match join automatically.
          </p>
          <div className="mt-3">
            <FilterBuilder value={draftFilter} onChange={setDraftFilter} refs={{ groups: (groups ?? []).map((g) => ({ id: g.id, name: g.name, code: g.code })) }} preview={draftPreview} />
            <div className="mt-2 flex flex-wrap items-center gap-x-3 text-[11px] text-[#8e8e93]">
              <span>Current roster: {previewGroup ? membersIn(previewGroup.id).length : '…'}</span>
              <span>Rule matches: {draftPreview.count === null ? '…' : draftPreview.count}</span>
              <span className="text-[#ffb340]">Will add {draftImpact ? draftImpact.added : '…'} · remove {draftImpact ? draftImpact.removed : '…'}</span>
            </div>
            {ruleEmpty ? (
              <p className="mt-1 text-[11px] text-[#ffb340]">Add at least one rule to preview and save this smart group.</p>
            ) : (
              <MatchesPanel count={draftPreview.count} load={() => api.adminPreviewMemberFilter(draftFilter)} />
            )}
            {previewGroup && !ruleEmpty && <DiffPanel load={() => api.adminMemberFilterDiff(previewGroup.id, draftFilter)} />}
          </div>
          <div className="mt-5 flex flex-wrap items-center justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            {saveArm ? (
              <>
                <span className="mr-auto text-[11px] text-[#ffb340]">This rule removes {draftImpact?.removed ?? 0} current {draftImpact?.removed === 1 ? 'member' : 'members'}. Save anyway?</span>
                <PillButton className="glass-inner" onClick={() => setSaveArm(false)}>Cancel</PillButton>
                <PillButton destructive onClick={() => { setSaveArm(false); void saveDynamic(false) }}>Save anyway</PillButton>
              </>
            ) : freezeArm ? (
              <>
                <span className="mr-auto text-[11px] text-[#ffb340]">Copy the current matches as members, then remove the rule?</span>
                <PillButton className="glass-inner" onClick={() => setFreezeArm(false)}>Cancel</PillButton>
                <PillButton destructive onClick={() => void freezeToStatic()}>Freeze</PillButton>
              </>
            ) : (
              <>
                {previewGroup?.member_filter && <PillButton className="glass-inner" onClick={() => void saveDynamic(true)}>Turn off</PillButton>}
                {previewGroup?.member_filter && !isEmptyFilter(draftFilter) && <PillButton className="glass-inner" onClick={() => setFreezeArm(true)}>Freeze…</PillButton>}
                <PillButton className="glass-inner" onClick={() => setDynamicOpen(false)}>Cancel</PillButton>
                <PillButton className="glass-inner" primary disabled={ruleEmpty} onClick={requestSave}>Save</PillButton>
              </>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted global-groups dialog. */
export function IncludeGroupDialog() {
  const {
    sources,
    sourceOpen,
    setSourceOpen,
    sourceId,
    setSourceId,
    sourceMode,
    setSourceMode,
    busy,
    previewGroup,
    addSource
  } = useGlobalGroups()

  return (
    <>
      <Dialog open={sourceOpen} onOpenChange={setSourceOpen}>
        <DialogContent sheet className="max-w-[440px] p-5">
          <DialogTitle>Include a global group</DialogTitle>
          <div className="mt-3 space-y-2">
            <Select value={sourceId || 'none'} onValueChange={(v) => setSourceId(v === 'none' ? '' : v)}>
              <SelectTrigger className="w-full"><SelectValue placeholder="Choose a global group" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="none">Choose a group</SelectItem>
                {sources.filter((g) => g.id !== previewGroup?.id).map((g) => <SelectItem key={g.id} value={g.id}>{g.name}</SelectItem>)}
              </SelectContent>
            </Select>
            <Select value={sourceMode} onValueChange={(v) => setSourceMode(v as 'LIVE' | 'FROZEN')}>
              <SelectTrigger className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value="LIVE">Live</SelectItem><SelectItem value="FROZEN">Snapshot</SelectItem></SelectContent>
            </Select>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setSourceOpen(false)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={!sourceId || busy} onClick={() => void addSource()}>Include</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted global-groups dialog. */
export function AddGlobalMembersDialog() {
  const {
    sources,
    memberOpen,
    setMemberOpen,
    memberQuery,
    setMemberQuery,
    candidates,
    setCandidates,
    filterPrefix,
    setFilterPrefix,
    filterFrom,
    setFilterFrom,
    filterTo,
    setFilterTo,
    filterSource,
    setFilterSource,
    filterCount,
    setFilterCount,
    busy,
    addMember,
    previewFilter,
    addByFilter
  } = useGlobalGroups()

  // Same rule as the platform picker: a stale match count must not survive an
  // edit to the filter it was computed from.
  useEffect(() => {
    setFilterCount(null)
  }, [filterPrefix, filterFrom, filterTo, filterSource, setFilterCount])
  const hasFilter = Boolean(filterPrefix.trim() || filterFrom.trim() || filterTo.trim() || filterSource)

  return (
    <>
      <Dialog open={memberOpen} onOpenChange={(open) => { setMemberOpen(open); if (!open) { setMemberQuery(''); setCandidates([]); setFilterCount(null) } }}>
        <DialogContent sheet className="max-w-[480px] p-5">
          <DialogTitle>Add people</DialogTitle>
          <div className="mt-3"><SearchField nested value={memberQuery} onChange={setMemberQuery} placeholder="Search by name, username or email" /></div>
          {candidates.length > 0 && (
            <div className="mt-2 overflow-hidden rounded-[10px] bg-white/[0.03]">
              {candidates.map((u) => (
                <div key={u.id} className="flex items-center gap-2 border-t border-white/[0.05] px-3 py-2 first:border-t-0">
                  <Avatar name={u.display_name} seed={u.username} size={24} />
                  <span className="min-w-0 flex-1 truncate text-[12px]">{u.display_name} <span className="text-[#8e8e93]">@{u.username}</span></span>
                  <MiniButton onClick={() => void addMember(u)}>Add</MiniButton>
                </div>
              ))}
            </div>
          )}
          <div className="mt-4 space-y-2 rounded-[10px] bg-white/[0.03] p-2.5 ring-1 ring-white/[0.05]">
            <div className="text-[11px] text-[#8e8e93]">Add by filter</div>
            <div className="flex gap-2">
              <Input data-kind="dark" value={filterPrefix} onChange={(e) => setFilterPrefix(e.target.value)} placeholder="ID prefix" className="h-8 text-[12px]" />
              <Input data-kind="dark" value={filterFrom} onChange={(e) => setFilterFrom(e.target.value)} placeholder="ID from" className="h-8 text-[12px]" />
              <Input data-kind="dark" value={filterTo} onChange={(e) => setFilterTo(e.target.value)} placeholder="ID to" className="h-8 text-[12px]" />
            </div>
            <Select value={filterSource || 'none'} onValueChange={(v) => setFilterSource(v === 'none' ? '' : v)}>
              <SelectTrigger className="w-full"><SelectValue placeholder="Member of global group (any)" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="none">Any global group</SelectItem>
                {sources.map((g) => <SelectItem key={g.id} value={g.id}>{g.name}</SelectItem>)}
              </SelectContent>
            </Select>
            <div className="flex items-center gap-2">
              <MiniButton disabled={!hasFilter} onClick={() => void previewFilter()}>Preview</MiniButton>
              {!hasFilter && <span className="text-[11px] text-[#6e6e73]">Set a condition first</span>}
              {filterCount !== null && <span className="text-[11px] text-[#8e8e93]">{filterCount} match{filterCount === 1 ? '' : 'es'}</span>}
              <MiniButton className="ml-auto" disabled={!filterCount || busy} onClick={() => void addByFilter()}>Add all</MiniButton>
            </div>
          </div>
          <div className="mt-5 flex justify-end [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setMemberOpen(false)}>Done</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted global-groups dialog. */
export function RenameGlobalGroupDialog() {
  const {
    editing,
    setEditing,
    editName,
    setEditName,
    busy,
    saveRename
  } = useGlobalGroups()

  return (
    <>
      <Dialog open={Boolean(editing)} onOpenChange={(o) => { if (!o) setEditing(null) }}>
        <DialogContent sheet className="max-w-[420px] p-5">
          <DialogTitle>Rename group</DialogTitle>
          <div className="mt-3"><Input data-kind="dark" value={editName} onChange={(e) => setEditName(e.target.value)} placeholder="Name" className="h-10 text-[14px]" /></div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setEditing(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={busy || !editName.trim() || editName === editing?.name} onClick={() => void saveRename()}>{busy ? 'Saving…' : 'Save'}</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Extracted global-groups dialog. */
export function DeleteGlobalGroupDialog() {
  const {
    deleteTarget,
    setDeleteTarget,
    deleting,
    removeGroup
  } = useGlobalGroups()

  return (
    <>
      <Dialog open={Boolean(deleteTarget)} onOpenChange={(o) => { if (!o) setDeleteTarget(null) }}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Delete group?</DialogTitle>
          <p className="mt-1.5 text-[12px] leading-relaxed text-[#8e8e93]">
            <span className="text-[#d1d1d6]">{deleteTarget?.name}</span> will be removed and its permissions revoked. Child groups are moved up a level, not deleted.
          </p>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setDeleteTarget(null)}>Cancel</PillButton>
            <PillButton destructive disabled={deleting} onClick={() => void removeGroup()}>{deleting ? 'Deleting…' : 'Delete'}</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
