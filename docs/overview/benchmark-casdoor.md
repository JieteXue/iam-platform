# Casdoor 参考分析（对我们的取舍）

> 参考对象：[casdoor/casdoor](https://github.com/casdoor/casdoor)（Apache-2.0，Go + Casbin，约 1.5 万 star）。
> 目的：只借"多租户治理与可运营性"的设计，不照搬它的身份基础设施。
> 结论先行：**我们采纳"配置即代码"和"事件外发"两类能力，明确不引入第二个策略引擎、不接管认证。**

---

## 1. Casdoor 的定位（事实）

- 单 Go 二进制 + Web 控制台 + 数据库，自带完整 IdP：OAuth2/OIDC/SAML/CAS/LDAP/SCIM、WebAuthn、TOTP/MFA。
- 对象模型：`Organization → Application → (Users, Providers, Roles, Permissions, Sessions, Tokens)`；
  权限用 **Casbin**（model + adapter + enforcer）表达，支持 ACL/RBAC/ABAC。
- 组织级策略：密码类型/复杂度/过期/历史、`RecordRetentionDays`、`TokenRetentionDays`、MFA 项、
  账号字段可见/可改规则（AccountItem）、默认应用、IP 白名单、软删除。
- 应用级策略：`EnableSignUp`、`EnablePassword`、`EnableCodeSignin`、`SigninMethods`（可 `SkipMfa`）、
  `SignupItems`（visible/required/prompted/regex）、`GrantTypes`、`RedirectUris`、`SignupUrl/SigninUrl/ForgetUrl`、
  每个 provider 单独开关 signin/signup/unlink。
- 权限对象：`users/groups/roles/domains + model/adapter + resourceType/resources/actions + effect`，
  带 `expireTime`（到期自动撤销）与 `submitter/approver/state`（审批流）。
- Webhook：`type`（HTTP/Email/SMS/Notification）、`events`、`headers`、`tokenFields/objectFields`、
  `maxRetries` + `retryInterval` + 指数退避。
- 会话：按 用户×应用 记录 `sessionId/ip/userAgent/lastActive/expire`，可强制下线。
- 配置即代码：启动时应用 JSON/YAML `initData`，支持 `initDataMerge` + 定时 watch；另有 Terraform provider。
- 同步器：LDAP/AD/AzureAD/Google Workspace/Okta/Keycloak/SCIM/钉钉/飞书/企业微信/AWS IAM + cron。
- 其他：注册审批、密码历史、MFA（TOTP/SMS/push/RADIUS/step-up/remember）、第三方账号绑定、用户合并、
  DPoP/CIBA/DCR/PAR/JAG 等 OAuth 扩展。

## 2. 我们的定位差异

| 维度 | Casdoor | 我们（IAM Platform） |
|---|---|---|
| 核心 | 身份提供方（自己管密码、发 token） | 授权服务（Keycloak 管身份，我们管"能做什么"） |
| 租户模型 | Organization → Application | Platform → 群组（可多层），角色/权限按平台隔离 |
| 策略 | Casbin model/adapter/enforcer | 平台角色 + 权限 + 绑定作用域（GLOBAL/ORG/PROJECT/RESOURCE）+ OpenFGA 投影 |
| 判定 | enforcer 表达式 | 默认拒绝、可解释来源、SQL 预过滤 + OpenFGA 确认、`policy_version` |
| 配置 | 控制台 + initData + Terraform | 控制台 + 声明式 `iamctl plan/apply` + API |
| 运营 | 自带控制台 | AI 执行 + 审计 + 命令目录 |

> 因此：**不把 Casdoor 当竞品对照，而把它当"成熟 IAM 的运营清单"来查缺补漏。**

## 3. 值得借鉴的点（按优先级）

### P0-1 配置即代码（已采纳）

Casdoor 把组织/应用/角色/权限/用户放进 `initData` 文件，启动应用并支持热加载——这正是我们
"AI 操作、可复现"的方向。

**我们已实现**：`iamctl plan/apply -f manifest.yaml`，声明 **平台 + 权限 + 角色(含权限) + 资源 +
群组(成员/角色绑定)**，幂等、只增不删、`--dry-run` 可预演。

```yaml
platforms:
  - code: teaching
    name: 教学平台
    owners: [alice]
    permissions: [{code: course.read, name: 查看课程}]
    roles: [{code: teacher, name: 教师, permissions: [course.read]}]
    groups: [{code: teachers, name: 教师组, members: [alice, bob], roles: [teacher]}]
```

未做：watch/热加载、Terraform provider。**建议**：等 manifest 字段稳定后再加 watch。

### P0-2 事件外发 Webhook（已实现）

对标 Casdoor 的 webhook：订阅表（平台/全局）、事件匹配、HMAC 签名、指数退避、投递历史。

- `iam_webhook` + `iam_webhook_delivery` + worker 游标（迁移 0012）；
- `iam-webhook` worker（systemd `iam-webhook.service`）；
- 全局与平台两套管理 API（含 `test`、`rotate-secret`、`deliveries`）；
- outbox 增加 `platform_id`，平台订阅只收本平台事件；
- 细节与验签示例见 [`webhooks.md`](../guides/webhooks.md)。

### P0-3 会话可见与强制下线（已实现）

对标 Casdoor 的会话管理：通过 Keycloak Admin API 提供只读会话视图与强制下线。

- 管理员：`GET /users/{id}/sessions`、`POST /users/{id}/logout`、`DELETE /users/{id}/sessions/{sessionId}`
- 本人：`/me/sessions`、`/me/logout-all`、`/me/sessions/{sessionId}`
- 审计：`USER_LOGGED_OUT` 等；未配置时返回 `501 not_configured`
- 服务账号脚本：`deployment/prod/create-keycloak-admin-client.sh`
- 细节见 [`sessions.md`](../guides/sessions.md)。

### P1-1 应用级（平台级）注册策略

Casdoor 把 `EnableSignUp / SigninMethods / SignupItems` 放在 Application 上，每个应用可以不同。

我们的注册策略是全局的（`IAM_REGISTRATION_MODE`）。**建议**在平台上加策略：

```json
{"allow_self_registration": false, "require_approval": true,
 "allowed_email_domains": ["example.edu"], "default_role_codes": ["student"]}
```

落点：平台创建/邀请/首次登录时校验；需要"带平台标识的注册入口"（例如邀请链接已携带）。

### P1-2 通知渠道抽象（已实现，SMTP）

对标 Casdoor 的 provider：`iam_notify_provider`（平台/全局）+ 测试发送，
邀请/审批邮件按"平台 Provider → 全局 Provider → env SMTP"顺序解析。见 [`notify-providers.md`](../guides/notify-providers.md)。

### P1-3 SCIM / 目录同步（已实现最小子集）

`/api/v1/scim/v2` 支持 Users/Groups 的列表/创建/查询/PATCH/停用，分页与
`filter=userName eq "x"`；认证走全局管理员 token。见 [`scim.md`](../guides/scim.md)。
后续可加 bulk、更多 filter 属性和专用 SCIM token。

### P2 审批态与到期回收

Casdoor 的权限有 `submitter/approver/state/expireTime`。我们已有 `valid_from/valid_until`
（到期自动失效），但没有"待审批"状态。

**建议**：绑定增加 `state: pending|active`，高敏授权走"申请→审批→生效"，到期自动失效；
这与 `docs/management/handbook.md` 的权限申请流程正好对应。

### P2 账号绑定自助

Casdoor 支持第三方账号绑定/解绑（provider 级开关）。我们有 `iam_identity`，但只有管理员能绑定。
**建议**：`GET/POST/DELETE /me/identities`，绑定需已验证邮箱确认，解绑保留至少一个登录方式。

## 4. 明确不采纳

| Casdoor 能力 | 不采纳原因 |
|---|---|
| 自己管密码 / 发 token / SAML / CAS / LDAP / WebAuthn | Keycloak 已经负责，重复实现违反"认证与授权分离" |
| Casbin model/adapter/enforcer 作为主引擎 | 我们已选 OpenFGA + SQL 预过滤；再加一套策略引擎会让"为什么允许"难以解释 |
| 支付/套餐/优惠券等商业化对象 | 与业务无关 |
| 控制台优先的配置方式 | 本项目当前 API/CLI 优先，界面按 `interaction-inventory.md` 后置 |
| 巨型对象模型（几十张表一次性铺开） | 按需求增量演进，避免维护成本 |

## 5. 对照表：Casdoor 概念 → 我们的对应物

| Casdoor | 我们 | 差距 |
|---|---|---|
| Organization | Platform / 群组树 | 组织模型已移除；层级由群组承担 |
| Application | 平台（+ 未来"平台内应用"） | 缺应用级注册/登录策略 |
| Role / Permission | 平台角色 / 权限 | 基本对齐 |
| Casbin model + enforcer | 绑定 + OpenFGA 投影 | 我们不支持自定义策略表达式（暂不需要） |
| Permission.expireTime | binding.valid_until | 已具备（无审批态） |
| Webhook | `/webhooks` + HMAC 签名 + 重试 + 死信 | 已对齐 |
| Session | Keycloak Admin API | 已具备：`/me/sessions`、`/users/{id}/sessions`、强制下线 |
| initData / Terraform | `iamctl plan/apply` | 已具备（无 watch） |
| Syncer | CSV 导入 + SCIM 2.0 服务端 | 已对齐（最小集） |
| Provider（Email/SMS） | `notify-providers`（数据库化 SMTP）+ 测试发送 | 已对齐（仅 SMTP） |
| Record | 审计日志 + 保留策略 | 已具备 |

## 6. 下一步建议（按投入产出）

1. **Webhook 订阅**（2–3 天）：表 + worker + 签名 + 重试 + 平台自助配置。
2. **会话视图/强制下线**（1–2 天）：Keycloak Admin API 封装 + 审计。
3. **平台注册策略**（2–3 天）：字段 + 校验 + 邀请入口配合。
4. **SCIM 2.0 最小实现**（3–5 天）：Users/Groups 的 CRUD 与分页。
5. **绑定审批态**（3–5 天）：绑定状态机 + 审批人 + 到期任务（可与现有 `valid_until` 合并）。

> 每项都应遵循现有约束：平台隔离、默认拒绝、写操作审计、判定可解释、`policy_version` 递增。
