import { getJSON } from './client'
import type {
  AdminUser,
  Page,
} from './types'

/** Result of comparing the IAM row with its Keycloak projection. */
export interface ProfileSyncResult {
  subject: string
  changed: string[]
  dry_run: boolean
  profile: {
    first_name: string
    last_name: string
    chinese_name: string
    employee_id: string
    email: string
    github_login: string
  }
}

/** users endpoints — merged into `api` by index.ts. */
export const usersApi = {
  users: (q: string, status: string, offset = 0) =>
    getJSON<Page<AdminUser>>(`/users?q=${encodeURIComponent(q)}&status=${status}&limit=100&offset=${offset}`),

  approveUser: (id: string) => getJSON<void>(`/users/${id}/approve`, { method: 'POST' }),

  disableUser: (id: string) => getJSON<void>(`/users/${id}/disable`, { method: 'POST' }),

  enableUser: (id: string) => getJSON<void>(`/users/${id}/enable`, { method: 'POST' }),

  userMemberships: (userId: string) =>
    getJSON<{ items: { platform_id: string; platform_code: string; platform_name: string; role_id: string; role_code: string; role_name: string; scope_type: string }[] }>(
      `/users/${userId}/memberships`,
    ),

  // Re-projects one user's IAM row onto Keycloak. `dry_run` reports the diff
  // without writing; an empty `changed` means the two sides already agree.
  syncUserProfile: (userId: string, body: { dry_run?: boolean; include_github?: boolean } = {}) =>
    getJSON<ProfileSyncResult>(`/users/${userId}/profile/sync`, { method: 'POST', body: JSON.stringify(body) }),

  platformUsers: (platformId: string, q = '') =>
    getJSON<Page<AdminUser>>(`/platform-admin/${platformId}/users?q=${encodeURIComponent(q)}&limit=20`),
}
