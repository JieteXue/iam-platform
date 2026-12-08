import { useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'
import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type AdminUser } from '../../admin/api'
import { Switch } from '../../components/ui/switch'
import { GitHubMark } from '../../components/github-mark'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { useListAnimation } from '../../lib/motion'
import { Avatar, Card, Empty, ErrorState, MiniButton, PillButton, RowAction, SearchField, Segmented, SkeletonRows, Status, formatDate, formatDateTime, relativeTime } from '../../admin/ui'
import { useDebounced } from '../../admin/hooks'

const hashQuery = (key: string) => new URLSearchParams(window.location.hash.split('?')[1] ?? '').get(key) ?? ''

export function Users() {
  const [listRef] = useListAnimation<HTMLDivElement>()
  // #/admin/users?q=<username> arrives from the command palette. The console
  // shell keeps this view mounted on a query-only change, so follow the hash.
  const [q, setQ] = useState(() => hashQuery('q'))
  const [status, setStatus] = useState('')
  const [openUser, setOpenUser] = useState<AdminUser | null>(null)
  const queryClient = useQueryClient()
  useEffect(() => {
    const sync = () => {
      const next = hashQuery('q')
      setQ((prev) => (prev === next ? prev : next))
    }
    window.addEventListener('hashchange', sync)
    return () => window.removeEventListener('hashchange', sync)
  }, [])
  // Keep the URL in step with the box so a refresh or a shared link keeps the
  // filter, and so "Users" in the sidebar clears it (hashchange above).
  const search = (value: string) => {
    setQ(value)
    if (hashQuery('q') || value) {
      const hash = value ? `#/admin/users?q=${encodeURIComponent(value)}` : '#/admin/users'
      window.history.replaceState(null, '', hash)
    }
  }
  const debouncedQ = useDebounced(q, 250)
  const [busy, setBusy] = useState('')
  const usersQuery = useInfiniteQuery({
    queryKey: ['users', debouncedQ, status],
    queryFn: ({ pageParam }) => api.users(debouncedQ, status, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last, all) => {
      const loaded = all.reduce((n, p) => n + p.items.length, 0)
      return loaded < (last.total ?? 0) ? loaded : undefined
    },
    placeholderData: keepPreviousData,
  })
  const items = usersQuery.data ? usersQuery.data.pages.flatMap((p) => p.items) : null
  const total = usersQuery.data?.pages[0]?.total ?? 0
  const more = usersQuery.isFetchingNextPage
  const loadError = usersQuery.isError
    ? (usersQuery.error instanceof Error ? usersQuery.error.message : 'The user list could not be read')
    : ''
  const load = (offset = 0) => (offset === 0 ? usersQuery.refetch() : usersQuery.fetchNextPage())

  const actMutation = useMutation({
    mutationFn: async ({ user, action }: { user: AdminUser; action: 'approve' | 'disable' | 'enable' }) => {
      if (action === 'approve') await api.approveUser(user.id)
      if (action === 'disable') await api.disableUser(user.id)
      if (action === 'enable') await api.enableUser(user.id)
      return { user, action }
    },
    onSuccess: async ({ user, action }) => {
      toast.success(action === 'approve' ? `${user.display_name} approved` : action === 'disable' ? `${user.display_name} disabled` : `${user.display_name} enabled`)
      await queryClient.invalidateQueries({ queryKey: ['users'] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : 'Action failed'),
  })
  const act = (user: AdminUser, action: 'approve' | 'disable' | 'enable') => {
    setBusy(user.id)
    actMutation.mutate({ user, action }, { onSettled: () => setBusy('') })
  }

  const rolesQuery = useQuery({
    queryKey: ['user-memberships', openUser?.id],
    queryFn: () => api.userMemberships(openUser!.id).then((r) => r.items ?? []),
    enabled: Boolean(openUser),
  })
  const ghQuery = useQuery({
    queryKey: ['user-github', openUser?.id],
    queryFn: () => api.linkedIdentities(openUser!.id),
    enabled: Boolean(openUser),
  })
  const userRoles = openUser ? (rolesQuery.data ?? null) : null
  const ghItem = ghQuery.data?.items.find((i) => i.provider === 'github')
  const linkedGithub = !openUser
    ? { loading: false, username: null, canStar: false }
    : ghQuery.isLoading
      ? { loading: true, username: null, canStar: false }
      : { loading: false, username: ghItem?.username ?? null, canStar: Boolean(ghItem?.can_star) }

  // One row per platform: the flat role list grew with every platform added.
  const accessByPlatform = useMemo<{ platform: string; roles: string[] }[]>(() => {
    const map = new Map<string, { platform: string; roles: string[] }>()
    for (const r of userRoles ?? []) {
      const platform = r.platform_name || 'Unknown platform'
      const entry = map.get(platform) ?? { platform, roles: [] }
      if (r.role_name && !entry.roles.includes(r.role_name)) entry.roles.push(r.role_name)
      map.set(platform, entry)
    }
    return [...map.values()].sort((a, b) => a.platform.localeCompare(b.platform))
  }, [userRoles])

  // "Sync from IAM" always previews first: a dry run tells us whether the
  // Keycloak projection already matches, so we never write pointlessly.
  const [syncing, setSyncing] = useState(false)
  const syncProfile = async (user: AdminUser) => {
    setSyncing(true)
    try {
      const preview = await api.syncUserProfile(user.id, { dry_run: true })
      if (preview.changed.length === 0) {
        toast.success('Already in sync')
        return
      }
      const done = await api.syncUserProfile(user.id, { dry_run: false })
      toast.success(`Synced from IAM: ${done.changed.join(', ')}`)
      const fresh = await usersQuery.refetch()
      const next = fresh.data?.pages.flatMap((p) => p.items).find((x) => x.id === user.id)
      if (next) setOpenUser(next)
      void queryClient.invalidateQueries({ queryKey: ['users'] })
    } catch (err) {
      const status = (err as { status?: number }).status ?? 0
      toast.error(
        status === 422
          ? 'This account is not managed by IAM'
          : status === 502 || status === 503
            ? 'Keycloak is unavailable'
            : err instanceof Error
              ? err.message
              : 'Sync failed',
      )
    } finally {
      setSyncing(false)
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-2">
        <SearchField value={q} onChange={search} placeholder="Search" className="w-full max-w-[260px]" />
        <Segmented
          value={status || ''}
          onChange={setStatus}
          options={[['', 'All'], ['active', 'Active'], ['pending', 'Pending'], ['disabled', 'Disabled']]}
        />
      </div>

      <Card ref={listRef}>
        {loadError ? <ErrorState message={loadError} onRetry={() => void load()} /> : items === null ? <SkeletonRows rows={6} /> : items.length === 0 ? <Empty icon="users" title="No accounts yet">People show up here after they register or are invited.</Empty> : items.map((u) => (
          <div
            key={u.id}
            className="relative flex w-full items-center gap-3 px-4 py-3 text-left before:absolute before:inset-x-4 before:top-0 before:h-px before:bg-white/[0.055] first:before:hidden"
          >
            {/* The row body is its own button: the status control must not be
                nested inside it (invalid HTML, and it stole the click). */}
            <button
              onClick={() => setOpenUser(u)}
              className="flex min-w-0 flex-1 items-center gap-3 text-left outline-none"
            >
              <Avatar name={u.display_name || u.username} seed={u.username} size={30} />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <span className="truncate text-[14px]">{u.display_name}</span>
                  <Status status={u.status} />
                </div>
                <div className="truncate text-[11px] text-[#8e8e93]">
                  @{u.username}{u.employee_id ? ` · ${u.employee_id}` : ''}{u.email ? ` · ${u.email}` : ''}
                </div>
              </div>
            </button>
            <span className="hidden shrink-0 text-[11px] text-[#6e6e73] sm:block">
              {u.last_login_at ? `seen ${relativeTime(u.last_login_at)}` : 'never signed in'}
            </span>
            {u.status === 'pending' ? (
              <RowAction onClick={() => void act(u, 'approve')} disabled={busy === u.id}>Approve</RowAction>
            ) : (
              <Switch
                checked={u.status === 'active'}
                disabled={busy === u.id}
                onCheckedChange={(on) => void act(u, on ? 'enable' : 'disable')}
                aria-label={u.status === 'active' ? 'Disable user' : 'Enable user'}
              />
            )}
          </div>
        ))}
      </Card>

      {items && total > items.length && (
        <div className="flex items-center justify-between px-2 text-[11px] text-[#6e6e73]">
          <span>{items.length} of {total} accounts</span>
          <MiniButton disabled={more} onClick={() => void load(items.length)}>{more ? 'Loading…' : 'Load more'}</MiniButton>
        </div>
      )}

      <Dialog open={Boolean(openUser)} onOpenChange={(open) => !open && setOpenUser(null)}>
        <DialogContent className="left-auto right-0 top-0 h-screen max-h-screen w-[380px] max-w-[92vw] translate-x-0 translate-y-0 rounded-none rounded-l-[18px] p-5">
          {openUser && (
            <>
              <div className="flex items-center gap-3">
                <Avatar name={openUser.display_name || openUser.username} seed={openUser.username} size={48} />
                <div className="min-w-0 flex-1">
                  <DialogTitle className="truncate">{openUser.display_name}</DialogTitle>
                  <div className="truncate text-[12px] text-[#8e8e93]">@{openUser.username}</div>
                </div>
                <Status status={openUser.status} />
              </div>
              <div className="mt-5 overflow-hidden rounded-[12px] bg-white/[0.04] ring-1 ring-white/[0.05]">
                {[
                  ['Email', openUser.email || '—'],
                  ['Email verified', openUser.email_verified ? 'Verified' : 'Not verified'],
                  ['Student / Staff ID', openUser.employee_id || '—'],
                  ['Last sign-in', openUser.last_login_at ? formatDateTime(openUser.last_login_at) : 'Never'],
                  ['Created', formatDate(openUser.created_at)],
                ].map(([k, v]) => (
                  <div key={k} className="flex items-start gap-3 border-t border-white/[0.05] px-3 py-2 first:border-t-0">
                    <span className="w-32 shrink-0 text-[11px] text-[#6e6e73]">{k}</span>
                    <span className="min-w-0 flex-1 select-all break-all text-[12px] text-[#d1d1d6]">{v}</span>
                  </div>
                ))}
              </div>
              <div className="mt-3 flex items-center gap-2.5 rounded-[12px] bg-white/[0.04] px-3 py-2 ring-1 ring-white/[0.05]">
                <GitHubMark size={15} className="text-[#8e8e93]" />
                <span className="min-w-0 flex-1 text-[12px] text-[#8e8e93]">GitHub</span>
                {linkedGithub.loading ? (
                  <span className="text-[11px] text-[#6e6e73]">…</span>
                ) : linkedGithub.username ? (
                  <>
                    <a
                      href={`https://github.com/${linkedGithub.username}`}
                      target="_blank"
                      rel="noreferrer"
                      className="truncate text-[12px] text-[#d1d1d6] hover:text-white"
                    >
                      @{linkedGithub.username}
                    </a>
                    {linkedGithub.canStar && (
                      <span className="shrink-0 rounded-full bg-[#30d158]/14 px-2 py-[1px] text-[10px] text-[#4ade80] ring-1 ring-[#30d158]/25">Starring</span>
                    )}
                  </>
                ) : (
                  <span className="text-[11px] text-[#6e6e73]">Not connected</span>
                )}
              </div>

              <div className="mt-3 flex items-center gap-2.5 rounded-[12px] bg-white/[0.04] px-3 py-2 ring-1 ring-white/[0.05]">
                <div className="min-w-0 flex-1">
                  <div className="text-[13px] text-[#d1d1d6]">Profile source</div>
                  <div className="mt-0.5 text-[11px] leading-snug text-[#6e6e73]">
                    Keycloak mirrors this account's name and student/staff id from IAM.
                  </div>
                </div>
                <PillButton disabled={syncing} onClick={() => void syncProfile(openUser)}>
                  {syncing ? 'Syncing…' : 'Sync from IAM'}
                </PillButton>
              </div>

              <div className="mt-4">
                <div className="flex items-baseline justify-between gap-2">
                  <span className="text-[11px] text-[#8e8e93]">Platform access</span>
                  {accessByPlatform.length > 0 && (
                    <span className="shrink-0 text-[10.5px] tabular-nums text-[#6e6e73]">
                      {accessByPlatform.length} platform{accessByPlatform.length === 1 ? '' : 's'}
                    </span>
                  )}
                </div>
                {userRoles === null ? (
                  <SkeletonRows rows={2} />
                ) : accessByPlatform.length === 0 ? (
                  <p className="mt-1 text-[12px] text-[#6e6e73]">No platform roles yet</p>
                ) : (
                  // Capped height keeps Close / Disable reachable even when a
                  // person belongs to dozens of platforms.
                  <div className="mt-1.5 max-h-[38vh] space-y-1.5 overflow-y-auto pr-0.5">
                    {accessByPlatform.map((p) => (
                      <div key={p.platform} className="rounded-[9px] bg-white/[0.04] px-2.5 py-2">
                        <div className="flex items-center gap-2">
                          <span className="min-w-0 flex-1 truncate text-[12px] text-[#d1d1d6]">{p.platform}</span>
                          <span className="shrink-0 text-[10px] text-[#6e6e73]">{p.roles.length} role{p.roles.length === 1 ? '' : 's'}</span>
                        </div>
                        <div className="mt-1 flex flex-wrap gap-1">
                          {p.roles.map((role) => (
                            <span key={role} className="rounded-full bg-white/[0.07] px-2 py-px text-[10.5px] text-[#8e8e93] ring-1 ring-white/[0.05]">{role}</span>
                          ))}
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
              <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
                <PillButton onClick={() => setOpenUser(null)}>Close</PillButton>
                {openUser.status === 'pending' ? (
                  <PillButton primary onClick={() => { void act(openUser, 'approve'); setOpenUser(null) }}>Approve</PillButton>
                ) : openUser.status === 'active' ? (
                  <PillButton destructive onClick={() => { void act(openUser, 'disable'); setOpenUser(null) }}>Disable</PillButton>
                ) : (
                  <PillButton primary onClick={() => { void act(openUser, 'enable'); setOpenUser(null) }}>Enable</PillButton>
                )}
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}
