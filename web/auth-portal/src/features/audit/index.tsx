import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { keepPreviousData, useInfiniteQuery } from '@tanstack/react-query'
import { api, type Platform } from '../../admin/api'
import { useListAnimation } from '../../lib/motion'
import { cn } from '../../lib/utils'
import { Card, Empty, ErrorState, Glyph, Icon, MiniButton, SearchField, Segmented, SkeletonRows, formatDateTime, relativeTime } from '../../admin/ui'
import { useDebounced } from '../../admin/hooks'
import { AUDIT_ICON, auditTitle, dayLabel, eventFields } from '../../admin/shared'

export function Audit({ platforms }: { platforms: Platform[] }) {
  const [listRef] = useListAnimation<HTMLDivElement>()
  // #/admin/audit?platform=<id> arrives from a platform's "All activity".
  const [platformFilter, setPlatformFilter] = useState<string>(() => new URLSearchParams(window.location.hash.split('?')[1] ?? '').get('platform') ?? '')
  const [q, setQ] = useState('')
  const [actor, setActor] = useState('')
  const [range, setRange] = useState<'24h' | '7d' | '30d' | 'all'>('7d')
  const [open, setOpen] = useState<number | null>(null)

  // "All activity" on a platform links to #/admin/audit?platform=<id>. The
  // console shell does not remount the Audit view when only the query changes
  // (same view name), so follow the hash ourselves instead of reading it once.
  useEffect(() => {
    const sync = () => {
      const next = new URLSearchParams(window.location.hash.split('?')[1] ?? '').get('platform') ?? ''
      setPlatformFilter((prev) => (prev === next ? prev : next))
      setOpen(null)
    }
    window.addEventListener('hashchange', sync)
    return () => window.removeEventListener('hashchange', sync)
  }, [])

  const dayMs = 24 * 60 * 60 * 1000
  const cutoff = range === 'all' ? 0 : Date.now() - (range === '24h' ? dayMs : range === '7d' ? 7 * dayMs : 30 * dayMs)
  const debouncedQ = useDebounced(q, 250)
  const debouncedActor = useDebounced(actor, 250)

  const auditQuery = useInfiniteQuery({
    queryKey: ['audit', debouncedQ, debouncedActor, platformFilter, range],
    queryFn: ({ pageParam }) => api.audit(debouncedQ, {
      actor: debouncedActor.trim() || undefined,
      platformId: platformFilter || undefined,
      limit: 100,
      offset: pageParam,
      from: cutoff ? new Date(cutoff).toISOString() : undefined,
    }),
    initialPageParam: 0,
    getNextPageParam: (last, all) => {
      const loaded = all.reduce((n, p) => n + p.items.length, 0)
      return loaded < (last.total ?? 0) ? loaded : undefined
    },
    placeholderData: keepPreviousData,
  })
  const items = auditQuery.data ? auditQuery.data.pages.flatMap((p) => p.items) : null
  const total = auditQuery.data?.pages[0]?.total ?? 0
  const more = auditQuery.isFetchingNextPage
  const auditError = auditQuery.isError
    ? (auditQuery.error instanceof Error ? auditQuery.error.message : 'The audit log could not be read')
    : ''
  const load = (offset = 0) => (offset === 0 ? auditQuery.refetch() : auditQuery.fetchNextPage())

  const shown = items ?? []

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <SearchField value={q} onChange={setQ} placeholder="Filter by action" className="w-full max-w-[220px]" />
        <SearchField value={actor} onChange={setActor} placeholder="Filter by actor" className="w-full max-w-[180px]" />
        <Segmented
          value={range}
          onChange={(v) => setRange(v as typeof range)}
          options={[['24h', '24h'], ['7d', '7d'], ['30d', '30d'], ['all', 'All']]}
        />
        <MiniButton
          icon="download"
          onClick={() => {
            const from = range === 'all' ? undefined : new Date(cutoff).toISOString()
            void api
              .exportAudit({ action: q, actor: actor.trim() || undefined, platformId: platformFilter || undefined, from })
              .then(() => toast.success('Export started'))
              .catch((err) => toast.error(err instanceof Error ? err.message : 'Could not export'))
          }}
        >
          Export
        </MiniButton>
        {platformFilter && (
          <button
            onClick={() => {
              // Drop the query too, otherwise a later hashchange replays it.
              window.history.replaceState(null, '', '#/admin/audit')
              setPlatformFilter('')
            }}
            className="inline-flex items-center gap-1.5 rounded-full bg-white/[0.08] px-2.5 py-1 text-[11px] text-[#d1d1d6] ring-1 ring-white/[0.06] transition-colors hover:bg-white/[0.12]"
            title="Clear the platform filter"
          >
            {platforms.find((p) => p.id === platformFilter)?.name ?? 'this platform'}
            <Icon name="plus" size={10} className="rotate-45 text-[#8e8e93]" />
          </button>
        )}
        <span className="ml-auto shrink-0 pr-1 text-[11px] text-[#6e6e73]">
          {items === null ? '' : `${total} event${total === 1 ? '' : 's'}`}
        </span>
      </div>
      <Card ref={listRef}>
        {auditError ? <ErrorState message={auditError} onRetry={() => void load()} /> : items === null ? <SkeletonRows rows={5} /> : shown.length === 0 ? (
          <Empty icon="list" title="No events match">Try a shorter action name or a wider time range.</Empty>
        ) : shown.map((e, i) => {
          const expanded = open === e.id
          const day = dayLabel(e.created_at)
          const newDay = i === 0 || dayLabel(shown[i - 1].created_at) !== day
          return (
          <div key={e.id} className="relative">
          {newDay && (
            <div className="sticky top-0 z-10 bg-[#111113]/85 px-4 py-1.5 text-[11px] font-medium text-[#8e8e93] backdrop-blur-xl">
              {day}
            </div>
          )}
              <button
                onClick={() => setOpen(expanded ? null : e.id)}
                className={cn(
                  'flex w-full items-start gap-3 px-4 py-3 text-left transition-colors hover:bg-white/[0.05] focus-visible:outline-none focus-visible:bg-white/[0.05]',
                  'before:absolute before:inset-x-4 before:top-0 before:h-px before:bg-white/[0.055] first:before:hidden',
                )}
              >
                <Glyph name={AUDIT_ICON(e.action)} seed={e.action} />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[13px] text-white">{auditTitle(e.action)}</div>
                  <div className="truncate text-[11px] text-[#8e8e93]">
                    {e.actor} · {e.subject_type.toLowerCase()}
                  </div>
                </div>
                <div className="flex shrink-0 flex-col items-end gap-0.5">
                  <span className="text-[11px] text-[#8e8e93]">{relativeTime(e.created_at)}</span>
                  <span className="hidden font-mono text-[10px] text-[#5d5d63] sm:inline">{formatDateTime(e.created_at)}</span>
                </div>
                <Icon name="chevron" size={12} className={cn('mt-1 shrink-0 rotate-90 text-[#5d5d63] transition-transform', expanded && 'rotate-[270deg]')} />
              </button>
              {expanded && (
                <div className="space-y-2 px-4 pb-3">
                  <div className="overflow-hidden rounded-[10px] bg-white/[0.03] ring-1 ring-white/[0.06]">
                    {eventFields(e).map(([k, v]) => (
                      <div key={k} className="flex items-start gap-3 border-t border-white/[0.05] px-3 py-1.5 first:border-t-0">
                        <span className="w-28 shrink-0 font-mono text-[10px] uppercase tracking-[0.04em] text-[#6e6e73]">{k.replace(/_/g, ' ')}</span>
                        <span className="min-w-0 flex-1 select-all break-all font-mono text-[11px] text-[#d1d1d6]">{v}</span>
                      </div>
                    ))}
                  </div>
                  <details className="group">
                    <summary className="cursor-pointer select-none text-[11px] text-[#6e6e73] transition-colors hover:text-white">
                      Raw event
                    </summary>
                    <pre className="mt-1.5 max-h-[240px] overflow-auto rounded-[10px] bg-black/40 p-3 font-mono text-[11px] leading-relaxed text-[#a1a1a6] ring-1 ring-white/[0.06]">
{JSON.stringify({ action: e.action, actor: e.actor, subject: { type: e.subject_type, id: e.subject_id }, detail: e.detail ?? {} }, null, 2)}
                    </pre>
                  </details>
                </div>
              )}
            </div>
          )
        })}
      </Card>
      {items && total > items.length && (
        <div className="flex items-center justify-between px-2 pt-1 text-[11px] text-[#6e6e73]">
          <span>{items.length} of {total} events</span>
          <MiniButton disabled={more} onClick={() => void load(items.length)}>{more ? 'Loading…' : 'Load more'}</MiniButton>
        </div>
      )}
    </div>
  )
}
