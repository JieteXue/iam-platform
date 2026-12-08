# 架构设计

## 1. 设计目标

1. **账户统一**：用户只维护一个内部账户，可登录多个自主开发平台。
2. **群组管理**：支持全局、平台两类群组（可多层嵌套）。
3. **平台独立授权**：同一账户在不同平台拥有不同角色和权限。
4. **统一授权接口**：业务平台通过标准 API 查询“能不能做”，不各自实现授权逻辑。
5. **可解释、可审计**：能说明权限来自哪个群组、哪个角色、哪个范围。

规模假设：1,000–100,000 用户，多个业务平台；中规模部署。

## 2. 组件与职责

| 组件 | 技术 | 职责 | 不负责 |
|---|---|---|---|
| Keycloak | Keycloak 26 | 密码、MFA、SSO、OIDC、Token 签发 | 业务角色与资源权限 |
| IAM Core | Go | 用户、群组、平台、角色、授权关系、审计 | 登录凭据 |
| Authorization API | Go（与 Core 同进程） | 统一权限检查、批量检查、来源解释 | 业务资源操作 |
| OpenFGA | OpenFGA | 关系型授权判定 | 主数据、角色权限定义 |
| PostgreSQL | PostgreSQL 16 | IAM 业务主库、审计、Outbox | 登录会话 |
| Redis | Redis 7 | 判定缓存（可选，失败回退内存） | 事实来源 |

### 数据所有权

| 数据 | 唯一管理者 | 其他组件如何获取 |
|---|---|---|
| 密码 / MFA / 会话 | Keycloak | OIDC Token |
| 内部用户 ID | IAM Core | `issuer + subject` 映射 |
| 群组、成员关系 | IAM Core | API / OpenFGA 投影 |
| 平台、角色、权限 | IAM Core | API / OpenFGA 投影 |
| 用户/群组角色绑定 | IAM Core | API / OpenFGA 投影 |
| 资源访问判定 | IAM Authorization API | 业务平台调用 API |
| 审计 | IAM Core | 管理 API |

**OpenFGA 不是业务主数据库。** 清空 OpenFGA 后，必须能从 IAM PostgreSQL 完整重建关系。

## 3. 身份模型

### Keycloak

- 一个主 Realm：`main`。
- 每个业务平台一个 OIDC Client：`platform-a-web`、`platform-b-web`……
- 管理门户：`iam-admin-web`（Public + PKCE）。
- 服务调用：`iam-service`（Confidential / Client Credentials）。
- IAM 用户通过 `iam_identity(issuer, subject)` 映射，不使用 email 作为关联键。

JWT 只建议携带：

```json
{
  "iss": "https://auth.example.com/realms/main",
  "sub": "keycloak-user-id",
  "aud": "platform-a-api",
  "azp": "platform-a-web",
  "exp": 1795600000,
  "iat": 1795596400
}
```

不要把全部群组、角色、资源权限放进 Token：群组成员可能频繁变化，Token 未过期前授权可能已撤销。

## 4. 授权模型

### 4.1 群组

| 类型 | 约束 | 用途 |
|---|---|---|
| `GLOBAL` | `platform_id` 为空 | 跨平台共享的人员集合 |
| `PLATFORM` | 必须有 `platform_id` | 只属于一个平台的运营/项目组 |

> 组织（organizations）已整体移除（`0024_remove_organizations.sql`）：组织表、组织管理员、
> 组织作用域绑定都已删除，群组是唯一的层级容器。

群组可以有一层或多层父子关系（`parent_group_id`），**子群组继承父群组的角色绑定**：
成员在子群组里也能命中父群组上的绑定。父子必须在同一作用域（同平台或同为全局），
数据库触发器阻止跨作用域和循环。撤销父群组的绑定会同时影响所有后代群组的成员。

删除群组是软删除（`status=deleted`）：撤销其绑定、停用成员关系、子群组变成顶层，
并把 code 改名（`~del-…`）以释放原编码。

### 4.2 角色与权限

