import { useState } from 'react'
import { toast } from 'sonner'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Dialog, DialogContent, DialogTitle } from '../../../components/ui/dialog'
import { Input } from '../../../components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../../../components/ui/select'
import { api, type NotifyProvider, type NotifyProviderInput } from '../../../admin/api'
import { AddButton, Card, Empty, Icon, MiniButton, PillButton, Row, Section, SkeletonRows } from '../../../admin/ui'

// The API answers with a coarse code so an SMTP banner or dial address never
// reaches the browser. Keep the mapping in one place.
const TEST_ERROR_TEXT: Record<string, string> = {
  auth_failed: 'Authentication failed — check the username and password.',
  dial_failed: 'Could not reach the server — check the host and port.',
  tls_failed: 'TLS handshake failed — check the TLS mode and the certificate.',
  timeout: 'The server did not answer in time.',
  send_failed: 'The server accepted the connection but rejected the message.',
}

type TlsMode = 'starttls' | 'implicit' | 'none'

type FormState = {
  name: string
  host: string
  port: string
  username: string
  password: string
  from: string
  tls: TlsMode
}

const TLS_LABEL: Record<TlsMode, string> = {
  starttls: 'STARTTLS (port 587)',
  implicit: 'Implicit TLS (port 465)',
  none: 'No encryption (local relay)',
}

const blankForm = (): FormState => ({
  name: '', host: '', port: '587', username: '', password: '', from: '', tls: 'starttls',
})

const formFrom = (p: NotifyProvider): FormState => ({
  name: p.name,
  host: p.config.host,
  port: String(p.config.port),
  username: p.config.username ?? '',
  password: '',
  from: p.config.from,
  tls: (p.config.tls as TlsMode) || 'starttls',
})

function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1 block px-0.5 text-[12px] text-[#8e8e93]">{label}</span>
      {children}
      {hint && <span className="mt-1 block px-0.5 text-[11px] text-[#6e6e73]">{hint}</span>}
    </label>
  )
}

const fieldClass = 'glass glass-field glass-inner h-10 text-[14px]'

/**
 * Email delivery card for one platform: lists its SMTP providers and lets the
 * primary administrator add, edit, test or remove them.
 */
