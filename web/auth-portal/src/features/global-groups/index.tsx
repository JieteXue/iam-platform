import { Panel, PanelGroup, PanelResizeHandle } from 'react-resizable-panels'
import { Dialog, DialogContent } from '../../components/ui/dialog'
import { cn } from '../../lib/utils'
import { AddButton, Icon, MiniButton, SearchField, SkeletonRows } from '../../admin/ui'
import { GlobalGroupsProvider, useGlobalGroups } from './context'
import { GlobalGroupsFinder } from './finder'
import { GlobalGroupsPreview } from './preview'
import { CreateGlobalGroupDialog, GlobalSmartFilterDialog, IncludeGroupDialog, AddGlobalMembersDialog, RenameGlobalGroupDialog, DeleteGlobalGroupDialog } from './dialogs'

export function GlobalGroups() {
  return (
    <GlobalGroupsProvider>
      <GlobalGroupsShell />
    </GlobalGroupsProvider>
  )
}

function GlobalGroupsShell() {
  const {
    mobile,
    q,
    setQ,
    groups,
    path,
    setPreview,
    selectedIds,
    previewPanel,
    infoOpen,
    setInfoOpen,
    setCreating,
    setSourceOpen,
    setMemberOpen,
    setEditing,
    setEditName,
    previewGroup,
    previewMember,
    activeGroup,
    goUp,
    removeMember
  } = useGlobalGroups()

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        {mobile && path.length > 0 && (
          <MiniButton icon="chevron" iconClassName="rotate-180" onClick={goUp}>
            <span className="max-w-[120px] truncate">{groups?.find((g) => g.id === path[path.length - 1])?.parent_group_name || 'Global groups'}</span>
          </MiniButton>
        )}
        <SearchField value={q} onChange={setQ} placeholder="Search global groups" className="w-full max-w-[260px]" />
        <span className="text-[11px] text-[#6e6e73]">{(groups ?? []).length} group{(groups ?? []).length === 1 ? '' : 's'}</span>
        {mobile && activeGroup && <MiniButton icon="more" onClick={() => { setPreview({ kind: 'group', id: activeGroup.id }); setInfoOpen(true) }}>Actions</MiniButton>}
        <div className="ml-auto"><AddButton label="New group" onClick={() => setCreating(true)} /></div>
      </div>

      <div data-kind="dark" className="glass glass-card overflow-hidden">
        {groups === null ? <SkeletonRows rows={5} /> : (
          <>
            {mobile ? (
              <div className="h-[calc(100vh-300px)] min-h-[320px]"><GlobalGroupsFinder /></div>
            ) : (
              <PanelGroup direction="horizontal" autoSaveId="iam-global-groups-split" className="flex h-[calc(100vh-272px)] min-h-[380px]">
                <Panel minSize={45} className="min-w-0"><GlobalGroupsFinder /></Panel>
                <PanelResizeHandle className="group relative w-1.5 shrink-0 cursor-col-resize bg-white/[0.04] transition-colors hover:bg-white/[0.1]" />
                <Panel ref={previewPanel} defaultSize={32} minSize={20} maxSize={48} className="min-w-0">
                  <div className="h-full overflow-y-auto"><GlobalGroupsPreview /></div>
                </Panel>
              </PanelGroup>
            )}
            <div className="flex h-9 items-center border-t border-white/[0.06] px-3 text-[11px] text-[#8e8e93]">
              <div className="flex min-w-0 flex-1 items-center gap-1.5">
                <span className="truncate">Global groups</span>
                {path.map((id, i) => (
                  <span key={id} className="flex min-w-0 items-center gap-1.5">
                    <Icon name="chevron" size={9} className="shrink-0 text-[#48484a]" />
                    <span className={cn('truncate', i === path.length - 1 && 'text-[#d1d1d6]')}>{groups?.find((g) => g.id === id)?.name}</span>
                  </span>
                ))}
              </div>
              {selectedIds.size > 0 && <span className="shrink-0 text-[#d1d1d6]">{selectedIds.size} selected</span>}
            </div>
          </>
        )}
      </div>

      <Dialog open={mobile && infoOpen} onOpenChange={(o) => { setInfoOpen(o); if (!o) setPreview(null) }}>
        <DialogContent sheet className="max-w-[560px] p-0">
          <div className="max-h-[62dvh] overflow-y-auto"><GlobalGroupsPreview /></div>
          <div className="flex flex-wrap gap-2 border-t border-white/[0.07] px-4 py-3">
            {previewMember && previewMember.direct !== false && (
              <MiniButton danger onClick={() => { setInfoOpen(false); void removeMember(previewMember) }}>Remove from group</MiniButton>
            )}
            {previewGroup && (
              <>
                <MiniButton onClick={() => { setInfoOpen(false); setMemberOpen(true) }}>Add people</MiniButton>
                <MiniButton onClick={() => { setInfoOpen(false); setSourceOpen(true) }}>Include group</MiniButton>
                <MiniButton onClick={() => { setInfoOpen(false); setEditing(previewGroup); setEditName(previewGroup.name) }}>Rename</MiniButton>
              </>
            )}
          </div>
        </DialogContent>
      </Dialog>

      <CreateGlobalGroupDialog />

      <GlobalSmartFilterDialog />

      <IncludeGroupDialog />

      <AddGlobalMembersDialog />

      <RenameGlobalGroupDialog />

      <DeleteGlobalGroupDialog />

    </div>
  )
}
