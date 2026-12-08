# API 一览（自动生成）

> 由 `api/openapi.yaml` 生成，请勿手工编辑。重新生成：`make api-surface`。
> 共 271 个接口。通用约定见 [`api-conventions.md`](./api-conventions.md)，接入步骤见 [`integration-guide.md`](../guides/integration-guide.md)。

## Meta（匿名）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/meta` | Service metadata and limits (anonymous) |
| POST | `/api/v1/public/csp-report` | Collect CSP Report-Only violations (public, best effort) |
| GET | `/api/v1/public/status` | Machine-readable health of IAM dependencies |
| POST | `/api/v1/public/vitals` | Report a browser Web Vitals sample (public, best effort) |

## 授权判定（服务客户端）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/authorization/check` | Check one authorization question |
| POST | `/api/v1/authorization/check-batch` | Check up to 100 authorization questions |
| POST | `/api/v1/identity/resolve` | Resolve an OIDC identity (issuer+subject) to an IAM user |
| GET | `/api/v1/users/{id}/authorization-sources` | Explain why a permission is allowed or denied |
| GET | `/api/v1/users/{id}/effective-permissions` | Effective permissions for a user on a platform |
| GET | `/api/v1/users/{id}/effective-roles` | Effective roles for a user |

## 用户与身份（全局管理员）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/users` | List users |
| POST | `/api/v1/users` | Create internal user |
| GET | `/api/v1/users/export` | Export users as CSV |
| POST | `/api/v1/users/import` | Bulk import users (optional issuer/subject pre-binding) |
| GET | `/api/v1/users/{id}` | Get user |
| PATCH | `/api/v1/users/{id}` | Update display name or email |
| POST | `/api/v1/users/{id}/approve` | Approve a self-registered (pending) account |
| POST | `/api/v1/users/{id}/disable` | Disable user (new checks immediately denied) |
| POST | `/api/v1/users/{id}/enable` | Re-enable a disabled account |
| GET | `/api/v1/users/{id}/groups` | Groups of a user |
| GET | `/api/v1/users/{id}/identities` | External identities bound to a user |
| POST | `/api/v1/users/{id}/identities` | Bind an external identity |
| GET | `/api/v1/users/{id}/memberships` | Platforms and roles an account holds (global administrator) |
| POST | `/api/v1/users/{id}/profile/sync` | Project the IAM profile onto Keycloak |

## 平台 / 角色 / 权限 / 资源（全局管理员）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/permissions/{id}/disable` | Disable a permission (checks stop matching it) |
| POST | `/api/v1/permissions/{id}/enable` | Re-enable a permission |
| GET | `/api/v1/platform-requests` | Platform request queue (global administrator) |
| POST | `/api/v1/platform-requests/{id}/approve` | Approve a platform request |
| POST | `/api/v1/platform-requests/{id}/reject` | Reject a platform request |
| GET | `/api/v1/platforms` | List platforms |
| POST | `/api/v1/platforms` | Create platform |
| GET | `/api/v1/platforms/{id}` | Get one platform |
| PATCH | `/api/v1/platforms/{id}` | Rename a platform (global administrator) |
| POST | `/api/v1/platforms/{id}/disable` | Disable a platform (global administrator only) |
| POST | `/api/v1/platforms/{id}/enable` | Re-enable a platform |
| GET | `/api/v1/platforms/{id}/owners` | List platform owners |
| POST | `/api/v1/platforms/{id}/owners` | Add a platform owner |
| DELETE | `/api/v1/platforms/{id}/owners/{userId}` | Remove a platform owner (last owner protected) |
| GET | `/api/v1/platforms/{id}/permissions` | List platform permissions |
| POST | `/api/v1/platforms/{id}/permissions` | Create platform permission |
| GET | `/api/v1/platforms/{id}/resources` | List platform resources |
| POST | `/api/v1/platforms/{id}/resources` | Create a platform resource |
| GET | `/api/v1/platforms/{id}/roles` | List platform roles |
| POST | `/api/v1/platforms/{id}/roles` | Create platform role |
| POST | `/api/v1/resources/{id}/disable` | Disable a resource (checks scoped to it are denied) |
| POST | `/api/v1/resources/{id}/enable` | Re-enable a resource |
| GET | `/api/v1/roles/{id}` | Get one role |
| POST | `/api/v1/roles/{id}/disable` | Disable a role (super_admin cannot be disabled) |
| POST | `/api/v1/roles/{id}/enable` | Re-enable a role |
| GET | `/api/v1/roles/{id}/permissions` | Role permissions |
| PUT | `/api/v1/roles/{id}/permissions` | Replace role permissions |

