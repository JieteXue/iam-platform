import type { AuditEntry, PlatformOIDC, PlatformSummary } from '../../../admin/api'
import { AUDIT_ICON, auditTitle } from '../../../admin/shared'
import { Card, Empty, Glyph, MiniButton, PillButton, Row, Section, SkeletonRows, Stats, Status, relativeTime } from '../../../admin/ui'

const go = (hash: string) => {
  window.location.hash = hash
}

/** Overview tab: numbers, platform identity and the last few events. */
export function TabOverview({ platformId, summary, bindingCount, activity, oidc, globalAdmin, onRename }: {
  platformId: string
  summary: PlatformSummary
  bindingCount: number
  activity: AuditEntry[] | null
  oidc: PlatformOIDC | null
  globalAdmin?: boolean
  onRename: (name: string) => void
}) {
  return (
        <>
          <Stats
            items={[
              { label: 'Roles', value: summary.roles.length },
              { label: 'Permissions', value: summary.permissions.length },
              { label: 'Bindings', value: bindingCount },
            ]}
          />
          <Section title="Details">
            <Card>
              <Row>
                <div className="min-w-0 flex-1"><div className="text-[13px]">Platform name</div></div>
                <span className="truncate text-[13px] text-[#d1d1d6]">{summary.platform.name}</span>
                {globalAdmin && (
                  <MiniButton
                    icon="copy"
                    onClick={() => onRename(summary.platform.name)}
                  >
                    Rename
                  </MiniButton>
                )}
              </Row>
              <Row>
                <div className="min-w-0 flex-1"><div className="text-[13px]">Platform code</div></div>
                <span className="font-mono text-[12px] text-[#8e8e93]">{summary.platform.code}</span>
              </Row>
              <Row>
                <div className="min-w-0 flex-1"><div className="text-[13px]">Status</div></div>
                <Status status={summary.platform.status ?? 'active'} />
              </Row>
              <Row>
                <div className="shrink-0"><div className="text-[13px]">Issuer</div></div>
                <span className="min-w-0 flex-1 truncate text-right font-mono text-[11px] text-[#8e8e93]" title={oidc?.issuer ?? undefined}>{oidc?.issuer ?? '—'}</span>
              </Row>
              <Row>
                <div className="min-w-0 flex-1"><div className="text-[13px]">OIDC client</div></div>
                <span className="font-mono text-[11px] text-[#8e8e93]">{oidc?.client_id ?? `${summary.platform.code}-web`}</span>
              </Row>
            </Card>
          </Section>
          <Section title="Recent activity" action={<PillButton onClick={() => go(`#/admin/audit?platform=${platformId}`)}>All activity</PillButton>}>
            <Card>
              {activity === null ? <SkeletonRows rows={3} /> : activity.length === 0 ? (
                <Empty icon="list" title="No activity yet">Changes inside this platform show up here.</Empty>
              ) : activity.map((e) => (
                <Row key={e.id}>
                  <Glyph name={AUDIT_ICON(e.action)} seed={e.action} />
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[13px]">{auditTitle(e.action)}</div>
                    <div className="truncate text-[11px] text-[#8e8e93]">{e.actor}</div>
                  </div>
                  <span className="shrink-0 text-[11px] text-[#8e8e93]">{relativeTime(e.created_at)}</span>
                </Row>
              ))}
            </Card>
          </Section>
        </>
  )
}
