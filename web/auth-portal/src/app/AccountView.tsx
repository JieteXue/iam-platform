import { useEffect, useState } from 'react'
import { ApiError, getJSON, type ProfileResponse } from '../api'
import { isAuthenticated, logout } from '../auth'
import { Avatar } from '../components/ui/avatar'
import { Button } from '../components/ui/button'
import { cn } from '../lib/utils'
import { go } from './routes'
import { Spinner } from './ui'

type CompletionState = {
  required: boolean
  missing: string[]
  username: string
  email: string
  first_name: string
  last_name: string
  chinese_name: string
  employee_id: string
}

function Row({ label, value, mono }: { label: string; value: React.ReactNode; mono?: boolean }) {
  return (
    <div className="flex items-center justify-between gap-4 px-4 py-3">
      <span className="shrink-0 text-[15px] text-[#8e8e93]">{label}</span>
      <span className={cn('min-w-0 flex-1 truncate text-right text-[15px] text-white', mono && 'font-mono text-[13px]')}>{value}</span>
    </div>
  )
}

function StatusPill({ tone, children }: { tone: 'ok' | 'warn' | 'default'; children: React.ReactNode }) {
  const tones = {
    ok: 'bg-[#30d158]/15 text-[#4ade80]',
    warn: 'bg-[#ff9f0a]/15 text-[#ffb340]',
    default: 'bg-white/[0.08] text-[#ebebf5]/60',
  }
  return (
    <span className={cn('inline-flex items-center rounded-full px-2.5 py-0.5 text-[12px] font-medium', tones[tone])}>
      {children}
    </span>
  )
}

function ProfileEditRow({ label, required, children, last }: { label: string; required?: boolean; children: React.ReactNode; last?: boolean }) {
  return (
    <div className={cn('flex items-center gap-3 px-4 py-3', !last && 'border-b border-white/[0.07]')}>
      <span className="w-[136px] shrink-0 whitespace-nowrap text-[15px] text-[#8e8e93]">
        {label}
        {required && <span className="ml-1 text-[#ff6961]">*</span>}
      </span>
      <div className="min-w-0 flex-1 text-right">{children}</div>
    </div>
  )
}



