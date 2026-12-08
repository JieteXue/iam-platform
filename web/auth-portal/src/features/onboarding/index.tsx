import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type PlatformRequest } from '../../admin/api'
import { useListAnimation } from '../../lib/motion'
import { AdminInbox, MyRequestsList, WaitingSection } from './lists'
import { ApplyDialog, type RequestForm } from './apply-dialog'
import { RejectDialog, ReviewDialog } from './review-dialog'

export function PlatformRequests({ globalAdmin }: { globalAdmin: boolean }) {
  const [queueRef] = useListAnimation<HTMLDivElement>()
  const [inboxRef] = useListAnimation<HTMLDivElement>()
  const [mineRef] = useListAnimation<HTMLDivElement>()
  const queryClient = useQueryClient()
  const [mode, setMode] = useState<'new' | 'admin'>('new')
  const [busy, setBusy] = useState('')
  const [applyOpen, setApplyOpen] = useState(false)
  const [rejecting, setRejecting] = useState<PlatformRequest | null>(null)
  const [note, setNote] = useState('')
  const [form, setForm] = useState<RequestForm>(
    { code: '', name: '', reason: '', redirect: '', logout: '', platformCode: '', attrs: null },
  )
  const [reviewing, setReviewing] = useState<PlatformRequest | null>(null)
  const [reviewAttrs, setReviewAttrs] = useState<string[]>([])
  const [reviewNote, setReviewNote] = useState('')

  const catalogQuery = useQuery({ queryKey: ['attribute-catalog'], queryFn: () => api.attributes() })
  const catalog = catalogQuery.data?.groups ?? []
  const mineQuery = useQuery({ queryKey: ['my-platform-requests'], queryFn: () => api.myPlatformRequests() })
  const inboxQuery = useQuery({ queryKey: ['my-admin-requests'], queryFn: () => api.myAdminRequests() })
  const pendingQuery = useQuery({ queryKey: ['platform-requests', 'pending'], queryFn: () => api.platformRequests('pending'), enabled: globalAdmin })
  const mine = mineQuery.isLoading ? null : (mineQuery.data?.items ?? [])
  const inbox = inboxQuery.isLoading ? null : (inboxQuery.data?.items ?? [])
  const pending = globalAdmin ? (pendingQuery.isLoading ? null : (pendingQuery.data?.items ?? [])) : []
  const requestsError = [mineQuery.error, inboxQuery.error, pendingQuery.error]
    .find(Boolean) instanceof Error
    ? (([mineQuery.error, inboxQuery.error, pendingQuery.error].find(Boolean) as Error).message)
    : ''


  useEffect(() => {
    if (catalogQuery.data) {
      setForm((f) => (f.attrs === null ? { ...f, attrs: catalogQuery.data!.defaults } : f))
    }
  }, [catalogQuery.data])

  const refresh = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['my-platform-requests'] }),
      queryClient.invalidateQueries({ queryKey: ['my-admin-requests'] }),
      queryClient.invalidateQueries({ queryKey: ['platform-requests'] }),
    ])
  }

  const submit = async () => {
    setBusy('new')
    try {
      if (mode === 'admin') {
        await api.createPlatformRequest({
          kind: 'platform_admin',
          platform_code: form.platformCode.trim().toLowerCase(),
          reason: form.reason.trim(),
        })
        toast.success('Request sent', { description: "The platform's primary administrator decides." })
      } else {
        await api.createPlatformRequest({
          code: form.code.trim().toLowerCase(),
          name: form.name.trim(),
          reason: form.reason.trim(),
          redirect_uris: form.redirect.trim() ? [form.redirect.trim()] : [],
          post_logout_uris: form.logout.trim() ? [form.logout.trim()] : [],
          requested_attributes: form.attrs ?? undefined,
        })
        toast.success('Request sent', { description: 'You will own the platform once it is approved.' })
      }
      setApplyOpen(false)
      setMode('new')
      setForm({ code: '', name: '', reason: '', redirect: '', logout: '', platformCode: '', attrs: null })
      await refresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not send the request')
    } finally {
      setBusy('')
    }
  }

  const startReview = (req: PlatformRequest) => {
    // Mirror exactly what the applicant asked for. A new platform always keeps
    // the shared basics; a field-change request is a diff shown as submitted.
    const defaults = catalogQuery.data?.defaults ?? []
    const submitted = req.requested_attributes ?? []
    const proposed = req.kind === 'platform'
      ? Array.from(new Set([...defaults, ...submitted]))
      : (submitted.length > 0 ? submitted : defaults)
    setReviewAttrs(proposed)
    setReviewNote('')
    setReviewing(req)
  }

  const approve = async () => {
    if (!reviewing) return
    const req = reviewing
    setBusy(req.id)
    try {
      const out = await api.approvePlatformRequest(req.id, {
        requested_attributes: reviewAttrs,
        note: reviewNote.trim(),
      })
      if (req.kind === 'platform_attributes') {
        toast.success('Shared fields updated', { description: `Scope: openid · ${reviewAttrs.length} fields` })
      } else {
        toast.success(`${out.platform.name} created`, {
          description: `${out.oidc_client_id} · secret ${out.oidc_client_secret || 'not issued'}`,
          duration: 15000,
        })
      }
      setReviewing(null)
      await refresh()
      await queryClient.invalidateQueries({ queryKey: ['platform-oidc'] })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not approve')
    } finally {
      setBusy('')
    }
  }

  const approveAdmin = async (req: PlatformRequest) => {
    if (!req.target_platform_id) return
    setBusy(req.id)
    try {
      await api.approveAdminRequest(req.target_platform_id, req.id)
      toast.success(`${req.applicant_display_name} is now an administrator`)
      await refresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not approve')
    } finally {
      setBusy('')
    }
  }

  const rejectAdmin = async (req: PlatformRequest) => {
    if (!req.target_platform_id) return
    setBusy(req.id)
    try {
      await api.rejectAdminRequest(req.target_platform_id, req.id, '')
      toast.success('Request rejected')
      await refresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not reject')
    } finally {
      setBusy('')
    }
  }

  const reject = async () => {
    if (!rejecting) return
    setBusy(rejecting.id)
    try {
      await api.rejectPlatformRequest(rejecting.id, note.trim())
      toast.success('Request rejected')
      setRejecting(null)
      setNote('')
      await refresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not reject')
    } finally {
      setBusy('')
    }
  }
  return (
    <>
      <div className="space-y-6">
        <WaitingSection
          globalAdmin={globalAdmin}
          catalog={catalog}
          requestsError={requestsError}
          pending={pending}
          busy={busy}
          onRetry={() => void refresh()}
          onNew={() => setApplyOpen(true)}
          onReview={startReview}
          onReject={(req) => { setRejecting(req); setNote('') }}
          listRef={queueRef}
        />
        <AdminInbox
          inbox={inbox}
          busy={busy}
          onApprove={(req) => void approveAdmin(req)}
          onReject={(req) => void rejectAdmin(req)}
          listRef={inboxRef}
        />
        <MyRequestsList mine={mine} listRef={mineRef} />
      </div>

      <ApplyDialog
        open={applyOpen}
        onOpenChange={setApplyOpen}
        mode={mode}
        setMode={setMode}
        form={form}
        setForm={setForm}
        busy={busy}
        onSubmit={() => void submit()}
      />
      <ReviewDialog
        reviewing={reviewing}
        catalog={catalog}
        reviewAttrs={reviewAttrs}
        setReviewAttrs={setReviewAttrs}
        reviewNote={reviewNote}
        setReviewNote={setReviewNote}
        busy={busy}
        onClose={() => setReviewing(null)}
        onApprove={() => void approve()}
      />
      <RejectDialog
        rejecting={rejecting}
        note={note}
        setNote={setNote}
        busy={busy}
        onClose={() => setRejecting(null)}
        onReject={() => void reject()}
      />
    </>
  )
}