- 角色属于且仅属于一个平台：`UNIQUE(platform_id, code)`。
- 权限属于且仅属于一个平台：`UNIQUE(platform_id, code)`。
- 权限码建议 `模块.资源.操作`，例如 `course.create`、`task.approve`。
- 角色与权限是多对多：`iam_role_permission`。

同一个 `admin` 编码可以同时存在于教学平台和科研平台，但它们是两个独立角色实体。

### 4.3 授权绑定

授权绑定必须同时表达：**主体 × 平台 × 角色 × 范围 × 有效期**。

```text
iam_group_role_binding(group_id, platform_id, role_id, scope_type, scope_id, valid_from, valid_until)
iam_user_role_binding(user_id,  platform_id, role_id, scope_type, scope_id, valid_from, valid_until)
```

范围：

| `scope_type` | `scope_id` | 含义 |
|---|---|---|
| `GLOBAL` | NULL | 整个平台 |
| `PROJECT` | 项目资源 ID | 项目范围（含其子资源） |
| `RESOURCE` | 资源 ID | 单个资源（文档、课程等） |

资源通过 `iam_resource.parent_id` 构成层级；项目范围的授权可继承到其子资源。

### 4.4 约束

创建绑定时校验：

1. 角色属于目标平台且状态为 active。
2. `PLATFORM` 群组只能绑定到所属平台。
3. `PROJECT` 范围必须指向该平台的 `project` 资源。
4. `valid_until` 必须晚于 `valid_from`。
5. 同一主体、平台、角色、范围只能存在一条生效绑定（部分唯一索引）。

## 5. 权限检查算法

```text
输入：user_id, platform_code, resource_type, resource_id, action(permission_code)

1. 默认结论 = DENY
2. 用户存在且 active？否 → DENY("user disabled")
3. 平台存在且 active？否 → DENY("platform disabled")
4. 平台内存在该 permission_code？否 → DENY("permission undefined")
5. 加载资源及其祖先链（`iam_resource.parent_id` 递归）
6. 取用户的生效群组成员关系
7. 候选绑定 =
      用户直接绑定
    ∪ 群组绑定（群组 active、成员 active、未过期）
8. 过滤：
      role.platform_id = 目标平台
      role 包含 permission
      binding 在有效期内
      scope 命中：
        GLOBAL
        或 scope_id = 资源自身
        或 scope_id ∈ 资源祖先链（PROJECT / RESOURCE）
9. 去重后返回：
      allowed = 候选绑定非空
      sources = 每个命中绑定的主体、角色、范围
```

实现位置：`internal/store/authz.go`。SQL 一次完成成员关系、绑定、角色权限和范围过滤。

## 6. 认证与授权调用流程

```mermaid
sequenceDiagram
    participant U as 用户
    participant A as 业务平台
    participant K as Keycloak
    participant I as IAM API
    participant D as PostgreSQL

    U->>A: 访问业务平台
    A->>K: OIDC 登录（Code + PKCE）
    K->>U: 登录页
    U->>K: 提交凭据
    K->>A: Authorization Code
    A->>K: Code 换 Token
    K->>A: Access Token
    A->>I: 携带 Token 请求授权
    I->>K: JWKS 验签 / 校验 issuer
    I->>D: 用户映射 + 角色 + 绑定 + 范围
    D-->>I: 授权结果与来源
    I-->>A: allowed / denied + decision_id
```

业务平台也可以自行验证 JWT 签名，但 IAM 不能盲目信任平台传入的 `user_id`：

- 面向用户的查询应使用 Token 的 `sub` 解析内部用户；
- 服务间调用需要校验客户端身份（`azp` / `aud` / 服务角色）；
- 禁止客户端直接指定任意 `user_id` 查询权限。

当前 v0 在 dev 模式下简化了这部分；生产接入时按上述规则收紧。

## 7. 一致性：Outbox

授权变更与审计、Outbox 事件在同一 PostgreSQL 事务中完成：

