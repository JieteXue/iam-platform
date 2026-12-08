import { CopyButton } from '../../admin/ui'
import { cn } from '../../lib/utils'
import { Callout, Card, Cards, Icon, Tab, Tabs } from '../components'
import type { IntegrationDoc } from '../types'

export function DocOverview({ doc }: { doc: IntegrationDoc }) {
  return (
    <div>
      <div className="relative overflow-hidden rounded-3xl bg-[radial-gradient(120%_130%_at_0%_0%,rgba(10,132,255,0.24),rgba(10,132,255,0.04)_45%,transparent_70%)] p-6 ring-1 ring-white/10">
        <div className="flex items-center gap-2 text-[11px] uppercase tracking-[0.18em] text-[#64b5ff]">
          <Icon path="M2.5 4.5 8 1.5l5.5 3v7L8 14.5l-5.5-3v-7Z M8 1.8v12.4 M2.7 4.6 8 7.6l5.3-3" />
          Platform integration
        </div>
        <h2 className="mt-2 text-[28px] font-semibold tracking-[-0.02em] text-white">Integrating with IAM</h2>
        <p className="mt-2 max-w-[56ch] text-[13px] leading-relaxed text-[#a1a1a6]">{doc.description}</p>
        <div className="mt-4 flex flex-wrap items-center gap-2">
          <span className="rounded-full bg-white/[0.07] px-2.5 py-1 font-mono text-[11px] text-[#c7c7cc]">v{doc.changelog[0]?.version ?? 1}</span>
          <span className="rounded-full bg-white/[0.07] px-2.5 py-1 text-[11px] text-[#8e8e93]">Updated {doc.updated}</span>
          <CopyButton text={doc.template} label="Copy form" />
        </div>
      </div>

      <h2 className="mb-2 mt-6 px-1 text-[13px] text-[#8e8e93]">How platforms connect</h2>
      <div className="grid gap-2 sm:grid-cols-3">
        {doc.modes.map((mode, index) => {
          const tones = ['from-[#0a84ff]/30', 'from-[#30d158]/30', 'from-[#bf5af2]/30']
          return (
            <div key={mode.id} className="relative overflow-hidden rounded-2xl bg-white/[0.06] p-4 ring-1 ring-white/[0.06]">
              <div className={cn('absolute inset-x-0 top-0 h-[2px] bg-gradient-to-r to-transparent', tones[index % 3])} />
              <div className="flex flex-wrap items-center gap-2">
                <span className="grid h-6 w-6 place-items-center rounded-full bg-[#0a84ff]/15 font-mono text-[11px] text-[#64b5ff]">
                  {index + 1}
                </span>
                <span className="text-[14px] font-medium text-white">{mode.name}</span>
                {mode.id === doc.recommended_mode ? (
                  <span className="rounded-full bg-[#30d158]/15 px-2 py-0.5 text-[10px] font-medium text-[#4ade80]">Recommended</span>
                ) : mode.status === 'transitional' ? (
                  <span className="rounded-full bg-white/[0.08] px-2 py-0.5 text-[10px] text-[#8e8e93]">Transitional</span>
                ) : (
                  <span className="rounded-full bg-white/[0.06] px-2 py-0.5 text-[10px] text-[#6e6e73]">Optional</span>
                )}
              </div>
              {mode.name_en ? <div className="mt-1 font-mono text-[10px] text-[#6e6e73]">{mode.name_en}</div> : null}
              <p className="mt-2 text-[12px] leading-relaxed text-[#8e8e93]">{mode.summary}</p>
            </div>
          )
        })}
      </div>

      {doc.standard_path ? (
        <div className="mt-3 rounded-2xl bg-white/[0.06] p-4 ring-1 ring-[#30d158]/15">
          <div className="text-[11px] uppercase tracking-wide text-[#4ade80]">Standard path</div>
          <ul className="mt-1.5 space-y-1 text-[12px] leading-relaxed text-[#a1a1a6]">
            <li><span className="text-[#e5e5ea]">Sign-in.</span> {doc.standard_path.authentication}</li>
            <li><span className="text-[#e5e5ea]">Permissions.</span> {doc.standard_path.authorization}</li>
            <li><span className="text-[#e5e5ea]">Accounts.</span> {doc.standard_path.accounts}</li>
            <li><span className="text-[#e5e5ea]">Transition.</span> {doc.standard_path.transition}</li>
          </ul>
        </div>
      ) : null}

    </div>
  )
}

export function DocMachine() {
  return (
    <div>
      <Cards className="grid gap-2 sm:grid-cols-3">
        <Card title="JSON" description="/api/v1/public/integration" href="/api/v1/public/integration" />
        <Card title="Markdown" description="/api/v1/public/integration.md" href="/api/v1/public/integration.md" />
        <Card title="llms.txt" description="/llms.txt" href="/llms.txt" />
      </Cards>
      <Callout>
        Discovery: <span className="font-mono">/.well-known/iam-integration.json</span>. All three views render the same contract.
      </Callout>
    </div>
  )
}

export function DocQuickstart({ doc }: { doc: IntegrationDoc }) {
  return (
    <Tabs items={['curl', 'javascript', 'python']}>
      {(['curl', 'javascript', 'python'] as const).map((key) => (
        <Tab key={key} value={key}>
          <div className="overflow-hidden rounded-xl bg-black/40 ring-1 ring-white/[0.06]">
            <div className="flex items-center justify-end border-b border-white/[0.06] px-2 py-1.5">
              <CopyButton text={doc.quickstart[key]} label="Copy" />
            </div>
            <pre className="overflow-x-auto p-3 font-mono text-[11px] leading-relaxed text-[#c7c7cc]">{doc.quickstart[key]}</pre>
          </div>
        </Tab>
      ))}
    </Tabs>
  )
}

