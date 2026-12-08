import { type ReactNode } from 'react'
import { cn } from '../../lib/utils'
export { Avatar } from '../../components/ui/avatar'

export function Row({ children, onClick, className }: { children: ReactNode; onClick?: () => void; className?: string }) {
  const Comp = onClick ? 'button' : 'div'
  return (
    <Comp
      onClick={onClick}
      className={cn(
        'relative flex w-full items-center gap-3 px-4 py-3 text-left',
        'before:absolute before:inset-x-4 before:top-0 before:h-px before:bg-white/[0.055] first:before:hidden',
        onClick && 'transition-colors hover:bg-white/[0.05] active:bg-white/[0.07] focus-visible:outline-none focus-visible:bg-white/[0.075]',
        className,
      )}
    >
      {children}
    </Comp>
  )
}

export function RowAction({ children, onClick, destructive, disabled }: { children: ReactNode; onClick: () => void; destructive?: boolean; disabled?: boolean }) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={cn(
        'inline-flex h-7 shrink-0 items-center rounded-full px-3 text-[12px] ring-1 transition-[background-color,transform] duration-200 ease-out active:scale-[0.97] disabled:opacity-40',
        destructive
          ? 'bg-[#ff453a]/12 text-[#ff8b84] ring-[#ff453a]/25 hover:bg-[#ff453a]/18'
          : 'bg-[#0a84ff]/14 text-[#6cb6ff] ring-[#0a84ff]/25 hover:bg-[#0a84ff]/20',
      )}
    >
      {children}
    </button>
  )
}

/**
 * iOS segmented control: Radix ToggleGroup for semantics (single select,
 * arrow keys, roving focus) plus a thumb that slides and springs between items
 * the way UISegmentedControl does — Apple animates the indicator, not the text.
 */