## 平台管理面（平台所有者）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/me/platforms` | Platforms the caller can administer |
| POST | `/api/v1/platform-admin/{platformId}/admins` | Appoint a platform administrator (primary owner only) |
| DELETE | `/api/v1/platform-admin/{platformId}/admins/{userId}` | Remove a platform administrator (primary owner only) |
| GET | `/api/v1/platform-admin/{platformId}/audit` | Platform-scoped audit trail (the path pins the platform) |
| GET | `/api/v1/platform-admin/{platformId}/bindings` | List group→role bindings inside the platform |
| POST | `/api/v1/platform-admin/{platformId}/bindings` | Bind a platform group to a platform role |
| DELETE | `/api/v1/platform-admin/{platformId}/bindings/{bindingId}` | Revoke a binding |
| GET | `/api/v1/platform-admin/{platformId}/groups` | List platform groups (server-side search and pagination) |
| POST | `/api/v1/platform-admin/{platformId}/groups` | Create a platform group |
| GET | `/api/v1/platform-admin/{platformId}/groups/export` | Export platform groups as CSV (UTF-8 BOM) |
| POST | `/api/v1/platform-admin/{platformId}/groups/import` | Bulk import platform groups (group_type is forced to PLATFORM) |
| DELETE | `/api/v1/platform-admin/{platformId}/groups/{groupId}` | Delete a platform group |
| PATCH | `/api/v1/platform-admin/{platformId}/groups/{groupId}` | Rename a platform group |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/disable` | Disable a platform group |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/duplicate` | Copy a group with its members and role bindings |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/enable` | Re-enable a platform group |
| GET | `/api/v1/platform-admin/{platformId}/groups/{groupId}/members` | List group members |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/members` | Add a member |
| GET | `/api/v1/platform-admin/{platformId}/groups/{groupId}/members/export` | Export group roster as CSV |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/members/import` | Bulk import group members (username / email / user_id) |
| DELETE | `/api/v1/platform-admin/{platformId}/groups/{groupId}/members/{userId}` | Remove a member |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/move` | Move a group (re-parent it, or lift it to the platform root) |
| GET | `/api/v1/platform-admin/{platformId}/integration` | Read this platform's API integration |
| PUT | `/api/v1/platform-admin/{platformId}/integration` | Register or update this platform's API integration |
| POST | `/api/v1/platform-admin/{platformId}/integration/test` | Exchange a token and hit GET /iam/v1/profile to verify the integration |
| GET | `/api/v1/platform-admin/{platformId}/members/{userId}/sessions` | Read-only sign-in sessions of a member, scoped to this platform |
| GET | `/api/v1/platform-admin/{platformId}/oidc` | This platform's sign-in settings (OIDC client) |
| PUT | `/api/v1/platform-admin/{platformId}/oidc` | Change the login callback / post-logout allowlists |
| POST | `/api/v1/platform-admin/{platformId}/oidc/rotate-secret` | Rotate this platform's OIDC client secret |
| GET | `/api/v1/platform-admin/{platformId}/owners` | List platform owners (read-only) |
| GET | `/api/v1/platform-admin/{platformId}/permissions` | List platform permissions |
| POST | `/api/v1/platform-admin/{platformId}/permissions` | Create a platform permission |
| DELETE | `/api/v1/platform-admin/{platformId}/permissions/{permissionId}` | Delete a permission no role grants |
| PATCH | `/api/v1/platform-admin/{platformId}/permissions/{permissionId}` | Rename a permission (code/resource/action stay) |
| POST | `/api/v1/platform-admin/{platformId}/permissions/{permissionId}/disable` | Platform admin disables one of its permissions |
| POST | `/api/v1/platform-admin/{platformId}/permissions/{permissionId}/enable` | Platform admin re-enables a permission |
| PUT | `/api/v1/platform-admin/{platformId}/primary-owner` | Hand the primary owner role to another administrator |
| GET | `/api/v1/platform-admin/{platformId}/requests` | Admin requests waiting for this platform's primary owner |
| POST | `/api/v1/platform-admin/{platformId}/requests/{requestId}/approve` | Approve an admin request (primary owner only) |
| POST | `/api/v1/platform-admin/{platformId}/requests/{requestId}/reject` | Reject an admin request (primary owner only) |
| GET | `/api/v1/platform-admin/{platformId}/resources` | List platform resources |
| POST | `/api/v1/platform-admin/{platformId}/resources` | Create a platform resource |
| POST | `/api/v1/platform-admin/{platformId}/resources/{resourceId}/disable` | Platform admin disables a resource |
| POST | `/api/v1/platform-admin/{platformId}/resources/{resourceId}/enable` | Platform admin re-enables a resource |
| GET | `/api/v1/platform-admin/{platformId}/roles` | List platform roles |
| POST | `/api/v1/platform-admin/{platformId}/roles` | Create a platform role |
| DELETE | `/api/v1/platform-admin/{platformId}/roles/{roleId}` | Delete a role nobody holds (revoke its bindings first) |
| PATCH | `/api/v1/platform-admin/{platformId}/roles/{roleId}` | Rename a platform role (the code stays) |
| POST | `/api/v1/platform-admin/{platformId}/roles/{roleId}/disable` | Disable a platform role |
| POST | `/api/v1/platform-admin/{platformId}/roles/{roleId}/enable` | Re-enable a platform role |
| GET | `/api/v1/platform-admin/{platformId}/roles/{roleId}/permissions` | Permissions granted to a role |
| PUT | `/api/v1/platform-admin/{platformId}/roles/{roleId}/permissions` | Replace the permission set of a role |
| GET | `/api/v1/platform-admin/{platformId}/summary` | Platform overview for its super administrators |
| DELETE | `/api/v1/platform-admin/{platformId}/user-bindings` | Revoke one platform role from a batch of users at one scope |
| GET | `/api/v1/platform-admin/{platformId}/user-bindings` | List direct user→role bindings inside the platform (optional user_ids) |
| POST | `/api/v1/platform-admin/{platformId}/user-bindings` | Grant one platform role to a batch of users at one scope |
| GET | `/api/v1/platform-admin/{platformId}/users` | Search users (read-only, for group membership) |

