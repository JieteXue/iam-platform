import { type ReactNode, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { cn } from '../../lib/utils'

/**
 * Scroll area with an iOS-style edge fade: the mask only appears on the side
 * that actually has more content, so a short list keeps crisp edges. Give it a
 * maxHeight and the caller never has to guess whether a list will overflow.
 */
export function FadeScroll({ children, maxHeight, fade = 16, className }: {
  children: ReactNode
  maxHeight: number
  fade?: number
  className?: string
}) {
  const ref = useRef<HTMLDivElement>(null)
  const [edges, setEdges] = useState({ top: false, bottom: false })

  const update = useCallback(() => {
    const el = ref.current
    if (!el) return
    const top = el.scrollTop > 1
    const bottom = el.scrollTop + el.clientHeight < el.scrollHeight - 1
    setEdges((prev) => (prev.top === top && prev.bottom === bottom ? prev : { top, bottom }))
  }, [])

  useLayoutEffect(() => { update() })

  useEffect(() => {
    const el = ref.current
    if (!el) return
    el.addEventListener('scroll', update, { passive: true })
    if (typeof ResizeObserver === 'undefined') return () => el.removeEventListener('scroll', update)
    const ro = new ResizeObserver(update)
    ro.observe(el)
    if (el.firstElementChild) ro.observe(el.firstElementChild)
    return () => {
      el.removeEventListener('scroll', update)
      ro.disconnect()
    }
  }, [update, children])

  const mask = !edges.top && !edges.bottom
    ? undefined
    : edges.top && edges.bottom
      ? `linear-gradient(to bottom, transparent 0, #000 ${fade}px, #000 calc(100% - ${fade}px), transparent 100%)`
      : edges.top
        ? `linear-gradient(to bottom, transparent 0, #000 ${fade}px, #000 100%)`
        : `linear-gradient(to bottom, #000 0, #000 calc(100% - ${fade}px), transparent 100%)`

  return (
    <div
      ref={ref}
      onScroll={update}
      className={cn('overflow-y-auto overscroll-contain [scrollbar-width:thin]', className)}
      style={{ maxHeight, maskImage: mask, WebkitMaskImage: mask }}
    >
      {children}
    </div>
  )
}
