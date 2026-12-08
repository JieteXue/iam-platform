import { useEffect, useState } from 'react'
import { getJSON } from '../api'
import { Button } from '../components/ui/button'
import { cn } from '../lib/utils'
import { Spinner, go } from './components'
import { DocAttributes } from './sections/attributes'
import { DocChangelog } from './sections/changelog'
import { DocFAQ, DocCLI } from './sections/faq'
import { DocOIDC, DocAuth, DocTemplate } from './sections/oidc'
import { DocMachine, DocOverview, DocQuickstart } from './sections/overview'
import { DocGlossary, DocRules } from './sections/rules'
import { DocGitHubStar } from './sections/star'
import type { IntegrationDoc } from './types'

const DOC_SECTIONS: { id: string; title: string; group: string }[] = [
  { id: 'overview', title: 'Overview', group: 'Start' },
  { id: 'machine', title: 'Machine / AI entry', group: 'Start' },
  { id: 'quickstart', title: 'Quickstart', group: 'Start' },
  { id: 'oidc', title: 'OIDC sign-in', group: 'Integrate' },
  { id: 'star', title: 'GitHub starring', group: 'Integrate' },
  { id: 'attributes', title: 'Shared attributes', group: 'Integrate' },
  { id: 'auth', title: 'Authorization API', group: 'Integrate' },
  { id: 'template', title: 'Integration form', group: 'Integrate' },
  { id: 'cli', title: 'Command line', group: 'Integrate' },
  { id: 'rules', title: 'Rules and errors', group: 'Reference' },
  { id: 'glossary', title: 'Glossary', group: 'Reference' },
  { id: 'faq', title: 'FAQ', group: 'Reference' },
  { id: 'changelog', title: 'Changelog', group: 'Reference' },
]


