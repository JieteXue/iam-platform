import { useState } from 'react'
import { Toaster } from 'sonner'
import { ThemeSwitch } from '../../components/theme-switch'
import { useResolvedTheme } from '../../lib/theme'
import { logout } from '../../auth'
import { cn } from '../../lib/utils'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import type { ProfileResponse } from '../../api'
import type { Platform } from '../api'
import { Avatar, Chevron, Icon } from '../ui'
import { CommandPalette } from './CommandPalette'
import { DESCRIPTION, MOBILE_TABS, NAV } from './nav'
import { go, ViewRoutes, type View } from './routes'
import { Sidebar } from './Sidebar'

export function AdminShell({ view, title, platforms, profile, globalAdmin, error, refreshPlatforms, prefetchView, palette, setPalette, mobileShell }: {
  view: View
  title: string | undefined
  platforms: Platform[]
  profile: ProfileResponse | null
  globalAdmin: boolean
  error: string
  refreshPlatforms: () => Promise<void>
  prefetchView: (id: string) => void
  palette: boolean
  setPalette: (open: boolean) => void
  mobileShell: boolean
}) {
  const [moreOpen, setMoreOpen] = useState(false)

  return (
    <div className="app-backdrop relative min-h-screen bg-[#050506] text-white">
      <div className="app-beams pointer-events-none fixed inset-0 bg-[linear-gradient(160deg,#0e0e10_0%,#08080a_45%,#000_100%)]" />
      <Toaster
        theme={useResolvedTheme()}
        // A phone shows banners from the top (iOS); a desktop toast sits above
        // the bottom edge like before.
        position={mobileShell ? 'top-center' : 'bottom-center'}
        offset={mobileShell ? { top: 12 } : { bottom: 20 }}
        mobileOffset={{ top: 12 }}
        toastOptions={{
          classNames: { toast: 'glass glass-dark glass-popover', title: 'text-[13px]', description: 'text-[#a1a1a6]' },
        }}
      />

      <div className="relative flex min-h-screen">
        <button
          type="button"
          onClick={() => document.getElementById('main')?.focus()}
          className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-[100] focus:rounded-full focus:bg-[#0a84ff] focus:px-4 focus:py-2 focus:text-[13px] focus:text-[#fff]"
        >
          Skip to content
        </button>
        <Sidebar view={view} globalAdmin={globalAdmin} profile={profile} onOpenPalette={() => setPalette(true)} prefetchView={prefetchView} />

        <main id="main" tabIndex={-1} className="min-w-0 flex-1 outline-none px-4 pb-[calc(84px+env(safe-area-inset-bottom))] pt-5 md:px-10 md:pb-16 md:pt-8">
          <div className="mx-auto w-full max-w-[920px]">
            <header className="mb-8">
              {view.name === 'platform' && (
                <button
                  onClick={() => go('#/admin/platforms')}
                  className="mb-1.5 inline-flex items-center gap-1 text-[12px] text-[#8e8e93] transition-colors hover:text-white"
                >
                  <Icon name="chevron" size={12} className="rotate-180 text-[#6e6e73]" />
                  Platforms
                </button>
              )}
              <div className="flex items-end justify-between gap-4">
                <div className="min-w-0">
                  <h1 className="truncate text-[26px] font-semibold leading-[1.15] tracking-[-0.025em] md:text-[30px]">{title}</h1>
                  <p className="mt-1 text-[13px] leading-relaxed text-[#8e8e93]">
                    {view.name === 'platform'
                      ? platforms.find((p) => p.id === view.platformId)?.code ?? DESCRIPTION.platform
                      : DESCRIPTION[view.name]}
                  </p>
                </div>
              </div>
            </header>

            {error && <div className="mb-5 rounded-[10px] bg-[#ff453a]/12 px-4 py-3 text-[13px] text-[#ff6961]">{error}</div>}

            <ViewRoutes view={view} platforms={platforms} profile={profile} globalAdmin={globalAdmin} refreshPlatforms={refreshPlatforms} />
          </div>
        </main>
      </div>

      {/* Phone shell: an iOS tab bar, with everything else behind More. */}
      <nav
        aria-label="Console sections"
        className="fixed inset-x-0 bottom-0 z-30 border-t border-white/[0.08] bg-[#101012]/90 pb-[env(safe-area-inset-bottom)] shadow-[0_-8px_28px_-18px_rgba(0,0,0,0.9)] backdrop-blur-2xl md:hidden"
      >
        <div className="mx-auto flex max-w-[560px] items-stretch justify-around px-1">
          {MOBILE_TABS.map((tab) => {
            const active = view.name === tab.id || (tab.id === 'platforms' && view.name === 'platform')
            return (
              <button
                key={tab.id}
                onClick={() => go(`#/admin/${tab.id}`)}
                aria-current={active ? 'page' : undefined}
                className={cn(
                  'flex h-[56px] flex-1 flex-col items-center justify-center gap-[3px] rounded-[12px] text-[10px] font-medium tracking-[0.01em] transition-[color,transform] duration-150 active:scale-[0.94] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/60',
                  active ? 'text-[#0a84ff]' : 'text-[#8e8e93]',
                )}
              >
                <Icon name={tab.icon} size={22} />
                {tab.label}
              </button>
            )
          })}
          <button
            onClick={() => setMoreOpen(true)}
            aria-current={!MOBILE_TABS.some((t) => t.id === view.name || (t.id === 'platforms' && view.name === 'platform')) ? 'page' : undefined}
            className={cn(
              'flex h-[56px] flex-1 flex-col items-center justify-center gap-[3px] rounded-[12px] text-[10px] font-medium tracking-[0.01em] transition-[color,transform] duration-150 active:scale-[0.94] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/60',
              !MOBILE_TABS.some((t) => t.id === view.name || (t.id === 'platforms' && view.name === 'platform')) ? 'text-[#0a84ff]' : 'text-[#8e8e93]',
            )}
          >
            <Icon name="more" size={22} />
            More
          </button>
        </div>
      </nav>

      <Dialog open={moreOpen} onOpenChange={setMoreOpen}>
        <DialogContent sheet className="max-w-[560px] p-0">
          <div className="px-5 pb-1 pt-1">
            <DialogTitle>Console</DialogTitle>
            <p className="mt-0.5 text-[12px] text-[#8e8e93]">Everything the sidebar holds on a larger screen.</p>
          </div>
          <button
            onClick={() => { setMoreOpen(false); setPalette(true) }}
            className="mx-4 mt-3 flex h-10 items-center gap-2.5 rounded-[12px] bg-white/[0.07] px-3 text-left text-[13px] text-[#8e8e93] ring-1 ring-white/[0.06] active:bg-white/[0.1]"
          >
            <Icon name="search" size={15} />
            Find a person or platform
          </button>
          <div className="space-y-4 px-4 pb-4 pt-4">
            {NAV.map((section) => {
              const items = section.items.filter((i) => !i.adminOnly || globalAdmin)
              if (!items.length) return null
              return (
                <div key={section.group}>
                  <div className="px-3 pb-1.5 text-[11px] font-medium uppercase tracking-[0.04em] text-[#6e6e73]">{section.group}</div>
                  <div className="overflow-hidden rounded-[14px] bg-white/[0.05] ring-1 ring-white/[0.05]">
                    {items.map((item) => {
                      const active = !item.external && (view.name === item.id || (item.id === 'platforms' && view.name === 'platform'))
                      const body = (
                        <>
                          <Icon name={item.icon} size={17} className={cn('shrink-0', active ? 'text-[#0a84ff]' : 'text-[#8e8e93]')} />
                          <span className="min-w-0 flex-1 truncate text-[14px]">{item.label}</span>
                          {item.external ? <Icon name="external" size={12} className="text-[#6e6e73]" /> : <Chevron />}
                        </>
                      )
                      return item.external ? (
                        <a
                          key={`${section.group}-${item.label}`}
                          href={item.external}
                          target="_blank"
                          rel="noreferrer"
                          onClick={() => setMoreOpen(false)}
                          className="flex min-h-[46px] items-center gap-3 border-t border-white/[0.06] px-3.5 text-[#d1d1d6] first:border-t-0 active:bg-white/[0.06]"
                        >
                          {body}
                        </a>
                      ) : (
                        <button
                          key={`${section.group}-${item.id}`}
                          onClick={() => { setMoreOpen(false); go(`#/admin/${item.id}`) }}
                          className={cn(
                            'flex min-h-[46px] w-full items-center gap-3 border-t border-white/[0.06] px-3.5 text-left first:border-t-0 active:bg-white/[0.06]',
                            active ? 'text-white' : 'text-[#d1d1d6]',
                          )}
                        >
                          {body}
                        </button>
                      )
                    })}
                  </div>
                </div>
              )
            })}
            <div className="overflow-hidden rounded-[14px] bg-white/[0.05] ring-1 ring-white/[0.05]">
              <div className="mb-3 flex items-center justify-between rounded-[14px] bg-white/[0.05] px-3.5 py-2.5 ring-1 ring-white/[0.05]">
                <span className="text-[13px] text-[#a1a1a6]">Appearance</span>
                <ThemeSwitch compact />
              </div>
              <button
                onClick={() => { setMoreOpen(false); go('#/account') }}
                className="flex min-h-[52px] w-full items-center gap-3 px-3.5 text-left active:bg-white/[0.06]"
              >
                <Avatar name={profile?.user.display_name ?? 'A'} seed={profile?.user.username} size={26} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[14px] text-white">{profile?.user.display_name ?? 'Global administrator'}</span>
                  <span className="block truncate text-[11px] text-[#8e8e93]">@{profile?.user.username ?? 'admin'}</span>
                </span>
                <Chevron />
              </button>
              <button
                onClick={() => void logout()}
                className="flex min-h-[46px] w-full items-center gap-3 border-t border-white/[0.06] px-3.5 text-left text-[14px] text-[#ff6961] active:bg-white/[0.06]"
              >
                <Icon name="logout" size={17} />
                Sign out
              </button>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      <CommandPalette open={palette} onClose={() => setPalette(false)} platforms={platforms} globalAdmin={globalAdmin} />
    </div>
  )
}
