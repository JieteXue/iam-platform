import { Input } from '../../components/ui/input'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { Switch } from '../../components/ui/switch'
import type { AttributeGroup, PlatformRequest } from '../../admin/api'
import { AttributePicker, PillButton, attributeNeedsApproval } from '../../admin/ui'

type Catalog = AttributeGroup[]

// Fields every platform receives; shown as fixed so the reviewer sees exactly
// what the applicant's "always shared" note promised.
const BASIC_FIELDS: { key: string; label: string }[] = [
  { key: 'user_id', label: 'User ID' },
  { key: 'username', label: 'Username' },
  { key: 'display_name', label: 'Display name' },
  { key: 'email', label: 'Email' },
]

function Detail({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-3 py-1.5">
      <span className="shrink-0 text-[11px] text-[#8e8e93]">{label}</span>
      <span className="min-w-0 break-all text-right text-[12px] text-[#d1d1d6]">{children}</span>
    </div>
  )
}

/**
 * Approve dialog. A new platform shows exactly what the applicant submitted —
 * the always-shared basics plus the single optional "GitHub info" switch — and
 * the request details a reviewer must check (callback, purpose). A field-change
 * request keeps the full attribute picker.
 */
export function ReviewDialog({
  reviewing, catalog, reviewAttrs, setReviewAttrs, reviewNote, setReviewNote, busy, onClose, onApprove,
}: {
  reviewing: PlatformRequest | null
  catalog: Catalog
  reviewAttrs: string[]
  setReviewAttrs: (ids: string[]) => void
  reviewNote: string
  setReviewNote: (v: string) => void
  busy: string
  onClose: () => void
  onApprove: () => void
}) {
  const isFieldChange = reviewing?.kind === 'platform_attributes'
  const githubOn = reviewAttrs.includes('github_login')
  const toggleGithub = (on: boolean) => {
    const base = reviewAttrs.filter((a) => a !== 'github_login')
    setReviewAttrs(on ? [...base, 'github_login'] : base)
  }
  const needsNote = isFieldChange && attributeNeedsApproval(catalog, reviewAttrs)
  const title = isFieldChange
    ? `Field change · ${reviewing?.target_platform_name || reviewing?.code}`
    : `Approve ${reviewing?.name}`

  return (
    <Dialog open={Boolean(reviewing)} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-[520px] p-5">
        <DialogTitle>{title}</DialogTitle>
        <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
          {isFieldChange
            ? 'Adjust the list before approving. A reason is required when a sensitive field is granted.'
            : 'Approving creates the platform, the applicant as its super administrator, and the login client.'}
        </p>

        {!isFieldChange && reviewing && (
          <>
            <div className="mt-3 rounded-[10px] bg-white/[0.04] px-3 py-1.5 ring-1 ring-white/[0.07]">
              <Detail label="Applicant">{reviewing.applicant_display_name} @{reviewing.applicant_username}</Detail>
              <Detail label="Platform"><span className="font-mono">{reviewing.code}</span></Detail>
              {reviewing.reason.trim() && <Detail label="Purpose">{reviewing.reason}</Detail>}
              <Detail label="Login callback">
                {reviewing.redirect_uris.length > 0
                  ? reviewing.redirect_uris.map((u) => <span key={u} className="block font-mono text-[11px]">{u}</span>)
                  : <span className="text-[#ff6961]">none — required</span>}
              </Detail>
              {reviewing.post_logout_uris.length > 0 && (
                <Detail label="Logout return">
                  {reviewing.post_logout_uris.map((u) => <span key={u} className="block font-mono text-[11px]">{u}</span>)}
                </Detail>
              )}
            </div>

            <div className="mt-3">
              <div className="mb-1 px-1 text-[11px] text-[#8e8e93]">User information shared with this platform</div>
              <div className="overflow-hidden rounded-[10px] bg-white/[0.03] ring-1 ring-white/[0.06]">
                <div className="px-3 py-2.5">
                  <div className="text-[12.5px] text-white">Basic profile</div>
                  <div className="mt-1.5 flex flex-wrap gap-1.5">
                    {BASIC_FIELDS.map((f) => (
                      <span key={f.key} className="rounded-full bg-white/[0.07] px-2 py-0.5 text-[11px] text-[#d1d1d6]">{f.label}</span>
                    ))}
                  </div>
                  <div className="mt-1 text-[10.5px] text-[#6e6e73]">Always shared; cannot be removed.</div>
                </div>
                <div className="flex items-center justify-between gap-3 border-t border-white/[0.06] px-3 py-2.5">
                  <div className="min-w-0">
                    <div className="text-[12.5px] text-white">GitHub info</div>
                    <div className="mt-0.5 text-[10.5px] leading-relaxed text-[#6e6e73]">
                      {githubOn ? 'Requested by the applicant — share each member’s GitHub login.' : 'The applicant did not request GitHub info.'}
                    </div>
                  </div>
                  <Switch checked={githubOn} aria-label="Needs GitHub info" onCheckedChange={toggleGithub} />
                </div>
              </div>
            </div>
          </>
        )}

        {isFieldChange && (
          <>
            <div className="mt-3 max-h-[300px] overflow-y-auto rounded-[10px] bg-white/[0.04] ring-1 ring-white/[0.07]">
              <AttributePicker groups={catalog} selected={reviewAttrs} onChange={setReviewAttrs} />
            </div>
            {needsNote && (
              <div className="mt-3">
                <Input
                  placeholder="Reason (required for sensitive fields)"
                  value={reviewNote}
                  onChange={(e) => setReviewNote(e.target.value)}
                  className="h-10 text-[14px]"
                />
              </div>
            )}
          </>
        )}

        <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
          <PillButton onClick={onClose}>Cancel</PillButton>
          <PillButton
            primary
            disabled={busy === reviewing?.id || (needsNote && !reviewNote.trim())}
            onClick={() => void onApprove()}
          >
            {isFieldChange ? 'Approve change' : 'Approve'}
          </PillButton>
        </div>
      </DialogContent>
    </Dialog>
  )
}

/** Reject dialog: the applicant sees this note. */
export function RejectDialog({
  rejecting, note, setNote, busy, onClose, onReject,
}: {
  rejecting: PlatformRequest | null
  note: string
  setNote: (v: string) => void
  busy: string
  onClose: () => void
  onReject: () => void
}) {
  return (
      <Dialog open={Boolean(rejecting)} onOpenChange={(o) => !o && onClose()}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Reject {rejecting?.name}</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">The applicant sees this note. Nothing is created.</p>
          <div className="mt-3">
            <Input placeholder="Reason (optional)" value={note} onChange={(e) => setNote(e.target.value)} className="h-10 text-[14px]" />
          </div>
          <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton onClick={onClose}>Cancel</PillButton>
            <PillButton destructive disabled={busy === rejecting?.id} onClick={() => void onReject()}>Reject request</PillButton>
          </div>
        </DialogContent>
      </Dialog>
  )
}
