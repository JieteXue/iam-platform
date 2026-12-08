import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { api, type PlatformOIDC } from '../../../admin/api'
import { Dialog, DialogContent, DialogTitle } from '../../../components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../../../components/ui/dropdown-menu'
import { AttributePicker, Card, CopyButton, Icon, LevelBadge, MiniButton, PillButton, Row, Section, attributeNeedsApproval } from '../../../admin/ui'
import { PlatformEmailDelivery } from './platform-email'

/** Sign-in tab: Keycloak client wiring, shared profile fields and the SMTP provider. */
export function TabSignin({ platformId, isPrimary, globalAdmin, oidc, setOidc, onRefresh }: {
  platformId: string
  isPrimary: boolean
  globalAdmin: boolean
  oidc: PlatformOIDC | null
  setOidc: (next: PlatformOIDC | null | ((prev: PlatformOIDC | null) => PlatformOIDC | null)) => void
  onRefresh: () => Promise<void>
}) {
  const [oidcEdit, setOidcEdit] = useState<'redirect' | 'logout' | null>(null)
  const [oidcRedirects, setOidcRedirects] = useState('')
  const [oidcLogouts, setOidcLogouts] = useState('')
  const [oidcBusy, setOidcBusy] = useState(false)
  const [oidcReveal, setOidcReveal] = useState(false)
  const [confirmRotate, setConfirmRotate] = useState(false)
  const [oidcCheck, setOidcCheck] = useState<{ ok: boolean; text: string }[] | null>(null)
  const [attrSel, setAttrSel] = useState<string[]>([])
  const [attrEdit, setAttrEdit] = useState(false)
  const [attrReason, setAttrReason] = useState('')

  // Seed the editor from whatever the platform currently has; runs once per load
  // (and again after a save, when the server answers with the new state).
  useEffect(() => {
    if (!oidc) return
    setOidcRedirects(oidc.redirect_uris.join('\n'))
    setOidcLogouts(oidc.post_logout_uris.join('\n'))
    // Legacy clients have no explicit list; the server treats them as having
    // the full profile. Seed the editor with what is actually granted so the
    // boxes start checked.
    const LEGACY_GRANTED = ['user_id', 'username', 'display_name', 'email', 'first_name', 'last_name', 'chinese_name', 'employee_id', 'github_login']
    setAttrSel(oidc.attributes ?? LEGACY_GRANTED.filter((key) => oidc.catalog.some((g) => g.attributes.some((a) => a.key === key))))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [oidc])

  const saveOIDC = async () => {
    setOidcBusy(true)
    try {
      const out = await api.setPlatformOIDC(platformId, {
        redirect_uris: oidcRedirects.split(/\s+/).map((x) => x.trim()).filter(Boolean),
        post_logout_uris: oidcLogouts.split(/\s+/).map((x) => x.trim()).filter(Boolean),
      })
      setOidc(out)
      setOidcEdit(null)
      toast.success('Sign-in settings saved', { description: 'Keycloak picked up the new callbacks.' })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not save the sign-in settings')
    } finally {
      setOidcBusy(false)
    }
  }

  const attrGranted = new Set(oidc?.attributes ?? [])
  const attrLegacy = oidc?.attributes === null
  const attrAdded = attrSel.filter((key) => !attrGranted.has(key))
  const attrNeedsReview = attrLegacy || attributeNeedsApproval(oidc?.catalog ?? [], attrAdded)

  const saveAttributes = async () => {
    if (!oidc) return
    setOidcBusy(true)
    try {
      const out = await api.setPlatformOIDC(platformId, {
        redirect_uris: oidc.redirect_uris ?? [],
        post_logout_uris: oidc.post_logout_uris ?? [],
        attributes: attrSel,
        reason: attrReason,
      })
      setOidc({ ...oidc, ...out })
      setAttrEdit(false)
      setAttrReason('')
      if (out.pending) {
        toast.success('Sent for IAM approval', { description: 'A global administrator reviews the field list.' })
      } else {
        toast.success('Shared fields updated', { description: `Scope: ${out.scope}` })
        await onRefresh()
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not update the shared fields')
    } finally {
      setOidcBusy(false)
    }
  }

  const rotateSecret = async () => {
    setOidcBusy(true)
    try {
      const out = await api.rotatePlatformOIDCSecret(platformId)
      setOidc((prev) => (prev ? { ...prev, client_secret: out.client_secret, exists: true } : prev))
      setOidcReveal(true)
      toast.success('Client secret rotated', { description: 'Update the platform env now — the old secret is dead.' })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not rotate the secret')
    } finally {
      setOidcBusy(false)
    }
  }

  // Local sanity check of what is configured — catches the mistakes that make
  // Keycloak answer "invalid parameter: redirect_uri".
  const copyAuthorizeURL = async () => {
    const redirect = (oidcEdit === 'redirect' ? oidcRedirects : (oidc?.redirect_uris ?? []).join(' ')).split(/\s+/).filter(Boolean)[0]
    const issuer = oidc?.issuer
    if (!redirect || !issuer || !oidc?.client_id) {
      toast.error('Configure a login callback first')
      return
    }
    const bytes = new Uint8Array(32)
    crypto.getRandomValues(bytes)
    const b64 = (buf: ArrayBuffer | Uint8Array) => btoa(String.fromCharCode(...new Uint8Array(buf as ArrayBuffer))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
    const verifier = b64(bytes)
    const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(verifier))
    const challenge = b64(digest)
    const params = new URLSearchParams({
      client_id: oidc.client_id,
      response_type: 'code',
      scope: 'openid profile email',
      redirect_uri: redirect,
      state: b64(bytes).slice(0, 12),
      code_challenge: challenge,
      code_challenge_method: 'S256',
    })
    const url = `${issuer}/protocol/openid-connect/auth?${params.toString()}`
    await navigator.clipboard?.writeText(url)
    toast.success('Sign-in URL copied', { description: 'Open it in a browser: reaching your callback proves the client + redirect are accepted.' })
  }

  const checkOIDC = () => {
    const parse = (raw: string) => raw.split(/\s+/).map((x) => x.trim()).filter(Boolean)
    const redirects = oidcEdit === 'redirect' ? parse(oidcRedirects) : oidc?.redirect_uris ?? []
    const logouts = oidcEdit === 'logout' ? parse(oidcLogouts) : oidc?.post_logout_uris ?? []
    const rows: { ok: boolean; text: string }[] = []
    const badUrl = (u: string) => {
      try {
        const parsed = new URL(u)
        return parsed.protocol !== 'https:'
      } catch {
        return true
      }
    }
    rows.push({ ok: redirects.length > 0, text: redirects.length > 0 ? `${redirects.length} login callback${redirects.length === 1 ? '' : 's'}` : 'No login callback — sign-in cannot come back' })
    for (const u of redirects) rows.push({ ok: !badUrl(u), text: badUrl(u) ? `Not an absolute HTTPS URL: ${u}` : `OK ${u}` })
    for (const u of logouts) rows.push({ ok: !badUrl(u), text: badUrl(u) ? `Logout URL must be HTTPS: ${u}` : `OK logout ${u}` })
    rows.push({
      ok: Boolean(oidc?.exists),
      text: oidc?.exists ? 'Keycloak client exists' : 'Client not created yet — saving will create it',
    })
    if (oidc?.client_secret) rows.push({ ok: true, text: 'Client secret is set' })
    setOidcCheck(rows)
  }

  return (
    <>
      <Section
        title="Sign-in"
        action={oidc && oidcEdit === null ? (
          <div className="flex items-center gap-1.5">
            <a
              href="/#/docs/oidc"
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-7 items-center gap-1.5 rounded-full bg-white/[0.07] px-2.5 text-[12px] text-[#d1d1d6] ring-1 ring-white/[0.07] transition-colors hover:bg-white/[0.12] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/40"
            >
              Guide
              <Icon name="external" size={11} />
            </a>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <button
                  aria-label="Sign-in actions"
                  className="grid h-7 w-7 place-items-center rounded-full bg-white/[0.07] text-[#8e8e93] ring-1 ring-white/[0.07] transition-colors hover:bg-white/[0.12] hover:text-white"
                >
                  <Icon name="more" size={14} />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => void copyAuthorizeURL()}>Copy test URL</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => checkOIDC()}>Check configuration</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        ) : undefined}
        hint={<>Where the platform sends people after login, and where they land after logout. Both must be absolute HTTPS URLs. <a href="/#/docs/oidc" target="_blank" rel="noreferrer" className="text-[#0a84ff] underline-offset-2 hover:underline">OIDC guide</a></>}
      >
        <Card>
          <Row>
            <div className="min-w-0 flex-1">
              <div className="text-[13px]">Client ID</div>
              <div className="truncate font-mono text-[11px] text-[#8e8e93]">{oidc?.client_id ?? '—'}{oidc && !oidc.exists ? ' · not created yet' : ''}</div>
            </div>
            {oidc?.client_id && <CopyButton text={oidc.client_id} />}
          </Row>
          <Row>
            <div className="min-w-0 flex-1">
              <div className="text-[13px]">Client secret</div>
              <div className="truncate font-mono text-[11px] text-[#8e8e93]">{oidc?.client_secret ? (oidcReveal ? oidc.client_secret : '••••••••••••••••') : '—'}</div>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              <MiniButton className="min-w-[84px] justify-center" icon={oidcReveal ? 'eyeOff' : 'eye'} onClick={() => setOidcReveal((v) => !v)}>
                {oidcReveal ? 'Hide' : 'Reveal'}
              </MiniButton>
              <CopyButton text={oidc?.client_secret ?? ''} />
              <MiniButton
                className="min-w-[84px] justify-center"
                icon="rotate"
                danger
                disabled={oidcBusy || !oidc?.exists}
                onClick={() => setConfirmRotate(true)}
              >
                Rotate
              </MiniButton>
            </div>
          </Row>
          {oidcCheck && oidcEdit === null && (
            <div className="border-t border-white/[0.055] px-4 py-2.5">
              {oidcCheck.map((row, i) => (
                <div key={i} className="flex items-start gap-2 py-0.5 text-[11.5px]">
                  <span className={row.ok ? 'text-[#30d158]' : 'text-[#ff9f0a]'}>{row.ok ? '✓' : '!'}</span>
                  <span className={row.ok ? 'text-[#8e8e93]' : 'text-[#ffb340]'}>{row.text}</span>
                </div>
              ))}
            </div>
          )}
          {/* One row, one editor: the Edit pill opens only that field. */}
          {(() => {
            const canEdit = isPrimary || globalAdmin
            const cancel = () => {
              setOidcEdit(null)
              setOidcRedirects(oidc?.redirect_uris.join('\n') ?? '')
              setOidcLogouts(oidc?.post_logout_uris.join('\n') ?? '')
            }
            const editor = (field: 'redirect' | 'logout') => (
              <>
                <textarea
                  value={field === 'redirect' ? oidcRedirects : oidcLogouts}
                  onChange={(e) => (field === 'redirect' ? setOidcRedirects(e.target.value) : setOidcLogouts(e.target.value))}
                  rows={2}
                  placeholder={field === 'redirect' ? 'https://your.app/oidc/callback' : 'https://your.app/'}
                  className="mt-1.5 w-full rounded-[8px] bg-white/[0.06] px-2.5 py-2 font-mono text-[12px] text-white outline-none ring-1 ring-white/10 focus:ring-[#0a84ff]/50"
                  autoFocus
                />
                <div className="mt-2 flex justify-end gap-2 [&>button]:h-8 [&>button]:px-3.5 [&>button]:text-[13px]">
                  <PillButton onClick={cancel}>Cancel</PillButton>
                  <PillButton primary disabled={oidcBusy} onClick={() => void saveOIDC()}>Save</PillButton>
                </div>
              </>
            )
            return (
              <>
                <Row>
                  <div className="min-w-0 flex-1">
                    <div className="text-[13px]">Login callback</div>
                    {oidcEdit === 'redirect'
                      ? editor('redirect')
                      : <div className="truncate font-mono text-[11px] text-[#8e8e93]">{oidc?.redirect_uris?.join('  ') || '—'}</div>}
                  </div>
                  {oidcEdit !== 'redirect' && canEdit && <MiniButton onClick={() => setOidcEdit('redirect')}>Edit</MiniButton>}
                </Row>
                <Row>
                  <div className="min-w-0 flex-1">
                    <div className="text-[13px]">Post-logout return</div>
                    {oidcEdit === 'logout'
                      ? editor('logout')
                      : <div className="truncate font-mono text-[11px] text-[#8e8e93]">{oidc?.post_logout_uris?.join('  ') || '—'}</div>}
                  </div>
                  {oidcEdit !== 'logout' && canEdit && <MiniButton onClick={() => setOidcEdit('logout')}>Edit</MiniButton>}
                </Row>
              </>
            )
          })()}
        </Card>

        <div className="mt-5">
          <div className="mb-2 flex items-start justify-between gap-3 px-1">
            <div className="min-w-0">
              <div className="text-[13px] text-white">Shared profile fields</div>
              <p className="mt-0.5 text-[11px] leading-relaxed text-[#8e8e93]">
                {!isPrimary && !globalAdmin && 'Only the primary administrator can change these. '}
                What this platform may read about a user. IAM puts only these claims into the token and returns only these keys from{' '}
                <span className="font-mono text-[11px]">/api/v1/me/profile</span>. L2/L3 changes go to a global administrator.
              </p>
            </div>
            {oidc && !attrEdit && (isPrimary || globalAdmin) && <PillButton className="shrink-0" onClick={() => setAttrEdit(true)}>Edit fields</PillButton>}
          </div>
          <Card>
              {oidc?.pending_attributes && (
                <div className="border-b border-white/[0.055] bg-[#ff9f0a]/[0.08] px-4 py-3">
                  <div className="flex items-center gap-2 text-[12.5px] text-[#ffb340]">
                    <Icon name="clock" size={13} />
                    Awaiting IAM approval
                  </div>
                  <div className="mt-1.5 flex flex-wrap gap-1.5">
                    {oidc.pending_attributes.attributes.map((key) => {
                      const def = oidc.catalog.flatMap((g) => g.attributes).find((a) => a.key === key)
                      return (
                        <span key={key} className="inline-flex items-center gap-1 rounded-full bg-white/[0.09] px-2 py-0.5 text-[10.5px] text-[#d1d1d6]">
                          {def?.name ?? key}
                          {def && <LevelBadge level={def.level} />}
                        </span>
                      )
                    })}
                  </div>
                </div>
              )}
              {oidc && !attrEdit && (
                <>
                  <Row>
                    <div className="min-w-0 flex-1">
                      <div className="text-[13px]">Mode</div>
                      <div className="text-[11px] text-[#8e8e93]">
                        {oidc.attributes === null
                          ? 'Legacy — full profile (switching to a field list needs IAM approval)'
                          : `Declared — ${oidc.attributes.length} field${oidc.attributes.length === 1 ? '' : 's'}`}
                      </div>
                    </div>
                    <span className="rounded-full bg-white/[0.07] px-2 py-0.5 font-mono text-[10.5px] text-[#8e8e93]">scope={oidc.scope}</span>
                  </Row>
                  <Row>
                    <div className="min-w-0 flex-1">
                      <div className="mb-1 text-[13px]">Granted</div>
                      <div className="flex flex-wrap gap-1.5">
                        {oidc.attributes === null
                          ? <span className="text-[11.5px] text-[#8e8e93]">user_id, username, display_name, email, first_name, last_name, chinese_name, employee_id, github_login</span>
                          : oidc.attributes.length === 0
                            ? <span className="text-[11.5px] text-[#8e8e93]">Only sub, iss and status.</span>
                            : oidc.attributes.map((key) => {
                                const def = oidc.catalog.flatMap((g) => g.attributes).find((a) => a.key === key)
                                return (
                                  <span key={key} className="inline-flex items-center gap-1 rounded-full bg-white/[0.07] px-2 py-0.5 text-[11px] text-[#d1d1d6]">
                                    {def?.name ?? key}
                                    {def && <LevelBadge level={def.level} />}
                                  </span>
                                )
                              })}
                      </div>
                    </div>
                  </Row>
                </>
              )}
              {oidc && attrEdit && (
                <>
                  <AttributePicker
                    groups={oidc.catalog}
                    selected={attrSel}
                    onChange={setAttrSel}
                    disabled={oidcBusy}
                  />
                  {attrNeedsReview && (
                    <div className="border-t border-white/[0.055] px-4 py-3">
                      <div className="mb-1 text-[12.5px] text-[#ffb340]">This list includes a standard or sensitive field</div>
                      <textarea
                        value={attrReason}
                        onChange={(e) => setAttrReason(e.target.value)}
                        rows={2}
                        placeholder="Why does this platform need it? (sent to the IAM administrator)"
                        className="w-full rounded-[8px] bg-white/[0.06] px-2.5 py-2 text-[12px] text-white outline-none ring-1 ring-white/10 focus:ring-[#0a84ff]/50"
                      />
                    </div>
                  )}
                  <div className="flex justify-end gap-2.5 px-4 py-3 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
                    <PillButton onClick={() => { setAttrEdit(false); setAttrSel(oidc.attributes ?? []); setAttrReason('') }}>Cancel</PillButton>
                    <PillButton primary disabled={oidcBusy} onClick={() => void saveAttributes()}>
                      {attrNeedsReview ? 'Submit for approval' : 'Save'}
                    </PillButton>
                  </div>
                </>
              )}
          </Card>
        </div>
        <PlatformEmailDelivery platformId={platformId} canManage={isPrimary} />
      </Section>

      <Dialog open={confirmRotate} onOpenChange={setConfirmRotate}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Rotate the client secret?</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            The platform's env gets a new secret; the old one stops working immediately. Login callbacks stay the same.
          </p>
          <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton onClick={() => setConfirmRotate(false)}>Cancel</PillButton>
            <PillButton
              destructive
              disabled={oidcBusy}
              onClick={() => { setConfirmRotate(false); void rotateSecret() }}
            >
              Rotate
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
