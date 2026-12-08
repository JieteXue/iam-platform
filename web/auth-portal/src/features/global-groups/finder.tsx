import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuLabel, ContextMenuSeparator, ContextMenuTrigger } from '../../components/ui/context-menu'
import { FinderColumns as FinderView, MemberHeader, clickAction, type FinderRow } from '../../admin/finder'
import { IS_MAC } from '../../admin/shared'
import { Loading } from '../../admin/ui'
import { useGlobalGroups } from './context'

/** Finder strip of GLOBAL groups (columns + context menu). */
export function GlobalGroupsFinder() {
  const {
    mobile,
    path,
    setPath,
    focusCol,
    setFocusCol,
    setPreview,
    selectedIds,
    anchorId,
    setSelectedIds,
    setAnchorId,
    setFromMarquee,
    selectAllRows,
    selectRangeRows,
    toggleRow,
    clearSelection,
    memberFilter,
    setMemberFilter,
    memberSource,
    setMemberSource,
    memberGet,
    memberHas,
    memberLoading,
    columnsRef,
    typeahead,
    setCreating,
    setParentId,
    setSourceOpen,
    setMemberOpen,
    setEditing,
    setEditName,
    setDeleteTarget,
    previewGroup,
    previewMember,
    itemsIn,
    choose,
    enterColumn,
    goUp,
    setGroupEnabled,
    removeMember,
    goBackColumn
  } = useGlobalGroups()
  type GItem = { kind: 'group' | 'member'; id: string; name: string; username?: string; direct?: boolean; via?: string }

  const finderColumns = Array.from({ length: path.length + 1 }).map((_, col) => {
    const rows = itemsIn(col)
    const parentId = path[col - 1]
    const loading = Boolean(parentId && memberLoading.current.has(parentId) && !memberHas(parentId))
    const memberHeader = parentId ? (
      <MemberHeader
        filter={memberFilter}
        onFilter={setMemberFilter}
        source={memberSource}
        onSource={setMemberSource}
        count={(memberGet(parentId) ?? []).length}
      />
    ) : undefined
    const isEmptyGroup = Boolean(parentId) && !loading && !rows.length && !memberFilter.trim()
    const memberEmpty = parentId && !isEmptyGroup ? (
      loading ? <Loading /> : (
        <p className="px-3 py-4 text-center text-[12px] text-[#6e6e73]">{memberFilter.trim() ? 'No members match' : 'No members'}</p>
      )
    ) : undefined
    const empty = col === 0 && !rows.length ? (
      <div className="px-3 py-6 text-center">
        <p className="text-[12px] text-[#6e6e73]">No global groups</p>
        <button onClick={() => setCreating(true)} className="pointer-events-auto mt-2 text-[12px] text-[#0a84ff]">New group…</button>
      </div>
    ) : undefined
    return { key: String(col), rows: rows as FinderRow[], width: col === 0 ? 200 : 220, memberHeader, memberEmpty, empty }
  })

  const columnsView = (
    <FinderView
      columns={finderColumns}
      focusCol={focusCol}
      selectedIds={selectedIds}
      anchorId={anchorId}
      highlightIds={new Set(path)}
      columnsRef={columnsRef}
      onFocusCol={setFocusCol}
      onSelect={(col, row) => choose(col, row as GItem)}
      onOpen={(col) => enterColumn(col)}
      onBack={goBackColumn}
      onBackspace={goUp}
      /* Backspace = Finder "Back": pop the deepest column at the end of the trail. */
      onEscape={() => { clearSelection(); setPreview(null) }}
      onSelectAll={(col) => selectAllRows(itemsIn(col))}
      onClickRow={(col, row, e) => {
        const item = row as GItem
        switch (clickAction(e, item.kind === 'member', mobile)) {
          case 'range': {
            if (selectRangeRows(finderColumns[col]?.rows ?? [], item.id)) {
              setFocusCol(col)
              setPreview({ kind: item.kind === 'member' ? 'member' : 'group', id: item.id })
            } else {
              choose(col, item)
            }
            return
          }
          case 'toggle':
            toggleRow(item.id, true)
            setFocusCol(col)
            return
          default:
            choose(col, item)
        }
      }}
      onContextRow={(col, row) => {
        if (!selectedIds.has(row.id)) choose(col, row as GItem)
        else { setFocusCol(col); setPreview({ kind: row.kind === 'member' ? 'member' : 'group', id: row.id }) }
      }}
      onBlank={(col) => {
        setFocusCol(col)
        setSelectedIds(new Set())
        setAnchorId(null)
        setPath((p) => p.slice(0, col))
        const parentId = path[col - 1]
        setPreview(parentId ? { kind: 'group', id: parentId } : null)
      }}
      onBlankContext={(col) => {
        setFocusCol(col)
        setSelectedIds(new Set())
        setAnchorId(null)
        const parentId = path[col - 1]
        if (parentId) setPreview({ kind: 'group', id: parentId })
      }}
      onMarquee={(ids, anchor) => setFromMarquee(ids, anchor)}
      extraKeyDown={(e) => {
        const mod = IS_MAC ? e.metaKey : e.ctrlKey
        if (mod && e.key === 'ArrowUp') { e.preventDefault(); goUp(); return true }
        if (mod && (e.key === 'Backspace' || e.key === 'Delete')) {
          e.preventDefault()
          if (previewGroup) setDeleteTarget(previewGroup)
          return true
        }
        if (mod && e.key.toLowerCase() === 'n') {
          e.preventDefault()
          setParentId(previewGroup?.id ?? path[path.length - 1] ?? '')
          setCreating(true)
          return true
        }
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
  )

  return (
  <ContextMenu>
    <ContextMenuTrigger asChild><div className="h-full min-w-0">{columnsView}</div></ContextMenuTrigger>
    <ContextMenuContent>
      {previewMember && (
        <>
          <ContextMenuLabel>{previewMember.display_name}</ContextMenuLabel>
          {previewMember.direct !== false && (
            <ContextMenuItem destructive onSelect={() => void removeMember(previewMember)}>Remove from group…</ContextMenuItem>
          )}
        </>
      )}
      {previewGroup && (
        <>
          <ContextMenuLabel>{previewGroup.name}</ContextMenuLabel>
          <ContextMenuItem onSelect={() => setMemberOpen(true)}>Add people…</ContextMenuItem>
          <ContextMenuItem onSelect={() => setSourceOpen(true)}>Include group…</ContextMenuItem>
          <ContextMenuItem onSelect={() => { setEditing(previewGroup); setEditName(previewGroup.name) }}>Rename group…</ContextMenuItem>
          {previewGroup.status === 'disabled'
            ? <ContextMenuItem onSelect={() => void setGroupEnabled(previewGroup, true)}>Enable group</ContextMenuItem>
            : <ContextMenuItem onSelect={() => void setGroupEnabled(previewGroup, false)}>Disable group</ContextMenuItem>}
          <ContextMenuSeparator />
          <ContextMenuItem onSelect={() => { setParentId(previewGroup.id); setCreating(true) }}>New child group…</ContextMenuItem>
          <ContextMenuItem destructive onSelect={() => setDeleteTarget(previewGroup)}>Delete group…</ContextMenuItem>
        </>
      )}
      {!previewMember && !previewGroup && (
        <>
          <ContextMenuItem onSelect={() => setCreating(true)}>New group…</ContextMenuItem>
        </>
      )}
      <ContextMenuSeparator />
      <ContextMenuItem onSelect={() => {
        const all = itemsIn(focusCol)
        setSelectedIds(new Set(all.map((i) => i.id)))
        setAnchorId(all[0]?.id ?? null)
      }}>
        Select All
        <span className="ml-auto font-mono text-[10px] text-[#6e6e73]">{IS_MAC ? '⌘A' : 'Ctrl+A'}</span>
      </ContextMenuItem>
      <ContextMenuItem onSelect={() => { setParentId(previewGroup?.id ?? path[path.length - 1] ?? ''); setCreating(true) }}>
        New group…
        <span className="ml-auto font-mono text-[10px] text-[#6e6e73]">{IS_MAC ? '⌘N' : 'Ctrl+N'}</span>
      </ContextMenuItem>
    </ContextMenuContent>
  </ContextMenu>
  )
}
