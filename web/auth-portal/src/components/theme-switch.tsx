import { useEffect, useState } from 'react'
import { Monitor, Moon, Sun } from 'lucide-react'
import { cn } from '../lib/utils'
import { setThemeMode, subscribeTheme, themeMode, type ThemeMode } from '../lib/theme'

const OPTIONS: { mode: ThemeMode; label: string; icon: typeof Sun }[] = [
  { mode: 'system', label: 'Follow system', icon: Monitor },
  { mode: 'light', label: 'Light', icon: Sun },
  { mode: 'dark', label: 'Dark', icon: Moon },
]

/** Appearance switcher: one capsule per mode inside a quiet trough. */
export function ThemeSwitch({ className, compact }: { className?: string; compact?: boolean }) {
  const [mode, setMode] = useState<ThemeMode>(themeMode())
  useEffect(() => subscribeTheme(() => setMode(themeMode())), [])
  return (
    <div
      role="radiogroup"
      aria-label="Appearance"
      className={cn('inline-flex shrink-0 items-center gap-0.5 rounded-full bg-white/[0.07] p-[3px] ring-1 ring-white/[0.05]', className)}
    >
      {OPTIONS.map(({ mode: m, label, icon: Icon }) => {
        const active = mode === m
        return (
          <button
            key={m}
            role="radio"
            aria-checked={active}
            aria-label={label}
            title={label}
            onClick={() => setThemeMode(m)}
            className={cn(
              'inline-flex items-center justify-center gap-1.5 rounded-full transition-[background-color,color,transform] duration-200 ease-out active:scale-[0.97]',
              compact ? 'h-6 w-7' : 'h-7 px-2.5 text-[12px]',
              active ? 'bg-white/[0.16] text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.14)]' : 'text-[#8e8e93] hover:text-white',
            )}
          >
            <Icon size={compact ? 13 : 14} strokeWidth={1.9} />
            {!compact && <span className="hidden sm:inline">{m === 'system' ? 'Auto' : label}</span>}
          </button>
        )
      })}
    </div>
  )
}
