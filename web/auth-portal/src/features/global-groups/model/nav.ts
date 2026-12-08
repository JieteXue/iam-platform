import type { Dispatch, SetStateAction } from 'react'
import { type Group, type GroupMember } from '../../../admin/api'
import { memberSourceMatches } from '../../../admin/shared'

type GItem = { kind: 'group' | 'member'; id: string; name: string; username?: string; direct?: boolean; via?: string }

export interface FinderNavDeps {
  q: string
  groups: Group[] | null
  path: string[]
  setPath: Dispatch<SetStateAction<string[]>>
  focusCol: number
  setFocusCol: Dispatch<SetStateAction<number>>
  preview: { kind: 'group' | 'member'; id: string } | null
  setPreview: Dispatch<SetStateAction<{ kind: 'group' | 'member'; id: string } | null>>
  setSelectedIds: (ids: Set<string>) => void
  setAnchorId: (id: string | null) => void
  selectSingleRow: (id: string) => void
  anchorId: string | null
  memberGet: (id: string) => GroupMember[]
  memberSource: 'all' | 'direct' | 'included' | 'rule'
  memberFilter: string
  mobile: boolean
  setInfoOpen: Dispatch<SetStateAction<boolean>>
}

/** Column walking, selection and navigation for the global-groups Finder. */
export function createFinderNav(deps: FinderNavDeps) {
  const { q, groups, path, setPath, focusCol, setFocusCol, preview, setPreview, setSelectedIds, setAnchorId, selectSingleRow, anchorId, memberGet, memberSource, memberFilter, mobile, setInfoOpen } = deps
  const groupMatches = (g: Group) => !q.trim() || `${g.name} ${g.code}`.toLowerCase().includes(q.trim().toLowerCase())
  const itemsIn = (col: number): GItem[] => {
    const list = groups ?? []
    if (col === 0) {
      return list.filter((g) => (q.trim() ? groupMatches(g) : !g.parent_group_id)).sort((a, b) => a.name.localeCompare(b.name))
        .map((g) => ({ kind: 'group' as const, id: g.id, name: g.name }))
    }
    const parentId = path[col - 1]
    if (!parentId) return []
    const children = list.filter((g) => g.parent_group_id === parentId && groupMatches(g))
      .sort((a, b) => a.name.localeCompare(b.name))
      .map((g) => ({ kind: 'group' as const, id: g.id, name: g.name, badge: g.member_filter ? 'rule' : undefined }))
    const roster = (memberGet(parentId) ?? [])
      .filter((m) => memberSourceMatches(m, memberSource))
      .filter((m) => !memberFilter.trim() || `${m.display_name} ${m.username}`.toLowerCase().includes(memberFilter.trim().toLowerCase()))
      .slice()
      .sort((a, b) => a.display_name.localeCompare(b.display_name))
      .map((m) => ({
        kind: 'member' as const, id: m.user_id, name: m.display_name || m.username, username: m.username,
        direct: m.direct !== false,
        via: (m.sources ?? []).map((x) => x.name + (x.mode === 'FROZEN' ? ' (snapshot)' : '')).join(', ') || (m.direct === false ? 'rule' : undefined),
      }))
    return [...children, ...roster]
  }

  const selectItem = (col: number, item: GItem) => {
    selectSingleRow(item.id)
    setFocusCol(col)
    setPreview({ kind: item.kind, id: item.id })
  }
  const choose = (col: number, item: GItem) => {
    selectItem(col, item)
    if (item.kind === 'member') {
      setPath((p) => p.slice(0, col))
      if (mobile) setInfoOpen(true)
      return
    }
    setPath((p) => [...p.slice(0, col), item.id])
  }
  const enterColumn = (col: number) => {
    const items = itemsIn(col)
    const id = anchorId ?? preview?.id ?? null
    const item = items.find((i) => i.id === id)
    if (!item || item.kind === 'member') return
    setPath((p) => [...p.slice(0, col), item.id])
    setFocusCol(col + 1)
    const children = (groups ?? []).filter((g) => g.parent_group_id === item.id && groupMatches(g)).sort((a, b) => a.name.localeCompare(b.name))
    const member = (memberGet(item.id) ?? []).slice().sort((a, b) => a.display_name.localeCompare(b.display_name))[0]
    const first: GItem | null = children[0]
      ? { kind: 'group', id: children[0].id, name: children[0].name }
      : member ? { kind: 'member', id: member.user_id, name: member.display_name || member.username } : null
    if (first) {
      setSelectedIds(new Set([first.id])); setAnchorId(first.id); setPreview({ kind: first.kind, id: first.id })
    } else {
      setSelectedIds(new Set()); setAnchorId(null); setPreview({ kind: 'group', id: item.id })
    }
  }
  const goUp = () => {
    if (!path.length) return
    const next = path.slice(0, -1)
    setPath(next)
    setFocusCol(Math.max(0, next.length - 1))
    const last = next[next.length - 1]
    setPreview(last ? { kind: 'group', id: last } : null)
    setSelectedIds(last ? new Set([last]) : new Set())
    setAnchorId(last ?? null)
  }

  const membersIn = (id: string) => memberGet(id) ?? []

  const goBackColumn = () => {
    if (focusCol <= 0) return
    setFocusCol(focusCol - 1)
    const parent = path[focusCol - 1]
    if (parent) {
      setSelectedIds(new Set([parent]))
      setAnchorId(parent)
      setPreview({ kind: 'group', id: parent })
    }
  }
  return { groupMatches, itemsIn, selectItem, choose, enterColumn, goUp, membersIn, goBackColumn }
}
