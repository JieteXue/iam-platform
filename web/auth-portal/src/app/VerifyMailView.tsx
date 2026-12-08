import { useState } from 'react'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { go } from './routes'
import { Mark } from './ui'

export function VerifyMailView() {
  const params = new URLSearchParams(window.location.hash.split('?')[1] ?? '')
  const expected = (params.get('u') ?? '').trim()
  const rawNext = params.get('next') ?? ''
  const next = (() => {
    try {
      const url = new URL(rawNext)
      return url.origin === window.location.origin ? url.toString() : ''
    } catch {
      return ''
    }
  })()
  const [name, setName] = useState('')
  const [error, setError] = useState('')

  const confirm = () => {
    if (!next) {
      setError('This link is not valid. Open the button in the email again.')
      return
    }
    if (!expected) {
      setError('The link has no account. Ask an administrator to resend the verification email.')
      return
    }
    if (name.trim().toLowerCase() !== expected.toLowerCase()) {
      setError('That username does not match. Check it and try again.')
      return
    }
    window.location.assign(next)
  }

  return (
    <div className="glass-panel mx-auto w-full max-w-[400px] p-8">
      <div className="flex justify-center"><Mark /></div>
      <h1 className="mt-6 text-center text-[24px] font-semibold tracking-[-0.02em] text-white">Verify your email</h1>
      <p className="mt-2 text-center text-[14px] leading-relaxed text-[#8e8e93]">
        Type your username to finish verifying — this stops a scanner or a stray tap from confirming it for you.
      </p>
      <div className="mt-6 space-y-3">
        <Input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Username"
          autoFocus
          className="h-11 rounded-xl text-[15px]"
          onKeyDown={(e) => { if (e.key === 'Enter') confirm() }}
        />
        {error && <p className="px-1 text-[12px] text-[#ff6961]">{error}</p>}
        <Button className="w-full" onClick={confirm} disabled={!name.trim()}>Verify</Button>
        <Button variant="ghost" className="w-full" onClick={() => go('#/login')}>Cancel</Button>
      </div>
    </div>
  )
}

