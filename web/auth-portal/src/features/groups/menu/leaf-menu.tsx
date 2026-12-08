import { ContextMenuContent, ContextMenuItem, ContextMenuLabel, ContextMenuSeparator } from '../../../components/ui/context-menu'
import { IS_MAC, personName } from '../../../admin/shared'
import { useGroups } from '../context'

/** Extracted from the Groups view; reads the shared model from context. */
export function GroupsContextMenu() {
  const {
    focusCol,
    setDeleteTarget,
    setMoveTarget,
    setDuplicateTarget,
    setDupCode,
    setDupName,
    selectAllRows,
    setBatchRemoveOpen,
    setMemberDialogOpen,
    platformId,
    previewGroup,
    previewMember,
    previewPlatform,
    itemsIn,
    selectedMemberIds,
    openMemberPermissions,
    openGroupCreate,
    openSelectedEditor,
    openBinding
  } = useGroups()

  return (
    <ContextMenuContent>
            <>
              {selectedMemberIds.size > 1 ? (
                <>
                  <ContextMenuLabel>{selectedMemberIds.size} members selected</ContextMenuLabel>
                  <ContextMenuItem onSelect={() => void openMemberPermissions()}>Permissions…</ContextMenuItem>
                  <ContextMenuItem destructive onSelect={() => setBatchRemoveOpen(true)}>Remove members…</ContextMenuItem>
                </>
              ) : previewMember ? (
                <>
                  <ContextMenuLabel>{personName(previewMember)}</ContextMenuLabel>
                  <ContextMenuItem onSelect={() => void openMemberPermissions()}>Permissions…</ContextMenuItem>
                  <ContextMenuItem destructive onSelect={() => setBatchRemoveOpen(true)}>Remove from group…</ContextMenuItem>
                </>
              ) : previewGroup ? (
                <>
                  <ContextMenuLabel>{previewGroup.name}</ContextMenuLabel>
                  <ContextMenuItem onSelect={() => setMemberDialogOpen(true)}>Add member…</ContextMenuItem>
                  <ContextMenuItem onSelect={openBinding}>Add permission…</ContextMenuItem>
                  <ContextMenuSeparator />
                  <ContextMenuItem onSelect={openSelectedEditor}>Rename group…</ContextMenuItem>
                  <ContextMenuItem
                    onSelect={() => {
                      setDuplicateTarget(previewGroup)
                      setDupCode(`${previewGroup.code}_copy`)
                      setDupName(`${previewGroup.name} copy`)
                    }}
                  >
                    Duplicate group…
                  </ContextMenuItem>
                  <ContextMenuItem onSelect={() => setMoveTarget(previewGroup)}>Move group…</ContextMenuItem>
                  <ContextMenuItem destructive onSelect={() => setDeleteTarget(previewGroup)}>Delete group…</ContextMenuItem>
                </>
              ) : previewPlatform ? (
                <>
                  <ContextMenuLabel>{previewPlatform.name}</ContextMenuLabel>
                  <ContextMenuItem onSelect={openGroupCreate}>New group…</ContextMenuItem>
                </>
              ) : null}

              {previewMember || previewGroup || previewPlatform ? <ContextMenuSeparator /> : null}
              <ContextMenuItem onSelect={() => selectAllRows(itemsIn(focusCol))}>
                Select All
                <span className="ml-auto font-mono text-[10px] text-[#6e6e73]">{IS_MAC ? '⌘A' : 'Ctrl+A'}</span>
              </ContextMenuItem>
              <ContextMenuItem disabled={!platformId} onSelect={openGroupCreate}>
                New group…
                <span className="ml-auto font-mono text-[10px] text-[#6e6e73]">{IS_MAC ? '⌘N' : 'Ctrl+N'}</span>
              </ContextMenuItem>
            </>
    </ContextMenuContent>
  )
}