export function AccountView() {
  const [profile, setProfile] = useState<ProfileResponse | null>(null)
  const [error, setError] = useState<{ code: string; message: string } | null>(null)
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState(false)
  const [username, setUsername] = useState('')
  const [firstName, setFirstName] = useState('')
  const [lastName, setLastName] = useState('')
  const [chineseName, setChineseName] = useState('')
  const [employeeId, setEmployeeId] = useState('')
  const [saving, setSaving] = useState(false)
  const [editError, setEditError] = useState('')
  const [completion, setCompletion] = useState<CompletionState | null>(null)
  const [cFirst, setCFirst] = useState('')
  const [cLast, setCLast] = useState('')
  const [cChinese, setCChinese] = useState('')
  const [cEmployee, setCEmployee] = useState('')
  const [cBusy, setCBusy] = useState(false)
  const [cError, setCError] = useState('')

  const load = async () => {
    setLoading(true)
    setError(null)
    try {
      const p = await getJSON<ProfileResponse>('/me/profile')
      setProfile(p)
    } catch (err) {
      if (err instanceof ApiError) setError({ code: err.code, message: err.message })
      else setError({ code: 'unknown', message: 'Could not load' })
      if (err instanceof ApiError && err.code === 'profile_incomplete') {
        try {
          const state = await getJSON<CompletionState>('/me/profile/completion')
          setCompletion(state)
          setCFirst(state.first_name)
          setCLast(state.last_name)
          setCChinese(state.chinese_name)
          setCEmployee(state.employee_id)
        } catch {
          setCompletion(null)
        }
      }
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (!isAuthenticated()) {
      go('#/login')
      return
    }
    void load()
  }, [])

  const openEditor = () => {
    const p = profile?.profile
    setUsername(profile?.user.username || '')
    setFirstName(p?.first_name || '')
    setLastName(p?.last_name || '')
    setChineseName(p?.chinese_name || '')
    setEmployeeId(p?.employee_id || profile?.user.employee_id || '')
    setEditError('')
    setEditing(true)
  }

  const completeProfile = async () => {
    setCBusy(true)
    setCError('')
    try {
      await getJSON('/me/profile/completion', {
        method: 'PUT',
        body: JSON.stringify({
          first_name: cFirst.trim(),
          last_name: cLast.trim(),
          chinese_name: cChinese.trim(),
          employee_id: cEmployee.trim(),
        }),
      })
      setCompletion(null)
      await load()
    } catch (err) {
      setCError(err instanceof Error ? err.message : 'Could not save the profile')
    } finally {
      setCBusy(false)
    }
  }

  const saveProfile = async () => {
    setSaving(true)
    setEditError('')
    try {
      const res = await getJSON<ProfileResponse>('/me/profile', {
        method: 'PATCH',
        body: JSON.stringify({
          username: username.trim(),
          first_name: firstName.trim(),
          last_name: lastName.trim(),
          chinese_name: chineseName.trim(),
          employee_id: employeeId.trim(),
        }),
      })
      setProfile((prev) => (prev ? { ...prev, user: res.user, profile: res.profile } : prev))
      setEditing(false)
    } catch (err) {
      setEditError(err instanceof Error ? err.message : 'Could not save the profile')
    } finally {
      setSaving(false)
    }
  }

  if (loading) {
    return <Spinner className="mx-auto" />
  }

  if (error && error.code === 'profile_incomplete' && completion) {
    const inputClass =
      'w-full rounded-[6px] bg-transparent px-1 py-0.5 text-right text-[15px] text-white outline-none transition-colors focus:bg-white/[0.05] focus:ring-1 focus:ring-[#0a84ff]/50'
    return (
      <div className="glass-panel mx-auto w-full max-w-[420px] p-6 sm:p-8">
        <h1 className="text-[24px] font-semibold tracking-[-0.02em] text-white">Complete your profile</h1>
        <p className="mt-2 text-[13px] leading-relaxed text-[#8e8e93]">
          Your account needs a real name and a student/staff id. We already know your username and email — fill in the rest and continue.
        </p>
        <section className="mt-6 divide-y divide-white/[0.06] overflow-hidden rounded-[18px] ring-1 ring-white/[0.05]">
          <ProfileEditRow label="Username">
            <span className="text-[15px] text-[#8e8e93]">{completion.username}</span>
          </ProfileEditRow>
          <ProfileEditRow label="Email">
            <span className="truncate text-[15px] text-[#8e8e93]">{completion.email}</span>
          </ProfileEditRow>
          <ProfileEditRow label="First name" required={completion.missing.includes('real_name')}>
            <input value={cFirst} onChange={(e) => setCFirst(e.target.value)} className={inputClass} autoFocus />
          </ProfileEditRow>
          <ProfileEditRow label="Last name" required={completion.missing.includes('real_name')}>
            <input value={cLast} onChange={(e) => setCLast(e.target.value)} className={inputClass} />
          </ProfileEditRow>
          <ProfileEditRow label="Chinese name">
            <input value={cChinese} onChange={(e) => setCChinese(e.target.value)} className={inputClass} placeholder="optional" />
          </ProfileEditRow>
          <ProfileEditRow label="Student / Staff ID" required={completion.missing.includes('employee_id')} last>
            <input value={cEmployee} onChange={(e) => setCEmployee(e.target.value)} className={inputClass} inputMode="numeric" />
          </ProfileEditRow>
        </section>
        {cError && <p className="mt-3 px-1 text-[13px] text-[#ff6961]">{cError}</p>}
        <div className="mt-6 space-y-3">
          <Button className="w-full" onClick={() => void completeProfile()} disabled={cBusy}>
            {cBusy ? 'Saving…' : 'Save and continue'}
          </Button>
          <Button variant="destructive" className="w-full" onClick={() => void logout()}>Sign out</Button>
        </div>
      </div>
    )
  }

  if (error) {
    const title =
      error.code === 'pending_approval' ? 'Account pending approval' :
      error.code === 'registration_not_allowed' ? 'Email domain not allowed' :
      error.code === 'email_not_verified' ? 'Verify your email' :
      error.code === 'profile_incomplete' ? 'Complete your profile' :
      error.code === 'user_disabled' ? 'Account disabled' : 'Could not load'
    return (
      <div className="glass-panel mx-auto w-full max-w-[420px] p-6 sm:p-8">
        <h1 className="text-[24px] font-semibold tracking-[-0.02em] text-white">{title}</h1>
        <p className="mt-2 text-[13px] leading-relaxed text-[#8e8e93]">{error.message}</p>
        <div className="mt-6 space-y-3">
          <Button className="w-full" onClick={() => void load()}>Retry</Button>
          <Button variant="destructive" className="w-full" onClick={() => void logout()}>Sign out</Button>
        </div>
      </div>
    )
  }

  const u = profile!.user
  const displayName = (u.display_name || '').trim() || u.username
  const pending = u.status === 'pending'
  return (
    <div className="glass-panel mx-auto w-full max-w-[420px] p-6 sm:p-8">
      <div className="flex items-center gap-4">
        <Avatar name={displayName} seed={u.username} size={58} />
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-[24px] font-semibold tracking-[-0.02em] text-white">{displayName}</h1>
          <div className="mt-0.5 truncate text-[14px] text-[#8e8e93]">@{u.username}</div>
        </div>
        <StatusPill tone={pending ? 'warn' : u.status === 'active' ? 'ok' : 'default'}>{u.status.charAt(0).toUpperCase() + u.status.slice(1)}</StatusPill>
      </div>

      <div className="mb-2 mt-7 flex items-center justify-between px-1">
        <h2 className="text-[13px] text-[#8e8e93]">{editing ? 'Edit profile' : 'Profile'}</h2>
        {!editing && (
          <button
            className="inline-flex items-center gap-1.5 rounded-full bg-white/[0.08] px-3 py-1 text-[13px] font-medium text-white/90 shadow-[inset_0_1px_0_rgba(255,255,255,0.14)] backdrop-blur-xl transition-[background-color,transform] duration-200 ease-out hover:bg-white/[0.13] active:scale-[0.97]"
            onClick={openEditor}
          >
            <svg viewBox="0 0 16 16" className="h-3 w-3" fill="none" aria-hidden="true">
              <path d="M11.3 2.4a1.4 1.4 0 0 1 2 2L5.6 12.1l-2.7.7.7-2.7 7.7-7.7Z" stroke="currentColor" strokeWidth="1.3" strokeLinejoin="round" />
            </svg>
            Edit
          </button>
        )}
      </div>

      {editing ? (
        <>
          <section className="divide-y divide-white/[0.06] overflow-hidden rounded-[18px] ring-1 ring-white/[0.05]">
            <ProfileEditRow label="First name" required>
              <input
                value={firstName}
                onChange={(e) => setFirstName(e.target.value)}
                className="w-full rounded-[6px] bg-transparent px-1 py-0.5 text-right text-[15px] text-white outline-none transition-colors focus:bg-white/[0.05] focus:ring-1 focus:ring-[#0a84ff]/50"
              />
            </ProfileEditRow>
            <ProfileEditRow label="Last name" required>
              <input
                value={lastName}
                onChange={(e) => setLastName(e.target.value)}
                className="w-full rounded-[6px] bg-transparent px-1 py-0.5 text-right text-[15px] text-white outline-none transition-colors focus:bg-white/[0.05] focus:ring-1 focus:ring-[#0a84ff]/50"
              />
            </ProfileEditRow>
            <ProfileEditRow label="Chinese name">
              <input
                value={chineseName}
                onChange={(e) => setChineseName(e.target.value)}
                placeholder="Optional"
                className="w-full rounded-[6px] bg-transparent px-1 py-0.5 text-right text-[15px] text-white outline-none transition-colors placeholder:text-[#6e6e73] focus:bg-white/[0.05] focus:ring-1 focus:ring-[#0a84ff]/50"
              />
            </ProfileEditRow>
            <ProfileEditRow label="Username" required>
              <input
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                className="w-full rounded-[6px] bg-transparent px-1 py-0.5 text-right font-mono text-[13px] text-white outline-none transition-colors focus:bg-white/[0.05] focus:ring-1 focus:ring-[#0a84ff]/50"
              />
            </ProfileEditRow>
            <ProfileEditRow label="Student / Staff ID" required>
              <input
                value={employeeId}
                onChange={(e) => setEmployeeId(e.target.value)}
                className="w-full rounded-[6px] bg-transparent px-1 py-0.5 text-right font-mono text-[13px] text-white outline-none transition-colors placeholder:text-[#6e6e73] focus:bg-white/[0.05] focus:ring-1 focus:ring-[#0a84ff]/50"
              />
            </ProfileEditRow>
            <Row
              label="Email"
              value={
                <span className="flex min-w-0 items-center justify-end gap-2">
                  <span className="truncate">{u.email || '—'}</span>
                  {u.email_verified && <span className="shrink-0 text-[12px] text-[#4ade80]">Verified</span>}
                </span>
              }
            />
            <Row
            label="Status"
            value={<StatusPill tone={pending ? 'warn' : u.status === 'active' ? 'ok' : 'default'}>{u.status.charAt(0).toUpperCase() + u.status.slice(1)}</StatusPill>}
          />
          </section>
          {editError && <p className="mt-2 px-1 text-[12px] text-[#ff6961]">{editError}</p>}
          <div className="mt-3 flex gap-2">
            <Button variant="secondary" size="sm" className="h-11 flex-1 text-[15px]" onClick={() => setEditing(false)}>Cancel</Button>
            <Button size="sm" className="h-11 flex-1 text-[15px]" disabled={saving || !firstName.trim() || !lastName.trim() || !username.trim() || !employeeId.trim()} onClick={() => void saveProfile()}>
              {saving ? 'Saving…' : 'Save'}
            </Button>
          </div>
        </>
      ) : (
        <section className="divide-y divide-white/[0.06] overflow-hidden rounded-[18px] ring-1 ring-white/[0.05]">
          <Row label="Username" value={`@${u.username}`} mono />
          <Row
            label="Email"
            value={
              <span className="flex min-w-0 items-center justify-end gap-2">
                <span className="truncate">{u.email || '—'}</span>
                {u.email_verified && <span className="shrink-0 text-[12px] text-[#4ade80]">Verified</span>}
              </span>
            }
          />
          <Row label="Student / Staff ID" value={u.employee_id || '—'} mono />
          {profile!.profile?.chinese_name ? <Row label="Chinese name" value={profile!.profile.chinese_name} /> : null}
        </section>
      )}

      {!editing && (
        <>
      {/* One console for every account: the admin sections appear inside it
          when the person has them. */}
      <Button className="mt-8 w-full" onClick={() => go('#/admin')}>Open console</Button>
      <Button variant="destructive" className="mt-3 w-full" onClick={() => void logout()}>Sign out</Button>
        </>
      )}

    </div>
  )
}
