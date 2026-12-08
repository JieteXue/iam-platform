import { useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'
import { api, type APIToken, type IntegrationInfo, type Platform } from '../../admin/api'
import { Checkbox } from '../../components/ui/checkbox'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { Input } from '../../components/ui/input'
import { useListAnimation } from '../../lib/motion'
import { cn } from '../../lib/utils'
import { ActionToggleGroup, AddButton, Card, CopyButton, Empty, ErrorState, FadeScroll, Glyph, Icon, MiniButton, PillButton, Section, SkeletonRows, formatDate, formatDateTime } from '../../admin/ui'

type Level = 'none' | 'read' | 'write'

const CATEGORIES = [
  { key: 'profile', label: 'Profile', hint: 'Your profile and self-service requests' },
  { key: 'sessions', label: 'Sessions', hint: 'Devices, applications and activity' },
  { key: 'tokens', label: 'Tokens', hint: 'Manage personal access tokens' },
  { key: 'github', label: 'GitHub', hint: 'Linked account and starring' },
  { key: 'platform', label: 'Platform admin', hint: 'Groups, roles and bindings', needPlatform: true },
  { key: 'admin', label: 'Global admin', hint: 'Users, groups, platforms and audit', needGlobal: true },
] as const
type CategoryKey = (typeof CATEGORIES)[number]['key']

const defaultLevels = (showPlatform: boolean, showAdmin: boolean): Record<CategoryKey, Level> => ({
  profile: 'read',
  sessions: 'read',
  tokens: 'write',
  github: 'read',
  platform: showPlatform ? 'read' : 'none',
  admin: showAdmin ? 'read' : 'none',
})

const buildScopes = (levels: Record<CategoryKey, Level>): string[] => {
  const out: string[] = []
  for (const key of Object.keys(levels) as CategoryKey[]) {
    const lvl = levels[key]
    if (lvl === 'none') continue
    out.push(`${key}:read`)
    if (lvl === 'write') out.push(`${key}:write`)
  }
  return out
}

const groupActions = (actions: string[]) => {
  const groups: Record<string, string[]> = {}
  for (const a of actions) {
    const i = a.lastIndexOf('.')
    const type = i > 0 ? a.slice(0, i) : a
    const verb = i > 0 ? a.slice(i + 1) : 'read'
    ;(groups[type] ||= []).push(verb)
  }
  return groups
}

const groupCount = (scopes: string[]) => {
  const groups = new Set<string>()
  for (const s of scopes) groups.add(s.split(':')[0])
  return groups.size
}

export function APITokens() {
  const [listRef] = useListAnimation<HTMLDivElement>()
  const [tokens, setTokens] = useState<APIToken[] | null>(null)
  const [tokensError, setTokensError] = useState('')
  const [platforms, setPlatforms] = useState<Platform[]>([])
  const [globalAdmin, setGlobalAdmin] = useState(false)
  const [createOpen, setCreateOpen] = useState(false)
  const [confirming, setConfirming] = useState<{ kind: 'regenerate' | 'delete'; token: APIToken } | null>(null)
  const [name, setName] = useState('')
  const [days, setDays] = useState(90)
  const [scope, setScope] = useState<string[]>([])
  const [levels, setLevels] = useState<Record<CategoryKey, Level>>(() => defaultLevels(false, false))
  const [integrations, setIntegrations] = useState<IntegrationInfo[]>([])
  const [grants, setGrants] = useState<Record<string, string[]>>({})
  const [openPlatforms, setOpenPlatforms] = useState<Record<string, boolean>>({})
  const [secret, setSecret] = useState('')
  const [busy, setBusy] = useState(false)

  const showPlatform = platforms.length > 0 || globalAdmin
  const showAdmin = globalAdmin

  const refresh = async () => {
    try {
      const [page, mine, integs] = await Promise.all([api.myAPITokens(), api.myPlatforms(), api.myIntegrations()])
      setTokens(page.items ?? [])
      setPlatforms(mine.items ?? [])
      setGlobalAdmin(Boolean(mine.global_admin))
      setIntegrations(integs.items ?? [])
    } catch (err) {
      setTokens([])
      setTokensError(err instanceof Error ? err.message : 'Tokens could not be loaded')
    }
  }

  useEffect(() => {
    void refresh()
  }, [])

  // Keep the permission grid honest about what this person can actually grant.
  useEffect(() => {
    setLevels((prev) => {
      if (!showAdmin && prev.admin !== 'none') return { ...prev, admin: 'none' }
      return prev
    })
  }, [showAdmin])

  const openCreate = () => {
    setName('')
    setDays(90)
    setScope([])
    setLevels(defaultLevels(showPlatform, showAdmin))
    setGrants({})
    setOpenPlatforms({})
    setCreateOpen(true)
  }

  const setLevel = (key: CategoryKey, lvl: Level) => {
    setLevels((prev) => ({ ...prev, [key]: lvl }))
    // admin:* cannot be combined with a platform restriction.
    if (key === 'admin' && lvl !== 'none') setScope([])
  }

  const chosenScopes = useMemo(() => buildScopes(levels), [levels])

  const setGroupActions = (platformId: string, type: string, actions: string[]) => {
    setGrants((prev) => {
      const cur = prev[platformId] ?? []
      const rest = cur.filter((a) => !a.startsWith(type + '.'))
      return { ...prev, [platformId]: [...rest, ...actions] }
    })
  }
  const toggleAllActions = (it: IntegrationInfo) => {
    setGrants((prev) => {
      const cur = prev[it.platform_id] ?? []
      return { ...prev, [it.platform_id]: cur.length === it.actions.length ? [] : [...it.actions] }
    })
  }

  const create = async () => {
    setBusy(true)
    try {
      const integrationGrants = integrations
        .map((it) => ({ platform_id: it.platform_id, actions: grants[it.platform_id] ?? [] }))
        .filter((g) => g.actions.length > 0)
        .map((g) => {
          const it = integrations.find((x) => x.platform_id === g.platform_id)!
          return { platform_id: g.platform_id, actions: g.actions.length === it.actions.length ? ['*'] : g.actions }
        })
      const out = await api.createAPIToken({ name: name.trim(), expires_in_days: days, platform_ids: scope, scopes: chosenScopes, integration_grants: integrationGrants.length > 0 ? integrationGrants : undefined })
      setSecret(out.secret)
      setCreateOpen(false)
      await refresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not create the token')
    } finally {
      setBusy(false)
    }
  }

  const runConfirm = async () => {
    if (!confirming) return
    setBusy(true)
    try {
      if (confirming.kind === 'regenerate') {
        const out = await api.regenerateAPIToken(confirming.token.id)
        setSecret(out.secret)
        toast.success('Token regenerated', { description: 'The old secret stopped working.' })
      } else {
        await api.deleteAPIToken(confirming.token.id)
        toast.success('Token deleted')
      }
      setConfirming(null)
      await refresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not update the token')
    } finally {
      setBusy(false)
    }
  }

  const expiryLabel = (t: APIToken) => {
    if (!t.expires_at) return 'No expiration'
    const at = new Date(t.expires_at)
    const daysLeft = Math.ceil((at.getTime() - Date.now()) / 86400000)
    if (daysLeft <= 0) return 'Expired'
    if (daysLeft <= 30) return `Expires in ${daysLeft} day${daysLeft === 1 ? '' : 's'}`
    return `Expires ${formatDate(at.toISOString())}`
  }

  const platformLabel = (t: APIToken) =>
    t.platform_ids.length === 0 ? 'All platforms you administer' : (t.platform_names?.join(', ') || `${t.platform_ids.length} platform(s)`)

  const scopeSummary = (t: APIToken) =>
    t.scopes?.includes('*') ? 'Full access (legacy)' : `${groupCount(t.scopes ?? [])} permission group(s)`

  const expiringSoon = (t: APIToken) => Boolean(t.expires_at) && (new Date(t.expires_at!).getTime() - Date.now()) / 86400000 <= 30

  return (
    <>
      <Section
        title="Personal access tokens"
        action={<AddButton label="Generate new token" onClick={openCreate} />}
        hint="GitHub-style fine-grained tokens. Choose what each token may do, then copy the secret once."
      >
        {tokensError ? (
          <Card><ErrorState message={tokensError} onRetry={() => void refresh()} /></Card>
        ) : tokens === null ? (
          <Card><SkeletonRows rows={3} /></Card>
        ) : tokens.length === 0 ? (
          <Card>
            <Empty icon="key" title="No tokens yet">Generate one to drive <span className="font-mono">iamctl</span> from your machine.</Empty>
          </Card>
        ) : (
          <Card ref={listRef}>
            <div className="hidden grid-cols-[1.3fr_1.1fr_1.1fr_1fr_auto] gap-3 px-4 py-2 text-[11px] text-[#6e6e73] md:grid">
              <span>Name</span><span>Permissions</span><span>Admin scope</span><span>Last used</span><span />
            </div>
            {tokens.map((t) => {
              const dead = Boolean(t.expires_at ? new Date(t.expires_at) < new Date() : false)
              return (
                <div key={t.id} className="grid grid-cols-1 gap-1.5 border-t border-white/[0.055] px-4 py-3 md:grid-cols-[1.3fr_1.1fr_1.1fr_1fr_auto] md:items-center md:gap-3">
                  <div className="min-w-0">
                    <div className="truncate text-[14px]">{t.name || 'token'}</div>
                    <div className="truncate font-mono text-[11px] text-[#8e8e93]">{t.prefix}…</div>
                  </div>
                  <div className="min-w-0">
                    <div className="truncate text-[12px] text-[#a1a1a6]">{scopeSummary(t)}</div>
                    <div className={cn('truncate text-[11px]', dead ? 'text-[#ff6961]' : expiringSoon(t) ? 'text-[#ffb340]' : 'text-[#6e6e73]')}>{expiryLabel(t)}</div>
                  </div>
                  <div className="truncate text-[12px] text-[#a1a1a6]">{platformLabel(t)}</div>
                  <div className="text-[12px] text-[#8e8e93]">{t.last_used_at ? formatDateTime(t.last_used_at) : 'Never used'}</div>
                  <div className="flex items-center justify-end gap-1.5">
                    {!dead && (
                      <MiniButton icon="rotate" disabled={busy} onClick={() => setConfirming({ kind: 'regenerate', token: t })}>Regenerate</MiniButton>
                    )}
                    <MiniButton danger disabled={busy} onClick={() => setConfirming({ kind: 'delete', token: t })}>Delete</MiniButton>
                  </div>
                </div>
              )
            })}
          </Card>
        )}
      </Section>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="max-w-[520px] p-5">
          <DialogTitle>Generate new token</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Choose what this token may do. The secret is shown once and never again.
          </p>
          <div className="mt-3 space-y-3">
            <label className="block">
              <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Note</span>
              <Input placeholder="laptop / ci / scripts" value={name} onChange={(e) => setName(e.target.value)} className="h-10 text-[14px]" autoFocus />
            </label>
            <div>
              <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Expiration</span>
              <div className="flex flex-wrap gap-1.5">
                {[[30, '30 days'], [60, '60 days'], [90, '90 days'], [365, '1 year'], [0, 'No expiration']].map(([value, label]) => (
                  <button
                    key={value}
                    onClick={() => setDays(value as number)}
                    className={cn(
                      'rounded-[8px] px-2.5 py-1 text-[12px] transition-colors',
                      days === value ? 'bg-white/[0.14] text-white' : 'bg-white/[0.05] text-[#8e8e93] hover:text-white',
                    )}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>

            <div>
              <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Permissions</span>
              <div className="overflow-hidden rounded-[10px] bg-white/[0.03] ring-1 ring-white/[0.06]">
                {CATEGORIES.filter((c) => (!('needPlatform' in c) || !c.needPlatform || showPlatform) && (!('needGlobal' in c) || !c.needGlobal || showAdmin)).map((c, i) => {
                  const disabledAdmin = c.key === 'admin' && scope.length > 0
                  const lvl = levels[c.key]
                  return (
                    <div key={c.key} className={cn('flex items-center gap-3 px-3 py-2.5', i > 0 && 'border-t border-white/[0.05]')}>
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-[13px] text-white">{c.label}</div>
                        <div className="truncate text-[11px] text-[#6e6e73]">{disabledAdmin ? 'Unavailable with a platform restriction' : c.hint}</div>
                      </div>
                      <div className="flex shrink-0 overflow-hidden rounded-[8px] ring-1 ring-white/[0.08]">
                        {(['none', 'read', 'write'] as Level[]).map((opt) => {
                          const active = lvl === opt
                          const disabled = disabledAdmin && opt !== 'none'
                          return (
                            <button
                              key={opt}
                              type="button"
                              disabled={disabled}
                              onClick={() => setLevel(c.key, opt)}
                              className={cn(
                                'px-2.5 py-1 text-[11px] capitalize transition-colors',
                                active ? 'bg-[#0a84ff] text-white' : 'text-[#a1a1a6] hover:text-white',
                                disabled && 'cursor-not-allowed opacity-40',
                              )}
                            >
                              {opt === 'none' ? 'None' : opt === 'read' ? 'Read' : 'Write'}
                            </button>
                          )
                        })}
                      </div>
                    </div>
                  )
                })}
              </div>
            </div>

            <div>
              <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Platform admin access</span>
              <p className="mb-1.5 px-1 text-[10.5px] leading-relaxed text-[#6e6e73]">
                Limits platform-admin API calls to these platforms. It does not grant platform business actions.
              </p>
              <FadeScroll maxHeight={150} fade={12} className="rounded-[10px] bg-white/[0.03]">
                <div
                  onClick={() => setScope([])}
                  className="flex cursor-pointer items-center gap-2.5 px-3 py-2"
                >
                  <span className="pointer-events-none"><Checkbox checked={scope.length === 0} /></span>
                  <span className="text-[13px] text-white">All platforms you administer</span>
                </div>
                {platforms.map((p) => {
                  const checked = scope.includes(p.id)
                  return (
                    <div
                      key={p.id}
                      onClick={() => {
                        const next = checked ? scope.filter((x) => x !== p.id) : [...scope, p.id]
                        setScope(next)
                        if (next.length > 0) setLevels((prev) => ({ ...prev, admin: 'none' }))
                      }}
                      className="flex cursor-pointer items-center gap-2.5 border-t border-white/[0.05] px-3 py-2"
                    >
                      <span className="pointer-events-none"><Checkbox checked={checked} /></span>
                      <span className="flex-1 truncate text-[13px]">{p.name}</span>
                      <span className="font-mono text-[11px] text-[#6e6e73]">{p.code}</span>
                    </div>
                  )
                })}
              </FadeScroll>
            </div>
          </div>
          {integrations.length > 0 && (
            <div className="mt-3">
              <div className="mb-1 flex items-center justify-between px-1">
                <span className="text-[11px] font-medium text-[#8e8e93]">Platform API actions</span>
                <span className="text-[10.5px] tabular-nums text-[#6e6e73]">
                  {integrations.length} platform{integrations.length === 1 ? '' : 's'}
                </span>
              </div>
              <p className="mb-1.5 px-1 text-[10.5px] leading-relaxed text-[#6e6e73]">
                Allow this token to call these platforms' own APIs through IAM, as you. The platform still checks your permission.
              </p>
              <div className="divide-y divide-white/[0.055] overflow-hidden rounded-[12px] bg-white/[0.04] ring-1 ring-white/[0.06]">
                {integrations.map((it) => {
                  const sel = grants[it.platform_id] ?? []
                  const allSel = it.actions.length > 0 && sel.length === it.actions.length
                  const groups = groupActions(it.actions)
                  const expanded = Boolean(openPlatforms[it.platform_id])
                  const toggle = () => setOpenPlatforms((prev) => ({ ...prev, [it.platform_id]: !prev[it.platform_id] }))
                  return (
                    <div key={it.platform_id}>
                      <div className="flex items-center gap-2 px-4 py-3">
                        <button
                          type="button"
                          onClick={toggle}
                          aria-expanded={expanded}
                          className="flex min-w-0 flex-1 items-center gap-2.5 rounded-[8px] text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/40"
                        >
                          <Glyph name="platform" seed={it.platform_code} />
                          <span className="min-w-0 flex-1">
                            <span className="block truncate text-[13px] font-medium text-white">{it.platform_name || it.platform_code}</span>
                            <span className="block truncate font-mono text-[10.5px] text-[#6e6e73]">{it.platform_code}</span>
                          </span>
                          <span className="shrink-0 text-[10.5px] tabular-nums text-[#8e8e93]">
                            {sel.length === 0 ? 'None' : `${sel.length}/${it.actions.length}`}
                          </span>
                        </button>
                        {expanded && (
                          <MiniButton onClick={() => toggleAllActions(it)} className="h-6 shrink-0 px-2.5 text-[11px]">
                            {allSel ? 'Clear' : 'Select all'}
                          </MiniButton>
                        )}
                        <button
                          type="button"
                          onClick={toggle}
                          aria-expanded={expanded}
                          aria-label={expanded ? 'Collapse actions' : 'Expand actions'}
                          className="grid h-7 w-7 shrink-0 place-items-center rounded-full text-[#8e8e93] transition-colors hover:bg-white/[0.06] hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/40"
                        >
                          <Icon name="chevron" size={13} className={cn('transition-transform duration-200', expanded && 'rotate-90')} />
                        </button>
                      </div>
                      <div className={cn(
                        'grid transition-[grid-template-rows] duration-200 ease-[cubic-bezier(0.32,0.72,0,1)] motion-reduce:transition-none',
                        expanded ? 'grid-rows-[1fr]' : 'grid-rows-[0fr]',
                      )}>
                        <div className="overflow-hidden">
                          <FadeScroll maxHeight={200} fade={14} className="px-4 pb-3">
                            <div className="space-y-2">
                              {Object.entries(groups).map(([type, verbs]) => {
                                const values = verbs.map((v) => `${type}.${v}`)
                                const chosen = values.filter((a) => sel.includes(a))
                                return (
                                  <div key={type} className="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-2.5">
                                    <span className="shrink-0 text-[11px] font-medium text-[#8e8e93] sm:w-[76px]">{type}</span>
                                    <ActionToggleGroup
                                      actions={verbs.map((v) => ({ value: `${type}.${v}`, label: v }))}
                                      value={chosen}
                                      onChange={(next) => setGroupActions(it.platform_id, type, next)}
                                      label={`${it.platform_name || it.platform_code} ${type} actions`}
                                    />
                                  </div>
                                )
                              })}
                            </div>
                          </FadeScroll>
                        </div>
                      </div>
                    </div>
                  )
                })}
              </div>
            </div>
          )}
          <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton onClick={() => setCreateOpen(false)}>Cancel</PillButton>
            <PillButton primary disabled={busy || !name.trim() || chosenScopes.length === 0} onClick={() => void create()}>Generate token</PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(confirming)} onOpenChange={(open) => !open && setConfirming(null)}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>{confirming?.kind === 'regenerate' ? 'Regenerate token' : 'Delete token'}</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            {confirming?.kind === 'regenerate'
              ? `"${confirming?.token.name}" gets a new secret and the old one stops working immediately. Permissions, expiration and platform access stay the same.`
              : `"${confirming?.token.name}" stops working immediately. This cannot be undone.`}
          </p>
          <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton onClick={() => setConfirming(null)}>Cancel</PillButton>
            <PillButton destructive={confirming?.kind === 'delete'} primary={confirming?.kind === 'regenerate'} disabled={busy} onClick={() => void runConfirm()}>
              {confirming?.kind === 'regenerate' ? 'Regenerate' : 'Delete'}
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(secret)} onOpenChange={(open) => !open && setSecret('')}>
        <DialogContent className="max-w-[460px] p-5">
          <DialogTitle>Copy your token now</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">Shown once, never again.</p>
          <div className="mt-3 select-all break-all rounded-[10px] bg-white/[0.06] px-3 py-2 font-mono text-[12px] text-white ring-1 ring-white/10">
            {secret}
          </div>
          <pre className="mt-3 overflow-x-auto rounded-[10px] bg-black/40 p-3 font-mono text-[11px] leading-relaxed text-[#a1a1a6]">{`export IAM_BASE=https://iam.example.com
export IAM_TOKEN=${secret}
iamctl whoami`}</pre>
          <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <CopyButton text={secret} className="h-9 px-4 text-[14px]" />
            <PillButton primary onClick={() => setSecret('')}>Done</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
