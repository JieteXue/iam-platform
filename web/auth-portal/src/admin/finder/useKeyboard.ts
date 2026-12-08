import type { KeyboardEvent } from 'react'
import type { FinderColumn, FinderRow } from './types'

type Options = {
  columns: FinderColumn[]
  focusCol: number
  selectedIds: Set<string>
  anchorId: string | null
  onSelect: (col: number, row: FinderRow) => void
  onOpen: (col: number) => void
  onBack: () => void
  /** Backspace / Finder “Back”: collapses the deepest column (defaults to onBack). */
  onBackspace?: () => void
  onEscape: () => void
  onSelectAll: (col: number) => void
  /** Return true when the caller consumed the key (⌘N, delete, …). */
  extraKeyDown?: (e: KeyboardEvent) => boolean
}

/**
 * Arrow keys / Enter / Backspace / ⌘A for the Finder strip. Extracted verbatim
 * from the old FinderView so every surface navigates the same way.
 */
export function useFinderKeyboard({
  columns, focusCol, selectedIds, anchorId,
  onSelect, onOpen, onBack, onBackspace, onEscape, onSelectAll, extraKeyDown,
}: Options) {
  return (e: KeyboardEvent) => {
    const t = e.target as HTMLElement
    if (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable) return
    if (extraKeyDown?.(e)) return
    const items = columns[focusCol]?.rows ?? []
    const idx = (() => {
      const ids = items.map((r) => r.id)
      const anchor = anchorId ? ids.indexOf(anchorId) : -1
      if (anchor >= 0) return anchor
      for (const id of selectedIds) {
        const at = ids.indexOf(id)
        if (at >= 0) return at
      }
      return -1
    })()
    const mod = navigator.platform.toLowerCase().includes('mac') ? e.metaKey : e.ctrlKey
    if (mod && e.key.toLowerCase() === 'a') {
      e.preventDefault(); onSelectAll(focusCol); return
    }
    if (!items.length && !['ArrowLeft', 'Backspace', 'Escape'].includes(e.key)) return
    switch (e.key) {
      case 'Escape':
        e.preventDefault(); onEscape(); break
      case 'ArrowDown': {
        e.preventDefault()
        if (items.length) onSelect(focusCol, items[Math.min(items.length - 1, Math.max(0, idx + 1))])
        break
      }
      case 'ArrowUp': {
        e.preventDefault()
        if (items.length) onSelect(focusCol, items[Math.max(0, idx <= 0 ? 0 : idx - 1)])
        break
      }
      case 'Home':
        e.preventDefault(); if (items[0]) onSelect(focusCol, items[0]); break
      case 'End':
        e.preventDefault(); if (items.length) onSelect(focusCol, items[items.length - 1]); break
      case 'ArrowRight':
      case 'Enter':
        e.preventDefault(); onOpen(focusCol); break
      case 'ArrowLeft':
        e.preventDefault(); onBack(); break
      case 'Backspace':
        e.preventDefault(); (onBackspace ?? onBack)(); break
    }
  }
}
