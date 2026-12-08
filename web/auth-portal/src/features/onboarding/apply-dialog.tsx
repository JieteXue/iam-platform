import { Input } from '../../components/ui/input'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { PillButton } from '../../admin/ui'
import { Switch } from '../../components/ui/switch'
import { cn } from '../../lib/utils'

export type RequestForm = { code: string; name: string; reason: string; redirect: string; logout: string; platformCode: string; attrs: string[] | null }

/** "Apply for a platform" dialog: a new platform, or platform-admin rights. */
export function ApplyDialog({
  open, onOpenChange, mode, setMode, form, setForm, busy, onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  mode: 'new' | 'admin'
  setMode: (m: 'new' | 'admin') => void
  form: RequestForm
  setForm: (f: RequestForm) => void
  busy: string
  onSubmit: () => void
}) {
  return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-[520px] p-5">
          <DialogTitle>Apply for a platform</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            You become the platform's super administrator once it is approved. The login callback is required: it is the URL your app sends people back to after sign-in.
          </p>
          <div className="mt-3 flex gap-1 rounded-[10px] bg-white/[0.06] p-1">
            {(['new', 'admin'] as const).map((m) => (
              <button
                key={m}
                onClick={() => setMode(m)}
                className={cn(
                  'flex-1 rounded-[8px] py-1.5 text-[12px] transition-colors',
                  mode === m ? 'bg-white/[0.12] text-white' : 'text-[#8e8e93] hover:text-white',
                )}
              >
                {m === 'new' ? 'New platform' : 'Administer an existing one'}
              </button>
            ))}
          </div>
          {mode === 'admin' ? (
            <div className="mt-4 space-y-3">
              <label className="block">
                <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Platform code</span>
                <Input placeholder="rcams" value={form.platformCode} onChange={(e) => setForm({ ...form, platformCode: e.target.value })} className="h-9 text-[14px]" />
                <span className="mt-1 block px-1 text-[10px] leading-relaxed text-[#6e6e73]">
                  Approved by that platform’s <b>primary administrator</b>. You become an administrator and manage its people, groups, roles and permissions.
                </span>
              </label>
              <label className="block">
                <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Why (optional)</span>
                <Input placeholder="Maintaining this platform's data" value={form.reason} onChange={(e) => setForm({ ...form, reason: e.target.value })} className="h-9 text-[14px]" />
              </label>
            </div>
          ) : (
          <div className="mt-4 space-y-2.5">
            <div className="grid gap-2.5 sm:grid-cols-2">
              <label className="block">
                <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Platform code</span>
                <Input placeholder="rcams" value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} className="h-9 text-[14px]" />
                <span className="mt-1 block px-1 text-[10px] leading-relaxed text-[#6e6e73]">Lowercase, immutable; prefixes the OIDC client (<code>-web</code>).</span>
              </label>
              <label className="block">
                <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Platform name</span>
                <Input placeholder="RCAMS" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} className="h-9 text-[14px]" />
                <span className="mt-1 block px-1 text-[10px] leading-relaxed text-[#6e6e73]">Shown in the console; not your personal name.</span>
              </label>
            </div>
            <label className="block">
              <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Purpose (optional)</span>
              <Input placeholder="Research data platform" value={form.reason} onChange={(e) => setForm({ ...form, reason: e.target.value })} className="h-9 text-[14px]" />
            </label>
            <label className="block">
              <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Login callback (required)</span>
              <Input placeholder="https://your.app/oidc/callback" value={form.redirect} onChange={(e) => setForm({ ...form, redirect: e.target.value })} className="h-9 text-[14px]" />
            </label>
            <label className="block">
              <span className="mb-1 block px-1 text-[11px] text-[#8e8e93]">Logout return (optional)</span>
              <Input placeholder="https://your.app/" value={form.logout} onChange={(e) => setForm({ ...form, logout: e.target.value })} className="h-9 text-[14px]" />
            </label>
            {(() => {
              // Basic profile fields are granted by default; the only optional
              // one offered at this stage is the member's GitHub login.
              const needsGithub = (form.attrs ?? []).includes('github_login')
              return (
                <div className="flex items-center justify-between gap-3 rounded-[10px] bg-white/[0.04] px-3 py-2.5 ring-1 ring-white/[0.07]">
                  <div className="min-w-0">
                    <div className="text-[12.5px] text-white">GitHub info</div>
                    <div className="mt-0.5 text-[10.5px] leading-relaxed text-[#6e6e73]">
                      Share each member's GitHub login with this platform.
                    </div>
                  </div>
                  <Switch
                    checked={needsGithub}
                    aria-label="Needs GitHub info"
                    onCheckedChange={(on) => {
                      const base = (form.attrs ?? []).filter((a) => a !== 'github_login')
                      setForm({ ...form, attrs: on ? [...base, 'github_login'] : base })
                    }}
                  />
                </div>
              )
            })()}
            <p className="px-1 text-[10px] leading-relaxed text-[#6e6e73]">
              Name, username and email are shared by default; an IAM administrator can add more fields later.
            </p>
          </div>
          )}
          <div className="mt-4 flex justify-end gap-2.5 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton onClick={() => onOpenChange(false)}>Cancel</PillButton>
            <PillButton
              primary
              disabled={busy === 'new' || (mode === 'admin' ? !form.platformCode.trim() : !form.code.trim() || !form.name.trim() || !form.redirect.trim())}
              onClick={() => void onSubmit()}
            >
              Send request
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
  )
}
