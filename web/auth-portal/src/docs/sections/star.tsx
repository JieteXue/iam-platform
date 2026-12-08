import { cn } from '../../lib/utils'
import { METHOD_TONE } from '../types'
import type { IntegrationDoc } from '../types'

export function DocGitHubStar({ doc }: { doc: IntegrationDoc }) {
  const base = String(doc.oidc.issuer ?? '').replace(/\/auth\/realms.*$/, '')
  const rows: [string, string][] = [
    ['POST', '/api/v1/github/connect  { "return_to": "https://your-app/callback" }'],
    ['GET', '/api/v1/github/connection'],
    ['GET', '/api/v1/github/starred?repo=owner/name'],
    ['PUT', '/api/v1/github/starred/{owner}/{repo}'],
    ['DELETE', '/api/v1/github/starred/{owner}/{repo}'],
  ]
  return (
    <article className="space-y-4 text-[13px] leading-relaxed text-[#d1d1d6]">
      <p>Sign users in with IAM OIDC, then forward their IAM access token to these endpoints. IAM performs the GitHub call as that user.</p>
      <div className="rounded-[12px] bg-white/[0.04] p-3 ring-1 ring-white/[0.05]">
        <div className="text-[11px] text-[#8e8e93]">Flow</div>
        <ol className="mt-1 list-decimal space-y-1 pl-5">
          <li>User signs in to your platform through IAM (OIDC).</li>
          <li><code>POST /github/connect</code> → open <code>authorize_url</code> (GitHub, scopes <code>read:user public_repo</code>).</li>
          <li>After the round-trip, poll <code>/github/connection</code> until <code>can_star</code>.</li>
          <li>Use <code>GET/PUT/DELETE /github/starred</code> with the user's IAM token.</li>
        </ol>
      </div>
      <div className="overflow-hidden rounded-[12px] ring-1 ring-white/[0.06]">
        {rows.map(([m, p2]) => (
          <div key={p2} className="flex items-center gap-3 border-t border-white/[0.05] px-3 py-2 first:border-t-0">
            <span className={cn('w-14 shrink-0 rounded px-1.5 py-[1px] text-center text-[10px] font-medium', METHOD_TONE[m])}>{m}</span>
            <code className="min-w-0 flex-1 truncate font-mono text-[11px] text-[#e5e5ea]">{p2}</code>
          </div>
        ))}
      </div>
      <div className="rounded-[12px] bg-white/[0.04] p-3 ring-1 ring-white/[0.05]">
        <div className="text-[11px] text-[#8e8e93]">Errors</div>
        <ul className="mt-1 space-y-1">
          <li><code>github_not_connected</code> / <code>github_reconnect_required</code> — send the user through <code>connect</code> again.</li>
          <li><code>repo_blocked</code> — IAM has blocked this repository; do not retry.</li>
          <li><code>star_quota_exceeded</code> (429) — the user hit the daily star budget; resets at local midnight.</li>
          <li><code>github_rate_limited</code>, <code>github_sso_required</code> — surface a specific message.</li>
        </ul>
      </div>
      <p className="text-[12px] text-[#8e8e93]">
        Only public repositories are supported. Starring is open by default; administrators can block a repository with{' '}
        <code>iamctl call github.repo.block --set repo=owner/name</code>, and each user has a daily star budget (see{' '}
        <code>/github/connection</code> → <code>star_quota</code>). Unstarring always works, even for a blocked repo. Base URL:{' '}
        <code>{base || 'https://iam.example.org'}</code>.
      </p>
    </article>
  )
}
