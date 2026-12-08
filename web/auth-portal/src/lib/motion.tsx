import { useAutoAnimate } from '@formkit/auto-animate/react'
import type { ReactNode } from 'react'
import { cn } from './utils'

// Our animation layer: one open-source piece for list changes and a couple of
// CSS-driven entrance primitives. Apple's motion language is short (~200ms),
// decelerating hard at the end, so everything below uses the same curve.

export const IOS_EASE = 'cubic-bezier(0.32, 0.72, 0, 1)'

/**
 * Ref for a list that should animate rows being added, removed or reordered.
 * Attach it to the element whose *direct children* are the rows.
 *
 *   const [listRef] = useListAnimation<HTMLDivElement>()
 *   <Card ref={listRef}>…rows…</Card>
 */
export function useListAnimation<T extends Element>() {
  return useAutoAnimate<T>({ duration: 200, easing: IOS_EASE })
}

/**
 * Page/section entrance: fades up a few pixels.
 * tw-animate-css supplies the keyframes (animate-in / fade-in / slide-in-from-bottom),
 * so there is no motion CSS of our own.
 */
export function Enter({ children, className, delay = 0 }: { children: ReactNode; className?: string; delay?: number }) {
  return (
    <div
      className={cn('animate-in fade-in slide-in-from-bottom-1 duration-300 ease-[cubic-bezier(0.32,0.72,0,1)] fill-mode-both motion-reduce:animate-none', className)}
      style={delay ? { animationDelay: `${delay}ms` } : undefined}
    >
      {children}
    </div>
  )
}

/** Plain cross-fade, for swapped content (tabs, panels). */
export function Fade({ children, className, delay = 0 }: { children: ReactNode; className?: string; delay?: number }) {
  return (
    <div
      className={cn('animate-in fade-in duration-200 fill-mode-both motion-reduce:animate-none', className)}
      style={delay ? { animationDelay: `${delay}ms` } : undefined}
    >
      {children}
    </div>
  )
}

/** Staggers its children on mount (each wrapped in a span, delay = index * step). */
export function Stagger({ children, step = 40, className }: { children: ReactNode[]; step?: number; className?: string }) {
  return (
    <div className={className}>
      {children.map((child, i) => (
        <div
          key={i}
          className="animate-in fade-in slide-in-from-bottom-1 duration-300 fill-mode-both motion-reduce:animate-none"
          style={{ animationDelay: `${i * step}ms` }}
        >
          {child}
        </div>
      ))}
    </div>
  )
}