## 身份开通 / 自助 / 邀请

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/integrations/{platformCode}/invoke` | Invoke a platform's standard action as the token's owner (PAT only) |
| GET | `/api/v1/invitations` | List invitations |
| POST | `/api/v1/invitations` | Invite an email address to a platform with roles/groups (emails platform-wide invites only) |
| DELETE | `/api/v1/invitations/{id}` | Revoke a pending invitation |
| POST | `/api/v1/invitations/{id}/resend` | Rotate the invitation token, extend validity and resend the email |
| GET | `/api/v1/me/activity` | Recent audit entries about me |
| GET | `/api/v1/me/admin-requests` | Admin requests waiting for me as a primary owner |
| GET | `/api/v1/me/api-tokens` | List my personal access tokens |
| POST | `/api/v1/me/api-tokens` | Create a personal access token |
| DELETE | `/api/v1/me/api-tokens/{id}` | Delete my personal access token (gone for good) |
| PATCH | `/api/v1/me/api-tokens/{id}` | Rename a token (GitHub's "note") |
| POST | `/api/v1/me/api-tokens/{id}/regenerate` | Rotate a token's secret (old secret dies immediately) |
| GET | `/api/v1/me/applications` | Web apps I signed into (from my Keycloak sessions) |
| DELETE | `/api/v1/me/applications/{clientId}` | Sign out of one application |
| GET | `/api/v1/me/authorization-sources` | Explain why the caller is (not) allowed (same engine as /authorization/check) |
| GET | `/api/v1/me/groups` | Groups the caller belongs to (self-service, paginated) |
| GET | `/api/v1/me/directory/users/{username}` | Exact IAM username lookup for platform co-creator pickers (self-service) |
| GET | `/api/v1/me/integrations` | Platforms with an API integration a personal token may be granted (for the token picker) |
| GET | `/api/v1/me/linked-identities` | External accounts linked to me |
| POST | `/api/v1/me/linked-identities/{provider}/unlink` | Unlink one external account from me (audited) |
| GET | `/api/v1/me/memberships` | Platforms and roles the caller holds (self-service) |
| GET | `/api/v1/me/permissions` | Effective permissions of the caller in one platform |
| GET | `/api/v1/me/platform-requests` | My platform requests |
| POST | `/api/v1/me/platform-requests` | Apply for a new platform |
| GET | `/api/v1/me/profile` | Current user profile (provisions the account on first login) |
| PATCH | `/api/v1/me/profile` | Update the display name (the only self-service field owned by IAM) |
| GET | `/api/v1/me/profile/completion` | What the identity profile is still missing (works before provisioning) |
| PUT | `/api/v1/me/profile/completion` | Complete the profile and provision the account |
| GET | `/api/v1/me/roles` | Effective roles of the caller in one platform |
| GET | `/api/v1/platform-admin/{platformId}/invitations` | Platform invitations |
| POST | `/api/v1/platform-admin/{platformId}/invitations` | Invite someone to this platform (platform_id is forced to the path value) |
| DELETE | `/api/v1/platform-admin/{platformId}/invitations/{invitationId}` | Revoke an invitation of this platform |
| POST | `/api/v1/platform-admin/{platformId}/invitations/{invitationId}/resend` | Platform admin resends one of its invitations |
| GET | `/api/v1/platform-admin/{platformId}/join-codes` | List self-service join codes of this platform |
| POST | `/api/v1/platform-admin/{platformId}/join-codes` | Create a join code (activation channel) |
| POST | `/api/v1/platform-admin/{platformId}/join-codes/{joinCodeId}/disable` | Disable a join code |
| GET | `/api/v1/platform-admin/{platformId}/join-registrations` | People who used a join code |
| POST | `/api/v1/platform-admin/{platformId}/join-registrations/{registrationId}/approve` | Approve a registration (grants defaults, activates the account) |
| POST | `/api/v1/platform-admin/{platformId}/join-registrations/{registrationId}/reject` | Reject a registration (queues a rejection email) |
| GET | `/api/v1/public/integration` | Machine-readable platform integration contract (anonymous) |
| GET | `/api/v1/public/integration.md` | The same integration contract rendered as Markdown (anonymous) |
| GET | `/api/v1/public/invitations/{token}` | Public invitation preview for the registration page |
| GET | `/api/v1/public/join-codes/{code}` | Public info for a join code (anonymous) |
| POST | `/api/v1/public/join-codes/{code}/registrations` | Register an email against a join code (anonymous) |
| GET | `/api/v1/public/registration-info` | Public self-registration policy (anonymous) |

## 群组与名单

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/group-filter-templates` | List reusable smart-group rule templates |
| POST | `/api/v1/group-filter-templates` | Create or replace a rule template (administrators) |
| DELETE | `/api/v1/group-filter-templates/{id}` | Delete a rule template (administrators) |
| PATCH | `/api/v1/group-filter-templates/{id}` | Rename a rule template (administrators) |
| GET | `/api/v1/group-sources` | Groups usable as inclusion sources (global + public) |
| GET | `/api/v1/group-sources/{sourceGroupId}/members` | Read-only effective members of a visible source group |
| GET | `/api/v1/groups` | List groups |
| POST | `/api/v1/groups` | Create group |
| GET | `/api/v1/groups/export` | Export groups as CSV |
| POST | `/api/v1/groups/import` | Bulk import groups (row-level results) |
| POST | `/api/v1/groups/member-filter/preview` | Preview people matched by an advanced member filter |
| DELETE | `/api/v1/groups/{id}` | Soft-delete a group (revokes its bindings, detaches child groups) |
| GET | `/api/v1/groups/{id}` | Get group |
| PATCH | `/api/v1/groups/{id}` | Update group name/description |
| POST | `/api/v1/groups/{id}/disable` | Disable a group (its authorization stops immediately) |
| POST | `/api/v1/groups/{id}/enable` | Re-enable a group |
| GET | `/api/v1/groups/{id}/inclusions` | Groups included by this group |
| POST | `/api/v1/groups/{id}/inclusions` | Include a source group (LIVE or FROZEN) |
| DELETE | `/api/v1/groups/{id}/inclusions/{inclusionId}` | Remove an inclusion and its snapshot members |
| POST | `/api/v1/groups/{id}/inclusions/{inclusionId}/{action}` | Freeze or resume an inclusion |
| POST | `/api/v1/groups/{id}/member-filter/diff` | People a rule would add or drop for an existing group |
| POST | `/api/v1/groups/{id}/member-filter/impact` | How a rule would change an existing group's membership |
| GET | `/api/v1/groups/{id}/members` | List group members |
| POST | `/api/v1/groups/{id}/members` | Add group member |
| GET | `/api/v1/groups/{id}/members/export` | Export a group roster as CSV |
| POST | `/api/v1/groups/{id}/members/filter` | Add every person matched by a member filter |
| POST | `/api/v1/groups/{id}/members/import` | Bulk import group members (username/email/user_id) |
| DELETE | `/api/v1/groups/{id}/members/{userId}` | Remove group member |
| GET | `/api/v1/platform-admin/{platformId}/filter-templates` | List global and platform rule templates |
| POST | `/api/v1/platform-admin/{platformId}/filter-templates` | Save a platform-private rule template |
| DELETE | `/api/v1/platform-admin/{platformId}/filter-templates/{id}` | Delete a platform-private rule template |
| PATCH | `/api/v1/platform-admin/{platformId}/filter-templates/{id}` | Rename a platform-private rule template |
| GET | `/api/v1/platform-admin/{platformId}/group-sources` | Sources available to a platform administrator |
| GET | `/api/v1/platform-admin/{platformId}/group-sources/{sourceGroupId}/members` | Read-only source members |
| POST | `/api/v1/platform-admin/{platformId}/groups/member-filter/preview` | Preview filtered people in this platform |
| GET | `/api/v1/platform-admin/{platformId}/groups/{groupId}/inclusions` | Inclusions of a platform group |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/inclusions` | Include a source in a platform group |
| DELETE | `/api/v1/platform-admin/{platformId}/groups/{groupId}/inclusions/{inclusionId}` | Remove an inclusion |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/inclusions/{inclusionId}/{action}` | Freeze or resume an inclusion |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/member-filter/diff` | People a rule would add or drop for a platform group |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/member-filter/impact` | How a rule would change a platform group's membership |
| POST | `/api/v1/platform-admin/{platformId}/groups/{groupId}/members/filter` | Add filtered people to a group |

