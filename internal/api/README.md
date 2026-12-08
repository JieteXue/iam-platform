# internal/api

HTTP 层。只做三件事：**认证上下文 → 参数解析 → 调用 store**。业务规则留在
`internal/store`，CLI（`iam-sync`、`iam-maintenance`）和测试复用同一套逻辑。

对外约定（分页、错误码、状态、版本策略）见 `docs/reference/api-conventions.md`；
业务方接入见 `docs/guides/integration-guide.md`。

## 文件组织

```text
api.go                 Server/Options/NewWithOptions（只做装配）
routes.go              chi 装配 + 四类 audience 分组
routes_admin.go        /api/v1/**（全局管理员）
routes_self.go         /api/v1/me/**、/meta、/public/**（本人 + 匿名）
routes_platform_admin.go  /platform-admin/{platformId}/**（平台所有者）
routes_service.go      /authorization/**、/users/{id}/effective-*（服务客户端）
routes_scim.go         /scim/v2/**（IdP 同步）
routes_join_codes.go   /public/join-codes/**
routes_notify_providers.go  /api/v1/notify-providers（全局 SMTP）
routes_reports.go      /api/v1/reports/**
middleware.go          CORS
respond.go             writeJSON / writeItems / writePage / writeError / fail / decodeJSON
params.go              路径参数、平台参数、分页、服务端平台白名单
meta.go                /api/v1/meta（版本、能力、限制）
authz_engine.go        授权引擎装配（store.Check 之上的一层）
decide.go            /authorization/decide 兼容面
device.go             会话设备名推导（UA → 可读名称）
filter_validate.go    群组成员筛选规则校验（树形 + legacy）
```

### 个人面（self）

| 文件 | 职责 |
|---|---|
| `provisioning.go` | 登录身份 → IAM 用户（`provisionCaller`）、active 校验、注册/建档错误映射、属性共享裁剪 helper |
| `handlers_profile.go` | `/me/profile` 读写、姓名拆分、学号格式 |
| `handlers_invitations.go` | 邀请（创建/重发/撤销/预览/列表）、审批、发信封装（`emailSender`/`recordMailSuppressed`）与链接 helper |
| `handlers_self_views.go` | `/me/groups`、`/me/memberships`、`/me/roles`、`/me/permissions`、`/me/authorization-sources`、身份解析、注册信息 |
| `handlers_console.go` | 个人控制台：应用授权记录、活动、退出应用 |
| `handlers_console_scope.go` | 控制台数据的 token 平台范围裁剪（`appVisibleToToken` 等） |
| `handlers_api_tokens.go` | 个人 PAT |
| `handlers_sessions.go` | `/me/sessions`、登出全部、设备名记录与会话探针 |
| `handlers_sessions_admin.go` | 全局管理员按用户查会话/踢下线 |
| `handlers_session_platform.go` | 平台超管只读成员会话（按本平台客户端裁剪） |
| `handlers_linked_identities.go` | 第三方身份关联（GitHub 等） |
| `handlers_github_oauth.go` | GitHub OAuth 发起/回调/断开、`return_to` 白名单 |
| `handlers_github_connection.go` | 连接状态查询（`/me/github` 视图） |
| `handlers_github_star.go` | 仓库 star/unstar/状态、白名单与错误映射 |
| `handlers_github_admin.go` | star 仓库白名单管理（全局管理员） |

### 平台面（platform）

| 文件 | 职责 |
|---|---|
| `platform_admin_middleware.go` | `requirePlatformAdmin`、`platformGroupFor`、`tokenAllowsPlatform`、`platformIDFromPath`、`platformUserOption` |
| `platform_admin_catalog.go` | 平台概览、角色/权限/资源目录读写 |
| `platform_admin_groups.go` | 平台群组 CRUD、复制/移动、成员增删、导入导出 |
| `platform_admin_bindings.go` | 角色绑定（组/用户）、用户选择器、超管角色判定 |
| `platform_admin_self.go` | `listMyPlatforms`（`/me/platforms`） |
| `handlers_platform_*.go` | 平台管理员任命/申请、OIDC 客户端、SMTP 提供商、所有者 |
| `handlers_join_codes.go` | 加入码与加入审批 |
| `handlers_scim.go` | SCIM 装配、元数据、协议 helper 与 GLOBAL-only 闸门 |
| `handlers_scim_users.go` | SCIM 用户端点 |
| `handlers_scim_groups.go` | SCIM 群组端点（仅 GLOBAL 组） |

