import { forwardRef, useState, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { cn } from '../../lib/utils'
import { Icon } from './format'

export function CopyButton({ text, label = 'Copy', className }: { text: string; label?: string; className?: string }) {
  const [done, setDone] = useState(false)
  return (
    <button
      onClick={() => {
        void navigator.clipboard?.writeText(text).then(() => {
          setDone(true)
          window.setTimeout(() => setDone(false), 1600)
        })
      }}
      className={cn(
        'inline-flex h-7 shrink-0 items-center justify-center gap-1.5 rounded-full px-3 text-[12px] ring-1 transition-[background-color,color,transform] duration-200 ease-out active:scale-[0.97]',
        done
          ? 'bg-[#30d158]/14 text-[#4ade80] ring-[#30d158]/25'
          : 'bg-white/[0.07] text-[#d1d1d6] ring-white/[0.07] hover:bg-white/[0.12]',
        className,
      )}
      aria-live="polite"
      style={{ minWidth: 84 }}
    >
      <Icon name={done ? 'check' : 'copy'} size={12} />
      {done ? 'Copied' : label}
    </button>
  )
}

/** Small pill action that sits inside a row (Reveal / Copy / Rotate). */

export function MiniButton({ children, onClick, danger, disabled, icon, className, iconClassName }: { children: ReactNode; onClick: () => void; danger?: boolean; disabled?: boolean; icon?: string; className?: string; iconClassName?: string }) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={cn(
        'inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-[12px] ring-1 transition-[background-color,transform] duration-200 ease-out active:scale-[0.97] disabled:opacity-40',
        danger
          ? 'bg-[#ff453a]/12 text-[#ff8b84] ring-[#ff453a]/25 hover:bg-[#ff453a]/18'
          : 'bg-white/[0.07] text-[#d1d1d6] ring-white/[0.07] hover:bg-white/[0.12]',
        className,
      )}
    >
      {icon ? <Icon name={icon} size={12} className={iconClassName} /> : null}
      {children}
    </button>
  )
}

/** Row-level action: a small tinted capsule, so it reads as a control, not a link. */

export const AddButton = forwardRef<HTMLButtonElement, Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'aria-label'> & { label: string }>(
  ({ label, className, ...props }, ref) => (
    <button
      ref={ref}
      {...props}
      data-kind="dark"
      data-pill
      type="button"
      aria-label={label}
      className={cn('glass glass-control grid h-7 w-7 shrink-0 place-items-center rounded-full text-[#d1d1d6] hover:text-white disabled:opacity-40', className)}
    >
      <Icon name="plus" size={14} />
    </button>
  ),
)

/** Capsule action (Apple small control). md matches the 30px toolbar controls. */

export function PillButton({ children, onClick, primary, destructive, disabled, size = 'sm', className }: { children: ReactNode; onClick: () => void; primary?: boolean; destructive?: boolean; disabled?: boolean; size?: 'sm' | 'md'; className?: string }) {
  return (
    <button
      data-kind="dark"
      data-pill
      onClick={onClick}
      disabled={disabled}
      className={cn(
        'inline-flex items-center rounded-full text-[12px] transition-colors disabled:opacity-40',
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#0a84ff]/60',
        className,
        // One compact tier for every row action: 28px, matching MiniButton,
        // the Finder action buttons and the segmented control.
        size === 'md' ? 'h-[30px] px-3.5' : 'h-7 px-3',
        primary
          ? 'bg-[#0a84ff] text-[#fff] shadow-[inset_0_1px_0_rgba(255,255,255,0.28),0_4px_14px_rgba(10,132,255,0.35)] hover:bg-[#0071e3]'
          : destructive
            ? 'bg-[#ff453a] text-[#fff] shadow-[inset_0_1px_0_rgba(255,255,255,0.25)] hover:bg-[#ff5f55]'
            : 'glass glass-control text-[#d1d1d6] hover:text-white',
      )}
    >
      {children}
    </button>
  )
}

/** macOS-style search field: capsule-ish, filled, no border. */
