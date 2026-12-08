export interface Resource {
  type: string
  id: string
}

export interface CheckRequest {
  user_id?: string
  /** May replace user_id; IAM resolves issuer+subject to an IAM user. */
  issuer?: string
  subject?: string
  platform: string
  resource: Resource
  action: string
  context?: Record<string, unknown>
}

export interface PermissionSource {
  type: 'USER' | 'GROUP'
  binding_id: string
  group_id?: string
  group_name?: string
  role_code: string
  role_name: string
  scope_type: string
  scope_id?: string
}

export interface Decision {
  allowed: boolean
  decision_id: string
  user_id: string
  platform: string
  resource_type: string
  resource_id: string
  action: string
  reason: string
  policy_version: number
  sources?: PermissionSource[]
}

export interface IamMeta {
  service: string
  api_version: string
  server_version?: string
  authz_engine?: string
  registration_mode?: string
  capabilities?: string[]
  limits?: Record<string, number>
}

export interface ResolvedUser {
  user_id: string
  username: string
  display_name: string
  status: 'active' | 'pending' | 'disabled'
}
