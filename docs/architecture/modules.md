# IAM 模块地图

（English: [modules.en.md](modules.en.md)）

给新加入的工程师 / AI agent 的入口文档：每层管什么、依赖朝哪边走、新功能落在哪。
与当前代码一一对应；结构大改时请同步更新本文件。

## 1. 分层与依赖方向

```
cmd/*  →  internal/app  →  internal/api  →  internal/{mailer,onboarding,…}  →  internal/store  →  internal/model
```

`internal/platform/errs` 是所有层共用的错误分类（Kind → HTTP 状态码由 api 映射）；
领域包（`mailer`、`onboarding`、`groups`）只依赖 `store`/`notify`/`model`，不得 import `internal/api`；
纯策略函数可以反向被调用：`store` 使用 `groups.DecideMemberAdd`、`groups.ValidateFilter`，这些函数不含数据库代码，不构成循环。

依赖只允许向下；`internal/arch/arch_test.go` 用 `go list` 断言的规则：

| 规则 | 测试名 |
|---|---|
| `store` 不得 import `api` / `cmd` | `TestStoreDoesNotDependOnTransport` |
| `model` 只允许标准库 + `github.com/google/uuid` | `TestModelStaysDependencyLight` |
| `api` 不得直接 import pgx 驱动 | `TestAPIHasNoDirectDatabaseDriver` |
| `cmd/*` 不得 import `api` 或 pgx（只能经 `internal/app`） | `TestCommandsOnlyUseApp` |
| 除 `internal/app` 外，任何内部包不得 import `api` | `TestOnlyAppImportsAPI` |

| 包 | 职责 | 可以被谁 import |
|---|---|---|
| `internal/model` | 领域类型（User/Platform/Group/Role…），零业务逻辑 | 所有人 |
| `internal/store` | 业务规则 + PostgreSQL 的唯一实现；事务、审计、事件、`authz_version` | `api`、`app`、CLI、测试 |
| `internal/api` | HTTP：认证上下文 → 参数解析 → 调 store → 响应 | `app` |
| `internal/app` | 装配：config/store/keycloak/openfga → 启动各服务；每个后台任务一个 `Run*` | `cmd` |
| `internal/authn` | JWT/PAT/dev 身份解析，`RequireAdmin` / `RequireAuthenticated` / `RequireService` | `api`、`app` |
| `internal/keycloak` | Admin API 客户端、user profile 与 token mapper；**用户资料的唯一写入口**（`UpdateUserProfile`），见 [ADR 0004](../decisions/0004-profile-ownership.md) | `app`、`api`（经 Options 注入） |
| `internal/openfga` | OpenFGA 客户端；模型源在 `authorization/openfga-model/` | `app`、`store` 投影 |
| `internal/access` | 授权词汇表：角色/权限/资源编码格式（供工具复用） | `store` |
| `internal/scopes` | 个人令牌的细粒度权限（6 组 × read/write，`*` = 与所有者同等）与子集判定 | `api` |
| `internal/identity` | 注册策略：审批状态、邮箱域名白名单、显示名可用性 | `store` |
| `internal/attributes` | 可共享用户属性的唯一目录（分类/L1–L4/claim/API 字段） | `api`、`store`、`app` |
| `internal/scim` | SCIM 2.0 类型、filter 解析、meta | `api` |
| `internal/notify` | SMTP 发信 + 收件人限频 `Throttled` | `api`、`app` |
| `internal/webhook` | 出站投递（含私网/回环拦截） | `app` |
| `internal/outbox` / `internal/reconcile` | 事件投影到 OpenFGA tuples / 对账 | `app` |
| `internal/metrics` / `internal/telemetry` | Prometheus / OTel | 所有人 |
| `internal/secretbox` | AES-GCM 加密（GitHub token、SMTP 口令） | `store`、`app` |
| `internal/cache` | 授权决策缓存（内存）与共享限流计数（Redis `Counter`，失败回退内存） | `app`、`store`、`api` 调用方 |
| `internal/config` | 环境变量解析 | `app`、`cmd` |
| `internal/github` | GitHub REST 调用（star） | `api`、`app` |
| `internal/profile` | 比对 IAM 记录与 Keycloak 投影、`-fix` 时回填；`iam-profile-reconcile` 的实现 | `cmd/iam-profile-reconcile` |
| `internal/iamctl` | CLI 命令目录 `catalog.json` 与声明式 apply | `cmd/iamctl` |

