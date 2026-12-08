import { Dialog, DialogContent, DialogTitle } from '../../../components/ui/dialog'
import { Input } from '../../../components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../../../components/ui/select'
import { Switch } from '../../../components/ui/switch'
import { api } from '../../../admin/api'
import { MemberModePicker } from '../../../admin/filter/MemberModePicker'
import { isEmptyFilter } from '../../../admin/filter/types'
import { PillButton } from '../../../admin/ui'
import { useGroups } from '../context'

/** Extracted from the Groups view; reads the shared model from context. */
export function CreateGroupDialog() {
  const {
    creating,
    setCreating,
    name,
    setName,
    code,
    setCode,
    groupParentId,
    setGroupParentId,
    isPublic,
    setIsPublic,
    createSourceId,
    setCreateSourceId,
    createMode,
    setCreateMode,
    createMemberMode,
    setCreateMemberMode,
    createFilter,
    setCreateFilter,
    createPreview,
    sources,
    platformId,
    groups,
    roles,
    previewGroup,
    flattenGroups,
    platforms,
    saving,
    create
  } = useGroups()

  return (
    <>
      <Dialog open={creating} onOpenChange={setCreating}>
        <DialogContent className="max-w-[640px] p-5">
          <DialogTitle>New group</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Groups are the people you grant roles to; members and child groups inherit those roles.
          </p>
          <div className="mt-3 space-y-3">
            <Input data-kind="dark" value={name} onChange={(e) => setName(e.target.value)} placeholder="Name" className="glass glass-field glass-inner h-10 text-[14px]" />
            <Input data-kind="dark" value={code} onChange={(e) => setCode(e.target.value)} placeholder="Code (unique in scope)" className="glass glass-field glass-inner h-10 font-mono text-[14px]" />
            <div className="flex items-center justify-between rounded-[10px] bg-white/[0.04] px-3 py-2 ring-1 ring-white/[0.05]">
              <div>
                <div className="text-[12px]">Public group</div>
                <div className="text-[10.5px] text-[#6e6e73]">Other platform admins can use it as a source</div>
              </div>
              <Switch checked={isPublic} onCheckedChange={setIsPublic} aria-label="Public group" />
            </div>
            <div className="space-y-1.5">
              <div className="text-[11px] text-[#8e8e93]">Start from a group (optional)</div>
              <div className="flex gap-2">
                <Select value={createSourceId || 'none'} onValueChange={(v) => setCreateSourceId(v === 'none' ? '' : v)}>
                  <SelectTrigger className="min-w-0 flex-1"><SelectValue placeholder="None" /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">None</SelectItem>
                    {sources.filter((g) => g.id !== previewGroup?.id).map((g) => (
                      <SelectItem key={g.id} value={g.id}>
                        {g.group_type === 'GLOBAL' ? 'Global' : g.platform_name || 'Platform'} · {g.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <Select value={createMode} onValueChange={(v) => setCreateMode(v as 'SNAPSHOT' | 'LIVE')}>
                  <SelectTrigger className="w-[128px]"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="SNAPSHOT">Snapshot</SelectItem>
                    <SelectItem value="LIVE">Live</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
            <MemberModePicker
              mode={createMemberMode}
              onMode={setCreateMemberMode}
              filter={createFilter}
              onFilter={setCreateFilter}
              preview={createPreview}
              platformId={platformId}
              matchesLoad={() => api.previewMemberFilter(platformId, createFilter)}
              refs={{
                groups: groups.map((g) => ({ id: g.id, name: g.name, code: g.code })),
                platforms: platforms.filter((p) => p.id === platformId).map((p) => ({ id: p.id, name: p.name, code: p.code })),
                roles: roles.map((r) => ({ id: r.id, name: r.name, code: r.code })),
              }}
            />
            <div className="space-y-1.5">
              <div className="text-[11px] text-[#8e8e93]">Parent group</div>
              <Select value={groupParentId || 'none'} onValueChange={(v) => setGroupParentId(v === 'none' ? '' : v)}>
                <SelectTrigger className="w-full"><SelectValue placeholder="None" /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">None · top level</SelectItem>
                  {flattenGroups(groups).map(({ group: g, depth }) => (
                    <SelectItem key={g.id} value={g.id}>{'  '.repeat(depth)}{g.name}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setCreating(false)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={saving || !name.trim() || !code.trim() || (createMemberMode !== 'static' && isEmptyFilter(createFilter))} onClick={() => void create()}>{saving ? 'Creating…' : 'Create'}</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
