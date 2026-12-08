import { useEffect, useState } from 'react'
import { getJSON } from './api'

type Component = { status: string; latency_ms?: number; pending?: number; failed?: number }
type Status = { status: string; checked_at: string; components: Record<string, Component> }

const LABELS: Record<string, string> = {
  database: 'Database', keycloak: 'Identity (Keycloak)', cache: 'Authorization cache', outbox: 'Event outbox',
  calendar: 'Calendar', rcams: 'RCAMS',
}

function tone(status: string) {
  if (status === 'ok') return { dot: 'bg-[#30d158]', text: 'text-[#4ade80]' }
  if (status === 'disabled') return { dot: 'bg-[#8e8e93]', text: 'text-[#8e8e93]' }
  if (status === 'degraded') return { dot: 'bg-[#ff9f0a]', text: 'text-[#ffb340]' }
  return { dot: 'bg-[#ff453a]', text: 'text-[#ff6961]' }
}

export function StatusView() {
  const [data, setData] = useState<Status | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    const load = async () => {
      try {
        const s = await getJSON<Status>('/public/status')
        if (alive) { setData(s); setError('') }
      } catch (err) {
        if (alive) setError(err instanceof Error ? err.message : 'Status unavailable')
      }
    }
    void load()
    const t = window.setInterval(load, 30_000)
    return () => { alive = false; window.clearInterval(t) }
  }, [])

  const overall = data?.status ?? 'unknown'
  const t = tone(overall)

  return (
    <div className="min-h-screen bg-[#050506] px-5 py-16 text-white">
      <div className="mx-auto w-full max-w-[560px]">
        <a href="#/login" className="text-[12px] text-[#0a84ff] hover:opacity-80">← IAM</a>
        <div className="glass glass-card mt-3 overflow-hidden">
          <div className="flex items-center gap-3 px-5 py-4">
            <span className={`h-2.5 w-2.5 rounded-full ${t.dot} shadow-[0_0_10px_currentColor] ${t.text}`} />
            <div className="min-w-0 flex-1">
              <h1 className="text-[17px] font-semibold tracking-[-0.01em]">System status</h1>
              <div className="text-[11px] text-[#8e8e93]">
                {error ? error : data ? `Checked ${new Date(data.checked_at).toLocaleString()}` : 'Checking…'}
              </div>
            </div>
            <span className={`rounded-full bg-white/[0.06] px-2.5 py-[2px] text-[11px] uppercase tracking-wide ${t.text}`}>{overall}</span>
          </div>
          <div>
            {data && Object.entries(data.components).map(([key, c]) => {
              const ct = tone(c.status)
              return (
                <div key={key} className="flex items-center gap-3 border-t border-white/[0.06] px-5 py-3">
                  <span className={`h-2 w-2 rounded-full ${ct.dot}`} />
                  <span className="min-w-0 flex-1 text-[13px] text-[#d1d1d6]">{LABELS[key] ?? key}</span>
                  {c.latency_ms !== undefined && <span className="text-[11px] tabular-nums text-[#6e6e73]">{c.latency_ms}ms</span>}
                  {c.pending !== undefined && <span className="text-[11px] text-[#6e6e73]">{c.pending} pending</span>}
                  {c.failed !== undefined && c.failed > 0 && <span className="text-[11px] text-[#ff6961]">{c.failed} failed</span>}
                  <span className={`w-16 text-right text-[11px] capitalize ${ct.text}`}>{c.status}</span>
                </div>
              )
            })}
          </div>
        </div>
        <p className="mt-4 px-1 text-[11px] leading-relaxed text-[#6e6e73]">
          Public health summary for IAM dependencies. Machine-readable at <a className="text-[#0a84ff]" href="/api/v1/public/status">/api/v1/public/status</a>.
        </p>
      </div>
    </div>
  )
}