## 2. 请求生命周期

1. **chi 中间件**（`internal/api/routes.go`）：RequestID → RealIP → otelhttp → metrics → Logger → Recoverer → Timeout(30s) → CORS。
2. **按 audience 分组**：全局 `RequireAdmin`；个人面 `RequireAuthenticated`；服务面 `RequireService`。个人/管理组都追加 `requireLiveSession`（登出即失效）与 `recordSessionDevice`。
3. **handler**（`handlers_*.go` / `platform_admin_*.go`）：解析路径/查询/JSON（`params.go`、`respond.go`），拿 `authn.Identity`（含 `TokenPlatforms` 范围），做**归属闸门**（`requirePlatformAdmin`、`tokenAllowsPlatform`）。
4. **store**：`withTx` 内完成读写；写操作调 `auditAndOutbox`（审计 + 领域事件 + 推进 `iam_authz_version`）→ 缓存代际失效。
5. **授权判定**：`store.Check` 计算来源（直接绑定 / 群组继承 / inclusion / filter），结果层叠加 `internal/cache`；OpenFGA 处于 shadow/enforced 模式时由 `outbox` 投影 tuples。

## 3. 扩展点

| 场景 | 要改的代码 | 数据库迁移 | Keycloak |
|---|---|---|---|
| 接入新平台 | `store/orgs_platforms.go`（平台记录 + owner）；`internal/api/handlers_platform_oidc.go`（client 配置/轮换）；console `views/platform/tab-signin.tsx`；流程见 `docs/guides/platform-onboarding.md` | 一般不需要 | 是：realm 内建 OIDC client（`<code>-web`）与回调白名单 |
| 新增可共享属性 | 只加一条 entry：`internal/attributes/catalog.go`（Key/Category/Level/Claim/APIPath）；在 `/me/profile` 与 invite 裁剪里按 Level 放行；文档 `docs/operations/attributes.md` | 属性授权表已存在（`0034_attribute_sharing.sql`），通常无需新表 | 是：新增 mapper `iam-attr-<claim>` 并挂到 client scope |
| 新增权限 / 角色 | 数据由 console/CLI 写入，无代码；权限码格式由 `store/code_format.go` 校验；判定逻辑在 `store/authz.go` | 否 | 否 |
| 新增写入路径 | handler（对应 `routes_*.go` 挂载）→ store 方法（`withTx` + `auditAndOutbox`）→ 更新 `api/openapi.yaml` → 平台面路由必须补 `internal/iamctl/catalog.json`（`TestCatalogCoversPlatformRoutes` 会红）→ 测试放 `api/<topic>_test.go` | 视表结构 | 否 |
| 新增后台任务 | `internal/app/<name>.go` 提供 `Run<Name>(ctx)`；`cmd/<binary>/main.go` 保持薄壳（后台服务通常 ≤40 行；`iamctl`、`iam-profile-reconcile` 这类工具型命令例外）；部署脚本加 unit | 否 | 否 |
| 新增可写用户字段 | 先登记所有权 → `internal/attributes/catalog.go` → realm user profile → `keycloak.UpdateUserProfile` → `/me/profile` 裁剪 → 漂移清单（`internal/profile`）；见 ADR 0002 | 否 | 是（attribute + mapper） |

## 4. 前端结构（`web/auth-portal/src/`）

`src/features/<name>/` 存放自包含的产品区域（目前 `me`：账号相关页面）；只允许路由引用 feature，
feature 内部引用 `components/ui`、`admin/ui`、`admin/api`。约定见 `src/features/README.md`。

