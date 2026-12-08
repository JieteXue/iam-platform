import { useEffect, useState } from 'react'
import { beginLogin, isAuthenticated, isOIDC, useSessionUser } from '../auth'
import { Button } from '../components/ui/button'
import { Mark, Note } from './ui'
import { go } from './routes'

export function LoginCard({ fatal }: { fatal: string }) {
  const [busy, setBusy] = useState<'login' | 'register' | null>(null)
  const [error, setError] = useState('')
  const [ended, setEnded] = useState(false)
  const user = useSessionUser()

  useEffect(() => {
    // A session can end on another device; the API sends us here with a flag.
    if (new URLSearchParams(window.location.hash.split('?')[1] ?? '').get('ended') === '1') {
      setEnded(true)
      window.history.replaceState(null, '', '#/login')
    }
  }, [])

  // #/login?register=1 arrives from invitation / join-code emails.
  useEffect(() => {
    const query = window.location.hash.split('?')[1] ?? ''
    if (new URLSearchParams(query).get('register') === '1') void start(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const start = async (register = false) => {
    if (register && !isOIDC()) {
      setError('Registration is not available in dev mode')
      return
    }
    setBusy(register ? 'register' : 'login')
    setError('')
    try {
      await beginLogin('#/account', register ? { register: true } : undefined)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Identity service unreachable')
      setBusy(null)
    }
  }

  if (isOIDC() && isAuthenticated() && user) {
    return (
      <div className="glass-panel mx-auto w-full max-w-[360px] px-8 py-10 text-center">
        <div className="flex justify-center"><Mark /></div>
        <h1 className="mt-5 text-[28px] font-semibold tracking-[-0.02em] text-white">Signed in</h1>
        <p className="mt-2 text-[15px] text-[#8e8e93]">{user.name}</p>
        <Button className="mt-9 w-full" onClick={() => go('#/account')}>Open account</Button>
      </div>
    )
  }

  return (
    <div className="glass-panel mx-auto w-full max-w-[360px] px-8 py-10 text-center">
      <div className="flex justify-center"><Mark /></div>
      <h1 className="mt-5 text-[28px] font-semibold tracking-[-0.02em] text-white">Sign in</h1>
      <p className="mt-1.5 text-pretty text-[15px] leading-snug text-[#86868b]">Username, email or student/staff ID</p>
      {ended && !fatal && !error && (
        <div className="w-full"><Note tone="warn">Your session ended. Sign in again to continue.</Note></div>
      )}
      {(fatal || error) && <div className="w-full"><Note tone="error">{error || fatal}</Note></div>}
      <Button className="mt-7 w-full" onClick={() => void start()} disabled={busy !== null}>
        {busy === 'login' ? 'Redirecting…' : 'Continue'}
      </Button>
      <Button
        variant="secondary"
        className="mt-3 w-full"
        onClick={() => void start(true)}
        disabled={busy !== null}
      >
        {busy === 'register' ? 'Redirecting…' : 'Create an account'}
      </Button>
      {/* Deliberately quiet: docs is not an action of the sign-in card. */}
      <p className="mt-6 text-[12px] text-[#6e6e73]">
        <button
          className="rounded-[6px] transition-colors hover:text-[#a1a1a6] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/40"
          onClick={() => go('#/docs')}
        >
          Developer docs ↗
        </button>
      </p>
    </div>
  )
}

