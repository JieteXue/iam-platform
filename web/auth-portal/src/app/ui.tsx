import { cn } from '../lib/utils'

export function Mark() {
  return (
    <img
      src="/brand/iam-mark-ui.png"
      alt="IAM"
      width={48}
      height={48}
      className="h-12 w-12 drop-shadow-[0_10px_24px_rgba(10,132,255,0.35)]"
    />
  )
}

export function Spinner({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        'inline-block h-6 w-6 animate-spin rounded-full border-2 border-white/10 border-t-[#8e8e93]',
        className,
      )}
    />
  )
}

export function Note({ tone, children }: { tone: 'error' | 'warn' | 'ok'; children: React.ReactNode }) {
  const tones = {
    error: 'bg-[#ff453a]/12 text-[#ff6961]',
    warn: 'bg-[#ff9f0a]/12 text-[#ffb340]',
    ok: 'bg-[#30d158]/12 text-[#4ade80]',
  }
  const icon = tone === 'ok' ? 'M5 12.5 9.5 17 19 7' : 'M12 8v5m0 3.2v.1'
  return (
    <div className={cn('mt-3 flex items-start gap-2 rounded-[10px] px-3 py-2 text-left text-[12.5px] leading-snug ring-1', tones[tone], tone === 'error' ? 'ring-[#ff453a]/20' : tone === 'warn' ? 'ring-[#ff9f0a]/20' : 'ring-[#30d158]/20')}>
      <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" className="mt-[2px] shrink-0" aria-hidden="true">
        {tone === 'ok' ? <path d={icon} /> : <><circle cx="12" cy="12" r="9" opacity=".35" /><path d={icon} /></>}
      </svg>
      <span className="min-w-0 flex-1">{children}</span>
    </div>
  )
}