## 授权绑定

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/group-role-bindings` | List group role bindings |
| POST | `/api/v1/group-role-bindings` | Grant a role to a group |
| DELETE | `/api/v1/group-role-bindings/{id}` | Revoke a group role binding |
| GET | `/api/v1/user-role-bindings` | List user role bindings |
| POST | `/api/v1/user-role-bindings` | Grant a role directly to a user |
| DELETE | `/api/v1/user-role-bindings/{id}` | Revoke a user role binding |

## 审计与事件

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/audit-logs` | List audit logs |
| GET | `/api/v1/audit-logs/export` | Export audit events as CSV |
| GET | `/api/v1/outbox-events` | List outbox events |
| POST | `/api/v1/outbox-events/{id}/retry` | Requeue a failed outbox event |

## 健康检查

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` | Liveness |
| GET | `/metrics` | Prometheus metrics (internal port) |
| GET | `/readyz` | Readiness (PostgreSQL) |

## identity

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/attributes` | Shareable user attribute catalog |

## webhooks

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/platform-admin/{platformId}/webhooks` | Platform subscriptions |
| POST | `/api/v1/platform-admin/{platformId}/webhooks` | Create a subscription for this platform (platform_id is forced) |
| DELETE | `/api/v1/platform-admin/{platformId}/webhooks/{webhookId}` | Delete a platform subscription |
| GET | `/api/v1/platform-admin/{platformId}/webhooks/{webhookId}` | Get a platform subscription |
| PATCH | `/api/v1/platform-admin/{platformId}/webhooks/{webhookId}` | Update a platform subscription |
| GET | `/api/v1/platform-admin/{platformId}/webhooks/{webhookId}/deliveries` | Platform delivery history |
| POST | `/api/v1/platform-admin/{platformId}/webhooks/{webhookId}/deliveries/{deliveryId}/retry` | Platform admin re-queues a delivery |
| POST | `/api/v1/platform-admin/{platformId}/webhooks/{webhookId}/rotate-secret` | Rotate a platform subscription secret |
| POST | `/api/v1/platform-admin/{platformId}/webhooks/{webhookId}/test` | Test a platform subscription |
| GET | `/api/v1/webhook-events` | Supported webhook event types |
| GET | `/api/v1/webhooks` | List webhook subscriptions |
| POST | `/api/v1/webhooks` | Create a subscription (returns the signing secret once) |
| DELETE | `/api/v1/webhooks/{id}` | Delete a subscription and its delivery history |
| GET | `/api/v1/webhooks/{id}` | Get one subscription |
| PATCH | `/api/v1/webhooks/{id}` | Update url/events/enabled/max_retries/description |
| GET | `/api/v1/webhooks/{id}/deliveries` | Delivery history |
| POST | `/api/v1/webhooks/{id}/deliveries/{deliveryId}/retry` | Re-queue a delivery (typically a failed one) |
| POST | `/api/v1/webhooks/{id}/rotate-secret` | Rotate the signing secret (returns the new secret once) |
| POST | `/api/v1/webhooks/{id}/test` | Send a synchronous WEBHOOK_TEST delivery |

## notifications

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/notify-providers` | List notification providers (passwords never returned) |
| POST | `/api/v1/notify-providers` | Create an SMTP provider (platform scoped or global) |
| DELETE | `/api/v1/notify-providers/{id}` | Delete a provider |
| GET | `/api/v1/notify-providers/{id}` | Get a provider |
| PATCH | `/api/v1/notify-providers/{id}` | Update url/config/enabled (empty password keeps the existing one) |
| POST | `/api/v1/notify-providers/{id}/test` | Send a test email through the provider |
| GET | `/api/v1/platform-admin/{platformId}/notify-providers` | List this platform's SMTP providers |
| POST | `/api/v1/platform-admin/{platformId}/notify-providers` | Create an SMTP provider for this platform (platform_id is forced) |
| DELETE | `/api/v1/platform-admin/{platformId}/notify-providers/{id}` | Delete an own-platform provider (global providers are 403) |
| GET | `/api/v1/platform-admin/{platformId}/notify-providers/{id}` | Get a provider (own platform, or a global one read-only) |
| PATCH | `/api/v1/platform-admin/{platformId}/notify-providers/{id}` | Update an own-platform provider (global providers are 403) |
| POST | `/api/v1/platform-admin/{platformId}/notify-providers/{id}/test` | Send a test email through an own-platform provider (errors classified) |