```text
管理员操作
  → BEGIN
  → 更新业务表
  → 写 iam_audit_log
  → 写 iam_outbox_event
  → COMMIT
  → Worker 读取 pending 事件
  → 增量更新 OpenFGA
  → 标记 done / 重试 / 失败记录
```

一致性等级：

| 操作 | 要求 |
|---|---|
| 新增成员 / 新增授权 | 可短暂延迟生效 |
| 移除成员 / 撤销授权 | 尽快撤销 |
| 禁用用户 | 新检查立即拒绝 |
| 高权限角色撤销 | 绕过缓存 + 强制刷新 |

v0 的 SQL 判定器直接读主库，撤销即时生效；OpenFGA 增量 Worker 属于下一阶段。

**默认拒绝**：OpenFGA 不可用、模型版本不匹配、缓存无法确认时，一律不放行。

## 8. 缓存（规划）

```text
authz:{user_id}:{platform}:{resource_type}:{resource_id}:{action}:{policy_version}
```

- 普通权限 TTL：30–60 秒。
- 高风险权限：不缓存或极短 TTL。
- 权限变更通过事件主动失效。
- 缓存失败时保守拒绝。

## 9. 安全要点

- OIDC Authorization Code + PKCE。
- 生产环境强制 HTTPS；Keycloak 使用独立数据库账号。
- 管理后台强制 MFA；管理员角色分级。
- 服务间使用 Client Credentials + 短期凭证，必要时 mTLS。
- OpenFGA 只允许 IAM 服务访问，禁止公网直连。
- 审计记录操作者、动作、对象、变更详情。
- 跨平台检查必须同时校验 `user + platform + resource + action + scope`。

## 10. 生产拓扑

```text
Ingress / LB (TLS, WAF 可选)
  ├── Keycloak ×2        独立数据库 keycloak
  ├── IAM API ×2–3       独立数据库 iam
  ├── OpenFGA ×2         独立数据库 openfga
  └── Outbox Worker ×2
        │
        ├── PostgreSQL HA
        └── Redis（判定缓存，可选）
```

初期可以让 IAM Core 与 Authorization API 同进程部署，内部保持模块边界；规模上来后再拆分。
异步通知当前走 Outbox + `iam-webhook`，不依赖消息队列。

## 11. 代码分层

```text
┌──────────────────────────────────────────────┐
│ cmd/iam-*     可执行入口（server/seed/sync/…）│
└───────────────┬──────────────────────────────┘
                │
┌───────────────▼──────────────────────────────┐
│ internal/api  HTTP：认证上下文 → 参数 → 调用   │
│  routes_admin · self · platform_admin ·        │
│  service · public（按 audience 分文件）        │
└───────────────┬──────────────────────────────┘
                │
┌───────────────▼──────────────────────────────┐
│ internal/store 业务规则 + SQL + 审计/Outbox    │
│   users · onboarding · groups · authz_version   │
│   roles · bindings · authz · audit             │
└───────────────┬──────────────────────────────┘
                │
        PostgreSQL（事实来源）· Redis（缓存）· OpenFGA（投影）
```

约束：

1. **handler 不写 SQL**，业务规则集中在 store；CLI 与测试复用同一份逻辑。
2. **audience 与文件一一对应**：新增接口必须落到 `routes_*.go`，并选择正确的中间件。
3. **所有写操作**在同一事务里写审计（`auditAndOutbox` / `writeAudit`）并推进授权版本。
4. **平台归属校验只允许一个入口**：`platformGroupFor` / `platformIDFromPath` / `RequirePlatformAdmin`。
5. HTTP 是唯一对外契约：接口变更必须同步 `api/openapi.yaml`；控制台（`web/auth-portal/src/admin`）只消费这些接口，不另建数据通路。

## 12. 界面与 API 的关系

早期曾把界面从构建链撤出，先把模型、接口、审计与测试做扎实；现在控制台已按
`interaction-inventory.md` 重新落地（Finder 式群组、平台详情、请求审批、开发者工具），
但它只是 API 的一个消费者：所有写操作走同一套 handler/store/审计，不存在"界面专用"的后门。
