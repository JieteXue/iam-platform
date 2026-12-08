import type { GroupMemberFilter } from '../api'
import { stringifyDsl } from './dsl'
import { normalizeLegacy, type FilterGroup, type FilterRefs } from './types'

/** A one-line, human-readable summary of a group rule (tree or legacy). */
export function describeFilter(f: GroupMemberFilter | undefined, refs: FilterRefs = {}): string {
  if (!f) return 'No conditions'
  if (!('rules' in (f as Record<string, unknown>))) {
    const flat = f as Record<string, unknown>
    const parts: string[] = []
    if (flat.q) parts.push(`matches “${flat.q}”`)
    if (flat.employee_id_prefix) parts.push(`ID starts with ${flat.employee_id_prefix}`)
    if (flat.employee_id_from || flat.employee_id_to) parts.push(`ID ${flat.employee_id_from || '…'}–${flat.employee_id_to || '…'}`)
    if (flat.source_group_id) parts.push('member of a selected group')
    if (flat.platform_id) parts.push('already in this platform')
    return parts.length ? parts.join(' · ') : 'No conditions'
  }
  const text = stringifyDsl(normalizeLegacy(f) as FilterGroup, refs)
  return text || 'No conditions'
}