## sessions

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/me/logout-all` | Terminate all my sessions |
| GET | `/api/v1/me/sessions` | My active sessions |
| DELETE | `/api/v1/me/sessions/{sessionId}` | Terminate one of my sessions |
| GET | `/api/v1/users/{id}/linked-identities` | External accounts (GitHub) linked to a user |
| POST | `/api/v1/users/{id}/logout` | Terminate all sessions of a user (audited) |
| GET | `/api/v1/users/{id}/sessions` | Active Keycloak sessions of a user |
| DELETE | `/api/v1/users/{id}/sessions/{sessionId}` | Terminate one session of a user |

## reports

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/platform-admin/{platformId}/reports/access-review` | Access review report for one platform |
| GET | `/api/v1/reports/access-review` | Quarterly access review report (all platforms or one) |

## scim

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/scim/v2/Groups` | List groups (startIndex/count/filter=displayName eq "x") |
| POST | `/api/v1/scim/v2/Groups` | Create a group |
| DELETE | `/api/v1/scim/v2/Groups/{id}` | Disable a SCIM group |
| GET | `/api/v1/scim/v2/Groups/{id}` | Get a SCIM group |
| PATCH | `/api/v1/scim/v2/Groups/{id}` | Patch a SCIM group (add/remove members) |
| GET | `/api/v1/scim/v2/ResourceTypes` | SCIM resource types |
| GET | `/api/v1/scim/v2/Schemas` | SCIM schemas |
| GET | `/api/v1/scim/v2/ServiceProviderConfig` | SCIM service provider configuration |
| GET | `/api/v1/scim/v2/Users` | List users (startIndex/count/filter=userName eq "x") |
| POST | `/api/v1/scim/v2/Users` | Create a user |
| DELETE | `/api/v1/scim/v2/Users/{id}` | Deactivate a SCIM user |
| GET | `/api/v1/scim/v2/Users/{id}` | Get a SCIM user |
| PATCH | `/api/v1/scim/v2/Users/{id}` | Patch a SCIM user (replace active/displayName, add/remove members not applicable) |

## github

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/github/callback` | GitHub OAuth callback (public; validated by signed single-use state) |
| POST | `/api/v1/github/connect` | Start the GitHub OAuth round-trip (returns an authorize URL) |
| GET | `/api/v1/github/connection` | GitHub connection and starring capability for the caller |
| POST | `/api/v1/github/disconnect` | Remove the stored GitHub token and federated identity |
| GET | `/api/v1/github/repos` | List the repository policy rows (administrators) |
| POST | `/api/v1/github/repos` | Add a repository policy row (administrators) |
| DELETE | `/api/v1/github/repos/{owner}/{name}` | Remove a repository from the allow-list (administrators) |
| GET | `/api/v1/github/starred` | Whether the caller has starred a repository |
| DELETE | `/api/v1/github/starred/{owner}/{repo}` | Unstar a repository as the caller |
| PUT | `/api/v1/github/starred/{owner}/{repo}` | Star a repository as the caller |