function DocsView({ section }: { section: string }) {
  const [doc, setDoc] = useState<IntegrationDoc | null>(null)
  const [error, setError] = useState('')
  const [find, setFind] = useState('')

  useEffect(() => {
    void (async () => {
      try {
        setDoc(await getJSON<IntegrationDoc>('/public/integration'))
      } catch {
        setError('Could not load the integration contract')
      }
    })()
  }, [])

  const active = DOC_SECTIONS.some((item) => item.id === section) ? section : 'overview'
  const index = DOC_SECTIONS.findIndex((item) => item.id === active)
  const prev = DOC_SECTIONS[index - 1]
  const next = DOC_SECTIONS[index + 1]
  const groups = [...new Set(DOC_SECTIONS.map((item) => item.group))]

  if (error) {
    return (
      <div className="glass-panel mx-auto w-full max-w-[420px] p-8 text-center">
        <p className="text-[15px] text-[#ff6961]">{error}</p>
        <Button variant="secondary" className="mt-6 w-full" onClick={() => go('#/login')}>Back to sign in</Button>
      </div>
    )
  }
  if (!doc) return <Spinner className="mx-auto" />

  return (
    <>
      <aside className="hidden shrink-0 md:fixed md:inset-y-0 md:left-0 md:z-20 md:block md:w-[280px] md:p-3">
        <div className="glass glass-dark flex h-full flex-col overflow-hidden rounded-[20px]" data-kind="dark">
          <div className="flex items-center gap-2 px-4 pb-3 pt-4">
            <span className="grid h-7 w-7 place-items-center rounded-[8px] bg-white/[0.1] ring-1 ring-white/10"><img src="/brand/iam-mark-ui.png" alt="" className="h-[18px] w-[18px]" /></span>
            <div className="min-w-0">
              <div className="truncate text-[13px] font-medium text-[#d1d1d6]">IAM Docs</div>
              <div className="truncate text-[10px] text-[#6e6e73]">Platform integration · v{doc.changelog[0]?.version ?? 1}</div>
            </div>
          </div>
          <div className="px-3 pb-2">
            <button
              className="flex w-full items-center gap-1.5 rounded-[9px] px-2 py-1.5 text-[12px] text-[#8e8e93] transition-colors hover:bg-white/[0.06] hover:text-white"
              onClick={() => go('#/login')}
            >
              ← Back to sign in
            </button>
          </div>
          <div className="px-3 pb-2">
            <div className="relative">
              <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[#6e6e73]">⌕</span>
              <input
                value={find}
                onChange={(e) => setFind(e.target.value)}
                placeholder="Find a section"
                className="h-7 w-full rounded-[8px] bg-white/[0.06] pl-7 pr-2 text-[12px] text-white outline-none ring-1 ring-white/[0.05] placeholder:text-[#6e6e73] focus:ring-2 focus:ring-[#0a84ff]/40"
              />
            </div>
          </div>
          <nav className="min-h-0 flex-1 space-y-5 overflow-y-auto px-3 pb-4">
            {groups.map((group) => {
              const matches = DOC_SECTIONS.filter((item) => item.group === group && item.title.toLowerCase().includes(find.trim().toLowerCase()))
              if (matches.length === 0) return null
              return (
              <div key={group}>
                <div className="px-2 pb-1 text-[11px] font-medium text-[#6e6e73]">{group}</div>
                {matches.map((item) => (
                  <button
                    key={item.id}
                    className={cn(
                      'flex w-full items-center rounded-[9px] px-2.5 py-[6px] text-left text-[13px] transition-colors',
                      item.id === active
                        ? 'nav-active text-white'
                        : 'text-[#a1a1a6] hover:bg-white/[0.07] hover:text-white',
                    )}
                    onClick={() => go(`#/docs/${item.id}`)}
                  >
                    {item.title}
                  </button>
                ))}
              </div>
              )
            })}
            {find.trim() && DOC_SECTIONS.every((item) => !item.title.toLowerCase().includes(find.trim().toLowerCase())) && (
              <p className="px-2 text-[12px] text-[#6e6e73]">No section matches “{find.trim()}”.</p>
            )}
          </nav>
        </div>
      </aside>

      <main data-docs className="min-w-0 flex-1 md:ml-[280px]">
        <div className="mx-auto w-full max-w-[1080px] px-5 py-6 md:px-10 md:py-8">
          <div className="mb-3 flex gap-1 overflow-x-auto pb-1 md:hidden">
            {DOC_SECTIONS.map((item) => (
              <button
                key={item.id}
                className={cn(
                  'shrink-0 rounded-full px-3 py-1 text-[12px] transition',
                  item.id === active ? 'bg-[#0a84ff]/15 text-white ring-1 ring-[#0a84ff]/25' : 'text-[#8e8e93] hover:text-white',
                )}
                onClick={() => go(`#/docs/${item.id}`)}
              >
                {item.title}
              </button>
            ))}
          </div>
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-white/[0.07] pb-3">
            <h1 className="text-[20px] font-semibold tracking-[-0.015em] text-white">
              {DOC_SECTIONS[index]?.title ?? 'Overview'}
            </h1>
            <div className="flex items-center gap-3">
              <span className="font-mono text-[11px] text-[#6e6e73]">Updated {doc.updated}</span>
              {/* Leaving docs is not "previous section" — say what it does. */}
              <button className="text-[12px] text-[#8e8e93] transition hover:text-white md:hidden" onClick={() => go('#/login')}>
                Back to sign in
              </button>
            </div>
          </div>

          {active === 'overview' ? <DocOverview doc={doc} /> : null}
          {active === 'machine' ? <DocMachine /> : null}
          {active === 'quickstart' ? <DocQuickstart doc={doc} /> : null}
          {active === 'oidc' ? <DocOIDC doc={doc} /> : null}
          {active === 'star' ? <DocGitHubStar doc={doc} /> : null}
          {active === 'attributes' ? <DocAttributes doc={doc} /> : null}
          {active === 'auth' ? <DocAuth doc={doc} /> : null}
          {active === 'template' ? <DocTemplate doc={doc} /> : null}
          {active === 'cli' ? <DocCLI /> : null}
          {active === 'rules' ? <DocRules doc={doc} /> : null}
          {active === 'glossary' ? <DocGlossary doc={doc} /> : null}
          {active === 'faq' ? <DocFAQ doc={doc} /> : null}
          {active === 'changelog' ? <DocChangelog doc={doc} /> : null}

          <div className="mt-8 flex items-center justify-between gap-2 border-t border-white/[0.07] pt-3">
            {prev ? (
              <button className="text-[12px] text-[#0a84ff] hover:underline" onClick={() => go(`#/docs/${prev.id}`)}>
                ← {prev.title}
              </button>
            ) : <span />}
            {next ? (
              <button className="text-[12px] text-[#0a84ff] hover:underline" onClick={() => go(`#/docs/${next.id}`)}>
                {next.title} →
              </button>
            ) : <span />}
          </div>
        </div>
      </main>
    </>
  )
}



export { DocsView }
