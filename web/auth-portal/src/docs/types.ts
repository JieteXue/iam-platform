// Public integration contract types shared by every docs section.
export type IntegrationDoc = {
  name: string
  description: string
  portal: string
  issuer: string
  account_url: string
  human_docs: string
  modes: { id: string; name: string; name_en?: string; summary: string; status?: string }[]
  recommended_mode?: string
  standard_path?: Record<string, string>
  oidc: Record<string, string | string[]>
  endpoints: { id: string; method: string; path: string; auth: string; request?: unknown; response?: unknown; max?: number }[]
  rules: { username: string; activation: string; caching: string; source_of_truth: string; errors: Record<string, string> }
  attributes?: {
    catalog: { key: string; name: string; name_en: string; attributes: { key: string; name: string; level: string; claim?: string; description: string }[] }[]
    defaults: string[]
    levels: Record<string, string>
    scope: string
    always: string[]
    endpoint: string
  }
  onboarding: { platform_team_sends: string[]; iam_team_configures: string[]; acceptance: string[] }
  quickstart: { curl: string; javascript: string; python: string }
  faq: { q: string; a: string }[]
  glossary: Record<string, string>
  changelog: { version: string; date: string; notes: string }[]
  updated: string
  template: string
}

export const METHOD_TONE: Record<string, string> = {
  GET: 'bg-[#30d158]/15 text-[#4ade80]',
  POST: 'bg-[#0a84ff]/15 text-[#64b5ff]',
  PUT: 'bg-[#ff9f0a]/15 text-[#ffb340]',
  DELETE: 'bg-[#ff453a]/15 text-[#ff6961]',
}
