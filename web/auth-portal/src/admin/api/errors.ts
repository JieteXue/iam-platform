/**
 * Human messages for the two failures a smart-group rule can produce now that
 * the API validates rules per platform:
 *
 *  403 — a rule references a group (or platform) the caller cannot see.
 *  422 — the rule is empty or otherwise invalid for this scope.
 *
 * Anything else keeps the server's message so unrelated failures stay useful.
 */
export function ruleErrorKind(err: unknown): 'forbidden' | 'invalid' | 'other' {
  const status = (err as { status?: number } | null)?.status
  if (status === 403) return 'forbidden'
  if (status === 422) return 'invalid'
  return 'other'
}

export function ruleErrorMessage(err: unknown, fallback: string): string {
  switch (ruleErrorKind(err)) {
    case 'forbidden':
      return 'This rule points at a group you cannot see. Pick a group you have access to, or ask its owner to make it public.'
    case 'invalid':
      return 'This rule is not valid for this platform. Add at least one condition and only reference groups you can see.'
    default:
      return err instanceof Error && err.message ? err.message : fallback
  }
}
