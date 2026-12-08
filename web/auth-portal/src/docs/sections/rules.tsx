import type { IntegrationDoc } from '../types'

export function DocRules({ doc }: { doc: IntegrationDoc }) {
  return (
    <div>
      <div className="grid gap-2 sm:grid-cols-2">
        {[
          ['Username', doc.rules.username],
          ['Activation', doc.rules.activation],
          ['Caching', doc.rules.caching],
          ['Source of truth', doc.rules.source_of_truth],
        ].map(([label, text]) => (
          <div key={label} className="rounded-2xl bg-white/[0.06] p-3.5">
            <div className="text-[11px] uppercase tracking-wide text-[#0a84ff]">{label}</div>
            <p className="mt-1 text-[12px] leading-relaxed text-[#a1a1a6]">{text}</p>
          </div>
        ))}
      </div>
      <h3 className="mb-2 mt-5 px-1 text-[13px] text-[#8e8e93]">Error codes</h3>
      <div className="space-y-1.5">
        {Object.entries(doc.rules.errors).map(([code, meaning]) => (
          <div key={code} className="flex flex-wrap items-center gap-2 rounded-xl bg-white/[0.05] px-3 py-2">
            <span className="font-mono text-[11px] text-[#ff6961]">{code}</span>
            <span className="text-[12px] text-[#8e8e93]">{meaning}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

export function DocGlossary({ doc }: { doc: IntegrationDoc }) {
  return (
    <div className="grid gap-1.5 sm:grid-cols-2">
      {Object.entries(doc.glossary).map(([term, meaning]) => (
        <div key={term} className="rounded-xl bg-white/[0.05] px-3 py-2">
          <div className="font-mono text-[11px] text-[#64b5ff]">{term}</div>
          <div className="mt-0.5 text-[12px] leading-relaxed text-[#8e8e93]">{meaning}</div>
        </div>
      ))}
    </div>
  )
}

