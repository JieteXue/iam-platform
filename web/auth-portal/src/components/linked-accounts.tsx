import { useEffect, useState } from 'react'
import { ExternalLink } from 'lucide-react'
import { GitHubMark } from './github-mark'
import { getGitHubConnection, startGitHubConnect, disconnectGitHub, type GitHubConnection } from '../api'
import { cn } from '../lib/utils'

function hashQueryParam(key: string): string | null {
  const hash = window.location.hash
  const q = hash.includes('?') ? hash.slice(hash.indexOf('?') + 1) : ''
  if (!q) return null
  const value = new URLSearchParams(q).get(key)
  if (!value) return null
  // Remove the marker from the URL so a refresh does not replay the toast.
  const cleanHash = hash.slice(0, hash.indexOf('?'))
  window.history.replaceState(null, '', window.location.pathname + window.location.search + cleanHash)
  return value
}

function returnTo(): string {
  const hash = window.location.hash.split('?')[0] || '#/account'
  return window.location.origin + window.location.pathname + hash
}

/**
 * GitHub is a single authorization: it links the account and stores a
 * public_repo token IAM uses to star repositories on the user's behalf.
 */
export function LinkedAccounts({ variant = 'account' }: { variant?: 'account' | 'console' }) {
  const [conn, setConn] = useState<GitHubConnection | null>(null)
  const [error, setError] = useState('')
  const [note, setNote] = useState<{ tone: 'ok' | 'error'; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState(false)

  const refresh = async () => {
    try {
      setConn(await getGitHubConnection())
      setError('')
    } catch (err) {
      setConn(null)
      setError(err instanceof Error ? err.message : 'Could not read the GitHub connection')
    }
  }

  useEffect(() => {
    const result = hashQueryParam('github')
    if (result === 'connected') setNote({ tone: 'ok', text: 'GitHub connected — starring is enabled' })
    if (result === 'error') setNote({ tone: 'error', text: 'GitHub could not be connected. If it is already linked to another account, disconnect it there first.' })
    void refresh()
  }, [])

  const connected = Boolean(conn?.connected)
  const legacy = Boolean(conn?.legacy_connected) && !connected
  const available = conn?.configured !== false
  const canStar = Boolean(conn?.can_star)
  const needsReconnect = legacy || (connected && (!canStar || Boolean(conn?.needs_reconnect)))

  const connect = async () => {
    setNote(null)
    setBusy(true)
    try {
      const { authorize_url } = await startGitHubConnect(returnTo())
      window.location.assign(authorize_url)
    } catch (err) {
      setNote({ tone: 'error', text: err instanceof Error ? err.message : 'Could not start GitHub authorization' })
      setBusy(false)
    }
  }

  const disconnect = async () => {
    setBusy(true)
    setNote(null)
    try {
      await disconnectGitHub()
      setNote({ tone: 'ok', text: 'GitHub disconnected' })
      setConfirming(false)
      await refresh()
    } catch (err) {
      setNote({ tone: 'error', text: err instanceof Error ? err.message : 'Could not disconnect GitHub' })
    } finally {
      setBusy(false)
    }
  }

  const capsule = 'inline-flex h-7 shrink-0 items-center justify-center gap-1.5 rounded-full px-3 text-[12px] ring-1 transition-[background-color,transform] duration-200 ease-out active:scale-[0.97] disabled:opacity-40'

  return (
    <section>
      <div className="mb-2 mt-7 flex items-center justify-between px-1">
        <h2 className="text-[13px] text-[#8e8e93]">Linked accounts</h2>
      </div>
      <div
        data-kind={variant === 'console' ? 'dark' : undefined}
        className={cn('overflow-hidden', variant === 'console' ? 'glass glass-card' : 'rounded-[18px] ring-1 ring-white/[0.05]')}
      >
        <div className="flex items-center gap-3 px-4 py-3">
          <span className="grid h-9 w-9 shrink-0 place-items-center overflow-hidden rounded-full bg-white/[0.08] text-[#d1d1d6] ring-1 ring-white/[0.06]">
            {conn?.avatar_url ? (
              <img src={conn.avatar_url} alt="" className="h-full w-full object-cover" referrerPolicy="no-referrer" loading="lazy" decoding="async" />
            ) : (
              <GitHubMark size={18} />
            )}
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <span className="text-[14px] text-white">GitHub</span>
              {connected && canStar && (
                <span className="shrink-0 rounded-full bg-[#30d158]/14 px-2 py-[1px] text-[10px] font-medium text-[#4ade80] ring-1 ring-[#30d158]/25">Starring enabled</span>
              )}
              {connected && !canStar && (
                <span className="shrink-0 rounded-full bg-[#ff9f0a]/14 px-2 py-[1px] text-[10px] font-medium text-[#ffb340] ring-1 ring-[#ff9f0a]/25">Reconnect</span>
              )}
              {legacy && (
                <span className="shrink-0 rounded-full bg-[#ff9f0a]/14 px-2 py-[1px] text-[10px] font-medium text-[#ffb340] ring-1 ring-[#ff9f0a]/25">Linked only</span>
              )}
            </div>
            {conn === null && !error ? (
              <div className="mt-1 h-3 w-24 animate-pulse rounded bg-white/[0.07]" />
            ) : connected || legacy ? (
              <div className="mt-0.5 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-[#8e8e93]">
                <a href={conn?.profile_url} target="_blank" rel="noreferrer" className="truncate text-[#d1d1d6] hover:text-white">
                  @{conn?.login}
                </a>
                {conn?.profile_url && (
                  <a href={conn.profile_url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-[#0a84ff] hover:opacity-80">
                    github.com <ExternalLink size={10} aria-hidden="true" />
                  </a>
                )}
                <span className="text-[#6e6e73]">
                  {connected && canStar ? '· can star repositories for you' : '· one tap to enable starring'}
                </span>
              </div>
            ) : (
              <p className="mt-0.5 text-[11px] text-[#8e8e93]">
                {available ? 'Connect GitHub once to link your account and enable starring on IAM platforms.' : 'GitHub is not configured on this server.'}
              </p>
            )}
            {error && <p className="mt-1 text-[11px] text-[#ff6961]">{error}</p>}
            {note && <p className={cn('mt-1 text-[11px]', note.tone === 'ok' ? 'text-[#4ade80]' : 'text-[#ff6961]')}>{note.text}</p>}
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            {confirming ? (
              <>
                <button className={cn(capsule, 'bg-white/[0.07] text-[#d1d1d6] ring-white/[0.07]')} disabled={busy} onClick={() => setConfirming(false)}>
                  Cancel
                </button>
                <button className={cn(capsule, 'bg-[#ff453a]/12 text-[#ff8b84] ring-[#ff453a]/25')} disabled={busy} onClick={() => void disconnect()}>
                  {busy ? 'Disconnecting…' : 'Disconnect'}
                </button>
              </>
            ) : needsReconnect ? (
              <>
                <button
                  className={cn(capsule, 'bg-[#0a84ff]/14 text-[#6cb6ff] ring-[#0a84ff]/25 hover:bg-[#0a84ff]/20')}
                  disabled={busy || !available}
                  onClick={() => void connect()}
                >
                  <GitHubMark size={12} />
                  {busy ? 'Opening…' : 'Reconnect'}
                </button>
                <button className={cn(capsule, 'bg-white/[0.07] text-[#d1d1d6] ring-white/[0.07]')} disabled={busy} onClick={() => setConfirming(true)}>
                  Disconnect
                </button>
              </>
            ) : connected ? (
              <>
                {/* Available even when the token still works: re-authorising is
                    how a person moves to a new GitHub App (or refreshes scopes)
                    without disconnecting first. */}
                <button
                  className={cn(capsule, 'bg-white/[0.07] text-[#d1d1d6] ring-white/[0.07] hover:bg-white/[0.1]')}
                  disabled={busy || !available}
                  onClick={() => void connect()}
                >
                  {busy ? 'Opening…' : 'Reconnect'}
                </button>
                <button className={cn(capsule, 'bg-[#ff453a]/12 text-[#ff8b84] ring-[#ff453a]/25 hover:bg-[#ff453a]/18')} disabled={busy} onClick={() => setConfirming(true)}>
                  Disconnect
                </button>
              </>
            ) : (
              <button
                className={cn(capsule, 'bg-[#0a84ff]/14 text-[#6cb6ff] ring-[#0a84ff]/25 hover:bg-[#0a84ff]/20')}
                disabled={busy || !available || conn === null}
                onClick={() => void connect()}
              >
                <GitHubMark size={12} />
                {busy ? 'Opening…' : 'Connect GitHub'}
              </button>
            )}
          </div>
        </div>
      </div>
      <p className="mt-1.5 px-1 text-[11px] leading-relaxed text-[#6e6e73]">
        Connecting authorizes read-only profile access plus starring public repositories. IAM stores the token encrypted, never shares it with websites, and you can disconnect at any time.
      </p>
    </section>
  )
}
