import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { getJSON } from '../../api'
import { accountConsoleURL, logout } from '../../auth'
import { LinkedAccounts } from '../../components/linked-accounts'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { Card, Empty, ErrorState, Glyph, Icon, PillButton, Row, Section, SkeletonRows, formatDateTime, relativeTime } from '../../admin/ui'

type MyApp = { client_id: string; name: string; platform?: string; last_access: string; sessions: number; ips?: string[] }
type MySession = {
  id: string
  current?: boolean
  ip_address?: string
  start: string
  last_access: string
  clients?: string[]
  device?: string
  user_agent?: string
}


export function MyApplications() {
  const [items, setItems] = useState<MyApp[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('')
  const load = async () => {
    setError('')
    try {
      const res = await getJSON<{ items: MyApp[] }>('/me/applications')
      setItems(res.items ?? [])
    } catch (err) {
      setItems([])
      setError(err instanceof Error ? err.message : 'Applications could not be loaded')
    }
  }
  useEffect(() => { void load() }, [])

  const signOutApp = async (clientID: string) => {
    setBusy(clientID)
    try {
      const res = await getJSON<{ signed_out: number }>(`/me/applications/${encodeURIComponent(clientID)}`, { method: 'DELETE' })
      toast.success(res.signed_out > 0 ? `Signed out of ${res.signed_out} session${res.signed_out === 1 ? '' : 's'}` : 'No session to end')
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not sign out of the app')
    } finally {
      setBusy('')
    }
  }

  return (
    <Section title="Applications" hint="Every web app that holds a session for you. Signing out of a session on the Sessions page removes it here.">
      <Card>
        {error ? <ErrorState message={error} onRetry={() => void load()} /> : items === null ? <SkeletonRows rows={3} /> : items.length === 0 ? (
          <Empty icon="apps" title="No applications yet">Apps that sign you in with IAM appear here.</Empty>
        ) : items.map((app) => (
          <Row key={app.client_id}>
            <Glyph name="platform" seed={app.platform || app.client_id} />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2">
                <span className="truncate text-[14px]">{app.name}</span>
                {app.platform && <span className="shrink-0 rounded-full bg-white/[0.07] px-2 py-[1px] text-[10px] text-[#8e8e93]">platform</span>}
              </div>
              {app.client_id !== app.name && (
                <div className="truncate font-mono text-[11px] text-[#8e8e93]">{app.client_id}</div>
              )}
            </div>
            <div className="hidden shrink-0 text-right sm:block">
              <div className="text-[12px] text-[#d1d1d6]">{relativeTime(app.last_access)}</div>
              <div className="text-[11px] text-[#6e6e73]">
                {app.sessions} session{app.sessions === 1 ? '' : 's'}{app.ips?.length ? ` · ${app.ips[0]}` : ''}
              </div>
            </div>
            <PillButton destructive disabled={busy === app.client_id} onClick={() => void signOutApp(app.client_id)}>
              Sign out
            </PillButton>
          </Row>
        ))}
      </Card>
    </Section>
  )
}

export function MySessions() {
  const [items, setItems] = useState<MySession[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('')
  const [confirmAll, setConfirmAll] = useState(false)
  const load = async () => {
    setError('')
    try {
      const res = await getJSON<{ items: MySession[] }>('/me/sessions')
      setItems(res.items ?? [])
    } catch (err) {
      setItems([])
      setError(err instanceof Error ? err.message : 'Sessions could not be loaded')
    }
  }
  useEffect(() => { void load() }, [])

  const signOutOne = async (id: string, current?: boolean) => {
    setBusy(id)
    try {
      await getJSON(`/me/sessions/${id}`, { method: 'DELETE' })
      if (current) {
        // This is the session we are using: drop the local tokens and leave for
        // the sign-in page instead of sitting on a page whose session just died.
        toast.success('Signed out on this device')
        await logout()
        return
      }
      toast.success('Signed out that session')
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not sign out')
    } finally {
      setBusy('')
    }
  }
  const signOutAll = async () => {
    setBusy('all')
    try {
      await getJSON('/me/logout-all', { method: 'POST' })
      toast.success('Signed out everywhere')
      window.setTimeout(() => void logout(), 600)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not sign out everywhere')
    } finally {
      setBusy('')
    }
  }
  // Keep this device signed in and end every other session.
  const signOutOthers = async () => {
    const others = (items ?? []).filter((s) => !s.current)
    if (others.length === 0) return
    setBusy('others')
    try {
      for (const s of others) await getJSON(`/me/sessions/${s.id}`, { method: 'DELETE' })
      toast.success(`Signed out ${others.length} other device${others.length === 1 ? '' : 's'}`)
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not sign out the other devices')
      await load()
    } finally {
      setBusy('')
    }
  }

  const ordered = [...(items ?? [])].sort((a, b) =>
    Number(Boolean(b.current)) - Number(Boolean(a.current)) ||
    new Date(b.last_access).getTime() - new Date(a.last_access).getTime(),
  )
  const otherCount = ordered.filter((s) => !s.current).length

  return (
    <Section
      title="Sessions"
      action={(
        <div className="flex items-center gap-2">
          {otherCount > 0 && (
            <PillButton disabled={busy !== ''} onClick={() => void signOutOthers()}>Sign out others</PillButton>
          )}
          <PillButton destructive disabled={busy !== ''} onClick={() => setConfirmAll(true)}>Sign out everywhere</PillButton>
        </div>
      )}
      hint="Each row is a live session. Signing one out cuts its API access within seconds."
    >
      <Card>
        {error ? <ErrorState message={error} onRetry={() => void load()} /> : items === null ? <SkeletonRows rows={3} /> : items.length === 0 ? (
          <Empty icon="device" title="No active sessions">Sign in somewhere and it shows up here.</Empty>
        ) : ordered.map((s) => (
          <Row key={s.id}>
            <Glyph name="device" seed={s.id} />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2">
                <span className="truncate text-[13px]">{s.device || 'Unknown device'}</span>
                {s.current && (
                  <span className="shrink-0 rounded-full bg-[#30d158]/14 px-2 py-0.5 text-[10.5px] font-medium text-[#4ade80] ring-1 ring-[#30d158]/25">This device</span>
                )}
              </div>
              <div className="truncate text-[11px] text-[#8e8e93]">
                <span className="sm:hidden">last used {relativeTime(s.last_access)}</span>
                <span className="hidden sm:inline">started {formatDateTime(s.start)} · last used {relativeTime(s.last_access)}</span>
              </div>
              {(() => {
                // IP and apps share the quiet third line so the device name keeps
                // room on a phone.
                const meta = [...(s.clients ?? []), s.ip_address].filter(Boolean).join(' · ')
                return meta ? <div className="truncate text-[11px] text-[#6e6e73]">{meta}</div> : null
              })()}
            </div>
            <PillButton destructive disabled={busy === s.id} onClick={() => void signOutOne(s.id, s.current)}>Sign out</PillButton>
          </Row>
        ))}
      </Card>

      <Dialog open={confirmAll} onOpenChange={setConfirmAll}>
        <DialogContent sheet className="max-w-[440px] p-5">
          <DialogTitle>Sign out of all devices?</DialogTitle>
          <p className="mt-1.5 text-[12.5px] leading-relaxed text-[#8e8e93]">
            Every browser holding this account is signed out, including this one. Other devices lose API access within seconds.
          </p>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setConfirmAll(false)}>Cancel</PillButton>
            <PillButton className="glass-inner text-[#ff6961]" disabled={busy === 'all'} onClick={() => { setConfirmAll(false); void signOutAll() }}>
              Sign out everywhere
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </Section>
  )
}


export function MySecurity() {
  const [busy, setBusy] = useState(false)
  const signOutAll = async () => {
    setBusy(true)
    try {
      await getJSON('/me/logout-all', { method: 'POST' })
      toast.success('Signed out everywhere')
      window.setTimeout(() => void logout(), 600)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not sign out everywhere')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="space-y-6">
      <LinkedAccounts variant="console" />
      <Section title="Password and two-factor" hint="Passwords, one-time codes and recovery codes are managed by the identity service.">
        <Card>
          <Row onClick={() => window.location.assign(accountConsoleURL())}>
            <Glyph name="shield" seed="security" />
            <div className="min-w-0 flex-1">
              <div className="text-[14px]">Open the account console</div>
              <div className="text-[11px] text-[#8e8e93]">Change password, set up one-time codes</div>
            </div>
            <Icon name="external" size={13} className="text-[#5d5d63]" />
          </Row>
        </Card>
      </Section>
      <Section title="Sign out" hint="Ends every session for this account, including this one.">
        <Card>
          <Row>
            <Glyph name="logout" seed="signout" />
            <div className="min-w-0 flex-1">
              <div className="text-[14px]">Sign out everywhere</div>
              <div className="text-[11px] text-[#8e8e93]">Use this if you signed in on a shared machine</div>
            </div>
            <PillButton destructive disabled={busy} onClick={() => void signOutAll()}>Sign out</PillButton>
          </Row>
        </Card>
      </Section>
    </div>
  )
}

