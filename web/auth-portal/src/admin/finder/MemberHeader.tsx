import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from '../../components/ui/dropdown-menu'
import { cn } from '../../lib/utils'
import { Icon } from '../ui'

export type MemberSource = 'all' | 'direct' | 'included' | 'rule'

const SOURCES: { value: MemberSource; label: string }[] = [
  { value: 'all', label: 'All members' },
  { value: 'direct', label: 'Direct only' },
  { value: 'included', label: 'Included only' },
  { value: 'rule', label: 'From rule only' },
]

/**
 * Members column header: one title row (count + a source filter menu) over a
 * single search field. It used to stack a full-width select under the input,
 * which read as two cramped boxes.
 *
 * The Finder pane wraps headers in `pointer-events-none` so blank clicks fall
 * through; the input and the menu button opt back in.
 */
export function MemberHeader({
  filter, onFilter, source, onSource, count, total,
}: {
  filter: string
  onFilter: (v: string) => void
  source: MemberSource
  onSource: (v: MemberSource) => void
  count: number
  total?: number
}) {
  const filtered = filter.trim().length > 0
  const countLabel = filtered && total ? `${count} of ${total}` : String(total ?? count)
  return (
    <div className="mx-2 mb-1 mt-2">
      <div className="flex h-6 items-center gap-2 px-1">
        <span className="text-[11px] font-medium text-[#8e8e93]">Members</span>
        <span className="ml-auto text-[11px] tabular-nums text-[#6e6e73]">{countLabel}</span>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              aria-label="Filter members by source"
              title={SOURCES.find((s) => s.value === source)?.label}
              className={cn(
                'pointer-events-auto grid h-5 w-5 shrink-0 place-items-center rounded-full transition-colors',
                source === 'all' ? 'text-[#8e8e93] hover:bg-white/[0.08] hover:text-white' : 'text-[#0a84ff] hover:bg-white/[0.08]',
              )}
            >
              <Icon name="filter" size={12} />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuRadioGroup value={source} onValueChange={(v) => onSource(v as MemberSource)}>
              {SOURCES.map((s) => (
                <DropdownMenuRadioItem key={s.value} value={s.value}>{s.label}</DropdownMenuRadioItem>
              ))}
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <input
        value={filter}
        onChange={(e) => onFilter(e.target.value)}
        placeholder="Filter members"
        aria-label="Filter members in this group"
        className="pointer-events-auto mt-1 h-7 w-full rounded-[7px] bg-white/[0.06] px-2 text-[12px] text-white outline-none ring-1 ring-white/[0.05] transition-colors placeholder:text-[#6e6e73] focus:ring-[#0a84ff]/50"
      />
      <div className="mt-1.5 h-px bg-white/[0.06]" />
    </div>
  )
}
