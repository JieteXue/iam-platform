# IAM 系统介绍

> 一句话：**Keycloak 回答"你是谁"，IAM 回答"你能在这个平台的什么地方做什么"，业务系统只问一个问题。**
>
> 本文是功能总览；接口细节见 [`../reference/api-surface.md`](../reference/api-surface.md)，
> 业务接入见 [`../guides/integration-guide.md`](../guides/integration-guide.md)，
> 运维执行见 `../operations/runbook.md`（仅私有仓）。

---

## 1. 定位与边界

### 它是什么

一个**多平台统一授权系统**：一个账号登录所有业务平台，但每个平台的角色、权限、资源范围**各自独立**。
IAM 是所有"授权关系"的事实来源，对外只暴露 REST API。唯一的交互界面是登录门户
（登录 / 加入码激活 / 本人账号页），管理操作全部走 API 与 `iamctl`。

### 它不是什么

| 不做 | 由谁做 |
|---|---|
| 密码、MFA、注册表单、登录会话、SSO 协议（OIDC/SAML/CAS） | Keycloak |
| 业务数据、业务流程、业务侧风控 | 各业务平台 |
| 关系型策略的执行引擎（作为"确认"而非事实来源） | OpenFGA（可选） |
| 通用权限中间件/SDK 之外的东西 | 业务平台自带 |

**核心约束**：业务平台不得直接访问 IAM 数据库或 OpenFGA，只能调用判定接口；不得把 Keycloak 的 realm role 当作业务权限。

---

## 2. 解决的问题

1. **多平台权限割裂**：同一个老师在教学平台是"教师"、在科研平台是"研究员"、在项目平台是"项目管理员"。
2. **人员流动不可控**：离职、转岗、临时授权需要可撤销、可到期、可审计。
3. **跨平台协作**：一个群组可以同时被多个平台授予不同角色，但作用域互不干扰。
4. **群组即层级**：群组可多层嵌套，子群组继承祖先的角色绑定；跨平台共享用 `GLOBAL` 群组，平台内用 `PLATFORM` 群组。
5. **对外可解释**：每次判定都能回答"为什么允许/拒绝、命中了哪条授权"。
6. **AI 可运营**：命令目录 + CLI + 声明式配置，让自动化代理能安全地执行管理动作。

---

## 3. 架构

```text
                     ┌──────────────────────────────────────────┐
   业务平台 / AI / 运维 ─▶│                IAM API (Go)              │
   （REST + JWT）        │  /api/v1 四类调用方：admin/self/platform/ │
                     │            service + public             │
                     └───────┬───────────────────────┬──────────┘
                             │                       │
                  ┌──────────▼────────┐     ┌────────▼─────────┐
                  │     Keycloak      │     │     OpenFGA      │
                  │ 登录 / OIDC / 会话 │     │ 关系投影（可选）  │
                  └──────────┬────────┘     └────────┬─────────┘
                             │                       │
                  ┌──────────▼───────────────────────▼─────────┐
                  │            PostgreSQL（事实来源）            │
                  │ 用户/群组/平台/角色/权限/绑定/审计/Outbox    │
                  └──────────┬───────────────────────┬─────────┘
                             │                       │
                     ┌───────▼──────┐        ┌───────▼────────┐
                     │    Redis     │        │   iam-webhook  │
                     │ 授权缓存/版本 │        │ 事件投递 worker │
                     └──────────────┘        └────────────────┘
```

