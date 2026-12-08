import { PlatformAudit } from './platform-audit'

/** Audit tab: the platform-scoped event feed. */
export function TabAudit({ platformId }: { platformId: string }) {
  return <PlatformAudit platformId={platformId} />
}