### 全局管理员与其他领域

| 文件 | 职责 |
|---|---|
| `handlers_identity.go` | 用户目录、身份与资料管理 |
| `handlers_roles.go` / `handlers_bindings.go` / `handlers_groups.go` | 角色、权限、绑定、全局群组 |
| `handlers_group_inclusions.go` | 群组包含与成员筛选（含来源组可见性） |
| `handlers_attributes.go` | 属性目录与属性共享申请 |
| `handlers_authz.go` | `/authorization/check`、`check-batch`、审计查询与活动流 |
| `handlers_exports.go` | CSV 导出（审计、成员、组） |
| `handlers_webhooks.go` / `handlers_notify_providers.go` / `handlers_platform_notify.go` | Webhook、SMTP 提供商 |
| `handlers_reports.go` / `handlers_status.go` / `handlers_vitals.go` | 报表、状态页、Web Vitals |
| `handlers_csp.go` / `handlers_integration.go` / `handlers_filter_templates.go` / `handlers_imports.go` | CSP 上报、接入文档与集成、筛选模板、批量导入 |

### 相邻包（拆分后）

| 包 | 文件组织 |
|---|---|
| `internal/authn` | `identities.go`（身份类型/上下文）、`middlewares.go`（`RequireAuthenticated/Admin/Service`）、`tokens.go`（PAT 与服务令牌解析） |
| `internal/store` | `provisioning.go` + `provision_username.go`/`provision_identity.go`、`invitations.go`、`join_codes.go`/`join_registrations.go`、`groups*.go`、`group_inclusions.go`/`group_sources.go`/`group_filters.go`、`webhooks.go`/`webhooks_delivery.go`/`webhooks_validate.go`、`platform_requests.go` |
| `internal/app` | `bootstrap.go`（配置/依赖装配）、`server.go`、各 worker 的 `Run*`；`cmd/*/main.go` 只做 flag 解析 |

> 命名约定：同一领域的新文件用「领域前缀_用途.go」（如 `platform_admin_groups.go`），避免与既有文件产生符号冲突；单文件不超过约 450 行。

## audience 规则

| audience | 中间件 | 能做什么 |
|---|---|---|
| admin | `auth.RequireAdmin` | 全局读写 |
| self | `auth.RequireAuthenticated` | 本人资料、我的权限；平台/组织管理路由再经各自中间件 |
| platform | `requirePlatformAdmin` | 只允许本平台 `super_admin`（全局管理员直达） |
| service | `auth.RequireService` | 授权判定；受 `OIDC_CLIENT_PLATFORMS` 白名单限制 |
| public | 无 | `/meta`、邀请预览（脱敏） |

## 新增接口的检查清单

1. 属于哪个 audience？加到对应的 `routes_*.go`，不要塞进 `routes.go`。
2. 平台归属校验用 `platformGroupFor` / `platformIDFromPath`。
3. 集合返回 `writeItems`（items+total）或 `writePage`（+limit/offset），支持 `q` 时写进规范。
4. 错误统一走 `s.fail`（`ErrNotFound/ErrConflict/ErrValidation/ErrForbidden`）。
5. 变更必须写审计（`auditAndOutbox` / `writeAudit`）。
6. 更新 `api/openapi.yaml` 与文档；`TestOpenAPICoversRoutes` 会检查路由与规范一致。

## 测试约定

- 共享环境与 HTTP 工具集中在 `testkit_test.go`：`newPlatformAdminEnv`、`decodeInto`、`apiCall`、`serve`、`newRequest`、`devPolicy`。
- 夹具工厂统一 `tk` 前缀，直接走 store：`tkPlatform(t, env, actor, code)`、`tkRole(t, env, actor, platformID, code)`、`tkGroup(t, env, actor, platformID /*nil=GLOBAL*/, code)`、`tkBinding(t, env, actor, platformID, roleID, groupID)`、`tkUserID(t, env, username)`。
- 包级测试标识符必须带文件前缀（`tk`/`mf`/`as`/`wp`…），避免同一包内重复符号；同一特性一个 `*_test.go`。
- 每个测试自带 `TRUNCATE`/`t.Cleanup`；并行 agent 请各用独立库（`iam_test_w1`…），否则互相清表。
