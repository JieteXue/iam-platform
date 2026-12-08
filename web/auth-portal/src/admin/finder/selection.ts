/**
 * Pure selection algebra for the Finder. The component state lives in
 * `useFinderSelection`; these helpers only compute the next selected set, so
 * they are shared by the platform groups and the global groups views (⌘/Ctrl
 * click, Shift range, marquee, select-all) without duplicating the rules.
 */
export type Selection = { ids: Set<string>; anchor: string | null }

export const IS_MAC_PLATFORM = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform)

/** ⌘ on macOS, Ctrl elsewhere. */
export const modifierKey = (e: { metaKey: boolean; ctrlKey: boolean }) => (IS_MAC_PLATFORM ? e.metaKey : e.ctrlKey)

/** Single click: replace the selection, move the anchor. */
export const selectOnly = (id: string): Selection => ({ ids: new Set([id]), anchor: id })

/** Shift click: select the inclusive run between the anchor and `id`. */
export const selectRange = (list: { id: string }[], anchor: string | null, id: string): Selection | null => {
  const start = anchor ? list.findIndex((i) => i.id === anchor) : -1
  const end = list.findIndex((i) => i.id === id)
  if (start < 0 || end < 0) return null
  const [a, b] = start < end ? [start, end] : [end, start]
  return { ids: new Set(list.slice(a, b + 1).map((i) => i.id)), anchor }
}

/** ⌘/Ctrl click: flip one row. Selection is per column, so a click in another column starts fresh. */
export const toggleSelection = (prev: Iterable<string>, id: string): Set<string> => {
  const next = new Set(prev)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  return next
}

/** ⌘A / marquee: take every id in the column. */
export const selectEvery = (list: { id: string }[]): Selection => ({ ids: new Set(list.map((i) => i.id)), anchor: list[0]?.id ?? null })

/** Blank click / Escape. */
export const emptySelection = (): Selection => ({ ids: new Set(), anchor: null })

/**
 * The click rules every Finder surface shares: mobile tap on a file opens it,
 * Shift selects a range, ⌘/Ctrl toggles, anything else opens the row.
 */
export const clickAction = (e: { shiftKey: boolean; metaKey: boolean; ctrlKey: boolean }, isFile: boolean, mobile: boolean) => {
  if (mobile && isFile) return 'open' as const
  if (e.shiftKey) return 'range' as const
  if (modifierKey(e)) return 'toggle' as const
  return 'open' as const
}
