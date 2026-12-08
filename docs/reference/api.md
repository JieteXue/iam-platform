# API 参考（v1）

基础路径：`/api/v1`，请求与响应均为 JSON。

> 通用约定（分页、错误码、状态、版本）见 [`api-conventions.md`](./api-conventions.md)；
> 业务平台接入步骤见 [`integration-guide.md`](../guides/integration-guide.md)；
> 机器可读规范是 `api/openapi.yaml`。

## 1. 认证

### dev 模式（默认）

本地开发信任请求，管理接口的操作者从请求头读取：

```http
X-IAM-Actor: dev-admin
```

### oidc 模式

```http
Authorization: Bearer <Keycloak access token>
```

- 管理接口要求 Realm Role `iam-admin`。
- 授权检查接口要求 `iam-service` 角色或 `iam-service` 客户端身份；业务平台服务客户端按 `OIDC_CLIENT_PLATFORMS` 限制只能查询自己的平台。
- Token 通过 Keycloak JWKS 验签，校验 issuer 与有效期。

例如：

```text
OIDC_CLIENT_PLATFORMS=platform-a-api=teaching,platform-b-api=research,platform-c-api=project
```

`platform-a-api` 只能检查 `teaching` 平台；`iam-service` 和 `iam-admin` 可检查全部平台。

## 2. 错误格式

```json
{
  "error": {
    "code": "validation_failed",
    "message": "platform group cannot be bound to another platform"
  }
}
```

| HTTP | code | 含义 |
|---|---|---|
| 400 | `invalid_json` / `invalid_id` | 请求格式错误 |
| 401 | `unauthorized` | Token 缺失或无效 |
| 403 | `forbidden` | 角色不足 |
| 404 | `not_found` | 资源不存在 |
| 409 | `conflict` | 唯一约束冲突 |
| 422 | `validation_failed` | 业务校验失败 |
| 503 | `authorization_unavailable` | 授权引擎异常，默认拒绝 |

## 3. 用户与身份

| Method | Path | 功能 |
|---|---|---|
| GET | `/users?q=&status=&limit=&offset=` | 用户列表（分页） |
| POST | `/users` | 创建内部用户 |
| GET | `/users/{id}` | 用户详情 |
| PATCH | `/users/{id}` | 修改显示名 / 邮箱 |
| POST | `/users/{id}/disable` | 禁用用户 |
| POST | `/users/{id}/enable` | 重新启用 |
| POST | `/users/{id}/approve` | 审批自助注册（pending → active） |
| POST | `/users/import` | 批量导入（可带 issuer/subject 预绑定身份） |
| GET | `/users/{id}/identities` | 外部身份映射 |
| POST | `/users/{id}/identities` | 绑定 OIDC 身份 |
| GET | `/users/{id}/groups` | 用户所在群组 |

创建用户：

```bash
curl -X POST localhost:8080/api/v1/users \
  -H 'Content-Type: application/json' \
  -d '{"username":"dave","display_name":"Dave","email":"dave@example.edu"}'
```

绑定身份：

```json
{
  "issuer": "http://localhost:8081/realms/main",
  "subject": "9b0d...",
  "provider": "keycloak"
}
```

## 4. 平台

> 组织（`/organizations`、`/org-admin/**`、`/organization-types`）已在迁移 0024 移除，
> 相关路由不存在；层级关系改用群组（`/groups` 的 `parent_group_id`）。

| Method | Path | 功能 |
|---|---|---|
| GET | `/platforms` | 平台列表 |
| POST | `/platforms` | 创建平台 |
| GET | `/platforms/{id}` | 平台详情 |

```json
{"code":"teaching","name":"教学平台","owner_user_ids":["<user-uuid>"]}
```

平台生命周期（全局管理员）：

| Method | Path | 功能 |
|---|---|---|
| POST | `/platforms/{id}/disable` | 停用平台（授权检查立即变为 DENY） |
| POST | `/platforms/{id}/enable` | 恢复平台 |

## 5. 群组

| Method | Path | 功能 |
|---|---|---|
| GET | `/groups?group_type=&platform_id=&q=&limit=&offset=` | 群组列表（`group_type` 取 `GLOBAL` / `PLATFORM`；服务端搜索 + 分页） |
| POST | `/groups` | 创建群组 |
| GET | `/groups/{id}` | 群组详情 |
| PATCH | `/groups/{id}` | 修改名称 / 描述 |
| GET | `/groups/{id}/members` | 成员列表 |
| POST | `/groups/{id}/members` | 添加成员 |
| DELETE | `/groups/{id}/members/{userId}` | 移除成员 |

