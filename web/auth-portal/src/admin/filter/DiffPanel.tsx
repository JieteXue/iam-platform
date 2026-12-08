import { useState } from 'react'
import { Icon } from '../ui'
import { cn } from '../../lib/utils'

type Person = { id: string; display_name?: string; username: string; employee_id?: string }
type Diff = { added: Person[]; removed: Person[]; added_total: number; removed_total: number }

/** Expandable list of who a rule change would add / remove. */
export function DiffPanel({ load }: { load: () => Promise<Diff> }) {
  const [open, setOpen] = useState(false)
  const [loading, setLoading] = useState(false)
  const [data, setData] = useState<Diff | null>(null)
  const [error, setError] = useState('')

  const toggle = async () => {
    if (open) { setOpen(false); return }
    setOpen(true)
    if (data) return
    setLoading(true)
    setError('')
    try {
      setData(await load())
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the diff')
    } finally {
      setLoading(false)
    }
  }

  const row = (p: Person, sign: '+' | '−') => (
    <div key={`${sign}-${p.id}`} className="flex items-center gap-2 px-3 py-1">
      <span className={cn('w-3 shrink-0 text-center text-[11px] font-semibold', sign === '+' ? 'text-[#4ade80]' : 'text-[#ff6961]')}>{sign}</span>
      <span className="min-w-0 flex-1 truncate text-[12px] text-[#d1d1d6]">{p.display_name || p.username}</span>
      <span className="shrink-0 text-[10px] text-[#6e6e73]">@{p.username}{p.employee_id ? ` · ${p.employee_id}` : ''}</span>
    </div>
  )

  return (
    <div className="mt-1">
      <button type="button" onClick={() => void toggle()} className="inline-flex items-center gap-1 text-[11px] text-[#0a84ff] hover:opacity-80">
        <Icon name="chevron" size={10} className={cn('transition-transform', open && 'rotate-90')} />
        {open ? 'Hide change' : 'Review change'}
      </button>
      {open && (
        <div className="mt-1.5 max-h-52 overflow-y-auto rounded-[10px] bg-white/[0.03] ring-1 ring-white/[0.05]">
          {loading ? (
            <p className="px-3 py-3 text-[11px] text-[#6e6e73]">Loading…</p>
          ) : error ? (
            <p className="px-3 py-3 text-[11px] text-[#ff6961]">{error}</p>
          ) : !data ? null : (
            <>
              {data.added.length === 0 && data.removed.length === 0 && (
                <p className="px-3 py-3 text-[11px] text-[#6e6e73]">No membership change</p>
              )}
              {data.added.map((p) => row(p, '+'))}
              {data.removed.map((p) => row(p, '−'))}
              {(data.added_total > data.added.length || data.removed_total > data.removed.length) && (
                <p className="border-t border-white/[0.05] px-3 py-1.5 text-[10px] text-[#6e6e73]">
                  Showing up to 100 of +{data.added_total} / −{data.removed_total}
                </p>
              )}
            </>
          )}
        </div>
      )}
    </div>
  )
}
