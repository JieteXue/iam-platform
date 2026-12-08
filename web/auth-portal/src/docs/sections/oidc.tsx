import { CopyButton } from '../../admin/ui'
import { cn } from '../../lib/utils'
import { METHOD_TONE } from '../types'
import type { IntegrationDoc } from '../types'

export function DocOIDC({ doc }: { doc: IntegrationDoc }) {
  return (
    <div className="divide-y divide-white/[0.07] overflow-hidden rounded-2xl bg-white/[0.06]">
      {['issuer', 'authorize', 'token', 'logout', 'client', 'after_login'].map((key) => (
        <div key={key} className="flex items-center gap-3 px-4 py-2.5">
          <span className="w-[104px] shrink-0 font-mono text-[11px] text-[#8e8e93]">{key}</span>
          <span className="min-w-0 flex-1 truncate text-right font-mono text-[11px] text-[#e5e5ea]">{String(doc.oidc[key] ?? '')}</span>
          <CopyButton text={String(doc.oidc[key] ?? '')} label="Copy" />
        </div>
      ))}
      <div className="flex items-center gap-3 px-4 py-2.5">
        <span className="w-[104px] shrink-0 font-mono text-[11px] text-[#8e8e93]">scopes</span>
        <span className="ml-auto font-mono text-[11px] text-[#e5e5ea]">{String(doc.oidc.scopes)}</span>
      </div>
    </div>
  )
}

export function DocAuth({ doc }: { doc: IntegrationDoc }) {
  return (
    <div className="space-y-2">
      {doc.endpoints.map((ep) => (
        <div key={ep.id} className="rounded-2xl bg-white/[0.06] p-4 ring-1 ring-white/[0.06]">
          <div className="flex flex-wrap items-center gap-2">
            <span className={cn('rounded-md px-2 py-0.5 font-mono text-[10px] font-medium', METHOD_TONE[ep.method] ?? 'bg-white/[0.08] text-[#c7c7cc]')}>
              {ep.method}
            </span>
            <span className="font-mono text-[12px] text-white">{ep.path}</span>
            <span className="ml-auto text-[11px] text-[#6e6e73]">{ep.auth}</span>
          </div>
          {ep.request ? (
            <pre className="mt-2 overflow-x-auto rounded-lg bg-black/30 p-3 font-mono text-[11px] leading-relaxed text-[#c7c7cc]">
              {JSON.stringify(ep.request, null, 2)}
            </pre>
          ) : null}
        </div>
      ))}
    </div>
  )
}

export function DocTemplate({ doc }: { doc: IntegrationDoc }) {
  return (
    <div className="rounded-2xl bg-white/[0.06] p-4">
      <div className="flex items-center justify-between gap-3">
        <span className="text-[12px] text-[#8e8e93]">Send this to the platform team</span>
        <CopyButton text={doc.template} label="Copy template" />
      </div>
      <pre className="mt-2 whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-[#a1a1a6]">{doc.template}</pre>
    </div>
  )
}

