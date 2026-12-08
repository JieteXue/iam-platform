import type { AttributeGroup, PlatformRequest } from '../../admin/api'
import { AddButton, Card, Empty, ErrorState, Glyph, LevelBadge, PillButton, Row, RowAction, Section, SkeletonRows, Status, formatDate } from '../../admin/ui'

type Catalog = AttributeGroup[]

/** The approval queue (global admins), the primary-admin inbox and "my requests". */
export function WaitingSection({
  globalAdmin, catalog, requestsError, pending, busy, onRetry, onNew, onReview, onReject, listRef,
}: {
  globalAdmin: boolean
  catalog: Catalog
  requestsError: string
  pending: PlatformRequest[] | null
  busy: string
  onRetry: () => void
  onNew: () => void
  onReview: (req: PlatformRequest) => void
  onReject: (req: PlatformRequest) => void
  listRef: (el: HTMLDivElement | null) => void
}) {
  return (
      <Section
        title="Waiting for a decision"
        action={<AddButton label="New request" onClick={onNew} />}
        hint={globalAdmin ? 'Approving creates the platform, its administrators and the login client.' : undefined}
      >
        {!globalAdmin ? (
          <p className="px-1 text-[12px] leading-relaxed text-[#8e8e93]">
            Ask for a platform when you need your own. You become its super administrator as soon as it is approved.
          </p>
        ) : requestsError ? (
          <Card><ErrorState message={requestsError} onRetry={onRetry} /></Card>
        ) : pending === null ? (
          <Card><SkeletonRows rows={3} /></Card>
        ) : pending.length === 0 ? (
          <Card>
            <Empty icon="inbox" title="Nothing waiting">New platform requests show up here for approval.</Empty>
          </Card>
        ) : (
          <Card ref={listRef}>
            {pending.map((req) => (
              <div key={req.id} className="flex items-start gap-3 px-4 py-3.5">
                <Glyph name="platform" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[14px]">
                    {req.kind === 'platform_attributes' ? <>Field change · {req.target_platform_name || req.code}</> : req.name}
                  </div>
                  <div className="mt-0.5 font-mono text-[11px] text-[#8e8e93]">{req.code}{req.oidc_client_id ? ` · ${req.oidc_client_id}` : ''}</div>
                  <div className="mt-1 text-[12px] text-[#a1a1a6]">
                    {req.applicant_display_name} @{req.applicant_username}
                    {req.reason ? ` · ${req.reason}` : ''}
                  </div>
                  {req.kind === 'platform_attributes' ? (
                    <div className="mt-1 flex flex-wrap gap-1.5">
                      {(req.requested_attributes ?? []).map((key) => {
                        const def = catalog.flatMap((g) => g.attributes).find((a) => a.key === key)
                        return (
                          <span key={key} className="inline-flex items-center gap-1 rounded-full bg-white/[0.07] px-2 py-0.5 text-[11px] text-[#d1d1d6]">
                            {def?.name ?? key}
                            {def && <LevelBadge level={def.level} />}
                          </span>
                        )
                      })}
                    </div>
                  ) : (
                    <>
                      <div className="mt-1 flex flex-wrap gap-1.5">
                        <span className="inline-flex items-center rounded-full bg-white/[0.07] px-2 py-0.5 text-[11px] text-[#d1d1d6]">Basic info</span>
                        {(req.requested_attributes ?? []).includes('github_login') && (
                          <span className="inline-flex items-center rounded-full bg-white/[0.07] px-2 py-0.5 text-[11px] text-[#d1d1d6]">GitHub info</span>
                        )}
                      </div>
                      <div className="mt-0.5 truncate font-mono text-[11px] text-[#6e6e73]">{req.redirect_uris.join(' ')}</div>
                    </>
                  )}
                </div>
                <div className="flex shrink-0 items-center gap-3 pt-0.5">
                  <PillButton primary disabled={busy === req.id} onClick={() => onReview(req)}>Review</PillButton>
                  <RowAction destructive onClick={() => onReject(req)}>Reject</RowAction>
                </div>
              </div>
            ))}
          </Card>
        )}
      </Section>
  )
}

export function AdminInbox({
  inbox, busy, onApprove, onReject, listRef,
}: {
  inbox: PlatformRequest[] | null
  busy: string
  onApprove: (req: PlatformRequest) => void
  onReject: (req: PlatformRequest) => void
  listRef: (el: HTMLDivElement | null) => void
}) {
  if (!(inbox && inbox.length > 0)) return null
  return (
        <Section
          title="Admin requests for your platforms"
          hint="Only you, as primary administrator, can approve these."
        >
          <Card ref={listRef}>
            {inbox.map((req) => (
              <div key={req.id} className="flex items-start gap-3 px-4 py-3.5">
                <Glyph name="users" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[14px]">{req.applicant_display_name} <span className="text-[#8e8e93]">@{req.applicant_username}</span></div>
                  <div className="mt-0.5 text-[12px] text-[#a1a1a6]">wants to administer {req.target_platform_name || req.code}{req.reason ? ` · ${req.reason}` : ''}</div>
                </div>
                <div className="flex shrink-0 items-center gap-3">
                  <PillButton primary disabled={busy === req.id} onClick={() => onApprove(req)}>Approve</PillButton>
                  <RowAction destructive disabled={busy === req.id} onClick={() => onReject(req)}>Reject</RowAction>
                </div>
              </div>
            ))}
          </Card>
        </Section>
  )
}

export function MyRequestsList({ mine, listRef }: { mine: PlatformRequest[] | null; listRef: (el: HTMLDivElement | null) => void }) {
  return (
      <Section title="My requests">
        {mine === null ? (
          <Card><SkeletonRows rows={3} /></Card>
        ) : mine.length === 0 ? (
          <Card>
            <Empty icon="inbox" title="No requests yet">Ask for a new platform, or to administer an existing one.</Empty>
          </Card>
        ) : (
          <Card ref={listRef}>
            {mine.map((req) => (
              <Row key={req.id}>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="truncate text-[14px]">{req.name}</span>
                    <Status status={req.status === 'approved' ? 'active' : req.status} />
                  </div>
                  <div className="font-mono text-[11px] text-[#8e8e93]">{req.code}</div>
                  {req.status === 'rejected' && req.review_note && (
                    <div className="mt-1 text-[12px] text-[#ff6961]">{req.review_note}</div>
                  )}
                  {req.status === 'approved' && (
                    <div className="mt-1 space-y-0.5">
                      <div className="font-mono text-[11px] text-[#64b5ff]">{req.oidc_client_id}</div>
                      {req.oidc_client_secret && (
                        <div className="select-all font-mono text-[11px] text-[#8e8e93]">{req.oidc_client_secret}</div>
                      )}
                    </div>
                  )}
                </div>
                <span className="shrink-0 text-[11px] text-[#6e6e73]">{formatDate(req.created_at)}</span>
              </Row>
            ))}
          </Card>
        )}
      </Section>
  )
}