组件分工（Keycloak / IAM Core / OpenFGA / PostgreSQL / Redis / webhook）与数据所有权见
[架构设计 §2](architecture.md#2-组件与职责)。

---

## 4. 核心概念

| 概念 | 说明 |
|---|---|
| **平台 Platform** | 一个接入方（teaching / research / project…），角色、权限、资源都归属于平台 |
| **平台超级管理员（owner）** | 平台内最高权限，自动拥有全部平台权限；每平台至少 1 人 |
| **群组 Group** | 两类：`GLOBAL`（跨平台共享，`platform_id` 为空）、`PLATFORM`（平台内）；可多层嵌套，子群组继承祖先绑定 |
| **角色 Role** | 平台内的权限集合；`super_admin` 是隐式全权限 |
| **权限 Permission** | 最小判定单位，如 `course.read`；可停用 |
| **资源 Resource** | 业务对象（project/course/dataset…），有层级，可作为授权作用域 |
| **绑定 Binding** | 群组或用户 → 角色，带**作用域**（GLOBAL/PROJECT/RESOURCE）与**有效期** |
| **判定 Decision** | 对（用户, 平台, 资源, 动作）的回答，含 `allowed`、`reason`、`sources`、`policy_version` |

### 授权语义（摘要）

- **默认拒绝**，用户直连绑定与所有群组绑定取**并集**，平台之间严格隔离；
- 变更（移除成员、撤销绑定、停用对象）通过 `policy_version` 立即生效；
- 判定结果带 `sources` / `reason`，可解释可审计。

完整规则、作用域与判定算法见 [架构设计 §4–5](architecture.md#4-授权模型)。

---

## 5. 功能地图

### 5.1 身份与用户生命周期

| 能力 | 说明 |
|---|---|
| 首次登录自动建档（JIT） | 未知 OIDC 身份首次访问 `/me/**` 时自动创建 IAM 用户，按注册策略进入 `pending` 或 `active`；用户名绑定默认关闭，邮箱绑定要求已验证 |
| 身份绑定 | `issuer + subject` 唯一；支持预绑定（导入 Keycloak 存量用户） |
| 注册策略 | `open` / `invite`（默认，需审批）/ `closed`；可限定邮箱域名（如 `example.edu`） |
| 姓名 / 工号 | Keycloak 用户档案必填（firstName/lastName/employeeId），首次登录写入 IAM |
| 邀请 | 邮箱 + 角色 + 群组 + 有效期；一次性、可重发（轮换 token）、可撤销、自动发信 |
| 加入码（激活通道） | 平台发码（默认角色/群组、次数、有效期、是否审批）；外部人员登记邮箱 → 首次登录自动激活或待审批 |
| 审批 | 管理员审批 `pending` 用户；审批通过发"账号已开通"邮件 |
| 禁用 / 启用 | 禁用后所有判定立即 DENY；不做物理删除 |
| 自助资料 | 用户改显示名；查看自己的群组/角色/权限/权限来源 |
| 会话 | 查看自己的会话、全部下线；管理员可强制任意用户下线（Keycloak Admin API） |
| 存量导入 | `POST /users/import`（可带 issuer/subject）+ Keycloak 导出转换脚本 |

### 5.2 平台与授权管理

| 能力 | 说明 |
|---|---|
| 平台 | 创建（必须带 owner）、停用/启用、owner 增删（最后一人保护） |
| 角色 / 权限 / 资源 | 平台内维护；支持停用；角色权限全量覆盖式设置 |
| 授权绑定 | 群组/用户 → 角色，作用域 + 有效期；可撤销 |
| 平台管理面 | 平台所有者使用 `/platform-admin/{platformId}/**`，只看/只改本平台 |
| 群组层级 | 群组可多层嵌套（`parent_group_id`）；子群组继承祖先群组的角色绑定 |

### 5.3 群组与名单

- 两类群组（`GLOBAL` / `PLATFORM`）；群组编码按作用域唯一。
- 成员支持有效期；移除成员立即影响判定。
- 群组成员支持 **CSV 导入 / 导出**（UTF-8 BOM，可直接用 Excel 改完再导入）。
- 群组可停用（成员和绑定保留，但不再授权）。

### 5.4 业务平台集成（对外核心）

| 接口 | 用途 |
|---|---|
| `POST /authorization/check` | 单次判定；支持 `user_id` 或 `issuer+subject` |
| `POST /authorization/check-batch` | ≤100 条，并发执行、顺序返回 |
| `GET /users/{id}/effective-roles` | 生效角色 |
| `GET /users/{id}/effective-permissions` | 生效权限 |
| `GET /users/{id}/authorization-sources` | 解释为什么允许/拒绝 |
| `POST /identity/resolve` | Keycloak `sub` → IAM `user_id` |
| `GET /meta` | 版本、引擎、能力、限额（匿名） |

服务客户端受 `OIDC_CLIENT_PLATFORMS` 白名单限制；判定失败（5xx/超时）必须按拒绝处理。

### 5.5 事件与通知

- **Webhook**：平台/全局订阅，HMAC-SHA256 签名、指数退避重试、投递历史、死信重放；事件带平台归属。
- **通知渠道 Provider**：数据库化 SMTP，平台专属 → 全局 → 环境变量兜底；支持测试发送；密码不回显。
- 邀请、审批邮件已接入 Provider。

### 5.6 目录同步（SCIM）

`/api/v1/scim/v2` 提供 Users/Groups 的最小 SCIM 2.0：
列表（分页 + `filter=userName|displayName eq`）、创建、查询、PATCH（`active`、`displayName`、成员增删）、删除=停用。
认证使用全局管理员 token（后续可加专用 SCIM token）。

### 5.7 合规与审计

- 所有写操作写审计（操作者、动作、对象、详情），并推进 `policy_version`。
- 审计查询/筛选/CSV 导出；默认保留 365 天，月度清理任务 `iam-maintenance`。
- **季度权限复核报告**：`GET /reports/access-review`（JSON/CSV，全局或单平台），字段覆盖用户×平台×角色×来源×作用域×最近登录。
- 会话下线、邀请、绑定、停用等动作全部可追溯。

### 5.8 运维与 AI 运营

| 能力 | 说明 |
|---|---|
| 命令目录 | `internal/iamctl/catalog.json`（按 audience 分档），CI 用 `check-admin-commands.py` 校验与 OpenAPI 一致 |
| `iamctl` | `commands/describe/call/plan/apply/whoami/doctor`；dry-run、危险确认、`--verify` 回读 |
| 声明式基线 | `iamctl apply -f manifest.yaml`：平台/权限/角色/资源/群组/成员/绑定，幂等 |
| 验收 | `scripts/test/acceptance.py` / 生产 `run-acceptance.sh`；`verify-all.sh` |
| 部署 | `deploy-all.sh` 一键：二进制、缓存、落地页、webhook、重启、验证 |
| 备份 | 每日 PostgreSQL 备份 + 每周恢复演练 + 月度审计保留 |
| 指标 | `/metrics`（Prometheus）：判定、缓存、OpenFGA、Outbox |

---

## 6. 谁能做什么

| 操作 | 全局管理员 | 平台所有者 | 服务客户端 | 用户本人 |
|---|---|---|---|---|
| 建平台 / 停平台 / 改 owner | ✅ | ❌ | ❌ | ❌ |
| 角色 / 权限 / 资源 | ✅ | ✅ 本平台 | ❌ | ❌ |
| 群组 / 成员 / 名单 | ✅ | ✅ 本平台 | ❌ | ❌ |
| 授权绑定 | ✅ | ✅ 本平台 | ❌ | ❌ |
| 邀请 / 审批 / 禁用 | ✅ | 邀请本平台 | ❌ | ❌ |
| 会话查看 / 强制下线 | ✅ | ❌ | ❌ | 仅自己 |
| 判定 / 解释 | ✅ | — | ✅ 白名单平台 | — |
| 审计 / 复核报告 | ✅ | 复核报告（本平台） | ❌ | — |

---

## 7. 数据与一致性

- **PostgreSQL 是唯一事实来源**；OpenFGA 只是可重建的投影（`iam-sync` 全量重建）。
- **Outbox**：写操作在同事务写入事件，`iam-outbox` 负责投影到 OpenFGA，`iam-webhook` 负责对外投递。
- **授权版本**：每次授权相关变更递增，Redis 缓存与业务方缓存据此失效。
- **软状态**：用户/平台/群组/角色/权限/资源都有 `active|disabled`；不做物理删除。
- **迁移**：`database/migrations/NNNN_*.sql` 只追加，服务启动自动执行（当前 `0001–0036`）。

---

## 8. 部署拓扑（生产）

| 组件 | 位置/端口 |
|---|---|
| Nginx | `https://iam.example.com`（`/api/`、`/auth/`、API 说明页） |
| IAM API | systemd `iam`，`127.0.0.1:18080` |
| Keycloak | systemd `iam-keycloak`，`127.0.0.1:18081`（`/auth`） |
| OpenFGA | systemd `iam-openfga`，`127.0.0.1:18082` |
| Outbox / Webhook | `iam-outbox`、`iam-webhook` |
| PostgreSQL | `iam`、`iam_kc` |
| 定时器 | 每日备份、每周恢复演练、月度审计保留 |
| 机器身份 | `iam-ops`（全权）、`iam-ops-<platform>`（单平台）、`iam-session-admin`（会话） |

---

## 9. 规模与限制

| 项 | 限制 |
|---|---|
| 判定批量 | ≤100 条/批，服务端 8 路并发 |
| 列表分页 | 默认 50，上限 200 |
| 导入 | 用户/群组 ≤2000 行，名单 ≤10000 行 |
| SCIM | `filter` 仅支持 `userName/displayName eq`；候选上限 2000 |
| Webhook | 单订阅重试 0–20 次，退避上限 1h；至少一次投递 |
| 会话 | Keycloak realm 级，不按平台拆分 |
| 注册策略 | 全局（`IAM_REGISTRATION_MODE`），平台级策略尚未实现 |

---

## 10. 现状与下一步

**已具备**：平台/群组/角色/权限/资源/绑定/作用域、JIT + 邀请 + 审批、管理控制台、
Webhook、会话管理、SCIM 最小集、通知 Provider、季度复核报告、审计与保留、AI 运营工具链。

**建议下一步**（按真实需求触发）：
1. 平台级注册策略（邮箱域名白名单、审批、默认角色）——邀请外部人员时
2. 绑定审批态（申请→审批→生效）——合规要求"谁批准了这条授权"时
3. SCIM 硬化（bulk、更多 filter、专用 token）——接 Okta/Entra 时
4. Webhook 指标与历史保留——有平台真实订阅后
5. 密钥加密（systemd-creds / KMS）——真实密码进入数据库前

---

## 11. 文档导航

| 想知道 | 去哪 |
|---|---|
| 怎么接判定接口 | [`../guides/integration-guide.md`](../guides/integration-guide.md) |
| 接口约定（分页/错误/版本） | [`../reference/api-conventions.md`](../reference/api-conventions.md) |
| 全部接口 | [`../reference/api-surface.md`](../reference/api-surface.md) |
| 怎么执行管理操作（AI） | [`../guides/admin-commands.md`](../guides/admin-commands.md)、[`../guides/iamctl.md`](../guides/iamctl.md) |
| 部署/排障/备份 | `../operations/runbook.md`（仅私有仓） |
| 管理流程与指标 | [`../management/handbook.md`](../management/handbook.md) |
| 架构/数据模型 | [`architecture.md`](./architecture.md)、[`data-model.md`](./data-model.md) |