export function PlatformEmailDelivery({ platformId, canManage }: { platformId: string; canManage: boolean }) {
  const qc = useQueryClient()
  const providersQuery = useQuery({
    queryKey: ['notify-providers', platformId],
    queryFn: () => api.notifyProviders(platformId),
  })
  const providers = providersQuery.data?.items ?? []
  const refresh = () => qc.invalidateQueries({ queryKey: ['notify-providers', platformId] })

  const [editorOpen, setEditorOpen] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [form, setForm] = useState<FormState>(blankForm)
  const [saving, setSaving] = useState(false)

  const [confirmDelete, setConfirmDelete] = useState<NotifyProvider | null>(null)
  const [deleting, setDeleting] = useState(false)

  const [testTarget, setTestTarget] = useState<NotifyProvider | null>(null)
  const [testTo, setTestTo] = useState('')
  const [testBusy, setTestBusy] = useState(false)
  const [testResult, setTestResult] = useState<{ ok: boolean; text: string } | null>(null)

  const openCreate = () => {
    setEditingId(null)
    setForm(blankForm())
    setEditorOpen(true)
  }
  const openEdit = (p: NotifyProvider) => {
    setEditingId(p.id)
    setForm(formFrom(p))
    setEditorOpen(true)
  }
  const openTest = (p: NotifyProvider) => {
    setTestTarget(p)
    setTestTo('')
    setTestResult(null)
  }

  const save = async () => {
    const port = Number(form.port)
    if (!form.name.trim()) return toast.error('Give the provider a name')
    if (!form.host.trim()) return toast.error('Host is required')
    if (!Number.isInteger(port) || port < 1 || port > 65535) return toast.error('Port must be between 1 and 65535')
    if (!form.from.trim()) return toast.error('A From address is required')
    const body: NotifyProviderInput = {
      name: form.name,
      host: form.host,
      port,
      username: form.username,
      // Empty means "keep the stored password" once a provider exists.
      password: form.password,
      from: form.from,
      tls: form.tls,
    }
    setSaving(true)
    try {
      if (editingId) {
        await api.updateNotifyProvider(platformId, editingId, body)
        toast.success('Provider updated')
      } else {
        await api.createNotifyProvider(platformId, body)
        toast.success('Provider added')
      }
      setEditorOpen(false)
      await refresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not save the provider')
    } finally {
      setSaving(false)
    }
  }

  const remove = async () => {
    if (!confirmDelete) return
    setDeleting(true)
    try {
      await api.deleteNotifyProvider(platformId, confirmDelete.id)
      toast.success('Provider removed')
      setConfirmDelete(null)
      await refresh()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not remove the provider')
    } finally {
      setDeleting(false)
    }
  }

  const runTest = async () => {
    if (!testTarget) return
    if (!testTo.trim()) return toast.error('Enter a recipient address')
    setTestBusy(true)
    setTestResult(null)
    try {
      const res = await api.testNotifyProvider(platformId, testTarget.id, testTo.trim())
      setTestResult(res.ok
        ? { ok: true, text: `Test message sent in ${res.duration_ms} ms.` }
        : { ok: false, text: TEST_ERROR_TEXT[res.error ?? ''] ?? 'The test failed. Check the server settings.' })
    } catch (err) {
      setTestResult({ ok: false, text: err instanceof Error ? err.message : 'The test could not be started.' })
    } finally {
      setTestBusy(false)
    }
  }

  return (
    <div className="mt-5">
      <Section
        title="Email delivery"
        action={canManage ? <AddButton label="Add provider" onClick={openCreate} /> : undefined}
        hint={
          <>
            Invitations, approvals and notifications for this platform go out through this SMTP server.
            {!canManage && ' Only the primary administrator can change it.'}
          </>
        }
      >
        <Card>
          {providersQuery.isLoading ? (
            <SkeletonRows rows={2} />
          ) : providers.length === 0 ? (
            <Empty icon="inbox" title="No provider">
              {canManage
                ? 'Add an SMTP server so this platform’s mail comes from its own address.'
                : 'This platform uses the IAM default sender.'}
            </Empty>
          ) : providers.map((p) => {
            const global = p.platform_id === null
            const writable = canManage && !global
            return (
              <Row key={p.id}>
                <span className={p.enabled ? 'text-[#30d158]' : 'text-[#8e8e93]'} aria-hidden="true">
                  <Icon name="check" size={13} />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="truncate text-[14px]">{p.name}</span>
                    {global && (
                      <span className="shrink-0 rounded-full bg-white/[0.07] px-2 py-[1px] text-[10px] text-[#8e8e93]">Global</span>
                    )}
                    {!p.enabled && (
                      <span className="shrink-0 rounded-full bg-white/[0.07] px-2 py-[1px] text-[10px] text-[#8e8e93]">Off</span>
                    )}
                  </div>
                  <div className="truncate font-mono text-[11px] text-[#8e8e93]">
                    {p.config.host}:{p.config.port} · {p.config.from}
                  </div>
                  <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-[#6e6e73]">
                    <span className={`inline-block h-1.5 w-1.5 rounded-full ${p.password_set ? 'bg-[#30d158]' : 'bg-[#8e8e93]/50'}`} />
                    {p.password_set ? 'Password saved' : 'No password'}
                    {p.config.tls === 'none' && ' · unencrypted'}
                  </div>
                </div>
                {writable ? (
                  <div className="flex shrink-0 items-center gap-1.5">
                    <MiniButton disabled={testBusy} onClick={() => openTest(p)}>Test</MiniButton>
                    <MiniButton onClick={() => openEdit(p)}>Edit</MiniButton>
                    <MiniButton danger onClick={() => setConfirmDelete(p)}>Delete</MiniButton>
                  </div>
                ) : (
                  <span className="shrink-0 text-[11px] text-[#6e6e73]">
                    {global ? 'Managed by a global administrator' : 'Read-only'}
                  </span>
                )}
              </Row>
            )
          })}
        </Card>
      </Section>

      <Dialog open={editorOpen} onOpenChange={setEditorOpen}>
        <DialogContent className="max-w-[460px] p-5">
          <DialogTitle>{editingId ? 'Edit SMTP provider' : 'Add SMTP provider'}</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            The password is stored encrypted and never shown again. Leave it blank to keep the current one.
          </p>
          <div className="mt-4 space-y-3">
            <Field label="Name">
              <Input data-kind="dark" value={form.name} placeholder="Platform mail" className={fieldClass}
                onChange={(e) => setForm({ ...form, name: e.target.value })} />
            </Field>
            <div className="grid grid-cols-[1fr_110px] gap-3">
              <Field label="Host">
                <Input data-kind="dark" value={form.host} placeholder="smtp.example.org" className={fieldClass}
                  onChange={(e) => setForm({ ...form, host: e.target.value })} />
              </Field>
              <Field label="Port">
                <Input data-kind="dark" inputMode="numeric" value={form.port} placeholder="587" className={fieldClass}
                  onChange={(e) => setForm({ ...form, port: e.target.value.replace(/[^0-9]/g, '') })} />
              </Field>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Username">
                <Input data-kind="dark" value={form.username} autoComplete="off" className={fieldClass}
                  onChange={(e) => setForm({ ...form, username: e.target.value })} />
              </Field>
              <Field label="Password">
                <Input data-kind="dark" type="password" value={form.password} autoComplete="new-password"
                  placeholder={editingId ? 'Leave blank to keep' : ''} className={fieldClass}
                  onChange={(e) => setForm({ ...form, password: e.target.value })} />
              </Field>
            </div>
            <Field label="From address">
              <Input data-kind="dark" value={form.from} placeholder="no-reply@example.org" className={fieldClass}
                onChange={(e) => setForm({ ...form, from: e.target.value })} />
            </Field>
            <Field label="Encryption">
              <Select value={form.tls} onValueChange={(v) => setForm({ ...form, tls: v as TlsMode })}>
                <SelectTrigger className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {(Object.keys(TLS_LABEL) as TlsMode[]).map((mode) => (
                    <SelectItem key={mode} value={mode}>{TLS_LABEL[mode]}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" disabled={saving} onClick={() => setEditorOpen(false)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={saving} onClick={() => void save()}>
              {saving ? 'Saving…' : 'Save'}
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(testTarget)} onOpenChange={(open) => { if (!open) setTestTarget(null) }}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Send a test message</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            IAM delivers one short message through <span className="text-[#d1d1d6]">{testTarget?.name}</span> and reports the result here.
          </p>
          <div className="mt-4">
            <Field label="Send to">
              <Input data-kind="dark" type="email" value={testTo} placeholder="you@example.org" className={fieldClass}
                onChange={(e) => setTestTo(e.target.value)} />
            </Field>
          </div>
          {testResult && (
            <div className={`mt-3 flex items-start gap-2 rounded-[10px] px-3 py-2 text-[12px] ${testResult.ok ? 'bg-[#30d158]/10 text-[#4cd964]' : 'bg-[#ff453a]/10 text-[#ff6961]'}`}>
              <Icon name={testResult.ok ? 'check' : 'alert'} size={14} className="mt-[1px]" />
              <span>{testResult.text}</span>
            </div>
          )}
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" disabled={testBusy} onClick={() => setTestTarget(null)}>Close</PillButton>
            <PillButton className="glass-inner" primary disabled={testBusy || !testTo.trim()} onClick={() => void runTest()}>
              {testBusy ? 'Sending…' : 'Send test'}
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(confirmDelete)} onOpenChange={(open) => { if (!open) setConfirmDelete(null) }}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Remove this provider?</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            {confirmDelete?.name} will stop sending this platform’s mail. If it is the only provider, IAM falls back to its default sender.
          </p>
          <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton disabled={deleting} onClick={() => setConfirmDelete(null)}>Cancel</PillButton>
            <PillButton destructive disabled={deleting} onClick={() => void remove()}>Remove</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}
