import type { CheckRequest, Decision, IamMeta, ResolvedUser } from './types.js'

export interface TokenSource {
  getToken(): Promise<string>
}

export interface ClientCredentialsOptions {
  tokenUrl: string
  clientId: string
  clientSecret: string
  scopes?: string[]
  fetchImpl?: typeof fetch
  timeoutMs?: number
}

export class ClientCredentialsTokenSource implements TokenSource {
  private readonly fetchImpl: typeof fetch
  private readonly timeoutMs: number
  private token = ''
  private expiresAt = 0

  constructor(private readonly options: ClientCredentialsOptions) {
    this.fetchImpl = options.fetchImpl ?? fetch
    this.timeoutMs = options.timeoutMs ?? 10_000
  }

  async getToken(): Promise<string> {
    if (this.token && Date.now() < this.expiresAt - 30_000) return this.token
    const body = new URLSearchParams({
      grant_type: 'client_credentials',
      client_id: this.options.clientId,
      client_secret: this.options.clientSecret,
    })
    if (this.options.scopes?.length) body.set('scope', this.options.scopes.join(' '))

    const res = await this.request(this.options.tokenUrl, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body,
    })
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`IAM token request failed (${res.status}): ${text}`)
    }
    const data = (await res.json()) as { access_token?: string; expires_in?: number }
    if (!data.access_token) throw new Error('IAM token response has no access_token')
    this.token = data.access_token
    this.expiresAt = Date.now() + (data.expires_in ?? 60) * 1000
    return this.token
  }

  private request(input: string, init: RequestInit): Promise<Response> {
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), this.timeoutMs)
    return this.fetchImpl(input, { ...init, signal: controller.signal }).finally(() => clearTimeout(timer))
  }
}

export class IamApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message)
    this.name = 'IamApiError'
  }
}

export interface IamClientOptions {
  baseUrl: string
  tokenSource?: TokenSource
  fetchImpl?: typeof fetch
  timeoutMs?: number
}

export class IamClient {
  private readonly baseUrl: string
  private readonly fetchImpl: typeof fetch
  private readonly timeoutMs: number

  constructor(private readonly options: IamClientOptions) {
    this.baseUrl = options.baseUrl.replace(/\/+$/, '')
    this.fetchImpl = options.fetchImpl ?? fetch
    this.timeoutMs = options.timeoutMs ?? 10_000
  }

  /** Fetches /api/v1/meta (anonymous): version, capabilities and limits. */
  async meta(): Promise<IamMeta> {
    const res = await this.request(this.baseUrl + '/api/v1/meta', { method: 'GET' })
    const text = await res.text()
    if (!res.ok) throw new Error(`IAM meta failed (${res.status}): ${text}`)
    return JSON.parse(text) as IamMeta
  }

  /** Maps a Keycloak (issuer, subject) pair to an IAM user. */
  async resolveIdentity(issuer: string, subject: string): Promise<ResolvedUser> {
    return this.post<ResolvedUser>('/api/v1/identity/resolve', { issuer, subject })
  }

  async check(request: CheckRequest): Promise<Decision> {
    return this.post<Decision>('/api/v1/authorization/check', request)
  }

  async checkBatch(requests: CheckRequest[]): Promise<Decision[]> {
    if (requests.length === 0) throw new Error('at least one check is required')
    if (requests.length > 100) throw new Error('at most 100 checks per batch')
    const data = await this.post<{ items: Decision[] }>('/api/v1/authorization/check-batch', { checks: requests })
    return data.items
  }

  private async post<T>(path: string, payload: unknown): Promise<T> {
    const headers: Record<string, string> = { 'Content-Type': 'application/json' }
    if (this.options.tokenSource) {
      const token = await this.options.tokenSource.getToken()
      if (token) headers.Authorization = `Bearer ${token}`
    }
    const res = await this.request(this.baseUrl + path, {
      method: 'POST',
      headers,
      body: JSON.stringify(payload),
    })
    const text = await res.text()
    if (!res.ok) {
      let code = ''
      let message = text
      try {
        const body = JSON.parse(text) as { error?: { code?: string; message?: string } }
        code = body.error?.code ?? ''
        message = body.error?.message ?? text
      } catch {
        /* keep raw text */
      }
      throw new IamApiError(res.status, code, message)
    }
    return JSON.parse(text) as T
  }

  private request(input: string, init: RequestInit): Promise<Response> {
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), this.timeoutMs)
    return this.fetchImpl(input, { ...init, signal: controller.signal }).finally(() => clearTimeout(timer))
  }
}