创建两类群组：

```json
{"code":"developers","name":"研发人员","group_type":"GLOBAL","description":"跨平台共享"}
```

```json
{"code":"teaching_ops","name":"教学运营组","group_type":"PLATFORM","platform_id":"<platform-uuid>","parent_group_id":"<optional-parent-group-uuid>"}
```

`parent_group_id` 可选：父群组必须与子群组同 `group_type` 且同平台，子群组继承祖先群组的角色绑定。

添加成员：

```json
{"user_id":"<user-uuid>","expires_at":"2027-01-01T00:00:00Z"}
```

`expires_at` 可省略。移除成员会立即撤销该群组贡献的权限。

## 6. 角色、权限、资源

| Method | Path | 功能 |
|---|---|---|
| GET | `/platforms/{id}/roles` | 平台角色 |
| POST | `/platforms/{id}/roles` | 创建角色 |
| GET | `/roles/{id}` | 角色详情 |
| GET | `/roles/{id}/permissions` | 角色权限 |
| PUT | `/roles/{id}/permissions` | 覆盖设置角色权限 |
| GET | `/platforms/{id}/permissions` | 平台权限 |
| POST | `/platforms/{id}/permissions` | 创建权限 |
| GET | `/platforms/{id}/resources` | 资源列表 |
| POST | `/platforms/{id}/resources` | 创建资源 |

设置角色权限会递增 `iam_policy_version`：

```json
{
  "permission_ids": [
    "d1010101-0000-4000-8000-000000000001",
    "d1010101-0000-4000-8000-000000000002"
  ]
}
```

创建资源：

```json
{
  "resource_type": "document",
  "code": "doc-y",
  "name": "项目 X 文档",
  "parent_id": "<project-x-uuid>"
}
```

## 7. 授权绑定

| Method | Path | 功能 |
|---|---|---|
| GET | `/group-role-bindings?group_id=&platform_id=` | 群组授权列表 |
| POST | `/group-role-bindings` | 群组授权 |
| DELETE | `/group-role-bindings/{id}` | 撤销群组授权 |
| GET | `/user-role-bindings?user_id=&platform_id=` | 用户授权列表 |
| POST | `/user-role-bindings` | 用户直接授权 |
| DELETE | `/user-role-bindings/{id}` | 撤销用户授权 |

群组授权请求：

```json
{
  "group_id": "<group-uuid>",
  "platform_id": "<platform-uuid>",
  "role_id": "<role-uuid>",
  "scope": {
    "type": "PROJECT",
    "id": "<project-uuid>"
  },
  "valid_from": "2026-11-25T00:00:00Z",
  "valid_until": "2027-11-25T00:00:00Z"
}
```

`scope.type` 可为 `GLOBAL` / `PROJECT` / `RESOURCE`；`GLOBAL` 时 `id` 必须省略。

撤销采用软撤销：`status` 置为 `revoked`，保留审计记录。

## 8. 统一权限检查

### 单次检查

`POST /authorization/check`

```json
{
  "user_id": "a1111111-1111-4111-8111-111111111111",
  "platform": "project",
  "resource": {
    "type": "project",
    "id": "e1111111-1111-4111-8111-111111111111"
  },
  "action": "task.approve"
}
```

响应：

```json
{
  "allowed": true,
  "decision_id": "0b0ee2b4-cca9-4ed6-ad8d-f88b0d104efc",
  "user_id": "a1111111-1111-4111-8111-111111111111",
  "platform": "project",
  "resource_type": "project",
  "resource_id": "e1111111-1111-4111-8111-111111111111",
  "action": "task.approve",
  "reason": "matched 1 authorization source(s)",
  "policy_version": 1,
  "sources": [
    {
      "type": "GROUP",
      "binding_id": "f1111111-1111-4111-8111-111111111113",
      "group_id": "b2222222-2222-4222-8222-222222222222",
      "group_name": "技术部",
      "role_code": "project_admin",
      "role_name": "项目管理员",
      "scope_type": "PROJECT",
      "scope_id": "e1111111-1111-4111-8111-111111111111"
    }
  ]
}
```

平台级操作可将 `resource` 留空：

```json
{"type": "", "id": ""}
```

### 批量检查

`POST /authorization/check-batch`

