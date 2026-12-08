import type { RefObject } from 'react'
import { Chevron, Icon } from '../ui'
import { cn } from '../../lib/utils'
import type { FinderColumn, FinderRow } from './types'

type Props = {
  col: number
  spec: FinderColumn
  focusCol: number
  selectedIds: Set<string>
  highlightIds?: Set<string>
  columnsRef: RefObject<HTMLDivElement | null>
  onClickRow: (col: number, row: FinderRow, e: React.MouseEvent) => void
  onContextRow: (col: number, row: FinderRow) => void
  onFocusCol: (col: number) => void
  onBlankContext: (col: number) => void
  onMarqueeStart: (col: number, x: number, y: number) => void
}

/** One Finder column: header, folders, files, blank area (click → go back one level). */
export function FinderPane({
  col, spec, focusCol, selectedIds, highlightIds, columnsRef,
  onClickRow, onContextRow, onFocusCol, onBlankContext, onMarqueeStart,
}: Props) {
  const renderRow = (row: FinderRow, index: number, list: FinderRow[]) => {
    const active = selectedIds.has(row.id) && col === focusCol
    const ancestor = !active && Boolean(highlightIds?.has(row.id))
    const prev = col === focusCol && index > 0 && selectedIds.has(list[index - 1].id)
    const next = col === focusCol && index < list.length - 1 && selectedIds.has(list[index + 1].id)
    return (
      <div
        key={`${row.kind}-${row.id}`}
        data-item-id={row.id}
        data-selected={active ? '1' : undefined}
        tabIndex={-1}
        onClick={(e) => { onClickRow(col, row, e); columnsRef.current?.focus({ preventScroll: true }) }}
        onContextMenu={() => onContextRow(col, row)}
        className={cn(
          'mx-2 flex w-[calc(100%-16px)] cursor-pointer items-center gap-2 px-2.5 text-left text-[13px]',
          'min-h-[30px] py-1 transition-colors',
          active
            ? cn('bg-[#0a84ff] text-[#fff] shadow-[inset_0_1px_0_rgba(255,255,255,0.16),inset_0_-1px_0_rgba(0,0,0,0.18)]', !prev && 'rounded-t-[8px]', !next && 'rounded-b-[8px]')
            : ancestor ? 'rounded-[8px] bg-white/[0.15] text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.12)]'
              : 'rounded-[8px] text-[#d1d1d6] hover:bg-white/[0.06]',
        )}
      >
        {row.kind === 'member' ? (
          <span className={cn('grid h-5 w-5 shrink-0 place-items-center rounded-full text-[9px]', active ? 'bg-white/25 text-[#fff]' : 'bg-white/[0.08] text-[#d1d1d6]')}>
            {row.name.slice(0, 1)}
          </span>
        ) : (
          <>
            {row.status && <span className={cn('h-1.5 w-1.5 shrink-0 rounded-full', row.status === 'disabled' ? 'bg-[#ff6961]' : active ? 'bg-[#fff]' : 'bg-[#30d158]')} />}
            <Icon name={row.kind === 'platform' ? 'platform' : 'folder'} size={13} className={cn('shrink-0', active ? 'text-[#fff]/85' : 'text-[#8e8e93]')} />
          </>
        )}
        <span className="min-w-0 flex-1 truncate">{row.name}</span>
        {row.kind === 'member' ? (
          <span className={cn('truncate text-[10px]', active ? 'text-white/70' : 'text-[#6e6e73]')}>
            @{row.username}{row.via ? ` · via ${row.via}` : ''}
          </span>
        ) : (
          <>
            {row.badge && (
              <span className="shrink-0 rounded-full bg-[#0a84ff]/15 px-1.5 py-[1px] text-[9px] font-medium text-[#64b5ff] ring-1 ring-[#0a84ff]/20">
                {row.badge}
              </span>
            )}
            <Chevron />
          </>
        )}
      </div>
    )
  }

  const folders = spec.rows.filter((r) => r.kind !== 'member')
  const files = spec.rows.filter((r) => r.kind === 'member')
  const list = [...folders, ...files]

  return (
    <div
      data-col={col}
      className={cn('h-full shrink-0 select-none overflow-y-auto border-r border-white/[0.06] py-2.5', 'max-md:w-full max-md:border-r-0')}
      style={{ width: spec.width }}
      onPointerDown={(e) => {
        if (e.button !== 0 || e.target !== e.currentTarget) return
        // A press on the vertical scrollbar (right gutter) is not a blank
        // click: it must scroll, never collapse the path.
        if (e.nativeEvent.offsetX >= e.currentTarget.clientWidth) return
        // A blank press adopts this column for the keyboard and starts a
        // potential rubber-band drag. A click is only treated as "blank click"
        // once the pointer goes up without moving — collapsing the path on
        // pointerdown destroyed the column a drag was selecting inside.
        columnsRef.current?.focus({ preventScroll: true })
        onFocusCol(col)
        onMarqueeStart(col, e.clientX, e.clientY)
      }}
      onContextMenu={(e) => {
        if (e.target !== e.currentTarget) return
        onBlankContext(col)
      }}
      role="listbox"
      aria-label={col === 0 ? 'Finder' : 'Child groups and members'}
    >
      {/* Decorative children must not swallow the pane's blank-area click:
          clicks on the empty state / headers should behave like clicking the
          column background (Finder semantics). */}
      {spec.loading ? <div className="pointer-events-none px-3 py-6 text-center text-[12px] text-[#6e6e73]">Loading…</div> : null}
      {!spec.loading && folders.map((row, i) => renderRow(row, i, list))}
      {!spec.loading && spec.memberHeader ? <div className="pointer-events-none">{spec.memberHeader}</div> : null}
      {!spec.loading && files.length === 0 && spec.memberEmpty ? <div className="pointer-events-none">{spec.memberEmpty}</div> : null}
      {!spec.loading && files.map((row, i) => renderRow(row, folders.length + i, list))}
      {!spec.loading && spec.rows.length === 0 && spec.empty ? <div className="pointer-events-none">{spec.empty}</div> : null}
    </div>
  )
}
