import { useState } from 'react'
import { Icon } from '../ui'
import { cn } from '../../lib/utils'

type Person = { id: string; display_name?: string; username: string; email?: string; employee_id?: string }

type Props = {
  count: number | null
  load: () => Promise<{ items: Person[]; total: number }>
}

/** Expandable list of the people a smart-group rule currently matches. */
export function MatchesPanel({ count, load }: Props) {
  const [open, setOpen] = useState(false)
  const [loading, setLoading] = useState(false)
  const [people, setPeople] = useState<Person[] | null>(null)
  const [error, setError] = useState('')

  const toggle = async () => {
    if (open) { setOpen(false); return }
    setOpen(true)
    if (people) return
    setLoading(true)
    setError('')
    try {
      const page = await load()
      setPeople(page.items)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load matches')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="mt-2">
      <button
        type="button"
        onClick={() => void toggle()}
        className="inline-flex items-center gap-1 text-[11px] text-[#0a84ff] hover:opacity-80"
      >
        <Icon name="chevron" size={10} className={cn('transition-transform', open && 'rotate-90')} />
        {open ? 'Hide matches' : `View matches${count !== null ? ` (${count})` : ''}`}
      </button>
      {open && (
        <div className="mt-1.5 max-h-48 overflow-y-auto rounded-[10px] bg-white/[0.03] ring-1 ring-white/[0.05]">
          {loading ? (
            <p className="px-3 py-3 text-[11px] text-[#6e6e73]">Loading…</p>
          ) : error ? (
            <p className="px-3 py-3 text-[11px] text-[#ff6961]">{error}</p>
          ) : !people || people.length === 0 ? (
            <p className="px-3 py-3 text-[11px] text-[#6e6e73]">No matches</p>
          ) : (
            people.map((p) => (
              <div key={p.id} className="flex items-center gap-2 border-t border-white/[0.05] px-3 py-1.5 first:border-t-0">
                <span className="grid h-5 w-5 shrink-0 place-items-center rounded-full bg-white/[0.08] text-[9px] text-[#d1d1d6]">
                  {(p.display_name || p.username).slice(0, 1)}
                </span>
                <span className="min-w-0 flex-1 truncate text-[12px] text-[#d1d1d6]">{p.display_name || p.username}</span>
                <span className="shrink-0 text-[10px] text-[#6e6e73]">@{p.username}{p.employee_id ? ` · ${p.employee_id}` : ''}</span>
              </div>
            ))
          )}
          {people && count !== null && count > people.length && (
            <p className="border-t border-white/[0.05] px-3 py-1.5 text-[10px] text-[#6e6e73]">Showing {people.length} of {count}</p>
          )}
        </div>
      )}
    </div>
  )
}
