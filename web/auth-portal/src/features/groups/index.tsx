import { toast } from 'sonner'
import { Panel, PanelGroup, PanelResizeHandle } from 'react-resizable-panels'
import { api, type Platform } from '../../admin/api'
import { ContextMenu, ContextMenuTrigger } from '../../components/ui/context-menu'
import { Dialog, DialogContent } from '../../components/ui/dialog'
import { cn } from '../../lib/utils'
import { Card, Empty, Icon, MiniButton, SearchField } from '../../admin/ui'
import { GroupsProvider, useGroups } from './context'
import { GroupsFinder } from './finder'
import { GroupsPreview } from './preview'
import { GroupsContextMenu, CreateGroupDialog, RenameGroupDialog, MoveGroupDialog, DuplicateGroupDialog, DeleteGroupDialog, SmartFilterDialog, IncludeGroupDialog, GrantBindingDialog } from './group-menu'
import { BatchRemoveDialog, MemberPermissionsDialog } from './members'
import { AddMembersDialog } from './member-picker'

export function Groups({ platforms }: { platforms: Platform[] }) {
  return (
    <GroupsProvider platforms={platforms}>
      <GroupsShell />
    </GroupsProvider>
  )
}

function GroupsShell() {
  const {
    platforms,
    mobile,
    path,
    setPreview,
    infoOpen,
    setInfoOpen,
    q,
    setQ,
    setDeleteTarget,
    setMoveTarget,
    setDuplicateTarget,
    setDupCode,
    setDupName,
    selectedIds,
    setBatchRemoveOpen,
    setMemberDialogOpen,
    previewPanel,
    platformId,
    activeGroup,
    previewGroup,
    previewMember,
    previewPlatform,
    selectedMemberIds,
    goUp,
    togglePublic,
    openMemberPermissions,
    openGroupCreate,
    openSelectedEditor,
    openBinding,
    crumb,
    footerCount,
    parentName
  } = useGroups()

  if (!platforms.length) {
    return (
      <Card>
        <Empty
          action={<a href="#/admin/requests" className="text-[12px] text-[#0a84ff] hover:opacity-80">Request a platform →</a>}
        >
          No platforms you can administer. Ask for a platform, then its groups appear here.
        </Empty>
      </Card>
    )
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        {mobile && path.length > 1 && (
          <MiniButton icon="chevron" iconClassName="rotate-180" onClick={goUp}>
            <span className="max-w-[120px] truncate">{parentName || 'Back'}</span>
          </MiniButton>
        )}
        <SearchField value={q} onChange={setQ} placeholder="Search groups" disabled={!platformId} className="w-full max-w-[260px]" />
        {mobile && activeGroup && (
          <MiniButton icon="more" onClick={() => { setPreview({ kind: 'group', id: activeGroup.id }); setInfoOpen(true) }}>Actions</MiniButton>
        )}
        <MiniButton
          icon="download"
          disabled={!platformId}
          onClick={() => void api.exportGroups(platformId).then(() => toast.success('Export started')).catch((err) => toast.error(err instanceof Error ? err.message : 'Could not export'))}
        >
          Export
        </MiniButton>
        <div className="ml-auto hidden text-[11px] text-[#6e6e73] md:block">Right-click for actions</div>
        <div className="ml-auto text-[11px] text-[#6e6e73] md:hidden">Tap an item for actions</div>
      </div>

      <div data-kind="dark" className="glass glass-card overflow-hidden">
        <ContextMenu>
            <ContextMenuTrigger asChild>
              {/* One child only: Radix's asChild slot needs a single element, and
                  rendering the Finder twice would fight over the same ref. */}
              <div className="h-full min-w-0">
              {mobile ? (
                <div className="h-[calc(100dvh-300px)] min-h-[320px]"><GroupsFinder /></div>
              ) : (
              <PanelGroup direction="horizontal" autoSaveId="iam-groups-split" className="flex h-[calc(100vh-272px)] min-h-[380px]">
                <Panel minSize={45} className="min-w-0">
                  <GroupsFinder />
                </Panel>
                <PanelResizeHandle
                  onDoubleClick={() => {
                    const panel = previewPanel.current
                    if (!panel) return
                    panel.resize(panel.getSize() > 30 ? 20 : 34)
                  }}
                  title="Drag to resize · double-click to toggle"
                  className="group relative w-1.5 shrink-0 cursor-col-resize bg-white/[0.04] transition-colors hover:bg-white/[0.1] data-[resize-handle-state=drag]:bg-[#0a84ff]/50"
                >
                  <span className="absolute inset-y-0 left-1/2 w-px -translate-x-1/2 bg-white/[0.09]" />
                </PanelResizeHandle>
                <Panel ref={previewPanel} defaultSize={28} minSize={18} maxSize={45} className="min-w-0">
                  <div className="h-full overflow-y-auto"><GroupsPreview /></div>
                </Panel>
              </PanelGroup>
              )}
              </div>
            </ContextMenuTrigger>
            <GroupsContextMenu />
          </ContextMenu>

        <div className="flex h-9 items-center gap-3 border-t border-white/[0.06] px-3 text-[11px] text-[#8e8e93]">
          {selectedIds.size > 0 ? (
            <>
              <span className="shrink-0 text-[#d1d1d6]">{selectedIds.size} selected</span>
              {selectedMemberIds.size > 0 && <span className="shrink-0 text-[#6e6e73]">{selectedMemberIds.size} members</span>}
            </>
          ) : (
            <>
              <div className="flex min-w-0 flex-1 items-center gap-1.5">
                {crumb.map((label, i) => (
                  <span key={i} className="flex min-w-0 items-center gap-1.5">
                    {i > 0 && <Icon name="chevron" size={9} className="shrink-0 text-[#48484a]" />}
                    <span className={cn('truncate', i === crumb.length - 1 && 'text-[#d1d1d6]')}>{label}</span>
                  </span>
                ))}
              </div>
              <span className="shrink-0 tabular-nums">{footerCount}</span>
            </>
          )}
        </div>
      </div>

      <Dialog open={mobile && infoOpen} onOpenChange={(open) => { setInfoOpen(open); if (!open) setPreview(null) }}>
        <DialogContent sheet className="max-w-[560px] p-0">
          <div className="max-h-[62dvh] overflow-y-auto"><GroupsPreview /></div>
          <div className="flex flex-wrap gap-2 border-t border-white/[0.07] px-4 py-3">
            {previewMember && (
              <>
                <MiniButton onClick={() => { setInfoOpen(false); void openMemberPermissions() }}>Permissions…</MiniButton>
                <MiniButton danger onClick={() => { setInfoOpen(false); setBatchRemoveOpen(true) }}>Remove from group</MiniButton>
              </>
            )}
            {previewGroup && (
              <>
                <MiniButton onClick={() => { setInfoOpen(false); openSelectedEditor() }}>Rename</MiniButton>
                <MiniButton onClick={() => { setInfoOpen(false); setMemberDialogOpen(true) }}>Add member</MiniButton>
                <MiniButton onClick={() => { setInfoOpen(false); openBinding() }}>Add permission</MiniButton>
                <MiniButton onClick={() => { setInfoOpen(false); setDupCode(`${previewGroup.code}_copy`); setDupName(`${previewGroup.name} copy`); setDuplicateTarget(previewGroup) }}>Duplicate</MiniButton>
                <MiniButton onClick={() => { setInfoOpen(false); setMoveTarget(previewGroup) }}>Move</MiniButton>
                <MiniButton onClick={() => { setInfoOpen(false); void togglePublic(previewGroup, !previewGroup.is_public) }}>
                  {previewGroup.is_public ? 'Make private' : 'Make public'}
                </MiniButton>
                <MiniButton danger onClick={() => { setInfoOpen(false); setDeleteTarget(previewGroup) }}>Delete</MiniButton>
              </>
            )}
            {previewPlatform && (
              <MiniButton onClick={() => { setInfoOpen(false); openGroupCreate() }}>New group</MiniButton>
            )}
          </div>
        </DialogContent>
      </Dialog>

      <SmartFilterDialog />

      <IncludeGroupDialog />

      <RenameGroupDialog />

      <AddMembersDialog />

      <BatchRemoveDialog />

      <MemberPermissionsDialog />

      <DeleteGroupDialog />

      <GrantBindingDialog />

      <DuplicateGroupDialog />

      <MoveGroupDialog />

      <CreateGroupDialog />
    </div>
  )
}
