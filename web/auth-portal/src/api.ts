import { authorizedFetch } from './auth'

const BASE = import.meta.env.VITE_API_BASE ?? '/api/v1'

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export async function getJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await authorizedFetch(BASE + path, {
    ...init,
    headers: { 'Content-Type': 'application/json', ...(init?.headers ?? {}) },
  })
  if (!res.ok) {
    let code = `http_${res.status}`
    let message = `Request failed (${res.status})`
    try {
      const body = (await res.json()) as { error?: { code?: string; message?: string } }
      code = body.error?.code ?? code
      message = body.error?.message ?? message
    } catch {
      /* ignore */
    }
    throw new ApiError(res.status, code, message)
  }
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

export interface ProfileResponse {
  user: {
    id: string
    username: string
    display_name: string
    email: string
    employee_id?: string
    status: string
    email_verified: boolean
    created_at: string
  }
  profile?: {
    first_name: string
    last_name: string
    chinese_name: string
    employee_id: string
  }
  created: boolean
  identity: { global_admin: boolean; issuer: string; subject: string }
}

export interface Membership {
  id: string
  code: string
  name: string
  roles: { role_code: string; role_name: string; is_super_admin: boolean; scope_type: string }[]
}

export interface RegistrationInfo {
  mode: string
  registration_enabled: boolean
  allowed_email_domains: string[]
  require_employee_id: boolean
  registration_url: string
  login_url: string
  account_url?: string
}

export interface JoinCodeInfo {
  valid: boolean
  code: string
  name: string
  platform: { code: string; name: string }
  require_approval: boolean
  remaining_uses: number
  expires_at?: string
  registration_url: string
  login_url: string
}

export interface JoinRegistrationResult {
  next: 'login' | 'wait_approval'
  message: string
  registration_url: string
  login_url: string
  require_approval: boolean
}

export interface LinkedIdentity {
  provider: string
  username: string
  subject: string
  profile_url?: string
  avatar_url?: string
  can_star?: boolean
}

export interface LinkedIdentitiesResponse {
  items: LinkedIdentity[]
  providers?: Record<string, { available?: boolean }>
}

export const getLinkedIdentities = () => getJSON<LinkedIdentitiesResponse>('/me/linked-identities')

export interface GitHubConnection {
  configured: boolean
  connected: boolean
  login: string
  avatar_url: string
  profile_url: string
  scopes: string
  can_star: boolean
  needs_reconnect: boolean
  legacy_connected: boolean
  legacy_login: string
}

export const getGitHubConnection = () => getJSON<GitHubConnection>('/github/connection')
export const startGitHubConnect = (returnTo: string) =>
  getJSON<{ authorize_url: string }>('/github/connect', { method: 'POST', body: JSON.stringify({ return_to: returnTo }) })
export const disconnectGitHub = () => getJSON<void>('/github/disconnect', { method: 'POST' })


export const unlinkLinkedIdentity = (provider: string) =>
  getJSON<void>(`/me/linked-identities/${encodeURIComponent(provider)}/unlink`, { method: 'POST' })
