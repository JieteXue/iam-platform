import { Dialog, DialogContent, DialogTitle } from '../../../components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../../../components/ui/select'
import { api } from '../../../admin/api'
import { DiffPanel } from '../../../admin/filter/DiffPanel'
import { MatchesPanel } from '../../../admin/filter/MatchesPanel'
import { FilterBuilder } from '../../../admin/filter/lazy'
import { isEmptyFilter } from '../../../admin/filter/types'
import { PillButton } from '../../../admin/ui'
import { useGroups } from '../context'

/** Extracted from the Groups view; reads the shared model from context. */
export function SmartFilterDialog() {
  const {
    previewMembers,
    platformId,
    groups,
    roles,
    previewGroup,
    platforms,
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
    saveDynamic,
    requestSave,
    freezeToStatic
  } = useGroups()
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
            <FilterBuilder value={draftFilter} onChange={setDraftFilter} refs={{ groups: groups.map((g) => ({ id: g.id, name: g.name, code: g.code })), platforms: platforms.filter((p) => p.id === platformId).map((p) => ({ id: p.id, name: p.name, code: p.code })), roles: roles.map((r) => ({ id: r.id, name: r.name, code: r.code })) }} preview={draftPreview} platformId={platformId} />
            <div className="mt-2 flex flex-wrap items-center gap-x-3 text-[11px] text-[#8e8e93]">
              <span>Current roster: {previewMembers ? previewMembers.length : '…'}</span>
              <span>Rule matches: {draftPreview.count === null ? '…' : draftPreview.count}</span>
              <span className="text-[#ffb340]">Will add {draftImpact ? draftImpact.added : '…'} · remove {draftImpact ? draftImpact.removed : '…'}</span>
            </div>
            {ruleEmpty ? (
              <p className="mt-1 text-[11px] text-[#ffb340]">Add at least one rule to preview and save this smart group.</p>
            ) : (
              <MatchesPanel count={draftPreview.count} load={() => api.previewMemberFilter(platformId, draftFilter)} />
            )}
            {previewGroup && !ruleEmpty && <DiffPanel load={() => api.memberFilterDiff(platformId, previewGroup.id, draftFilter)} />}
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

/** Extracted from the Groups view; reads the shared model from context. */
export function IncludeGroupDialog() {
  const {
    sources,
    sourceOpen,
    setSourceOpen,
    sourceId,
    setSourceId,
    sourceMode,
    setSourceMode,
    previewGroup,
    addInclusion
  } = useGroups()

  return (
    <>
      <Dialog open={sourceOpen} onOpenChange={setSourceOpen}>
        <DialogContent sheet className="max-w-[440px] p-5">
          <DialogTitle>Include a group</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Live follows the source's members. Snapshot copies them once and can be resumed later.
          </p>
          <div className="mt-3 space-y-2">
            <Select value={sourceId || 'none'} onValueChange={(v) => setSourceId(v === 'none' ? '' : v)}>
              <SelectTrigger className="w-full"><SelectValue placeholder="Choose a group" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="none">Choose a group</SelectItem>
                {sources.filter((g) => g.id !== previewGroup?.id).map((g) => (
                  <SelectItem key={g.id} value={g.id}>
                    {g.group_type === 'GLOBAL' ? 'Global' : g.platform_name || 'Platform'} · {g.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select value={sourceMode} onValueChange={(v) => setSourceMode(v as 'LIVE' | 'FROZEN')}>
              <SelectTrigger className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="LIVE">Live (follow members)</SelectItem>
                <SelectItem value="FROZEN">Snapshot (copy once)</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setSourceOpen(false)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={!sourceId} onClick={() => void addInclusion()}>Add</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
