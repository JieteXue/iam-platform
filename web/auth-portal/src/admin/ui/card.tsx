import { forwardRef, type ReactNode } from 'react'
import { cn } from '../../lib/utils'

export function GroupHeader({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    // Actions may be several pills wide; on a phone they wrap under the title
    // instead of pushing the section off the edge.
    <div className="mb-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 px-4">
      <h2 className="text-[13px] font-medium tracking-[-0.01em] text-[#8e8e93]">{children}</h2>
      {action}
    </div>
  )
}

/** One settings block: small header (with optional action), the card, then a hint. */

export function Section({ title, action, hint, children }: { title: ReactNode; action?: ReactNode; hint?: ReactNode; children: ReactNode }) {
  return (
    <section>
      <GroupHeader action={action}>{title}</GroupHeader>
      {children}
      {hint ? <p className="mt-1.5 px-1 text-[11px] leading-relaxed text-[#6e6e73]">{hint}</p> : null}
    </section>
  )
}

export const Card = forwardRef<HTMLDivElement, { children: ReactNode; className?: string }>(({ children, className }, ref) => (
  <div ref={ref} data-kind="dark" className={cn('glass glass-card overflow-hidden', className)}>
    {children}
  </div>
))
Card.displayName = 'Card'

export function Stats({ items }: { items: { label: string; value: ReactNode; hint?: string }[] }) {
  return (
    <Card className="grid" >
      <div className="grid grid-cols-3 divide-x divide-white/[0.055]">
        {items.map((item) => (
          <div key={item.label} className="min-w-0 px-3.5 py-4 md:px-5 md:py-[18px]">
            <div className="truncate text-[10px] font-medium uppercase tracking-[0.02em] text-[#8e8e93] md:text-[11px] md:tracking-[0.04em]">{item.label}</div>
            <div className="mt-1.5 text-[24px] font-semibold leading-none tracking-[-0.03em] tabular-nums text-white md:text-[30px]">{item.value}</div>
            <div className="mt-1 h-4 truncate text-[10px] text-[#6e6e73] md:text-[11px]">{item.hint ?? ''}</div>
          </div>
        ))}
      </div>
    </Card>
  )
}

/**
 * Copy with feedback: the label flips to "Copied" for a moment and the width is
 * pinned so nothing around it moves.
 */
