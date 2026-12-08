import { useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { api, type AuditEntry } from '../../../admin/api'
import { Card, Empty, ErrorState, Glyph, MiniButton, SearchField, Segmented, SkeletonRows, formatDateTime, relativeTime } from '../../../admin/ui'
import { useDebounced } from '../../../admin/hooks'
import { AUDIT_ICON, auditTitle } from '../../../admin/shared'

const PAGE = 50
const DAY = 24 * 60 * 60 * 1000
const RANGES: Record<string, number> = { '24h': DAY, '7d': 7 * DAY, '30d': 30 * DAY, all: 0 }

/** Two key/value pairs from the event detail, truncated for the table cell. */
const summarise = (e: AuditEntry) => {
  const parts: string[] = []
  for (const [k, v] of Object.entries(e.detail ?? {})) {
    if (v === null || v === undefined || v === '') continue
    if (k === 'platform_id') continue
    parts.push(`${k.replace(/_/g, ' ')}: ${typeof v === 'object' ? JSON.stringify(v) : String(v)}`)
    if (parts.length === 2) break
  }
  return parts.join(' · ') || '—'
}

export function PlatformAudit({ platformId }: { platformId: string }) {
  const [q, setQ] = useState('')
  const [action, setAction] = useState('')
  const [range, setRange] = useState<'24h' | '7d' | '30d' | 'all'>('7d')
  const [offset, setOffset] = useState(0)

  const debouncedQ = useDebounced(q, 250)
  const cutoff = RANGES[range] ? Date.now() - RANGES[range] : 0

  const auditQuery = useQuery({
    queryKey: ['platform-audit-feed', platformId, debouncedQ, action, range, offset],
    queryFn: () => api.platformAudit(platformId, {
      limit: PAGE,
      offset,
      action: action || undefined,
      q: debouncedQ.trim() || undefined,
      from: cutoff ? new Date(cutoff).toISOString() : undefined,
    }),
    placeholderData: keepPreviousData,
  })

  const items = auditQuery.data?.items ?? null
  const total = auditQuery.data?.total ?? 0
  const error = auditQuery.isError
    ? (auditQuery.error instanceof Error ? auditQuery.error.message : 'The audit log could not be read')
    : ''

  // Action choices come from what we have loaded so far, so the filter never invents values.
  const actions = Array.from(new Set((items ?? []).map((e) => e.action))).sort()

  const reset = (fn: () => void) => { setOffset(0); fn() }

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <SearchField
          value={q}
          onChange={(v) => reset(() => setQ(v))}
          placeholder="Search action or detail"
          className="w-full max-w-[220px]"
        />
        <select
          value={action}
          onChange={(e) => reset(() => setAction(e.target.value))}
          aria-label="Filter by action"
          className="h-8 rounded-full bg-white/[0.06] px-3 text-[12px] text-[#d1d1d6] outline-none ring-1 ring-white/[0.07] transition-colors hover:bg-white/[0.09] focus:ring-[#0a84ff]/50"
        >
          <option value="">All actions</option>
          {actions.map((a) => (
            <option key={a} value={a}>{auditTitle(a)}</option>
          ))}
        </select>
        <Segmented
          value={range}
          onChange={(v) => reset(() => setRange(v as typeof range))}
          options={[['24h', '24h'], ['7d', '7d'], ['30d', '30d'], ['all', 'All']]}
        />
        <span className="ml-auto shrink-0 pr-1 text-[11px] tabular-nums text-[#6e6e73]">
          {items === null ? '' : `${total} event${total === 1 ? '' : 's'}`}
        </span>
      </div>

      <Card>
        <div className="hidden items-center gap-3 px-4 py-2 text-[10px] font-medium uppercase tracking-[0.06em] text-[#6e6e73] sm:grid sm:grid-cols-[110px_150px_minmax(0,190px)_minmax(0,1fr)_96px]">
          <span>Time</span>
          <span>Actor</span>
          <span>Action</span>
          <span>Detail</span>
          <span>Subject</span>
        </div>
        {error ? <ErrorState message={error} onRetry={() => void auditQuery.refetch()} /> : items === null ? (
          <SkeletonRows rows={6} />
        ) : items.length === 0 ? (
          <Empty icon="list" title="No events match">Try a wider time range or clear the filters.</Empty>
        ) : items.map((e) => (
          <div
            key={e.id}
            className="relative flex flex-col gap-1 px-4 py-2.5 before:absolute before:inset-x-4 before:top-0 before:h-px before:bg-white/[0.055] first:before:hidden hover:bg-white/[0.03] sm:grid sm:grid-cols-[110px_150px_minmax(0,190px)_minmax(0,1fr)_96px] sm:items-center sm:gap-3"
          >
            <span className="shrink-0 text-[11px] tabular-nums text-[#8e8e93]" title={formatDateTime(e.created_at)}>
              {relativeTime(e.created_at)}
            </span>
            <span className="min-w-0 truncate text-[12px] text-[#d1d1d6]">{e.actor}</span>
            <span className="flex min-w-0 items-center gap-2" title={e.action}>
              <Glyph name={AUDIT_ICON(e.action)} seed={e.action} />
              <span className="truncate text-[12px] text-white">{auditTitle(e.action)}</span>
            </span>
            <span className="min-w-0 truncate text-[11px] text-[#8e8e93]" title={summarise(e)}>{summarise(e)}</span>
            <span className="min-w-0 truncate font-mono text-[10px] uppercase tracking-[0.04em] text-[#6e6e73]">
              {e.subject_type.toLowerCase()}
            </span>
          </div>
        ))}
      </Card>

      {items && total > 0 && (
        <div className="flex items-center justify-between px-2 pt-1 text-[11px] tabular-nums text-[#6e6e73]">
          <span>{`${offset + 1}–${Math.min(offset + items.length, total)} of ${total}`}</span>
          <div className="flex items-center gap-1.5">
            <MiniButton disabled={offset === 0 || auditQuery.isFetching} onClick={() => setOffset(Math.max(0, offset - PAGE))}>
              Previous
            </MiniButton>
            <MiniButton disabled={offset + items.length >= total || auditQuery.isFetching} onClick={() => setOffset(offset + PAGE)}>
              Next
            </MiniButton>
          </div>
        </div>
      )}
    </div>
  )
}
