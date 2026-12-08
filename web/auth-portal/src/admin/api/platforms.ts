import { getJSON } from './client'
import type {
  AttributeCatalog,
  Binding,
  NotifyProvider,
  NotifyProviderInput,
  NotifyProviderTestResult,
  Page,
  Permission,
  Platform,
  PlatformOIDC,
  PlatformOwner,
  PlatformRequest,
  PlatformSummary,
  Role,
  UserBinding,
  IntegrationInfo,
  PlatformIntegration,
} from './types'

const notifyProviderWire = (b: NotifyProviderInput) => ({
  name: b.name.trim(),
  type: 'smtp',
  config: {
    host: b.host.trim(),
    port: b.port,
    username: (b.username ?? '').trim(),
    password: b.password ?? '',
    from: b.from.trim(),
    tls: b.tls,
  },
})

/** platforms endpoints — merged into `api` by index.ts. */
export const platformsApi = {
  myPlatforms: () => getJSON<Page<Platform> & { global_admin: boolean }>('/me/platforms'),
  myIntegrations: () => getJSON<Page<IntegrationInfo>>('/me/integrations'),
  platformIntegration: (platformId: string) => getJSON<PlatformIntegration>(`/platform-admin/${platformId}/integration`),
  savePlatformIntegration: (platformId: string, body: Partial<PlatformIntegration>) =>
    getJSON<PlatformIntegration>(`/platform-admin/${platformId}/integration`, { method: 'PUT', body: JSON.stringify(body) }),
  testPlatformIntegration: (platformId: string) =>
    getJSON<{ ok: boolean; status: number }>(`/platform-admin/${platformId}/integration/test`, { method: 'POST' }),

  summary: (platformId: string) => getJSON<PlatformSummary>(`/platform-admin/${platformId}/summary`),

  owners: (platformId: string) => getJSON<Page<PlatformOwner>>(`/platform-admin/${platformId}/owners`),
  /** CSV of every group in the platform (members included where the API returns them). */

  renamePlatform: (platformId: string, name: string) =>
    getJSON<Platform>(`/platforms/${platformId}`, { method: 'PATCH', body: JSON.stringify({ name }) }),

  addPlatformAdmin: (platformId: string, userId: string) =>
    getJSON<PlatformOwner>(`/platform-admin/${platformId}/admins`, { method: 'POST', body: JSON.stringify({ user_id: userId }) }),

  removePlatformAdmin: (platformId: string, userId: string) =>
    getJSON<void>(`/platform-admin/${platformId}/admins/${userId}`, { method: 'DELETE' }),

  transferPrimaryOwner: (platformId: string, userId: string) =>
    getJSON<PlatformOwner>(`/platform-admin/${platformId}/primary-owner`, { method: 'PUT', body: JSON.stringify({ user_id: userId }) }),

  myAdminRequests: () => getJSON<Page<PlatformRequest>>('/me/admin-requests'),

  approveAdminRequest: (platformId: string, requestId: string) =>
    getJSON<{ request: PlatformRequest; admin: PlatformOwner }>(`/platform-admin/${platformId}/requests/${requestId}/approve`, { method: 'POST' }),

  rejectAdminRequest: (platformId: string, requestId: string, note: string) =>
    getJSON<PlatformRequest>(`/platform-admin/${platformId}/requests/${requestId}/reject`, { method: 'POST', body: JSON.stringify({ note }) }),

  myPlatformRequests: () => getJSON<Page<PlatformRequest>>('/me/platform-requests'),

  createPlatformRequest: (body: {
    kind?: 'platform' | 'platform_admin'
    code?: string
    name?: string
    reason?: string
    platform_code?: string
    redirect_uris?: string[]
    post_logout_uris?: string[]
    requested_attributes?: string[]
  }) =>
    getJSON<PlatformRequest>('/me/platform-requests', { method: 'POST', body: JSON.stringify(body) }),

  platformRequests: (status = 'pending') => getJSON<Page<PlatformRequest>>(`/platform-requests?status=${status}`),

  approvePlatformRequest: (id: string, body?: { requested_attributes?: string[]; note?: string }) =>
    getJSON<{ request: PlatformRequest; platform: Platform; oidc_client_id: string; oidc_client_secret: string; issuer: string }>(
      `/platform-requests/${id}/approve`,
      { method: 'POST', body: body ? JSON.stringify(body) : undefined },
    ),

  rejectPlatformRequest: (id: string, note: string) =>
    getJSON<PlatformRequest>(`/platform-requests/${id}/reject`, { method: 'POST', body: JSON.stringify({ note }) }),

  attributes: () => getJSON<AttributeCatalog>('/attributes'),

  platformOIDC: (platformId: string) => getJSON<PlatformOIDC>(`/platform-admin/${platformId}/oidc`),

  setPlatformOIDC: (
    platformId: string,
    body: { redirect_uris: string[]; post_logout_uris: string[]; attributes?: string[]; reason?: string },
  ) => getJSON<PlatformOIDC>(`/platform-admin/${platformId}/oidc`, { method: 'PUT', body: JSON.stringify(body) }),

  rotatePlatformOIDCSecret: (platformId: string) =>
    getJSON<{ client_id: string; client_secret: string }>(`/platform-admin/${platformId}/oidc/rotate-secret`, { method: 'POST' }),

  notifyProviders: (platformId: string) =>
    getJSON<{ items: NotifyProvider[] }>(`/platform-admin/${platformId}/notify-providers`),

  createNotifyProvider: (platformId: string, body: NotifyProviderInput) =>
    getJSON<NotifyProvider>(`/platform-admin/${platformId}/notify-providers`, {
      method: 'POST',
      body: JSON.stringify(notifyProviderWire(body)),
    }),

  updateNotifyProvider: (platformId: string, id: string, body: NotifyProviderInput) =>
    getJSON<NotifyProvider>(`/platform-admin/${platformId}/notify-providers/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(notifyProviderWire(body)),
    }),

  deleteNotifyProvider: (platformId: string, id: string) =>
    getJSON<void>(`/platform-admin/${platformId}/notify-providers/${id}`, { method: 'DELETE' }),

  testNotifyProvider: (platformId: string, id: string, to: string) =>
    getJSON<NotifyProviderTestResult>(`/platform-admin/${platformId}/notify-providers/${id}/test`, {
      method: 'POST',
      body: JSON.stringify({ to }),
    }),

  roles: (platformId: string) => getJSON<Page<Role>>(`/platform-admin/${platformId}/roles`),

  createRole: (platformId: string, body: { code: string; name: string; description?: string }) =>
    getJSON<Role>(`/platform-admin/${platformId}/roles`, { method: 'POST', body: JSON.stringify(body) }),

  updateRole: (platformId: string, roleId: string, body: { name: string; description?: string }) =>
    getJSON<Role>(`/platform-admin/${platformId}/roles/${roleId}`, { method: 'PATCH', body: JSON.stringify(body) }),

  deleteRole: (platformId: string, roleId: string) =>
    getJSON<void>(`/platform-admin/${platformId}/roles/${roleId}`, { method: 'DELETE' }),

  updatePermission: (platformId: string, permissionId: string, body: { name: string }) =>
    getJSON<Permission>(`/platform-admin/${platformId}/permissions/${permissionId}`, { method: 'PATCH', body: JSON.stringify(body) }),

  deletePermission: (platformId: string, permissionId: string) =>
    getJSON<void>(`/platform-admin/${platformId}/permissions/${permissionId}`, { method: 'DELETE' }),

  disablePermission: (platformId: string, permissionId: string) =>
    getJSON<Permission>(`/platform-admin/${platformId}/permissions/${permissionId}/disable`, { method: 'POST' }),

  enablePermission: (platformId: string, permissionId: string) =>
    getJSON<Permission>(`/platform-admin/${platformId}/permissions/${permissionId}/enable`, { method: 'POST' }),

  disableRole: (platformId: string, roleId: string) =>
    getJSON<Role>(`/platform-admin/${platformId}/roles/${roleId}/disable`, { method: 'POST' }),

  enableRole: (platformId: string, roleId: string) =>
    getJSON<Role>(`/platform-admin/${platformId}/roles/${roleId}/enable`, { method: 'POST' }),

  rolePermissions: (platformId: string, roleId: string) =>
    getJSON<Page<Permission>>(`/platform-admin/${platformId}/roles/${roleId}/permissions`),

  setRolePermissions: (platformId: string, roleId: string, permissionIds: string[]) =>
    getJSON<Page<Permission>>(`/platform-admin/${platformId}/roles/${roleId}/permissions`, {
      method: 'PUT',
      body: JSON.stringify({ permission_ids: permissionIds }),
    }),

  permissions: (platformId: string) => getJSON<Page<Permission>>(`/platform-admin/${platformId}/permissions`),

  createPermission: (platformId: string, body: { code: string; name: string; resource_type: string; action: string }) =>
    getJSON<Permission>(`/platform-admin/${platformId}/permissions`, { method: 'POST', body: JSON.stringify(body) }),

  bindings: (platformId: string) => getJSON<Page<Binding>>(`/platform-admin/${platformId}/bindings`),

  userBindings: (platformId: string, userIds: string[]) =>
    getJSON<Page<UserBinding>>(`/platform-admin/${platformId}/user-bindings?user_ids=${encodeURIComponent(userIds.join(','))}`),

  grantUserBindings: (platformId: string, body: { user_ids: string[]; role_id: string; scope_type: string; scope_id?: string | null }) =>
    getJSON<{ granted: number; skipped: number }>(`/platform-admin/${platformId}/user-bindings`, { method: 'POST', body: JSON.stringify(body) }),

  revokeUserBindings: (platformId: string, body: { user_ids: string[]; role_id: string; scope_type: string; scope_id?: string | null }) =>
    getJSON<{ revoked: number }>(`/platform-admin/${platformId}/user-bindings`, { method: 'DELETE', body: JSON.stringify(body) }),

  bindGroup: (platformId: string, body: { group_id: string; role_id: string; scope_type: string; scope_id?: string | null }) =>
    getJSON<Binding>(`/platform-admin/${platformId}/bindings`, { method: 'POST', body: JSON.stringify(body) }),

  revokeBinding: (platformId: string, bindingId: string) =>
    getJSON<{ status: string }>(`/platform-admin/${platformId}/bindings/${bindingId}`, { method: 'DELETE' }),
}
