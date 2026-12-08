export interface Page<T> {
  items: T[]
  total: number
  limit?: number
  offset?: number
}

export interface AdminUser {
  id: string
  username: string
  display_name: string
  email: string
  employee_id?: string
  status: 'active' | 'pending' | 'disabled' | string
  email_verified: boolean
  last_login_at?: string
  created_at: string
}

export interface Platform {
  id: string
  code: string
  name: string
  status?: string
  description?: string
  super_admin_role_id?: string
  primary_owner_id?: string
}

export interface APIToken {
  id: string
  user_id: string
  name: string
  prefix: string
  platform_ids: string[]
  platform_names?: string[]
  scopes: string[]
  integration_grants?: { platform_id: string; actions: string[] }[]
  created_at: string
  last_used_at?: string
  expires_at?: string
}

export interface PlatformRequest {
  id: string
  kind: 'platform' | 'platform_admin' | 'platform_attributes'
  code: string
  name: string
  reason: string
  target_platform_id?: string
  target_platform_name?: string
  decision_by_user_id?: string
  redirect_uris: string[]
  post_logout_uris: string[]
  requested_attributes?: string[] | null
  applicant_user_id: string
  applicant_username: string
  applicant_display_name: string
  status: 'pending' | 'approved' | 'rejected'
  review_note: string
  platform_id?: string
  oidc_client_id?: string
  oidc_client_secret?: string
  created_at: string
  decided_at?: string
}

export interface Role {
  id: string
  code: string
  name: string
  description?: string
  is_super_admin?: boolean
  status?: string
  permission_count?: number
  binding_count?: number
}

export interface Permission {
  id: string
  platform_id: string
  code: string
  name: string
  resource_type: string
  action: string
  status: string
}

export interface Group {
  id: string
  code: string
  name: string
  group_type?: string
  platform_id?: string
  platform_name?: string
  parent_group_id?: string
  parent_group_name?: string
  description?: string
  status?: string
  is_public?: boolean
  member_filter?: MemberFilterInput
  member_count?: number
}

export interface MemberSource {
  inclusion_id: string
  group_id: string
  name: string
  mode: 'LIVE' | 'FROZEN' | string
}

export interface GroupInclusion {
  id: string
  target_group_id: string
  source_group_id: string
  source_group_name: string
  source_group_code: string
  source_group_type: string
  source_platform?: string
  mode: 'LIVE' | 'FROZEN' | string
  member_count: number
  created_by: string
  created_at: string
  updated_at: string
}

export interface LegacyMemberFilter {
  q?: string
  employee_id_prefix?: string
  employee_id_from?: string
  employee_id_to?: string
  source_group_id?: string
  platform_id?: string
}

export interface FilterTemplate {
  id: string
  name: string
  member_filter: MemberFilterInput
  platform_id?: string | null
  created_by?: string
  created_at?: string
  updated_at?: string
}

export type MemberFilterInput = import('../filter/types').FilterGroup | LegacyMemberFilter
/** Kept as an alias for the one-time "add by filter" helper. */
export type GroupMemberFilter = MemberFilterInput

export interface AuditEntry {
  id: number
  actor: string
  action: string
  subject_type: string
  subject_id?: string
  detail?: Record<string, unknown>
  created_at: string
}

export interface Binding {
  id: string
  group_id: string
  group_code: string
  group_name: string
  platform_id: string
  role_id: string
  role_code: string
  role_name: string
  scope_type: 'GLOBAL' | 'ORGANIZATION' | 'PROJECT' | 'RESOURCE' | string
  scope_id?: string
  status: string
  created_at: string
}

export interface UserBinding {
  id: string
  user_id: string
  username: string
  display_name: string
  platform_id: string
  platform_code: string
  role_id: string
  role_code: string
  role_name: string
  scope_type: string
  scope_id?: string
  status: string
}

export interface GroupMember {
  user_id: string
  username: string
  display_name: string
  email: string
  joined_at: string
  status: string
  direct?: boolean
  sources?: MemberSource[]
}

export interface PlatformOwner {
  user_id: string
  username: string
  display_name: string
  email: string
  since: string
  primary: boolean
}

export type AttributeLevel = 'L1' | 'L2' | 'L3' | 'L4'

export interface AttributeDef {
  key: string
  name: string
  category: string
  level: AttributeLevel
  claim?: string
  api_path?: string
  description: string
  since: string
}

export interface AttributeGroup {
  key: string
  name: string
  name_en: string
  attributes: AttributeDef[]
}

export interface AttributeCatalog {
  categories: { key: string; name: string; name_en: string }[]
  groups: AttributeGroup[]
  defaults: string[]
  levels: Record<string, string>
}

export interface PlatformOIDC {
  client_id: string
  exists: boolean
  issuer: string
  redirect_uris: string[]
  post_logout_uris: string[]
  web_origins: string[]
  client_secret: string
  /** null means legacy: the platform still receives the full profile. */
  attributes: string[] | null
  claims: string[]
  pending_attributes: { request_id: string; attributes: string[] } | null
  scope: string
  catalog: AttributeGroup[]
  tiers: Record<string, string>
  applied?: boolean
  pending?: boolean
  request_id?: string
}

export interface NotifyProviderConfigView {
  host: string
  port: number
  username?: string
  from: string
  tls: string
}

/** SMTP server a platform sends its transactional mail through. */
export interface NotifyProvider {
  id: string
  name: string
  type: string
  /** null for the shared global provider. */
  platform_id: string | null
  config: NotifyProviderConfigView
  password_set: boolean
  enabled: boolean
  created_by?: string
  created_at: string
  updated_at: string
}

/** Flat write shape; the client nests it into config{}. */
export interface NotifyProviderInput {
  name: string
  host: string
  port: number
  username?: string
  password?: string
  from: string
  tls: 'starttls' | 'implicit' | 'none'
}

export interface NotifyProviderTestResult {
  ok: boolean
  /** Coarse code: auth_failed | dial_failed | tls_failed | timeout | send_failed. */
  error?: string
  duration_ms: number
}


export interface PlatformSummary {
  platform: Platform
  roles: Role[]
  permissions: Permission[]
  resources: { id: string; code: string; name: string }[]
  groups: Group[]
  group_total: number
}

export interface IntegrationInfo {
  platform_id: string
  platform_code: string
  platform_name: string
  actions: string[]
}

export interface IntegrationResource {
  type: string
  verbs: string[]
}
export interface PlatformIntegration {
  platform_id: string
  platform_code?: string
  platform_name?: string
  base_url: string
  audience: string
  capabilities: { profile: boolean; resources: IntegrationResource[] }
  status: 'active' | 'disabled'
}
