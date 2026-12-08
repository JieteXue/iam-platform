import { getJSON } from './client'
import type {
  APIToken,
  Page,
} from './types'

/** tokens endpoints — merged into `api` by index.ts. */
export const tokensApi = {
  myAPITokens: () => getJSON<Page<APIToken>>('/me/api-tokens'),

  createAPIToken: (body: { name?: string; expires_in_days?: number; platform_ids?: string[]; scopes?: string[]; integration_grants?: { platform_id: string; actions: string[] }[] }) =>
    getJSON<{ token: APIToken; secret: string; usage: string }>('/me/api-tokens', { method: 'POST', body: JSON.stringify(body) }),

  renameAPIToken: (id: string, name: string) =>
    getJSON<APIToken>(`/me/api-tokens/${id}`, { method: 'PATCH', body: JSON.stringify({ name }) }),

  regenerateAPIToken: (id: string) =>
    getJSON<{ token: APIToken; secret: string }>(`/me/api-tokens/${id}/regenerate`, { method: 'POST' }),

  deleteAPIToken: (id: string) => getJSON<{ status: string }>(`/me/api-tokens/${id}`, { method: 'DELETE' }),
}
