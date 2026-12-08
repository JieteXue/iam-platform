import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../../components/ui/dropdown-menu'
import { Switch } from '../../components/ui/switch'
import { cn } from '../../lib/utils'
import { describeFilter } from '../../admin/filter/summary'
import { personName } from '../../admin/shared'
import {Avatar, Icon, MiniButton, PillButton, Status, formatDate} from '../../admin/ui'
import { useGroups } from './context'

/** Right-hand preview pane: selection summary, member/group/platform detail. */
export function GroupsPreview() {
  const {
    path,
    focusCol,
    setFocusCol,
    setDeleteTarget,
    selectedIds,
    setSelectedIds,
    setAnchorId,
    setBatchRemoveOpen,
    previewMembers,
    inclusions,
    setSourceOpen,
    setSourceId,
    setSourceMode,
    platformId,
    groups,
    bindings,
    roles,
    activeGroup,
    previewGroup,
    previewMember,
    previewPlatform,
    itemsIn,
    platforms,
    toggle,
    togglePublic,
    openMemberPermissions,
    openDynamic,
    inclusionAction,
    groupBindings,
    inheritedBindings,
    scopeLabel,
    revokeBinding
  } = useGroups()

    if (selectedIds.size > 1) {
      const picked = itemsIn(focusCol).filter((i) => selectedIds.has(i.id))
      const memberPicked = picked.filter((i) => i.kind === 'member')
      return (
        <div className="p-4">
          <div className="text-[15px] font-semibold tracking-[-0.01em]">{selectedIds.size} items selected</div>
          <div className="mt-1 text-[11px] text-[#8e8e93]">{memberPicked.length} members · {selectedIds.size - memberPicked.length} folders</div>
          <div className="mt-3 overflow-hidden rounded-[9px] bg-white/[0.04]">
            {picked.slice(0, 8).map((i) => (
              <div key={i.id} className="truncate border-t border-white/[0.05] px-2.5 py-1.5 text-[12px] first:border-t-0">{i.name}</div>
            ))}
            {picked.length > 8 && <div className="px-2.5 py-1.5 text-[11px] text-[#6e6e73]">+{picked.length - 8} more</div>}
          </div>
          {memberPicked.length > 0 && (
            <div className="mt-3 flex gap-2">
              <PillButton onClick={() => void openMemberPermissions()}>Permissions…</PillButton>
              <PillButton className="text-[#ff6961]" onClick={() => setBatchRemoveOpen(true)}>Remove</PillButton>
            </div>
          )}
        </div>
      )
    }

    if (previewMember) {
      return (
        <div className="p-4">
          <div className="flex items-start justify-between">
            <Avatar name={personName(previewMember)} seed={previewMember.username} size={44} />
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <button data-kind="dark" data-pill className="glass glass-control grid h-7 w-7 place-items-center rounded-full text-[#c7c7cc]" aria-label="Member actions">
                  <Icon name="more" size={14} />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" side="bottom">
                <DropdownMenuItem destructive onSelect={() => {
                  setSelectedIds(new Set([previewMember.user_id]))
                  setAnchorId(previewMember.user_id)
                  setFocusCol(path.length)
                  setBatchRemoveOpen(true)
                }}>
                  Remove from group…
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
          <div className="mt-3 text-[17px] font-semibold tracking-[-0.01em]">{personName(previewMember)}</div>
          <div className="font-mono text-[11px] text-[#8e8e93]">@{previewMember.username}</div>
          <div className="mt-2"><Status status={previewMember.status} /></div>

          <div className="mt-4 space-y-1 border-t border-white/[0.06] pt-3">
            {previewMember.email && (
              <div className="flex items-center justify-between gap-3 py-1">
                <span className="text-[11px] text-[#8e8e93]">Email</span>
                <span className="truncate text-[12px]">{previewMember.email}</span>
              </div>
            )}
            <div className="flex items-center justify-between gap-3 py-1">
              <span className="text-[11px] text-[#8e8e93]">Joined</span>
              <span className="text-[12px]">{formatDate(previewMember.joined_at)}</span>
            </div>
            {activeGroup && (
              <div className="flex items-center justify-between gap-3 py-1">
                <span className="text-[11px] text-[#8e8e93]">Member of</span>
                <span className="truncate text-[12px]">{activeGroup.name}</span>
              </div>
            )}
          </div>

          {(groupBindings.length > 0 || inheritedBindings.length > 0) && activeGroup && (
            <div className="mt-4 border-t border-white/[0.06] pt-3">
              <div className="text-[11px] font-medium text-[#8e8e93]">Access via {activeGroup.name}</div>
              <div className="mt-1.5 rounded-[9px] bg-white/[0.04]">
                {groupBindings.map((b) => (
                  <div key={b.id} className="border-t border-white/[0.05] px-2.5 py-2 first:border-t-0">
                    <div className="truncate text-[12px]">{b.role_name}</div>
                    <div className="truncate text-[11px] text-[#8e8e93]">{scopeLabel(b)}</div>
                  </div>
                ))}
                {inheritedBindings.map(({ b, from }) => (
                  <div key={`${b.id}-${from.id}`} className="border-t border-white/[0.05] px-2.5 py-2">
                    <div className="truncate text-[12px] text-[#d1d1d6]">{b.role_name}</div>
                    <div className="truncate text-[11px] text-[#8e8e93]">{scopeLabel(b)} · from {from.name}</div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )
    }

    if (previewGroup) {
      return (
        <div className="p-4">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <div className="truncate text-[17px] font-semibold tracking-[-0.01em]">{previewGroup.name}</div>
                {previewGroup.member_filter && <span className="shrink-0 rounded-full bg-[#0a84ff]/15 px-2 py-[1px] text-[10px] text-[#64b5ff] ring-1 ring-[#0a84ff]/20">Smart</span>}
              </div>
              <div className="font-mono text-[11px] text-[#8e8e93]">
                {previewGroup.code}{previewGroup.is_public ? ' · Public' : ''}
              </div>
              {previewGroup.parent_group_name && (
                <div className="truncate text-[11px] text-[#8e8e93]">Child of {previewGroup.parent_group_name}</div>
              )}
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <Switch
                checked={previewGroup.status !== 'disabled'}
                onCheckedChange={(on) => void toggle(previewGroup, on)}
                aria-label="Enable group"
              />
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <button data-kind="dark" data-pill className="glass glass-control grid h-7 w-7 place-items-center rounded-full text-[#c7c7cc]" aria-label="Group actions">
                    <Icon name="more" size={14} />
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" side="bottom">
                  <DropdownMenuItem onSelect={() => void togglePublic(previewGroup, !previewGroup.is_public)}>
                    {previewGroup.is_public ? 'Make private' : 'Make public'}
                  </DropdownMenuItem>
                  <DropdownMenuItem destructive onSelect={() => setDeleteTarget(previewGroup)}>Delete group…</DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>

          <div className="mt-3 flex items-center gap-4 text-[11px] text-[#8e8e93]">
            <span>{previewMembers ? `${previewMembers.length} members` : '…'}</span>
            <span>{groups.filter((g) => g.parent_group_id === previewGroup.id).length} child groups</span>
          </div>

          <div className="mt-3 rounded-[10px] bg-white/[0.04] p-2.5 ring-1 ring-white/[0.05]">
            <div className="flex items-center justify-between">
              <div className="text-[11px] font-medium text-[#8e8e93]">Smart group</div>
              <button onClick={() => openDynamic(previewGroup)} className="text-[11px] text-[#0a84ff] hover:opacity-80">
                {previewGroup.member_filter ? 'Edit filter' : 'Set filter'}
              </button>
            </div>
            {previewGroup.member_filter ? (
              <>
                <p className="mt-1 text-[12px] text-[#d1d1d6]">{describeFilter(previewGroup.member_filter, { groups: groups.map((g) => ({ id: g.id, name: g.name, code: g.code })), platforms: platforms.filter((p) => p.id === platformId).map((p) => ({ id: p.id, name: p.name, code: p.code })), roles: roles.map((r) => ({ id: r.id, name: r.name, code: r.code })) })}</p>
                <p className="mt-0.5 text-[10.5px] leading-relaxed text-[#6e6e73]">People matching this rule join automatically, including future registrations.</p>
              </>
            ) : (
              <p className="mt-1 text-[11px] text-[#6e6e73]">People matching the rule join automatically.</p>
            )}
          </div>
          {(() => {
            const bound = bindings
              .filter((b) => b.group_id === previewGroup.id && b.status === 'active')
              .map((b) => roles.find((r) => r.id === b.role_id)?.name ?? b.role_id)
            return (
              <div className="mt-3">
                <div className="text-[11px] text-[#8e8e93]">Roles</div>
                {bound.length === 0 ? (
                  <p className="mt-1 text-[12px] text-[#6e6e73]">No permissions granted yet</p>
                ) : (
                  <div className="mt-1 flex flex-wrap gap-1.5">
                    {bound.map((name, i) => (
                      <span key={`${name}-${i}`} className="rounded-full bg-white/[0.07] px-2 py-[2px] text-[11px] text-[#d1d1d6] ring-1 ring-white/[0.05]">
                        {name}
                      </span>
                    ))}
                  </div>
                )}
              </div>
            )
          })()}

          <div className="mt-4 border-t border-white/[0.06] pt-3">
            <div className="flex items-center justify-between">
              <div className="text-[11px] font-medium text-[#8e8e93]">Included groups</div>
              <button
                onClick={() => { setSourceOpen(true); setSourceId(''); setSourceMode('LIVE') }}
                className="text-[11px] text-[#0a84ff] hover:opacity-80"
              >
                Add
              </button>
            </div>
            {inclusions === null ? (
              <p className="mt-1 text-[11px] text-[#6e6e73]">Loading…</p>
            ) : inclusions.length === 0 ? (
              <p className="mt-1 text-[11px] text-[#6e6e73]">No included groups</p>
            ) : (
              <div className="mt-1.5 space-y-1">
                {inclusions.map((inc) => (
                  <div key={inc.id} className="rounded-[9px] bg-white/[0.04] px-2.5 py-2">
                    <div className="flex items-center gap-2">
                      <span className="min-w-0 flex-1 truncate text-[12px] text-[#d1d1d6]">{inc.source_group_name}</span>
                      <span className={cn('shrink-0 rounded-full px-1.5 py-[1px] text-[10px] ring-1', inc.mode === 'LIVE' ? 'bg-[#30d158]/14 text-[#4ade80] ring-[#30d158]/25' : 'bg-[#ff9f0a]/14 text-[#ffb340] ring-[#ff9f0a]/25')}>
                        {inc.mode === 'LIVE' ? 'Live' : 'Snapshot'}
                      </span>
                      <span className="shrink-0 text-[10px] text-[#6e6e73]">{inc.member_count}</span>
                    </div>
                    <div className="mt-1 flex flex-wrap gap-1.5">
                      {inc.mode === 'LIVE' ? (
                        <MiniButton onClick={() => void inclusionAction(inc, 'freeze')}>Freeze</MiniButton>
                      ) : (
                        <MiniButton onClick={() => void inclusionAction(inc, 'resume')}>Resume live</MiniButton>
                      )}
                      <MiniButton danger onClick={() => void inclusionAction(inc, 'delete')}>Remove</MiniButton>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="mt-4 border-t border-white/[0.06] pt-3">
            <div className="text-[11px] font-medium text-[#8e8e93]">Access</div>
            <div className="mt-1.5 rounded-[9px] bg-white/[0.04]">
              {groupBindings.length === 0 && inheritedBindings.length === 0 ? (
                <p className="px-2.5 py-2 text-[11px] text-[#6e6e73]">No roles bound</p>
              ) : (
                <>
                  {groupBindings.map((b) => (
                    <div key={b.id} className="group flex items-center gap-2 border-t border-white/[0.05] px-2.5 py-2 first:border-t-0">
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-[12px]">{b.role_name}</div>
                        <div className="truncate text-[11px] text-[#8e8e93]">{scopeLabel(b)}</div>
                      </div>
                      <MiniButton danger className="opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100 sm:focus-within:opacity-100" onClick={() => void revokeBinding(b)}>
                        Remove
                      </MiniButton>
                    </div>
                  ))}
                  {inheritedBindings.map(({ b, from }) => (
                    <div key={`${b.id}-${from.id}`} className="border-t border-white/[0.05] px-2.5 py-2">
                      <div className="truncate text-[12px] text-[#d1d1d6]">{b.role_name}</div>
                      <div className="truncate text-[11px] text-[#8e8e93]">{scopeLabel(b)} · inherited from {from.name}</div>
                    </div>
                  ))}
                </>
              )}
            </div>
          </div>
        </div>
      )
    }

    if (previewPlatform) {
      return (
        <div className="p-4">
          <div className="text-[17px] font-semibold tracking-[-0.01em]">{previewPlatform.name}</div>
          <div className="font-mono text-[11px] text-[#8e8e93]">{previewPlatform.code}</div>
          <div className="mt-4 space-y-1 border-t border-white/[0.06] pt-3 text-[12px]">
            <div className="flex justify-between gap-3 py-1"><span className="text-[11px] text-[#8e8e93]">Groups</span><span>{groups.length}</span></div>
          </div>
        </div>
      )
    }

    return <div className="flex h-full items-center justify-center px-6 text-center text-[12px] text-[#6e6e73]">Select an item to preview</div>
  
}
