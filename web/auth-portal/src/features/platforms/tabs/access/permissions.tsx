import type { Permission } from '../../../../admin/api'
import { cn } from '../../../../lib/utils'
import { Checkbox } from '../../../../components/ui/checkbox'
import { Dialog, DialogContent, DialogTitle } from '../../../../components/ui/dialog'
import { Input } from '../../../../components/ui/input'
import { Card, Empty, Icon, PillButton, SearchField } from '../../../../admin/ui'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../../../../components/ui/dropdown-menu'
import { BulkBar } from './roles'

/** The Permissions list with its bulk bar and search box. */
export function PermissionsSection({
  permissions, listed, query, onQuery, selected, setSelected, busy, onBulk, onEdit, onDelete,
}: {
  permissions: Permission[]
  listed: Permission[]
  query: string
  onQuery: (v: string) => void
  selected: Set<string>
  setSelected: (updater: (prev: Set<string>) => Set<string>) => void
  busy: boolean
  onBulk: (enable: boolean) => void
  onEdit: (p: Permission) => void
  onDelete: (p: Permission) => void
}) {
  return (
    <>
            <div className="flex items-center gap-2">
              <SearchField value={query} onChange={onQuery} placeholder="Search permissions" className="w-full max-w-[260px]" />
            </div>
            <BulkBar
              ids={listed.map((p) => p.id)}
              selected={selected}
              setSelected={(next) => setSelected(() => next)}
              busy={busy}
              onToggle={(enable) => void onBulk(enable)}
            />
            <Card>
              {permissions.length === 0 ? <Empty icon="grid" title="No permissions">Permission codes are the actions your platform checks.</Empty> : listed.length === 0 ? <Empty icon="search" title="No matches">No permission matches “{query.trim()}”.</Empty> : listed.map((p) => (
                <div
                  key={p.id}
                  className={cn(
                    'relative flex w-full items-center gap-3 px-4 py-3 text-left',
                    'before:absolute before:inset-x-4 before:top-0 before:h-px before:bg-white/[0.055] first:before:hidden',
                    selected.has(p.id) && 'row-selected',
                  )}
                >
                  {/* The row body is its own control: the trailing "…" menu must
                      not be nested inside a button. */}
                  <button
                    onClick={() => setSelected((prev) => {
                      const next = new Set(prev)
                      if (next.has(p.id)) next.delete(p.id)
                      else next.add(p.id)
                      return next
                    })}
                    className="flex min-w-0 flex-1 items-center gap-3 text-left outline-none"
                  >
                    <span className="pointer-events-none">
                      <Checkbox checked={selected.has(p.id)} />
                    </span>
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-[14px]">{p.name}</span>
                        {p.status === 'disabled' && <span className="text-[11px] text-[#ff6961]">disabled</span>}
                      </div>
                      <div className="font-mono text-[11px] text-[#8e8e93]">{p.code}</div>
                    </div>
                  </button>
                  <span className="shrink-0 text-[11px] text-[#8e8e93]">{p.resource_type} / {p.action}</span>
                  <span className="shrink-0">
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <button
                          aria-label={`Actions for ${p.name}`}
                          className="grid h-6 w-6 place-items-center rounded-full text-[#8e8e93] transition-colors hover:bg-white/[0.08] hover:text-white"
                        >
                          <Icon name="more" size={14} />
                        </button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => onEdit(p)}>Rename…</DropdownMenuItem>
                        <DropdownMenuItem destructive onSelect={() => onDelete(p)}>Delete permission…</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </span>
                </div>
              ))}
            </Card>
    </>
  )
}

/** Register a new permission code (resource type + action). */
export function NewPermissionDialog({
  newPermOpen, setNewPermOpen, newPermName, setNewPermName, newPermCode, setNewPermCode,
  newPermResource, setNewPermResource, newPermAction, setNewPermAction, busy, createPermission,
}: {
  newPermOpen: boolean
  setNewPermOpen: (open: boolean) => void
  newPermName: string
  setNewPermName: (v: string) => void
  newPermCode: string
  setNewPermCode: (v: string) => void
  newPermResource: string
  setNewPermResource: (v: string) => void
  newPermAction: string
  setNewPermAction: (v: string) => void
  busy: boolean
  createPermission: () => void
}) {
  return (
    <>
      <Dialog open={newPermOpen} onOpenChange={setNewPermOpen}>
        <DialogContent className="max-w-[460px] p-5">
          <DialogTitle>New permission</DialogTitle>
          <div className="mt-4 space-y-3">
            <Input data-kind="dark" value={newPermName} onChange={(e) => setNewPermName(e.target.value)} placeholder="Name" className="glass glass-field glass-inner h-10 text-[14px]" />
            <Input data-kind="dark" value={newPermCode} onChange={(e) => setNewPermCode(e.target.value)} placeholder="Code (unique in platform)" className="glass glass-field glass-inner h-10 font-mono text-[14px]" />
            <div className="grid grid-cols-2 gap-3">
              <Input data-kind="dark" value={newPermResource} onChange={(e) => setNewPermResource(e.target.value)} placeholder="Resource type" className="glass glass-field glass-inner h-10 font-mono text-[14px]" />
              <Input data-kind="dark" value={newPermAction} onChange={(e) => setNewPermAction(e.target.value)} placeholder="Action" className="glass glass-field glass-inner h-10 font-mono text-[14px]" />
            </div>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setNewPermOpen(false)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={busy || !newPermCode.trim() || !newPermName.trim()} onClick={() => void createPermission()}>Create</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
