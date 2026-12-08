import { getJSON, authorizedFetch } from './client'
import type {
  AuditEntry,
  Page,
} from './types'

/** audit endpoints — merged into `api` by index.ts. */
export const auditApi = {
  exportAudit: async (opts: { action?: string; actor?: string; platformId?: string; from?: string; to?: string } = {}) => {
    const params = new URLSearchParams()
    if (opts.action) params.set('action', opts.action)
    if (opts.actor) params.set('actor', opts.actor)
    if (opts.platformId) params.set('platform_id', opts.platformId)
    if (opts.from) params.set('from', opts.from)
    if (opts.to) params.set('to', opts.to)
    const res = await authorizedFetch(`/api/v1/audit-logs/export?${params.toString()}`)
    if (!res.ok) throw new Error(`Export failed (${res.status})`)
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `iam-audit-logs-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, '')}.csv`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  },

  audit: (q = '', opts: { actor?: string; platformId?: string; limit?: number; offset?: number; from?: string } = {}) => {
    const params = new URLSearchParams({ action: q, limit: String(opts.limit ?? 100) })
    if (opts.offset) params.set('offset', String(opts.offset))
    if (opts.actor) params.set('actor', opts.actor)
    if (opts.platformId) params.set('platform_id', opts.platformId)
    if (opts.from) params.set('from', opts.from)
    return getJSON<Page<AuditEntry>>(`/audit-logs?${params.toString()}`)
  },

  /** Platform-scoped audit feed; the platform is fixed by the path, filters match /audit-logs. */

  platformAudit: (platformId: string, params: { action?: string; actor?: string; q?: string; from?: string; to?: string; limit?: number; offset?: number } = {}) => {
    const p = new URLSearchParams({ limit: String(params.limit ?? 50) })
    if (params.offset) p.set('offset', String(params.offset))
    if (params.action) p.set('action', params.action)
    if (params.actor) p.set('actor', params.actor)
    if (params.q) p.set('q', params.q)
    if (params.from) p.set('from', params.from)
    if (params.to) p.set('to', params.to)
    return getJSON<Page<AuditEntry>>(`/platform-admin/${platformId}/audit?${p.toString()}`)
  },
}
