# API 约定（IAM v1）

> 面向所有调用方：业务平台（服务客户端）、管理员、以及未来的界面。
> 目标：同一套规则贯穿所有接口，新增接口照抄即可。

## 1. 基础

| 项 | 约定 |
|---|---|
| Base URL | `https://iam.example.com`（本地 `http://localhost:8080`） |
| 版本 | 路径版本 `/api/v1/...`；破坏性变更升 `/api/v2`，v1 只做加法 |
| 编码 | JSON（UTF-8），`Content-Type: application/json` |
| 命名 | 字段 `snake_case`；资源复数（`/users`、`/platforms`）；动作用子路径（`/disable`） |
| ID | UUID 字符串；路径参数必须是合法 UUID，否则 `400 invalid_id` |
| 时间 | RFC3339（如 `2026-11-26T09:00:00+08:00`）；请求里的时间过滤用 RFC3339 |
| 关联ID | 响应头回显 `X-Request-Id`，排查问题时带上 |
| 大小限制 | 请求体 1 MB；导入单次 ≤ 2000 行，名单 ≤ 10000 行 |

## 2. 调用方（audience）与认证

| audience | 认证 | 前缀 | 用途 |
|---|---|---|---|
| 服务客户端 | `Bearer` + realm role `iam-service`，并受 `OIDC_CLIENT_PLATFORMS` 白名单限制 | `/api/v1/authorization/**`、`/users/{id}/effective-*` | 业务平台做授权判定 |
| 已登录用户 | 任意有效 Keycloak token | `/api/v1/me/**` | 个人资料、我的权限 |
| 平台所有者 | 平台 `super_admin` 绑定 | `/api/v1/platform-admin/{platformId}/**` | 平台内管理 |
| 全局管理员 | realm role `iam-admin` | `/api/v1/**` | 全局管理 |
| 匿名 | 无 | `/api/v1/meta`、`/public/invitations/{token}` | 探测与邀请落地 |

- `dev` 模式仅本地开发：无 token 视为全局管理员；`X-IAM-Dev-User: <username>` 模拟普通用户（此时管理接口返回 403）。
- 生产必须 `AUTH_MODE=oidc`。

## 3. 响应结构

### 单个对象

```json
{ "id": "…", "code": "teaching", "status": "active" }
```

### 集合（所有列表统一）

```json
{
  "items": [ … ],
  "total": 42,
  "limit": 20,
  "offset": 0
}
```

- 非分页的列表也保证有 `items` + `total`（`total == len(items)`）。
- 分页参数：`limit`（默认 50，上限 200）、`offset`（默认 0）、`q`（关键字）。
  规范里列出这些参数的接口是可分页的（用户、群组、成员、审计、邀请等）。
- 未列分页参数的集合接口一次性返回全部（`items` + `total`），用于角色/权限/资源/所有者等
  小集合；数据量可能增长的场景一律走分页接口。
- 分页响应的 `total` 是**过滤后的总数**，不是当前页条数。

### 分组响应

少数接口在 `items` 之外带上下文（如 `user_id`、`platform`、`global_admin`），规则不变。

## 4. 错误

```json
{ "error": { "code": "validation_failed", "message": "code and name are required" } }
```

| HTTP | code | 含义 | 调用方建议 |
|---|---|---|---|
| 400 | `invalid_json` / `invalid_id` / `invalid_query` | 请求格式错误 | 修请求，不要重试 |
| 401 | `unauthorized` | 无 token / token 无效或过期 | 重新取 token |
| 403 | `forbidden` / `pending_approval` / `user_disabled` / `registration_closed` | 身份有效但无权限 | 不要重试，提示用户 |
| 404 | `not_found` | 资源不存在 | 不要重试 |
| 409 | `conflict` | 唯一键冲突 | 不要重试，按业务处理 |
| 422 | `validation_failed` | 语义错误（字段缺失/非法状态） | 不要重试 |
| 500 | `internal_error` | 未预期错误 | 可重试（退避） |
| 503 | `authorization_unavailable` | 授权引擎不可用 | **必须按拒绝处理**，可短期重试 |

服务端日志会打印 `api error <METHOD> <path>`，配合 `X-Request-Id` 定位。

## 5. 授权语义（业务平台必须知道）

- **默认拒绝**：用户 `pending`/`disabled`、平台停用、无匹配绑定、引擎错误 → `allowed=false`。
- 判定请求必须带：`platform`（平台编码）、`action`（权限码）、可选 `resource{type,id}`，
  以及身份：`user_id` 或 `issuer` + `subject`（服务端解析成 IAM 用户）。
- 服务客户端可用 `POST /api/v1/identity/resolve` 把 Keycloak `sub` 换成 IAM `user_id`。
- `allowed=true` 时返回 `sources`（哪个群组/直接绑定、哪个角色、什么范围）和 `policy_version`。
- `policy_version` 单调递增；业务方如果缓存判定结果，可用它判断缓存是否需要失效。
- 业务方**不要**解析 JWT 里的角色来判断业务权限；JWT 只证明"你是谁"。

## 6. 生命周期与状态

| 对象 | 状态 | 停用后的效果 |
|---|---|---|
| 用户 | `pending` / `active` / `disabled` | 判定一律 DENY |
| 平台 | `active` / `disabled` | 该平台所有判定 DENY |
| 群组 | `active` / `disabled` | 群组贡献的授权立即失效（成员/绑定保留） |
| 角色 | `active` / `disabled` | 该角色不再授权（`super_admin` 不可停用） |
| 权限 | `active` / `disabled` | 判定不再命中该权限 |
| 资源 | `active` / `disabled` | 以该资源为作用域的检查 DENY |

停用是逻辑删除，恢复后立即生效；所有状态变更都会推进授权版本（缓存失效）。

## 7. 批量导入

- 逐行返回结果：`{"items":[{"key":"…","status":"created|exists|error","id":"…","error":"…"}]}`
- 单行错误不影响其他行；调用方应按 `status` 区分处理。
- 导入是**非幂等**的：重复导入会得到 `exists`（或冲突），不会重复建对象。

## 8. 幂等与重试

- 目前写接口**没有** `Idempotency-Key`；重试写请求前请先查询是否已生效（例如按 `code` 搜索）。
- 读接口与授权判定可安全重试；建议指数退避（100ms 起，最多 3 次）。
- `503 authorization_unavailable` 必须按"拒绝"处理，不能当作"允许"。

## 9. 版本与兼容

- v1 内只做**加法**：新增字段、新增可选参数、新增接口。调用方必须忽略未知字段。
- 字段语义变更、删除字段、修改错误码含义 → 升 `v2`，v1 至少保留一个发布周期并标记 `deprecated`。
- 规范以 `api/openapi.yaml` 为准；服务端有 `TestOpenAPICoversRoutes` 保证路由与规范不漂移。

## 10. 新增接口的自检清单

1. 归入正确 audience（`routes_admin/self/platform_admin/service.go`）。
2. 列表返回 `items/total`（+ 分页参数），支持 `q` 时写进规范。
3. 错误只用 `ErrNotFound/ErrConflict/ErrValidation/ErrForbidden`，由 `s.fail` 映射。
4. 写操作写审计并推进授权版本。
5. 平台/群组归属校验只走统一 helper（`requirePlatformAdmin`、`GroupIsVisibleSource`），不手写比较。
6. 更新 `api/openapi.yaml` 与相关 docs；跑 `go test ./internal/api -run TestOpenAPICoversRoutes`。
