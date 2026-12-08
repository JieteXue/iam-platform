import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../../components/ui/dropdown-menu'
import { cn } from '../../lib/utils'
import { describeFilter } from '../../admin/filter/summary'
import {Avatar, Icon, MiniButton, Status} from '../../admin/ui'
import { useGlobalGroups } from './context'

/** Detail pane for the selected global group or member. */
export function GlobalGroupsPreview() {
  const {
    groups,
    inclusions,
    setSourceOpen,
    setMemberOpen,
    setEditing,
    setEditName,
    setDeleteTarget,
    previewGroup,
    previewMember,
    setGroupEnabled,
    removeMember,
    openDynamic,
    sourceAction,
    membersIn
  } = useGlobalGroups()

    if (previewMember) {
      return (
        <div className="p-4">
          <Avatar name={previewMember.display_name || previewMember.username} seed={previewMember.username} size={44} />
          <div className="mt-3 text-[17px] font-semibold tracking-[-0.01em]">{previewMember.display_name}</div>
          <div className="font-mono text-[11px] text-[#8e8e93]">@{previewMember.username}</div>
          {previewMember.direct === false && (
            <div className="mt-2 text-[11px] text-[#8e8e93]">via {(previewMember.sources ?? []).map((x) => `${x.name}${x.mode === 'FROZEN' ? ' (snapshot)' : ''}`).join(', ')}</div>
          )}
          <div className="mt-2"><Status status={previewMember.status} /></div>
          {previewMember.direct !== false && (
            <div className="mt-4"><MiniButton danger onClick={() => void removeMember(previewMember)}>Remove from group</MiniButton></div>
          )}
        </div>
      )
    }
    if (!previewGroup) {
      return <div className="flex h-full items-center justify-center px-6 text-center text-[12px] text-[#6e6e73]">Select a global group</div>
    }
    return (
      <div className="p-4">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <div className="truncate text-[18px] font-semibold tracking-[-0.01em]">{previewGroup.name}</div>
              {previewGroup.member_filter && <span className="shrink-0 rounded-full bg-[#0a84ff]/15 px-2 py-[1px] text-[10px] text-[#64b5ff] ring-1 ring-[#0a84ff]/20">Smart</span>}
            </div>
            <div className="font-mono text-[11px] text-[#8e8e93]">{previewGroup.code}</div>
            {previewGroup.parent_group_name && <div className="text-[11px] text-[#8e8e93]">Child of {previewGroup.parent_group_name}</div>}
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button aria-label="Group actions" data-kind="dark" data-pill className="glass glass-control grid h-7 w-7 place-items-center rounded-full text-[#c7c7cc]">
                <Icon name="more" size={14} />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={() => { setEditing(previewGroup); setEditName(previewGroup.name) }}>Rename group…</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => void setGroupEnabled(previewGroup, previewGroup.status === 'disabled')}>
                {previewGroup.status === 'disabled' ? 'Enable group' : 'Disable group'}
              </DropdownMenuItem>
              <DropdownMenuItem destructive onSelect={() => setDeleteTarget(previewGroup)}>Delete group…</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
        <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11px] text-[#8e8e93]">
          <span>{membersIn(previewGroup.id).length} members</span>
          <span>{groups?.filter((g) => g.parent_group_id === previewGroup.id).length ?? 0} child groups</span>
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
              <p className="mt-1 text-[12px] text-[#d1d1d6]">{describeFilter(previewGroup.member_filter, { groups: (groups ?? []).map((g) => ({ id: g.id, name: g.name, code: g.code })) })}</p>
              <p className="mt-0.5 text-[10.5px] leading-relaxed text-[#6e6e73]">People matching this rule join automatically, including future registrations.</p>
            </>
          ) : (
            <p className="mt-1 text-[11px] text-[#6e6e73]">Add members by a rule (ID prefix/range, group) and keep it in sync.</p>
          )}
        </div>
        <div className="mt-3 flex flex-wrap gap-1.5">
          <MiniButton icon="plus" onClick={() => setMemberOpen(true)}>Add people</MiniButton>
          <MiniButton icon="folder" onClick={() => setSourceOpen(true)}>Include group</MiniButton>
        </div>

        <div className="mt-4 border-t border-white/[0.06] pt-3">
          <div className="flex items-center justify-between">
            <span className="text-[11px] font-medium text-[#8e8e93]">Included groups</span>
            <span className="text-[10px] text-[#6e6e73]">{inclusions?.length ?? ''}</span>
          </div>
          {inclusions === null ? <p className="mt-1 text-[11px] text-[#6e6e73]">Loading…</p> : inclusions.length === 0 ? (
            <p className="mt-1 text-[11px] text-[#6e6e73]">None</p>
          ) : (
            <div className="mt-1.5 space-y-1">
              {inclusions.map((inc) => (
                <div key={inc.id} className="rounded-[9px] bg-white/[0.04] px-2.5 py-1.5">
                  <div className="flex items-center gap-2">
                    <span className="min-w-0 flex-1 truncate text-[12px] text-[#d1d1d6]">{inc.source_group_name}</span>
                    <span className={cn('shrink-0 rounded-full px-1.5 py-[1px] text-[10px] ring-1', inc.mode === 'LIVE' ? 'bg-[#30d158]/14 text-[#4ade80] ring-[#30d158]/25' : 'bg-[#ff9f0a]/14 text-[#ffb340] ring-[#ff9f0a]/25')}>
                      {inc.mode === 'LIVE' ? 'Live' : 'Snapshot'}
                    </span>
                  </div>
                  <div className="mt-1 flex flex-wrap gap-1.5">
                    {inc.mode === 'LIVE'
                      ? <MiniButton onClick={() => void sourceAction(inc, 'freeze')}>Freeze</MiniButton>
                      : <MiniButton onClick={() => void sourceAction(inc, 'resume')}>Resume</MiniButton>}
                    <MiniButton danger onClick={() => void sourceAction(inc, 'delete')}>Remove</MiniButton>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    )
  
}
