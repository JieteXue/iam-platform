// shadcn/ui Dialog (Radix), dark palette.
import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { cn } from '../../lib/utils'

const Dialog = DialogPrimitive.Root
const DialogTrigger = DialogPrimitive.Trigger
const DialogPortal = DialogPrimitive.Portal

const DialogOverlay = React.forwardRef<
  React.ElementRef<typeof DialogPrimitive.Overlay>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Overlay>
>(({ className, ...props }, ref) => (
  <DialogPrimitive.Overlay
    ref={ref}
    className={cn(
      'fixed inset-0 z-50 bg-black/55 backdrop-blur-[3px]',
      'data-[state=open]:animate-in data-[state=open]:fade-in-0',
      'data-[state=closed]:animate-out data-[state=closed]:fade-out-0',
      'duration-200',
      className,
    )}
    {...props}
  />
))
DialogOverlay.displayName = DialogPrimitive.Overlay.displayName

const DialogContent = React.forwardRef<
  React.ElementRef<typeof DialogPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content> & { sheet?: boolean }
>(({ className, children, sheet: _sheet, ...props }, ref) => {
  const innerRef = React.useRef<HTMLDivElement | null>(null)
  const closeRef = React.useRef<HTMLButtonElement>(null)
  // Drag offset lives in state: Radix re-renders the content (pointer-events),
  // and a direct style mutation would be wiped by the next render.
  const [dragY, setDragY] = React.useState(0)
  const draggingRef = React.useRef(false)
  const cleanupRef = React.useRef<(() => void) | undefined>(undefined)
  const forwarded = React.useRef<{ v: React.ForwardedRef<HTMLDivElement> }>({ v: ref })
  forwarded.current.v = ref

  // Phone sheets dismiss the way iOS sheets do: drag down from the top of the
  // content (or anywhere while it is already scrolled to the top) and let go
  // past a threshold. Native listeners because the move handler must be able
  // to preventDefault() the page's own scrolling.
  //
  // The listeners are attached by the ref callback, not an effect: Radix does
  // not render the content node until the dialog opens, so a mount-time effect
  // would run against a null node.
  const setupDrag = React.useCallback((el: HTMLDivElement) => {
    let scroller: HTMLElement | null = null
    let startY = 0
    let startX = 0
    let dy = 0
    let live = false
    let decided = false

    const reset = () => {
      live = false
      decided = false
      dy = 0
      draggingRef.current = false
      setDragY(0)
    }

    const onStart = (e: TouchEvent) => {
      if (e.touches.length !== 1) return
      if (!window.matchMedia('(max-width: 639px)').matches) return
      const target = e.target as HTMLElement
      if (target.closest('input, textarea, select, [contenteditable="true"], [data-no-sheet-drag]')) return
      // Horizontal strips (segmented controls, Finder columns) keep their swipe.
      if (target.closest('.overflow-x-auto')) return
      // The element the finger would actually scroll: innermost scrollable
      // ancestor, so an inner list at its top can still be pulled down.
      scroller = null
      for (let node = target; node && node !== el.parentElement; node = node.parentElement as HTMLElement) {
        const style = window.getComputedStyle(node)
        if (/(auto|scroll)/.test(style.overflowY) && node.scrollHeight > node.clientHeight + 1) {
          scroller = node
          break
        }
      }
      startY = e.touches[0].clientY
      startX = e.touches[0].clientX
      dy = 0
      live = true
      decided = false
    }

    const onMove = (e: TouchEvent) => {
      if (!live || e.touches.length !== 1) return
      const x = e.touches[0].clientX - startX
      const y = e.touches[0].clientY - startY
      if (!decided) {
        if (Math.abs(x) > Math.abs(y) && Math.abs(x) > 8) { live = false; return }
        if (Math.abs(y) < 8) return
        decided = true
      }
      if (y > 0 && (!scroller || scroller.scrollTop <= 0)) {
        e.preventDefault()
        dy = y
        draggingRef.current = true
        setDragY(y)
      } else if (dy) {
        // Pulling up again hands control back to the scroller.
        dy = 0
        reset()
      }
    }

    const onEnd = () => {
      if (!live) return
      const shouldClose = dy > 110
      live = false
      reset()
      if (shouldClose) closeRef.current?.click()
    }

    el.addEventListener('touchstart', onStart, { passive: true })
    el.addEventListener('touchmove', onMove, { passive: false })
    el.addEventListener('touchend', onEnd)
    el.addEventListener('touchcancel', onEnd)
    return () => {
      el.removeEventListener('touchstart', onStart)
      el.removeEventListener('touchmove', onMove)
      el.removeEventListener('touchend', onEnd)
      el.removeEventListener('touchcancel', onEnd)
    }
  }, [])

  const attach = React.useCallback((node: HTMLDivElement | null) => {
    cleanupRef.current?.()
    cleanupRef.current = undefined
    innerRef.current = node
    const fwd = forwarded.current.v
    if (typeof fwd === 'function') fwd(node)
    else if (fwd) (fwd as unknown as { current: HTMLDivElement | null }).current = node
    if (node) cleanupRef.current = setupDrag(node)
  }, [setupDrag])

  React.useEffect(() => () => cleanupRef.current?.(), [])

  return (
  <DialogPortal>
    <DialogOverlay />
    <DialogPrimitive.Content
      ref={attach}
      data-kind="dark"
      style={{
        '--radius': 18,
        '--density': 0.5,
        transform: dragY ? `translateY(${dragY}px)` : undefined,
        opacity: dragY ? Math.max(0.55, 1 - dragY / 640) : undefined,
        transition: draggingRef.current ? 'none' : 'transform 220ms cubic-bezier(0.32,0.72,0,1), opacity 180ms ease-out',
      } as React.CSSProperties}
      className={cn(
        'glass fixed left-1/2 top-1/2 z-50 flex w-full max-w-[560px] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden',
        'max-h-[85vh]',
        'shadow-[0_28px_70px_-24px_rgba(0,0,0,0.85)]',
        'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95',
        'data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95',
        'duration-200 ease-[cubic-bezier(0.32,0.72,0,1)] motion-reduce:animate-none',
        // On a phone every dialog is an iOS bottom sheet: full width, rounded
        // top corners, and it sits above the home bar.
        'max-sm:bottom-0! max-sm:top-auto! max-sm:max-h-[92dvh]! max-sm:w-full! max-sm:max-w-none! max-sm:translate-y-0! max-sm:rounded-t-[22px]! max-sm:rounded-b-none! max-sm:pb-[env(safe-area-inset-bottom)]!',
        className,
      )}
      {...props}
    >
      {/* iOS sheet affordance: a quiet grabber, not a title bar */}
      <div aria-hidden="true" className="flex shrink-0 cursor-grab justify-center pb-0.5 pt-2.5 active:cursor-grabbing">
        <span className="h-[5px] w-9 rounded-full bg-white/[0.16]" />
      </div>
      {/* Scroll lane of its own: the thin scrollbar must not sit on top of the
          inputs, and focus rings need a couple of pixels inside the edge. */}
      <div className="dialog-scroll min-h-0 flex-1 overflow-y-auto overscroll-contain px-1.5 pb-1">{children}</div>
      <DialogPrimitive.Close ref={closeRef} className="sr-only" aria-label="Close">Close</DialogPrimitive.Close>
    </DialogPrimitive.Content>
  </DialogPortal>
  )
})
DialogContent.displayName = DialogPrimitive.Content.displayName

const DialogTitle = React.forwardRef<
  React.ElementRef<typeof DialogPrimitive.Title>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Title>
>(({ className, ...props }, ref) => (
  <DialogPrimitive.Title ref={ref} className={cn('text-[16px] font-semibold tracking-[-0.01em] text-white', className)} {...props} />
))
DialogTitle.displayName = DialogPrimitive.Title.displayName

export { Dialog, DialogTrigger, DialogContent, DialogTitle }
