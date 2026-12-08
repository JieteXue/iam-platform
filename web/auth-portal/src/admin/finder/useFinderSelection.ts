import { useCallback, useState } from 'react'
import { emptySelection, selectEvery, selectOnly, selectRange as rangeOf, toggleSelection, type Selection } from './selection'

/**
 * Selected ids + anchor for one Finder strip. Both groups views used to carry
 * ~50 lines of near-identical handlers; they now share this hook.
 */
export function useFinderSelection() {
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [anchorId, setAnchorId] = useState<string | null>(null)

  const apply = useCallback((next: Selection) => {
    setSelectedIds(next.ids)
    setAnchorId(next.anchor)
  }, [])

  const selectSingle = useCallback((id: string) => apply(selectOnly(id)), [apply])
  const selectAll = useCallback((list: { id: string }[]) => apply(selectEvery(list)), [apply])
  const clear = useCallback(() => apply(emptySelection()), [apply])
  const setFromMarquee = useCallback((ids: string[], anchor: string | null) => apply({ ids: new Set(ids), anchor }), [apply])

  /** Shift range against the current anchor; returns false when the anchor is not in this list. */
  const selectRange = useCallback((list: { id: string }[], id: string) => {
    const next = rangeOf(list, anchorId, id)
    if (!next) return false
    apply(next)
    return true
  }, [anchorId, apply])

  /** ⌘/Ctrl toggle inside one column; a toggle in a new column starts from an empty set. */
  const toggleItem = useCallback((id: string, sameColumn: boolean) => {
    setSelectedIds((prev) => toggleSelection(sameColumn ? prev : [], id))
    setAnchorId(id)
  }, [])

  return { selectedIds, anchorId, setSelectedIds, setAnchorId, selectSingle, selectRange, toggleItem, selectAll, clear, setFromMarquee }
}
