import { useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { FinderPane } from './FinderPane'
import { useFinderKeyboard } from './useKeyboard'
import type { FinderColumn, FinderRow } from './types'

type Props = {
  columns: FinderColumn[]
  focusCol: number
  selectedIds: Set<string>
  anchorId: string | null
  highlightIds?: Set<string>
  columnsRef: RefObject<HTMLDivElement | null>
  onFocusCol: (col: number) => void
  onSelect: (col: number, row: FinderRow) => void
  onOpen: (col: number) => void
  onBack: () => void
  onBackspace?: () => void
  onEscape: () => void
  onSelectAll: (col: number) => void
  onClickRow: (col: number, row: FinderRow, e: React.MouseEvent) => void
  onContextRow: (col: number, row: FinderRow) => void
  onBlank: (col: number) => void
  onBlankContext: (col: number) => void
  onMarquee: (ids: string[], anchor: string | null) => void
  /** Return true when the caller consumed the key (⌘N, delete, …). */
  extraKeyDown?: (e: React.KeyboardEvent) => boolean
  /** Optional preview column rendered after the last Finder column. */
  preview?: ReactNode
}

/**
 * The Finder column strip: columns, row selection, rubber-band selection,
 * keyboard navigation and the drag box. Callers own the data and the path;
 * this component only draws and reports.
 */
export function FinderColumns({
  columns, focusCol, selectedIds, anchorId, highlightIds, columnsRef,
  onFocusCol, onSelect, onOpen, onBack, onBackspace, onEscape, onSelectAll,
  onClickRow, onContextRow, onBlank, onBlankContext, onMarquee, extraKeyDown, preview,
}: Props) {
  const [marquee, setMarquee] = useState<{ col: number; x1: number; y1: number; x2: number; y2: number } | null>(null)
  // Updated from native pointer events, so it cannot live in the marquee state
  // (that would re-run the effect and drop the in-flight listeners).
  const movedRef = useRef(false)
  const blankColRef = useRef<number | null>(null)

  useLayoutEffect(() => {
    if (!marquee) return
    const root = columnsRef.current
    const colEl = root?.querySelector<HTMLElement>(`[data-col="${marquee.col}"]`)
    if (!colEl) return
    const update = (x2: number, y2: number) => {
      const rect = {
        left: Math.min(marquee.x1, x2), top: Math.min(marquee.y1, y2),
        right: Math.max(marquee.x1, x2), bottom: Math.max(marquee.y1, y2),
      }
      const ids = [...colEl.querySelectorAll<HTMLElement>('[data-item-id]')]
        .filter((el) => {
          const r = el.getBoundingClientRect()
          return r.right > rect.left && r.left < rect.right && r.bottom > rect.top && r.top < rect.bottom
        })
        .map((el) => el.dataset.itemId ?? '')
        .filter(Boolean)
      onMarquee(ids, ids[0] ?? null)
    }
    const move = (e: PointerEvent) => {
      // A click is only a drag after a few pixels; below that it stays a click.
      if (Math.abs(e.clientX - marquee.x1) > 4 || Math.abs(e.clientY - marquee.y1) > 4) movedRef.current = true
      setMarquee((m) => (m ? { ...m, x2: e.clientX, y2: e.clientY } : m))
      if (movedRef.current) update(e.clientX, e.clientY)
    }
    const clear = () => {
      blankColRef.current = null
      movedRef.current = false
      setMarquee(null)
    }
    const up = () => {
      const col = blankColRef.current
      const wasDrag = movedRef.current
      clear()
      // Blank click (no drag): deselect / close deeper columns. A real drag
      // keeps the path and selection the user just painted.
      if (!wasDrag && col !== null) onBlank(col)
    }
    // Touch scrolling / OS gestures fire pointercancel: only tear down the
    // marquee, never treat it as a blank click that would collapse the path.
    const cancel = () => clear()
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', cancel)
    return () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', cancel)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [marquee?.col, marquee?.x1, marquee?.y1])

  const onKeyDown = useFinderKeyboard({
    columns, focusCol, selectedIds, anchorId,
    onSelect, onOpen, onBack, onBackspace, onEscape, onSelectAll, extraKeyDown,
  })

  return (
    <div
      ref={columnsRef}
      tabIndex={0}
      onKeyDown={onKeyDown}
      aria-label="Finder column view"
      className="flex h-full min-w-0 overflow-x-auto overscroll-x-contain outline-none"
    >
      {columns.map((spec, col) => (
        <FinderPane
          key={spec.key}
          col={col}
          spec={spec}
          focusCol={focusCol}
          selectedIds={selectedIds}
          highlightIds={highlightIds}
          columnsRef={columnsRef}
          onClickRow={onClickRow}
          onContextRow={onContextRow}
          onFocusCol={onFocusCol}
          onBlankContext={onBlankContext}
          onMarqueeStart={(c, x, y) => {
            blankColRef.current = c
            movedRef.current = false
            setMarquee({ col: c, x1: x, y1: y, x2: x, y2: y })
          }}
        />
      ))}
      {preview}
      {marquee && createPortal(
        <div
          data-marquee="1"
          className="pointer-events-none fixed z-[60] rounded-[3px] border border-[#0a84ff]/60 bg-[#0a84ff]/10"
          style={{
            left: Math.min(marquee.x1, marquee.x2),
            top: Math.min(marquee.y1, marquee.y2),
            width: Math.abs(marquee.x2 - marquee.x1),
            height: Math.abs(marquee.y2 - marquee.y1),
          }}
        />,
        document.body,
      )}
    </div>
  )
}
