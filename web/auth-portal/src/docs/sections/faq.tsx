import { Accordion, Accordions } from '../components'
import type { IntegrationDoc } from '../types'

export function DocFAQ({ doc }: { doc: IntegrationDoc }) {
  return (
    <Accordions type="multiple">
      {doc.faq.map((item) => (
        <Accordion key={item.q} title={item.q}>{item.a}</Accordion>
      ))}
    </Accordions>
  )
}

export function DocCLI() {
  const rows: [string, string][] = [
    ['iamctl commands --audience platform', 'List every platform command (75 of them)'],
    ['iamctl describe pa.group.create', 'Show the parameters a command expects'],
    ['iamctl call pa.summary', 'Platform overview: roles, permissions, bindings'],
    ['iamctl call pa.group.create --set code=editors --set name="Editors"', 'Create a group'],
    ['iamctl call pa.group.member.add --param groupId=<id> --set user_id=<id>', 'Add a person to a group'],
    ['iamctl call pa.permission.create --set code=calendar.edit --set name=Edit --set resource_type=resource --set action=edit', 'Define a permission code'],
    ["iamctl call pa.role.permissions.set --param roleId=<id> --set 'permission_ids=[\"<pid>\"]'", 'Replace the permissions of a role'],
    ["iamctl call pa.user-bindings.grant --set 'user_ids=[\"<uid>\"]' --set role_id=<rid> --set scope_type=GLOBAL", 'Grant a role to people in one call'],
    ["iamctl call pa.oidc.set --set 'redirect_uris=[\"https://app/oidc/callback\"]' --set 'post_logout_uris=[\"https://app/\"]'", 'Change the login callbacks'],
    ['iamctl call pa.admin.add --set user_id=<id>', 'Appoint an administrator (primary only)'],
  ]
  return (
    <div className="space-y-3">
      <div className="rounded-2xl bg-white/[0.06] p-4 ring-1 ring-white/[0.06]">
        <div className="text-[13px] font-medium text-white">Install</div>
        <pre className="mt-2 overflow-x-auto rounded-lg bg-black/40 p-3 font-mono text-[11px] leading-relaxed text-[#c7c7cc]">{`curl -fsSL https://iam.example.com/downloads/install.sh | sh`}</pre>
        <p className="mt-1.5 text-[11px] leading-relaxed text-[#6e6e73]">
          Picks darwin/linux and arm64/amd64 automatically, verifies the SHA-256, installs to /usr/local/bin (or ~/.local/bin).
        </p>
      </div>

      <div className="rounded-2xl bg-white/[0.06] p-4 ring-1 ring-white/[0.06]">
        <div className="text-[13px] font-medium text-white">Get a token</div>
        <p className="mt-1 text-[12px] leading-relaxed text-[#a1a1a6]">
          Console → Access → Command line → Generate new token. Choose an expiration (90 days by default) and the
          platforms it may touch. The secret <span className="font-mono text-[#e5e5ea]">iam_pat_…</span> is shown once;
          Regenerate keeps the note and scope, Delete removes it for good.
        </p>
        <pre className="mt-2 overflow-x-auto rounded-lg bg-black/40 p-3 font-mono text-[11px] leading-relaxed text-[#c7c7cc]">{`export IAM_BASE=https://iam.example.com
export IAM_TOKEN=iam_pat_…
export IAM_PLATFORM=calendar

iamctl whoami
iamctl commands --audience platform`}</pre>
      </div>

      <div className="rounded-2xl bg-white/[0.06] p-4 ring-1 ring-white/[0.06]">
        <div className="text-[13px] font-medium text-white">What a platform administrator may do</div>
        <ul className="mt-1.5 space-y-1 text-[12px] leading-relaxed text-[#a1a1a6]">
          <li><span className="text-[#e5e5ea]">Structure.</span> Create, rename, enable or delete groups; add and remove members; import and export rosters.</li>
          <li><span className="text-[#e5e5ea]">Permissions.</span> Define permission codes, group them into roles, and bind roles to people or groups — always platform-wide.</li>
          <li><span className="text-[#e5e5ea]">Access requests.</span> Approve or reject people asking to join this platform (primary administrator only).</li>
          <li><span className="text-[#e5e5ea]">Administrators.</span> Appoint or remove administrators and hand the primary role over (primary administrator only).</li>
          <li><span className="text-[#e5e5ea]">Sign-in.</span> Edit login callbacks, post-logout URLs and rotate the client secret.</li>
          <li><span className="text-[#e5e5ea]">Ops.</span> Invitations, join codes, webhooks, the quarterly access review.</li>
        </ul>
      </div>

      <div className="rounded-2xl bg-white/[0.06] p-4 ring-1 ring-[#ff9f0a]/20">
        <div className="text-[13px] font-medium text-[#ffb340]">What is refused</div>
        <ul className="mt-1.5 space-y-1 text-[12px] leading-relaxed text-[#a1a1a6]">
          <li>Profile fields owned by the identity provider: username, email, real name, student/staff id.</li>
          <li>The global administrator API (<span className="font-mono">/users</span>, <span className="font-mono">/platforms</span>) and any cross-platform query.</li>
          <li>Changing who owns a platform — that is an IAM decision, not a platform one.</li>
          <li>Anything outside the token's platform scope: <span className="font-mono">403 this token is limited to other platforms</span>.</li>
        </ul>
      </div>

      <div className="overflow-hidden rounded-2xl bg-white/[0.06] ring-1 ring-white/[0.06]">
        {rows.map(([cmd, meaning], i) => (
          <div key={i} className="border-t border-white/[0.05] px-4 py-2 first:border-t-0">
            <div className="font-mono text-[11px] text-[#64b5ff]">{cmd}</div>
            <div className="mt-0.5 text-[11px] text-[#8e8e93]">{meaning}</div>
          </div>
        ))}
      </div>
      <p className="px-1 text-[11px] leading-relaxed text-[#6e6e73]">
        Every platform route has a command — a contract test fails the build if one is missing. The console and the CLI
        share the same API and the same scopes.
      </p>
    </div>
  )
}

