import { useEffect, useRef, useState } from 'react'
import { api } from '../../../admin/api'
import { clickAction } from '../../../admin/finder'
import { memberSourceMatches, type FinderItem, type FinderNode } from '../../../admin/shared'
import type { GroupsData } from './index'

/** Finder navigation for the Groups view: columns, selection and drill-down. */
export function useFinderTree(g: GroupsData) {
  const {
    mobile, path, setPath, setInfoOpen, focusCol, setFocusCol, preview, setPreview, platformId, platforms, groups,
    members, memberSource, memberGet, memberHas, memberSet, memberLoading, activeGroup, previewGroup,
    selectedIds, anchorId, setSelectedIds, setAnchorId, setMemberTick,
    selectSingleRow, selectRangeRows, toggleRow, topGroups,
  } = g
  const columnsRef = useRef<HTMLDivElement>(null)
  const [canScrollRight, setCanScrollRight] = useState(false)
  const itemsIn = (col: number): FinderItem[] => {
    if (col === 0) {
      return platforms.map((p) => ({ kind: 'platform' as const, id: p.id, name: p.name }))
    }
    const parent = path[col - 1]
    if (!parent) return []
    if (parent.kind === 'group') {
      const group = groups.find((g) => g.id === parent.id)
      if (!group) return []
      const children = groups
        .filter((g) => g.parent_group_id === group.id)
        .sort((a, b) => a.name.localeCompare(b.name))
        .map((g) => ({ kind: 'group' as const, id: g.id, name: g.name, status: g.status, badge: g.member_filter ? 'rule' : undefined }))
      // The open (deepest) group uses the filtered list; ancestors use their
      // own cached roster.
      const roster = activeGroup?.id === group.id
        ? (members ?? [])
        : (memberGet(group.id) ?? [])
      const files = roster
        .filter((m) => memberSourceMatches(m, memberSource))
        .slice()
        .sort((a, b) => a.display_name.localeCompare(b.display_name))
        .map((m) => ({ kind: 'member' as const, id: m.user_id, name: m.display_name || m.username, username: m.username, status: m.status, direct: m.direct !== false, via: (m.sources ?? []).map((src) => src.name + (src.mode === 'FROZEN' ? ' (snapshot)' : '')).join(', ') || (m.direct === false ? 'rule' : undefined) }))
      return [...children, ...files]
    }
    if (parent.kind === 'platform') {
      if (parent.id !== platformId) return []
      return topGroups(null).map((g) => ({ kind: 'group' as const, id: g.id, name: g.name, status: g.status, badge: g.member_filter ? 'rule' : undefined }))
    }
    return []
  }

  // Each Finder column shows the members of *its* folder, not the deepest one.
  // Members are cached per group; ancestors are loaded lazily as the path grows.
  const ensureMembers = (groupId: string) => {
    if (!groupId || memberHas(groupId) || memberLoading.current.has(groupId)) return
    memberLoading.current.add(groupId)
    api.allGroupMembers(platformId, groupId)
      .then((p) => {
        memberSet(groupId, p.items)
      })
      .catch(() => memberSet(groupId, []))
      .finally(() => {
        memberLoading.current.delete(groupId)
        setMemberTick((n) => n + 1)
      })
  }

  useEffect(() => {
    for (const node of path) if (node.kind === 'group') ensureMembers(node.id)
    if (previewGroup) ensureMembers(previewGroup.id)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [platformId, path, previewGroup?.id])


  const selectSingle = (col: number, item: FinderItem) => {
    selectSingleRow(item.id)
    setFocusCol(col)
    setPreview({ kind: item.kind, id: item.id })
  }

  const selectRange = (col: number, item: FinderItem) => {
    if (!selectRangeRows(itemsIn(col), item.id)) {
      selectSingle(col, item)
      return
    }
    setFocusCol(col)
    setPreview({ kind: item.kind, id: item.id })
  }

  const toggleItem = (col: number, item: FinderItem) => {
    toggleRow(item.id, focusCol === col)
    setFocusCol(col)
    setPreview({ kind: item.kind, id: item.id })
  }

  const choose = (col: number, item: FinderItem) => {
    selectSingle(col, item)
    if (item.kind === 'member') {
      // A file has no contents: any columns opened by a previously selected
      // folder in this column must close.
      setPath((p) => p.slice(0, col))
      return
    }
    setPath((p) => [...p.slice(0, col), { kind: item.kind as FinderNode['kind'], id: item.id }])
  }

  const clickItem = (e: React.MouseEvent, col: number, item: FinderItem) => {
    switch (clickAction(e, item.kind === 'member', mobile)) {
      case 'range':
        selectRange(col, item)
        return
      case 'toggle':
        toggleItem(col, item)
        return
      default:
        choose(col, item)
        if (mobile && item.kind === 'member') setInfoOpen(true)
    }
  }

  const contextItem = (col: number, item: FinderItem) => {
    if (!selectedIds.has(item.id)) {
      choose(col, item)
    } else {
      setFocusCol(col)
      setPreview({ kind: item.kind, id: item.id })
    }
  }

  const enterColumn = (col: number) => {
    const items = itemsIn(col)
    const currentId = anchorId ?? (preview ? preview.id : null)
    const current = items.find((i) => i.id === currentId)
    if (!current || current.kind === 'member') return

    const folder = current.kind === 'group' ? groups.find((g) => g.id === current.id) : null
    if (current.kind === 'group' && !folder) return

    // Keep the path honest: this folder is what column `col` has selected.
    const nextPath = [...path.slice(0, col), { kind: current.kind, id: current.id } as FinderNode]
    const unchanged = path[col]?.kind === current.kind && path[col]?.id === current.id
    setPath(nextPath)
    setFocusCol(col + 1)

    // If the next column already belongs to this folder, keep its selection.
    if (unchanged && path[col + 1]) {
      const node = path[col + 1]
      setPreview({ kind: node.kind, id: node.id })
      setSelectedIds(new Set([node.id]))
      setAnchorId(node.id)
      return
    }

    // Otherwise select the first item of the folder we just opened.
    let first: FinderItem | null = null
    if (current.kind === 'group' && folder) {
      const child = groups
        .filter((g) => g.parent_group_id === folder.id)
        .sort((a, b) => a.name.localeCompare(b.name))[0]
      const member = (memberGet(folder.id) ?? [])
        .slice()
        .sort((a, b) => a.display_name.localeCompare(b.display_name))[0]
      if (child) first = { kind: 'group', id: child.id, name: child.name }
      else if (member) first = { kind: 'member', id: member.user_id, name: member.display_name || member.username }
    } else if (current.kind === 'platform') {
      const child = topGroups(null).sort((a, b) => a.name.localeCompare(b.name))[0]
      if (child) first = { kind: 'group', id: child.id, name: child.name }
    }
    if (first) {
      setSelectedIds(new Set([first.id]))
      setAnchorId(first.id)
      setPreview({ kind: first.kind, id: first.id })
    } else {
      setSelectedIds(new Set())
      setAnchorId(null)
      if (current.kind === 'group') setPreview({ kind: 'group', id: current.id })
    }
  }


  // Keep the selected row and its column visible as the path grows.
  useEffect(() => {
    const root = columnsRef.current
    if (!root) return
    const row = root.querySelector<HTMLElement>(`[data-col="${focusCol}"] [data-selected="1"]`)
    row?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [path, focusCol, preview?.id, groups.length])

  // Belt and braces on top of overscroll-behavior: a horizontal wheel at the
  // left/right edge must not chain to the browser's history gesture.
  useEffect(() => {
    const el = columnsRef.current
    if (!el) return
    const onWheel = (e: WheelEvent) => {
      if (Math.abs(e.deltaX) <= Math.abs(e.deltaY)) return
      const atLeft = el.scrollLeft <= 0
      const atRight = el.scrollLeft + el.clientWidth >= el.scrollWidth - 1
      if ((e.deltaX < 0 && atLeft) || (e.deltaX > 0 && atRight)) e.preventDefault()
    }
    el.addEventListener('wheel', onWheel, { passive: false })
    return () => el.removeEventListener('wheel', onWheel)
  }, [])

  // Finder rubber-band selection inside one column.

  const selectedMemberIds = new Set<string>()
  if (focusCol > 0 && path[focusCol - 1]?.kind === 'group') {
    for (const m of members ?? []) {
      if (selectedIds.has(m.user_id) && m.direct !== false) selectedMemberIds.add(m.user_id)
    }
  }

  const goUp = () => {
    if (path.length <= 1) return
    const nextPath = path.slice(0, -1)
    const last = nextPath[nextPath.length - 1]
    setPath(nextPath)
    setFocusCol(Math.max(0, nextPath.length - 1))
    setPreview(last ? { kind: last.kind, id: last.id } : null)
    setSelectedIds(last ? new Set([last.id]) : new Set())
    setAnchorId(last?.id ?? null)
  }

  const goBackColumn = () => {
    if (focusCol <= 0) return
    setFocusCol(focusCol - 1)
    const parent = path[focusCol - 1]
    if (parent) {
      setPreview({ kind: parent.kind, id: parent.id })
      setSelectedIds(new Set([parent.id]))
      setAnchorId(parent.id)
    }
  }

  return {
    columnsRef,
    canScrollRight,
    setCanScrollRight,
    itemsIn,
    ensureMembers,
    selectSingle,
    selectRange,
    toggleItem,
    choose,
    clickItem,
    contextItem,
    enterColumn,
    selectedMemberIds,
    goUp,
    goBackColumn,
  }
}
