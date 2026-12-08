import { useEffect, useState } from 'react'
import { CommandDialog, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '../../components/ui/command'
import { api, type AdminUser, type Platform } from '../api'
import { Icon } from '../ui'
import { go } from './routes'

/** Select-all stays in place; the actions float, so the list never shifts. */
export function CommandPalette({ open, onClose, platforms, globalAdmin }: { open: boolean; onClose: () => void; platforms: Platform[]; globalAdmin: boolean }) {
  const [q, setQ] = useState('')
  const [users, setUsers] = useState<AdminUser[]>([])

  useEffect(() => {
    if (!open || !globalAdmin) return
    const term = q.trim()
    if (term.length < 2) {
      setUsers([])
      return
    }
    const timer = window.setTimeout(() => {
      api.users(term, '').then((page) => setUsers(page.items.slice(0, 5))).catch(() => setUsers([]))
    }, 200)
    return () => window.clearTimeout(timer)
  }, [q, open, globalAdmin])

  const matches = platforms.filter((p) => `${p.name} ${p.code}`.toLowerCase().includes(q.trim().toLowerCase())).slice(0, 5)
  const pages = [
    ['overview', 'Overview', 'home'],
    ['users', 'Users', 'users'],
    ['groups', 'Groups', 'folder'],
    ['templates', 'Templates', 'grid'],
    ['platforms', 'Platforms', 'platform'],
    ['requests', 'Requests', 'plus'],
    ['audit', 'Audit log', 'list'],
    ['tokens', 'Command line', 'terminal'],
  ].filter(([id, label]) => (!globalAdmin && ['users', 'audit'].includes(id) ? false : `${label}`.toLowerCase().includes(q.trim().toLowerCase())))

  return (
    <CommandDialog open={open} onOpenChange={(o) => !o && onClose()}>
      <CommandInput value={q} onValueChange={setQ} placeholder="Search platforms and people" autoFocus />
      <CommandList>
        <CommandEmpty>{q.trim().length < 2 ? 'Type at least two characters' : 'No results'}</CommandEmpty>

        {pages.length > 0 && (
          <CommandGroup heading="Go to">
            {pages.map(([id, label, icon]) => (
              <CommandItem key={id} value={`page-${id}`} onSelect={() => { onClose(); go(`#/admin/${id}`) }}>
                <Icon name={icon} size={15} className="text-[#8e8e93]" />
                <span className="flex-1 truncate">{label}</span>
              </CommandItem>
            ))}
            <CommandItem
              value="page-docs"
              onSelect={() => { onClose(); window.open('/#/docs', '_blank', 'noreferrer') }}
            >
              <Icon name="book" size={15} className="text-[#8e8e93]" />
              <span className="flex-1 truncate">Developer docs</span>
              <Icon name="external" size={12} className="text-[#6e6e73]" />
            </CommandItem>
          </CommandGroup>
        )}

        {matches.length > 0 && (
          <CommandGroup heading="Platforms">
            {matches.map((p) => (
              <CommandItem key={p.id} value={`platform-${p.id}`} onSelect={() => { onClose(); go(`#/admin/platforms/${p.id}`) }}>
                <Icon name="platform" size={15} className="text-[#8e8e93]" />
                <span className="flex-1 truncate">{p.name}</span>
                <span className="font-mono text-[11px] text-[#6e6e73]">{p.code}</span>
              </CommandItem>
            ))}
          </CommandGroup>
        )}

        {users.length > 0 && (
          <CommandGroup heading="People">
            {users.map((u) => (
              <CommandItem key={u.id} value={`user-${u.id}`} onSelect={() => { onClose(); go(`#/admin/users?q=${encodeURIComponent(u.username)}`) }}>
                <span className="grid h-5 w-5 place-items-center rounded-full bg-white/[0.1] text-[9px]">{u.display_name.slice(0, 1)}</span>
                <span className="flex-1 truncate">{u.display_name}</span>
                <span className="truncate text-[11px] text-[#6e6e73]">@{u.username}</span>
              </CommandItem>
            ))}
          </CommandGroup>
        )}
      </CommandList>
    </CommandDialog>
  )
}
