import { useQuery } from '@tanstack/react-query'
import { getJSON } from '../../api'
import { api, type AuditEntry, type Platform } from '../api'
import { AUDIT_ICON, auditTitle } from '../shared'
import { Card, Chevron, Empty, Glyph, GroupHeader, PillButton, Row, Section, SkeletonRows, Stats, relativeTime } from '../ui'
import { go } from './routes'

export function Overview({ globalAdmin, platforms }: { globalAdmin: boolean; platforms: Platform[] }) {
  const appsQuery = useQuery({ queryKey: ['overview-apps'], queryFn: () => getJSON<{ total: number }>('/me/applications') })
  const sessionsQuery = useQuery({ queryKey: ['overview-sessions'], queryFn: () => getJSON<{ total: number }>('/me/sessions') })
  const mineQuery = useQuery({ queryKey: ['overview-activity'], queryFn: () => getJSON<{ items: AuditEntry[] }>('/me/activity') })
  const statsQuery = useQuery({
    queryKey: ['overview-admin-stats'],
    enabled: globalAdmin,
    queryFn: async () => {
      const [all, pending] = await Promise.all([api.users('', ''), api.users('', 'pending')])
      return { total: all.total, pending: pending.total }
    },
  })
  const eventsQuery = useQuery({ queryKey: ['overview-events'], enabled: globalAdmin, queryFn: () => api.audit('') })
  const users = statsQuery.data ?? null
  const events = eventsQuery.data ? eventsQuery.data.items.slice(0, 6) : null
  const apps = appsQuery.data?.total ?? null
  const sessions = sessionsQuery.data?.total ?? null
  const mine = mineQuery.data ? (mineQuery.data.items ?? []).slice(0, 5) : null

  return (
    <div className="space-y-6">
      <Stats
        items={
          globalAdmin
            ? [
                { label: 'Users', value: users?.total ?? '—', hint: users ? `${users.pending} pending` : '' },
                { label: 'Platforms', value: platforms.length },
                { label: 'Pending', value: users?.pending ?? '—', hint: 'need approval' },
              ]
            : [
                { label: 'Platforms', value: platforms.length },
                { label: 'Apps', value: apps ?? '—', hint: 'signed in' },
                { label: 'Sessions', value: sessions ?? '—', hint: 'active' },
              ]
        }
      />

      {platforms.length === 0 && (
        <Section
          title="Get started"
          action={<PillButton primary onClick={() => go('#/admin/requests')}>Request a platform</PillButton>}
          hint="Approved by a global administrator; you become its primary administrator."
        >
          <Card>
            <Row onClick={() => go('#/admin/requests')}>
              <Glyph name="inbox" seed="requests" />
              <div className="min-w-0 flex-1">
                <div className="text-[14px]">Ask for a new platform</div>
                <div className="text-[11px] text-[#8e8e93]">Or ask to administer an existing one.</div>
              </div>
              <Chevron />
            </Row>
          </Card>
        </Section>
      )}

      <section>
        <GroupHeader action={<PillButton onClick={() => go('#/admin/platforms')}>Show all</PillButton>}>
          Platforms
        </GroupHeader>
        <Card>
          {platforms.length === 0 ? <Empty icon="platform" title="No platforms">Nothing to administer yet.</Empty> : platforms.slice(0, 5).map((p) => (
            <Row key={p.id} onClick={() => go(`#/admin/platforms/${p.id}`)}>
              <Glyph name="platform" seed={p.code} />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[14px]">{p.name}</div>
                <div className="font-mono text-[11px] text-[#8e8e93]">{p.code}</div>
              </div>
              <Chevron />
            </Row>
          ))}
        </Card>
      </section>

      {!globalAdmin && platforms.length === 0 && (
        <Section
          title="Get started"
          action={<PillButton primary onClick={() => go('#/admin/requests')}>Request a platform</PillButton>}
          hint="Approved by a global administrator; you become its primary administrator."
        >
          <Card>
            <Row onClick={() => go('#/admin/requests')}>
              <Glyph name="inbox" seed="requests" />
              <div className="min-w-0 flex-1">
                <div className="text-[14px]">Ask for a new platform</div>
                <div className="text-[11px] text-[#8e8e93]">Or ask to administer an existing one.</div>
              </div>
              <Chevron />
            </Row>
          </Card>
        </Section>
      )}

      <Section
        title="My activity"
        action={<PillButton onClick={() => go('#/admin/sessions')}>Sessions</PillButton>}
      >
        <Card>
          {mine === null ? <SkeletonRows rows={3} /> : mine.length === 0 ? (
            <Empty icon="list" title="Nothing yet">Sign-ins and profile changes show up here.</Empty>
          ) : mine.map((e) => (
            <Row key={e.id}>
              <Glyph name={AUDIT_ICON(e.action)} seed={e.action} />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[13px]">{auditTitle(e.action)}</div>
                <div className="truncate text-[11px] text-[#8e8e93]">{e.subject_type.toLowerCase()}</div>
              </div>
              <span className="shrink-0 text-[11px] text-[#8e8e93]">{relativeTime(e.created_at)}</span>
            </Row>
          ))}
        </Card>
      </Section>

      {globalAdmin && (
        <section>
          <GroupHeader action={<PillButton onClick={() => go('#/admin/audit')}>Show all</PillButton>}>
            Recent activity
          </GroupHeader>
          <Card>
            {events === null ? <SkeletonRows rows={4} /> : events.length === 0 ? <Empty icon="list" title="No activity yet">Privileged actions show up here as they happen.</Empty> : events.map((e) => (
              <Row key={e.id} onClick={() => go('#/admin/audit')}>
                <Glyph name={AUDIT_ICON(e.action)} seed={e.action} />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[13px]">{auditTitle(e.action)}</div>
                  <div className="truncate text-[11px] text-[#8e8e93]">{e.actor} · {e.subject_type.toLowerCase()}</div>
                </div>
                <span className="shrink-0 text-[11px] text-[#8e8e93]">{relativeTime(e.created_at)}</span>
              </Row>
            ))}
          </Card>
        </section>
      )}
    </div>
  )
}

