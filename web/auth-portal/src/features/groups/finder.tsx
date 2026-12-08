import { FinderColumns as FinderView, MemberHeader, type FinderRow } from '../../admin/finder'
import { IS_MAC, type FinderItem } from '../../admin/shared'
import {ErrorState, Loading} from '../../admin/ui'
import { useGroups } from './context'

/** The Finder column strip for platform groups (columns + columns scroll shade). */
export function GroupsFinder() {
  const {
    path,
    setPath,
    focusCol,
    setFocusCol,
    setPreview,
    setDeleteTarget,
    selectedIds,
    anchorId,
    setSelectedIds,
    setAnchorId,
    setFromMarquee,
    selectAllRows,
    clearSelection,
    setBatchRemoveOpen,
    members,
    memberFilter,
    setMemberFilter,
    memberSource,
    setMemberSource,
    memberTotal,
    memberGet,
    memberHas,
    setMemberDialogOpen,
    columnsRef,
    canScrollRight,
    typeahead,
    platformId,
    groups,
    finderError,
    load,
    activeGroup,
    itemsIn,
    choose,
    clickItem,
    contextItem,
    enterColumn,
    selectedMemberIds,
    goUp,
    goBackColumn,
    openGroupCreate,
  } = useGroups()

  const finderColumns = Array.from({ length: path.length + 1 }).map((_, col) => {
    const rows = itemsIn(col)
    const parent = path[col - 1]
    const isGroupColumn = parent?.kind === 'group'
    const columnGroupId = isGroupColumn ? parent!.id : null
    const isActiveColumn = Boolean(columnGroupId && activeGroup?.id === columnGroupId)
    const columnMembers = columnGroupId
      ? (isActiveColumn ? (members ?? []) : (memberGet(columnGroupId) ?? []))
      : []
    const columnLoading = Boolean(columnGroupId && !isActiveColumn && !memberHas(columnGroupId))
    const loading = isGroupColumn && (isActiveColumn ? members === null : columnLoading)
    const memberHeader = isGroupColumn ? (
      <MemberHeader
        filter={isActiveColumn ? memberFilter : ''}
        onFilter={setMemberFilter}
        source={isActiveColumn ? memberSource : 'all'}
        onSource={setMemberSource}
        count={isActiveColumn ? (memberTotal || columnMembers.length) : columnMembers.length}
        total={isActiveColumn ? memberTotal : undefined}
      />
    ) : undefined
    const isEmptyGroup = isGroupColumn && !loading && !rows.length && !memberFilter.trim()
    const memberEmpty = isGroupColumn && !isEmptyGroup ? (
      loading ? <Loading /> : (
        <p className="px-3 py-4 text-center text-[12px] text-[#6e6e73]">{memberFilter.trim() ? 'No members match' : 'No members'}</p>
      )
    ) : undefined
    const empty = !loading && !rows.length && !(isGroupColumn && memberFilter.trim()) ? (
      isGroupColumn ? (
        <div className="px-3 py-6 text-center">
          <p className="text-[12px] text-[#6e6e73]">Empty group</p>
          <button onClick={() => setMemberDialogOpen(true)} className="pointer-events-auto mt-2 text-[12px] text-[#0a84ff] transition-opacity hover:opacity-70">Add members…</button>
        </div>
      ) : (
        <div className="px-3 py-6 text-center">
          <p className="text-[12px] text-[#6e6e73]">No groups yet</p>
          <button onClick={openGroupCreate} className="pointer-events-auto mt-2 text-[12px] text-[#0a84ff] transition-opacity hover:opacity-70">New group…</button>
        </div>
      )
    ) : undefined
    return { key: String(col), rows: rows as FinderRow[], width: col === 0 ? 200 : 220, memberHeader, memberEmpty, empty }
  })

  return finderError ? (
    <ErrorState message={finderError} onRetry={() => void load()} />
  ) : (
    <div className="relative h-full min-w-0 flex-1">
      {canScrollRight && (
        <div className="pointer-events-none absolute inset-y-0 right-0 z-10 w-10 bg-[linear-gradient(to_left,rgba(10,10,12,0.85),transparent)]" />
      )}
      <FinderView
        columns={finderColumns}
        focusCol={focusCol}
        selectedIds={selectedIds}
        anchorId={anchorId}
        highlightIds={new Set(path.map((n) => n.id))}
        columnsRef={columnsRef}
        onFocusCol={setFocusCol}
        onSelect={(col, row) => choose(col, row as FinderItem)}
        onOpen={(col) => enterColumn(col)}
        onBack={goBackColumn}
        onBackspace={goUp}
        onEscape={() => { clearSelection(); setPreview(null) }}
        onSelectAll={(col) => selectAllRows(itemsIn(col))}
        onClickRow={(col, row, e) => clickItem(e, col, row as FinderItem)}
        onContextRow={(col, row) => contextItem(col, row as FinderItem)}
        onBlank={(col) => {
          const keep = Math.max(1, col)
          const owner = path[keep - 1]
          setFocusCol(col)
          setSelectedIds(new Set())
          setAnchorId(null)
          setPath((p) => p.slice(0, keep))
          setPreview(owner ? { kind: owner.kind, id: owner.id } : null)
        }}
        onBlankContext={(col) => {
          const keep = Math.max(1, col)
          const owner = path[keep - 1]
          setFocusCol(col)
          setSelectedIds(new Set())
          setAnchorId(null)
          if (owner) setPreview({ kind: owner.kind, id: owner.id })
        }}
        onMarquee={(ids, anchor) => { setFromMarquee(ids, anchor); setPreview(null) }}
        extraKeyDown={(e) => {
          const mod = IS_MAC ? e.metaKey : e.ctrlKey
          if (mod && e.key.toLowerCase() === 'n' && platformId) {
            e.preventDefault(); openGroupCreate(); return true
          }
          if (mod && (e.key === 'Backspace' || e.key === 'Delete')) {
            e.preventDefault()
            if (selectedMemberIds.size > 0) setBatchRemoveOpen(true)
            else if (selectedIds.size === 1) {
              const only = itemsIn(focusCol).find((i) => selectedIds.has(i.id))
              const group = only?.kind === 'group' ? groups.find((g) => g.id === only.id) : null
              if (group) setDeleteTarget(group)
            }
            return true
          }
          if (mod && e.key === 'ArrowUp') { e.preventDefault(); goUp(); return true }
          if (e.key.length === 1 && /\S/.test(e.key) && !e.metaKey && !e.ctrlKey && !e.altKey) {
            const items = itemsIn(focusCol)
            const now = Date.now()
            const ta = typeahead.current
            ta.buf = now - ta.at < 700 ? ta.buf + e.key : e.key
            ta.at = now
            const hit = items.find((i) => i.name.toLowerCase().startsWith(ta.buf.toLowerCase()))
            if (hit) { e.preventDefault(); choose(focusCol, hit); return true }
          }
          return false
        }}
      />
    </div>
  )
}
