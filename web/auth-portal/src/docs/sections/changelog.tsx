import type { IntegrationDoc } from '../types'

export function DocChangelog({ doc }: { doc: IntegrationDoc }) {
  return (
    <div className="relative pl-4">
      <div className="absolute bottom-2 left-[5px] top-2 w-[1px] bg-white/10" />
      {doc.changelog.map((entry) => (
        <div key={entry.version} className="relative pb-3 last:pb-0">
          <span className="absolute -left-4 top-1 h-[9px] w-[9px] rounded-full bg-[#0a84ff] ring-4 ring-[#0a84ff]/15" />
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-mono text-[12px] text-white">v{entry.version}</span>
            <span className="text-[11px] text-[#6e6e73]">{entry.date}</span>
          </div>
          <p className="mt-0.5 text-[12px] text-[#a1a1a6]">{entry.notes}</p>
        </div>
      ))}
    </div>
  )
}