| 路径 | 说明 |
|---|---|
| `features/*` | 产品区域（me、groups、global-groups、platforms、users、onboarding、audit、templates）；`admin/views/*.tsx` 只剩兼容壳 |
| `features/groups/*` | Groups 功能：`index.tsx` 容器、`core.ts`/`derived.ts` 纯逻辑、`actions/` 变更、`context.tsx` 状态 |
| `features/platforms/*` | 平台列表、详情容器与 tab（`tabs/tab-overview` / `tab-admins` / `tab-signin` / …）；`platform-email.tsx`、`platform-audit.tsx` 为独立卡片 |
| `admin/finder/*` | Finder 公共件：`FinderColumns` / `FinderPane`（列式浏览）、`useFinderSelection`（⌘ 多选/范围）、`useKeyboard`（方向键）、`selection.ts`（纯函数） |
| `admin/api/*` | 按域拆分（`users` / `groups` / `platforms` / `audit` / `tokens` / `github`），`index.ts` 聚合成 `api.<method>` |
| `admin/ui/*` | 设计系统组件（`buttons` / `fields` / `card` / `row` / `badges` / `skeletons`） |
| `components/ui/*` | 无业务的基础件（button/input/dialog/menu/switch…，shadcn 风格） |

兼容壳：`views/groups.tsx`、`admin/api.ts`、`admin/ui.tsx` 只剩 re-export，**新代码直接 import 目录**，不要再往壳里加内容。

## 5. 测试约定

- `internal/api/testkit_test.go` 是共享夹具：`newPlatformAdminEnv`、`apiCall`、`decodeInto`、`serve`，以及 `tkUserID` / `tkPlatform` / `tkRole` / `tkGroup` / `tkBinding` 工厂。新测试优先复用，不要自建 server。
- 文件命名 `api/<主题>_test.go`，一个主题一个文件，文件名前缀与测试函数前缀一致（如 `rbac_cascade_test.go` → `TestRBACCascade*`），避免顶层符号冲突。
- **一个 agent/流程一个独立库**：`TEST_DATABASE_URL='postgres://localhost:5432/iam_test_<名字>?sslmode=disable'`；并发跑不同库，串行 `-p 1`。
- 门禁：直接跑 `make check`（结构守卫 → gofmt → 部署脚本护栏 → go build → go vet ./... → arch 规则 → `go test ./internal/... -p 1` → 门户 `tsc` + `vite build`），步骤定义在 `scripts/check.sh`。
- `make layout` 会在以下情况失败：Go 文件超过 600 行、`.tsx` 超过 600 行、`internal/<包>` 未登记在本文件、顶层出现未登记条目——用最低成本防止目录散乱。
- 契约测试：`internal/api/catalog_contract_test.go`（平台面路由 ↔ iamctl catalog）、`api/openapi.yaml` 手工维护。

## 6. 常见任务落点速查

| 我要… | 从这里开始 |
|---|---|
| 加一个 HTTP 接口 | `internal/api/routes_*.go` + `handlers_*.go` + store 方法 + `api/openapi.yaml` |
| 改授权判定 | `internal/store/authz.go`、`authz_matrix_test.go`（改前先读矩阵） |
| 加一个后台任务 | `internal/app/` 加 `Run*` + `cmd/<name>/` 薄壳 |
| 让平台能读取某字段 | `internal/attributes/catalog.go` + `/me/profile` 裁剪 + Keycloak mapper |
| 改控制台页面 | `web/auth-portal/src/admin/views/*`，公共逻辑进 `admin/finder` / `admin/api` |
| 加 CLI 能力 | `internal/iamctl/catalog.json` + `catalog.go`，并补契约测试 |
| 查运行手册 | `docs/operations/runbook.md`、`docs/operations/manual-test-checklist.md` |

## 7. 资料所有权与同步

IAM 的 `iam_user` / `iam_identity` 是用户资料的唯一事实来源，Keycloak 只是**投影**：
凭据、MFA、`emailVerified`、会话归 Keycloak；姓名、中文名、学号、邮箱、username、
`githubLogin` 归 IAM（完整矩阵见 [ADR 0004](../decisions/0004-profile-ownership.md)）。

- 写入只走 `keycloak.UpdateUserProfile`（先读旧值再合并），禁止拼完整对象。
- 部署脚本禁止 `kcadm update users/<id> -f`——整体替换会清空未携带字段；由
  `scripts/check.sh` 的 "deployment scripts must not PUT a whole Keycloak user" 步骤拦截
  （`users/profile` 是 profile schema，例外）。
- 新增属性必须同时出现在 realm user profile 与 `internal/attributes/catalog.go`，
  否则 Keycloak 写入时直接丢弃。
- 漂移由 `iam-profile-reconcile`（15 分钟，`-fix` 以 IAM 为准回填）修复，指标
  `iam_profile_drift_total{field}`；只补 Keycloak，绝不反向改 IAM。
