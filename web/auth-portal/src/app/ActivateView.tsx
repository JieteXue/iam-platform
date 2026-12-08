import { useEffect, useState } from 'react'
import { ApiError, getJSON, type JoinCodeInfo, type JoinRegistrationResult } from '../api'
import { beginLogin, isOIDC } from '../auth'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { go } from './routes'
import { Note } from './ui'

export function ActivateView({ initialCode }: { initialCode: string }) {
  const [code, setCode] = useState(initialCode.toUpperCase())
  const [info, setInfo] = useState<JoinCodeInfo | null>(null)
  const [loading, setLoading] = useState(false)
  const [lookupError, setLookupError] = useState('')
  const [email, setEmail] = useState('')
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<JoinRegistrationResult | null>(null)
  const [formError, setFormError] = useState('')

  const lookup = async (value: string) => {
    const trimmed = value.trim().toUpperCase()
    if (!trimmed) return
    setLoading(true)
    setLookupError('')
    setInfo(null)
    try {
      const data = await getJSON<JoinCodeInfo>(`/public/join-codes/${encodeURIComponent(trimmed)}`)
      setInfo(data)
      setCode(trimmed)
    } catch {
      setLookupError('This code is invalid or disabled')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (initialCode) void lookup(initialCode)
  }, [initialCode])

  const submit = async () => {
    if (!info) return
    if (!email.trim()) return setFormError('Enter your email')
    setBusy(true)
    setFormError('')
    try {
      const data = await getJSON<JoinRegistrationResult>(`/public/join-codes/${encodeURIComponent(info.code)}/registrations`, {
        method: 'POST',
        body: JSON.stringify({ email: email.trim(), display_name: name.trim() }),
      })
      setResult(data)
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : 'Could not submit')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="glass-panel mx-auto w-full max-w-[380px] p-8">
      <h1 className="text-[28px] font-semibold tracking-[-0.02em] text-white">Join code</h1>

      {!result && !info && (
        <>
          <Input
            value={code}
            maxLength={64}
            autoFocus
            placeholder="AB12CD34EF56"
            className="mt-7 font-mono tracking-[0.08em]"
            onChange={(e) => setCode(e.target.value.toUpperCase())}
            onKeyDown={(e) => e.key === 'Enter' && void lookup(code)}
          />
          {lookupError && <Note tone="error">{lookupError}</Note>}
          <Button className="mt-3 w-full" onClick={() => void lookup(code)} disabled={loading || !code.trim()}>
            {loading ? 'Checking…' : 'Continue'}
          </Button>
        </>
      )}

      {info && !result && (
        <>
          <section className="mt-7 divide-y divide-white/[0.07] overflow-hidden rounded-2xl bg-white/[0.06]">
            <div className="flex items-center justify-between gap-3 px-4 py-3">
              <span className="text-[15px] text-white">{info.platform.name}</span>
              <span className="font-mono text-[12px] text-[#8e8e93]">{info.platform.code}</span>
            </div>
            <div className="flex items-center justify-between gap-3 px-4 py-3">
              <span className="text-[15px] text-[#8e8e93]">
                {info.require_approval ? 'Needs approval' : 'Auto activate'}
              </span>
              <span className="text-[15px] text-white">
                {info.remaining_uses < 0 ? 'Unlimited' : `${info.remaining_uses} left`}
              </span>
            </div>
          </section>

          <div className="mt-5 space-y-[14px]">
            <Input type="email" placeholder="Email" value={email} onChange={(e) => setEmail(e.target.value)} />
            <Input placeholder="Name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          {formError && <Note tone="error">{formError}</Note>}
          <Button className="mt-6 w-full" onClick={() => void submit()} disabled={busy}>
            {busy ? 'Submitting…' : 'Continue'}
          </Button>
        </>
      )}

      {result && (
        <>
          <p className="mt-3 text-[15px] text-[#8e8e93]">
            Registered {email}
            {result.require_approval && ', pending approval'}
          </p>
          {isOIDC() ? (
            <div className="mt-7 space-y-3">
              <Button className="w-full" onClick={() => void beginLogin('#/account', { register: true })}>Create account</Button>
              <Button variant="secondary" className="w-full" onClick={() => void beginLogin('#/account')}>I already have an account</Button>
            </div>
          ) : (
            <Note tone="ok">Registered (dev mode).</Note>
          )}
        </>
      )}

      <p className="mt-8 text-center text-[15px] text-[#8e8e93]">
        <button className="text-[#0a84ff] transition-opacity hover:opacity-70" onClick={() => go('#/login')}>
          Back to sign in
        </button>
      </p>
    </div>
  )
}

