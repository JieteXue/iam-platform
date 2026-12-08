export type FilterRule = { field: string; operator: string; value?: unknown }
export type FilterGroup = {
  combinator?: 'and' | 'or'
  not?: boolean
  rules?: Array<FilterGroup | FilterRule>
}

export type FilterRefs = {
  groups?: { id: string; name: string; code: string }[]
  platforms?: { id: string; name: string; code: string }[]
  roles?: { id: string; name: string; code: string }[]
}

export const REF_FIELDS = new Set(['in_group', 'in_platform', 'has_role'])

export function isFilterGroup(node: unknown): node is FilterGroup {
  return !!node && typeof node === 'object' && Array.isArray((node as FilterGroup).rules)
}

export function isFilterRule(node: unknown): node is FilterRule {
  return !!node && typeof node === 'object' && typeof (node as FilterRule).field === 'string'
}

export function emptyFilter(): FilterGroup {
  return { combinator: 'and', rules: [] }
}

/**
 * True when the tree has no leaf rule at all — the shape the API rejects for a
 * platform scope (422). Mirrors the server's `filterTreeHasLeaf`: a group that
 * only contains empty groups counts as empty, a single leaf counts as a rule.
 */
export function isEmptyFilter(f: FilterGroup | null | undefined): boolean {
  if (!f || !Array.isArray(f.rules) || f.rules.length === 0) return true
  return f.rules.every((rule) => {
    const maybeGroup = rule as FilterGroup
    return Array.isArray(maybeGroup.rules) ? isEmptyFilter(maybeGroup) : false
  })
}

/** Convert the pre-0028 flat filter into an AND tree. */
export function normalizeLegacy(f: unknown): FilterGroup {
  if (!f || typeof f !== 'object') return emptyFilter()
  if (isFilterGroup(f)) return f
  const flat = f as Record<string, unknown>
  const rules: Array<FilterRule | FilterGroup> = []
  if (flat.employee_id_prefix) rules.push({ field: 'employee_id', operator: 'starts_with', value: String(flat.employee_id_prefix) })
  if (flat.employee_id_from || flat.employee_id_to) {
    rules.push({ field: 'employee_id', operator: 'between', value: [String(flat.employee_id_from ?? ''), String(flat.employee_id_to ?? '')] })
  }
  if (flat.source_group_id) rules.push({ field: 'in_group', operator: 'is', value: String(flat.source_group_id) })
  if (flat.platform_id) rules.push({ field: 'in_platform', operator: 'is', value: String(flat.platform_id) })
  if (flat.q) {
    // `q` maps to a name/username/email/id contains; expand into OR of fields.
    const q = String(flat.q)
    rules.push({
      combinator: 'or',
      rules: [
        { field: 'username', operator: 'contains', value: q },
        { field: 'display_name', operator: 'contains', value: q },
        { field: 'email', operator: 'contains', value: q },
        { field: 'employee_id', operator: 'contains', value: q },
      ],
    })
  }
  return { combinator: 'and', rules }
}

export function cloneFilter(f: FilterGroup): FilterGroup {
  return JSON.parse(JSON.stringify(f))
}
