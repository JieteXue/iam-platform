import { cn } from '../../lib/utils'
import { Callout } from '../components'
import type { IntegrationDoc } from '../types'

export function DocAttributes({ doc }: { doc: IntegrationDoc }) {
  const attrs = doc.attributes
  if (!attrs) return <Callout>This server does not publish an attribute catalog yet.</Callout>
  return (
    <div>
      <h2>Shared user attributes</h2>
      <p>
        A platform declares which fields it needs. IAM adds exactly those claims to the token and returns only those keys from{' '}
        <code>/api/v1/me/profile</code>; everything else is omitted.
      </p>
      <Callout>{attrs.scope}</Callout>
      <p className="mt-4 text-[12px] text-[#8e8e93]">
        Always present: {attrs.always.map((k) => <code key={k} className="mr-1.5">{k}</code>)}
      </p>
      {attrs.catalog.map((group) => (
        <div key={group.key} className="mt-5">
          <div className="mb-1.5 flex items-baseline gap-2">
            <h3 className="!mt-0">{group.name}</h3>
            <span className="text-[10.5px] uppercase tracking-wide text-[#5b5b60]">{group.name_en}</span>
          </div>
          <div className="overflow-hidden rounded-xl ring-1 ring-white/[0.08]">
            {group.attributes.map((a, i) => (
              <div key={a.key} className={cn('flex items-start gap-3 px-3 py-2', i > 0 && 'border-t border-white/[0.06]')}>
                <span className="mt-[2px] w-14 shrink-0 rounded-full bg-white/[0.06] py-[1px] text-center font-mono text-[10.5px] leading-[1.5] text-[#8e8e93]">{a.level}</span>
                <span className="min-w-0 flex-1">
                  <span className="text-[12.5px] text-white">{a.name}</span>
                  <span className="ml-2 font-mono text-[10.5px] text-[#5b5b60]">{a.key}{a.claim ? ` → ${a.claim}` : ''}</span>
                  <span className="mt-0.5 block text-[11px] leading-relaxed text-[#8e8e93]">{a.description}</span>
                </span>
              </div>
            ))}
          </div>
        </div>
      ))}
      <div className="mt-5">
        <h3>Levels</h3>
        <ul className="!space-y-1">
          {Object.entries(attrs.levels).map(([level, meaning]) => (
            <li key={level} className="text-[12px]"><code>{level}</code> — {meaning}</li>
          ))}
        </ul>
      </div>
    </div>
  )
}

