import type { ProfileResponse } from '../../api'
import { logout } from '../../auth'
import { cn } from '../../lib/utils'
import { Avatar, Icon } from '../ui'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuRadioGroup, DropdownMenuRadioItem,
  DropdownMenuSub, DropdownMenuSubContent, DropdownMenuSubTrigger, DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu'
import { NAV } from './nav'
import { go, type View } from './routes'
import { setThemeMode, useThemeMode, type ThemeMode } from '../../lib/theme'

export function Sidebar({ view, globalAdmin, profile, onOpenPalette, prefetchView }: {
  view: View
  globalAdmin: boolean
  profile: ProfileResponse | null
  onOpenPalette: () => void
  prefetchView: (id: string) => void
}) {
  const theme = useThemeMode()
  return (
    <aside className="sticky top-0 hidden h-screen w-[252px] shrink-0 p-3 md:flex">
      <div className="glass glass-dark flex h-full w-full flex-col overflow-hidden rounded-[20px] px-2.5 py-3" data-kind="dark">
      <div className="flex items-center gap-2 px-2 pb-3">
        <span className="grid h-7 w-7 place-items-center rounded-[8px] bg-white/[0.1] ring-1 ring-white/10"><img src="/brand/iam-mark-ui.png" alt="" className="h-[18px] w-[18px]" /></span>
        <span className="text-[13px] font-medium text-[#d1d1d6]">IAM Console</span>
      </div>

      <button
        onClick={onOpenPalette}
        className="mb-4 flex h-8 w-full items-center gap-2 rounded-[10px] bg-white/[0.08] px-2.5 text-left text-[12.5px] text-[#8e8e93] ring-1 ring-white/[0.05] transition-colors hover:bg-white/[0.11] hover:text-white focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-[#0a84ff]/30"
      >
        <Icon name="search" size={14} className="text-[#6e6e73]" />
        <span className="flex-1 truncate">Find a person or platform</span>
        <kbd className="rounded-[5px] bg-white/[0.08] px-1.5 py-[1px] font-mono text-[10px] text-[#8e8e93]">⌘K</kbd>
      </button>

      <nav className="min-h-0 flex-1 space-y-5 overflow-y-auto pr-0.5">
        {NAV.map((section) => {
          const items = section.items.filter((i) => !i.adminOnly || globalAdmin)
          if (!items.length) return null
          return (
            <div key={section.group}>
              <div className="px-2 pb-1 text-[11px] font-medium text-[#6e6e73]">{section.group}</div>
              {items.map((item) => {
                const active = !item.external && (view.name === item.id || (item.id === 'platforms' && view.name === 'platform'))
                if (item.external) {
                  return (
                    <a
                      key={item.label}
                      href={item.external}
                      target="_blank"
                      rel="noreferrer"
                      className="flex w-full items-center gap-2.5 rounded-[9px] px-2.5 py-[6px] text-[13px] text-[#a1a1a6] transition-colors hover:bg-white/[0.07] hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/40"
                    >
                      <Icon name={item.icon} size={16} className="text-[#8e8e93]" />
                      <span className="flex-1 truncate">{item.label}</span>
                      <Icon name="external" size={12} className="text-[#6e6e73]" />
                    </a>
                  )
                }
                return (
                  <button
                    key={item.id}
                    onClick={() => go(`#/admin/${item.id}`)}
                    onMouseEnter={() => prefetchView(item.id)}
                    onFocus={() => prefetchView(item.id)}
                    aria-current={active ? 'page' : undefined}
                    className={cn(
                      'flex w-full items-center gap-2.5 rounded-[9px] px-2.5 py-[6px] text-[13px] transition-colors',
                      'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/40',
                      active
                        ? 'nav-active text-white'
                        : 'text-[#a1a1a6] hover:bg-white/[0.07] hover:text-white',
                    )}
                  >
                    <Icon name={item.icon} size={16} className={active ? 'text-[#0a84ff]' : 'text-[#8e8e93]'} />
                    {item.label}
                  </button>
                )
              })}
            </div>
          )
        })}
      </nav>

      <div className="mt-auto px-1 pt-6">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button className="flex w-full items-center gap-2 rounded-[7px] px-2 py-1.5 text-left transition-colors hover:bg-white/[0.06] data-[state=open]:bg-white/[0.08]">
              <Avatar name={profile?.user.display_name ?? 'A'} seed={profile?.user.username} size={24} />
              <span className="min-w-0 flex-1 truncate text-[12px] text-[#a1a1a6]">{profile?.user.display_name ?? 'Global administrator'}</span>
              <Icon name="more" size={14} className="text-[#6e6e73]" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent side="top" align="start">
            <DropdownMenuItem onSelect={() => go('#/account')}>Account page</DropdownMenuItem>
            <DropdownMenuSub>
              <DropdownMenuSubTrigger>Appearance</DropdownMenuSubTrigger>
              <DropdownMenuSubContent>
                <DropdownMenuRadioGroup value={theme} onValueChange={(v) => setThemeMode(v as ThemeMode)}>
                  <DropdownMenuRadioItem value="system">Auto</DropdownMenuRadioItem>
                  <DropdownMenuRadioItem value="light">Light</DropdownMenuRadioItem>
                  <DropdownMenuRadioItem value="dark">Dark</DropdownMenuRadioItem>
                </DropdownMenuRadioGroup>
              </DropdownMenuSubContent>
            </DropdownMenuSub>
            <DropdownMenuItem destructive onSelect={() => void logout()}>Sign out</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      </div>
    </aside>
  )
}
