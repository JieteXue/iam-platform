import { FilterBuilder } from './lazy'
import { MatchesPanel } from './MatchesPanel'
import { emptyFilter, isEmptyFilter, type FilterGroup } from './types'
import { cn } from '../../lib/utils'

type RefList = { id: string; name: string; code: string }

export function MemberModePicker({ mode, onMode, filter, onFilter, refs, preview, platformId, matchesLoad }: {
  mode: 'static' | 'live' | 'snapshot'
  onMode: (m: 'static' | 'live' | 'snapshot') => void
  filter: FilterGroup
  onFilter: (q: FilterGroup) => void
  refs: { groups?: RefList[]; platforms?: RefList[]; roles?: RefList[] }
  preview: { count: number | null; names: string[] }
  platformId?: string
  matchesLoad?: () => Promise<{ items: { id: string; display_name?: string; username: string; email?: string; employee_id?: string }[]; total: number }>
}) {
  const modes: Array<['static' | 'live' | 'snapshot', string]> = [['static', 'Static'], ['live', 'Live rule'], ['snapshot', 'Snapshot']]
  const desc = mode === 'static'
    ? 'No rule — add members manually or later.'
    : mode === 'live'
      ? 'Members are matched live; people who register later join automatically.'
      : 'Copy everyone who matches right now; no automatic future joins.'
  const empty = mode !== 'static' && isEmptyFilter(filter)
  return (
    <div className="rounded-[10px] bg-white/[0.03] p-2.5 ring-1 ring-white/[0.05]">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-[12px]">Membership</span>
        <div className="flex items-center gap-2">
          {mode !== 'static' && !isEmptyFilter(filter) && (
            <button type="button" onClick={() => onFilter(emptyFilter())} className="text-[11px] text-[#6e6e73] hover:text-[#d1d1d6]">
              Clear
            </button>
          )}
          <div className="inline-flex rounded-full bg-white/[0.06] p-0.5">
            {modes.map(([m, label]) => (
              <button
                key={m}
                type="button"
                onClick={() => onMode(m)}
                className={cn('rounded-full px-2.5 py-1 text-[11px] transition-colors', mode === m ? 'bg-white/[0.16] text-white' : 'text-[#8e8e93]')}
              >
                {label}
              </button>
            ))}
          </div>
        </div>
      </div>
      <p className="mt-1 text-[10.5px] leading-relaxed text-[#6e6e73]">{desc}</p>
      {mode !== 'static' && (
        <div className="mt-2">
          <FilterBuilder value={filter} onChange={onFilter} refs={refs} preview={preview} platformId={platformId} />
          {empty && <p className="mt-1 text-[11px] text-[#ffb340]">Add at least one rule to create this group.</p>}
          {matchesLoad && !empty && <MatchesPanel count={preview.count} load={matchesLoad} />}
        </div>
      )}
    </div>
  )
}
