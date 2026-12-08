import type { AuditEntry } from './api'
import { formatDate } from './ui'

export const IS_MAC = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform)

export const personName = (p: { display_name?: string; username?: string }) => (p.display_name || '').trim() || p.username || ''

export type FinderNode = { kind: 'platform' | 'group'; id: string }
export type FinderItem = { kind: 'platform' | 'group' | 'member'; id: string; name: string; status?: string; username?: string; depth?: number; direct?: boolean; via?: string }
export type Preview = { kind: 'platform' | 'group' | 'member'; id: string } | null

export const AUDIT_ICON = (action: string) => {
  const a = action.toUpperCase()
  if (a.includes('TOKEN')) return 'key'
  if (a.includes('REQUEST')) return 'plus'
  if (a.includes('PLATFORM')) return 'platform'
  if (a.includes('GROUP')) return 'folder'
  if (a.includes('USER') || a.includes('MEMBER')) return 'users'
  if (a.includes('ROLE') || a.includes('PERMISSION') || a.includes('BINDING')) return 'grid'
  return 'list'
}

/** Flattens an audit event into readable key/value rows for the expanded view. */
export const eventFields = (e: AuditEntry): [string, string][] => {
  const rows: [string, string][] = [['actor', e.actor], ['subject', `${e.subject_type.toLowerCase()}${e.subject_id ? ` · ${e.subject_id}` : ''}`]]
  const d = e.detail ?? {}
  for (const [k, v] of Object.entries(d)) {
    if (v === null || v === undefined || v === '') continue
    rows.push([k, typeof v === 'object' ? JSON.stringify(v) : String(v)])
  }
  return rows
}

/** "Today" / "Yesterday" / "Nov 28, 2026" — the day separators in the timeline. */
export const dayLabel = (iso: string) => {
  const d = new Date(iso)
  const today = new Date()
  const startOf = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const diff = Math.round((startOf(today) - startOf(d)) / 86400000)
  if (diff === 0) return 'Today'
  if (diff === 1) return 'Yesterday'
  return formatDate(iso)
}

export const auditTitle = (action: string) => {
  const words = action.toLowerCase().replace(/_/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

export function memberSourceMatches(m: { direct?: boolean; sources?: { name: string; mode: string }[] }, source: string): boolean {
  const direct = m.direct !== false
  const included = !direct && (m.sources?.length ?? 0) > 0
  const rule = !direct && (m.sources?.length ?? 0) === 0
  return source === 'all' || (source === 'direct' && direct) || (source === 'included' && included) || (source === 'rule' && rule)
}