```json
{
  "checks": [
    {"user_id": "...", "platform": "teaching", "resource": {"type": "", "id": ""}, "action": "course.view"},
    {"user_id": "...", "platform": "research", "resource": {"type": "", "id": ""}, "action": "project.view"}
  ]
}
```

最多 100 条。返回 `{"items":[Decision...]}`。

## 8.5 自助视图（`/me`）

任何已登录用户都可以查自己的信息，服务端强制 `user = 当前身份`：

| Method | Path | 功能 |
|---|---|---|
| GET | `/me/profile` | 个人资料（首次登录会建档） |
| PATCH | `/me/profile` | 改显示名 |
| GET | `/me/platforms` | 我可管理的平台（平台超管） |
| GET | `/me/memberships` | 我在哪些平台有什么角色（所有人） |
| GET | `/me/groups?q=&limit=&offset=` | 我所在的群组 |
| GET | `/me/roles?platform=` | 我在该平台的有效角色 |
| GET | `/me/permissions?platform=` | 我在该平台的有效权限 |
| GET | `/me/authorization-sources?platform=&permission=&resource_type=&resource_id=` | 我为什么被允许/拒绝 |

创建邀请的响应：

```json
{
  "invitation": {"id":"...","email":"a@b.c","status":"pending","expires_at":"..."},
  "token": "一次性 token",
  "link": "https://iam.example.com/?invitation=<token>",
  "email_sent": true
}
```

`email_sent=false` 时附带 `email_error`（SMTP 未配置或发送失败），邀请本身仍然有效。

重发（会轮换 token 并延长有效期）：

```text
POST /invitations/{id}/resend
POST /platform-admin/{pid}/invitations/{invitationId}/resend
```

审批通过时会向用户邮箱发送"账号已开通"，响应为 `{"user": ..., "email_sent": true}`。

## 8.6 生命周期（停用 / 启用）

停用是"逻辑删除"：成员关系和绑定都保留，但授权检查立即不再命中（缓存版本同步递增）。

| Method | Path | 权限 |
|---|---|---|
| POST | `/groups/{id}/disable`、`/enable` | 全局管理员 |
| POST | `/roles/{id}/disable`、`/enable` | 全局管理员（`super_admin` 不可停用） |
| POST | `/permissions/{id}/disable`、`/enable` | 全局管理员（停用后判定不再命中该权限） |
| POST | `/resources/{id}/disable`、`/enable` | 全局管理员（资源作用域的检查会被拒绝） |
| POST | `/platforms/{id}/disable`、`/enable` | 全局管理员 |
| POST | `/platform-admin/{pid}/groups/{gid}/disable`、`/enable` | 平台所有者 |
| POST | `/platform-admin/{pid}/roles/{rid}/disable`、`/enable` | 平台所有者 |
| POST | `/platform-admin/{pid}/permissions/{pid2}/disable`、`/enable` | 平台所有者 |
| POST | `/platform-admin/{pid}/resources/{rid}/disable`、`/enable` | 平台所有者 |

## 9. 生效角色与来源

| Method | Path | 说明 |
|---|---|---|
| GET | `/users/{id}/effective-roles?platform=` | 生效角色（platform 可选） |
| GET | `/users/{id}/effective-permissions?platform=` | 最终权限（platform 必填） |
| GET | `/users/{id}/authorization-sources?platform=&permission=&resource_type=&resource_id=` | 某个权限的来源解释 |

示例：

```bash
curl 'localhost:8080/api/v1/users/a1111111-1111-4111-8111-111111111111/effective-permissions?platform=teaching'
```

```json
{
  "user_id": "...",
  "platform": "teaching",
  "items": [
    {
      "code": "user.manage",
      "name": "管理用户",
      "resource_type": "user",
      "action": "manage",
      "sources": [
        {
          "type": "GROUP",
          "binding_id": "...",
          "group_name": "研发人员",
          "role_code": "admin",
          "role_name": "管理员",
          "scope_type": "GLOBAL"
        }
      ]
    }
  ]
}
```

## 10. 审计与事件

| Method | Path | 说明 |
|---|---|---|
| GET | `/audit-logs?limit=&offset=` | 操作审计 |
| GET | `/outbox-events?limit=&status=` | Outbox 事件 |

## 11. 健康检查

| Method | Path | 说明 |
|---|---|---|
| GET | `/healthz` | 进程存活 |
| GET | `/readyz` | PostgreSQL 可用 |
| GET | `/metrics` | Prometheus 指标（内部端口，不经过 Nginx 公网路径） |
