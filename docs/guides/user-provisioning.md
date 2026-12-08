# 用户新增 / 注册 / 设置（用户生命周期）

> 目标：把"人怎么进来、进来是什么状态、谁能改什么"固定成逻辑与架构；
> 界面排版最后统一设计。全部交互点的清单见 `docs/reference/interaction-inventory.md`。

## 1. 职责边界

| 层 | 负责 | 不负责 |
|---|---|---|
| Keycloak | 密码、注册表单、邮箱验证、MFA、找回密码、登录会话 | 业务角色、平台权限、群组归属 |
| IAM Core | 用户档案、身份映射（issuer+subject）、状态（pending/active/disabled）、群组/角色、授权判定 | 保存密码、发信 |
| 业务平台 | 调用 `/authorization/check` 决定自己的资源 | 直接读 Keycloak 或 IAM 数据库 |

所以"新增用户"永远是两步：**先有登录身份（Keycloak），再映射成 IAM 用户**。
映射由 IAM 在第一次带 token 的请求里自动完成（JIT provisioning），不再需要手工填 `sub`。

## 2. 三条进门路径

### A. 自助注册（Keycloak 注册页）

1. `enable-self-registration.sh` 打开 Keycloak 注册（开启邮箱验证，邮箱作为用户名，禁止重复邮箱）。
2. 用户注册 → 邮箱验证 → 首次登录（任何需要身份的前端/客户端）。
3. 第一次调 `/api/v1/me/platforms` 或 `/api/v1/me/profile` 时，IAM 按 `IAM_REGISTRATION_MODE` 建档：
   - `open`：直接 `active`；
   - `invite`（默认）：`pending`，管理员审批前不能做任何事；
   - `closed`：直接拒绝（返回 `registration_closed`）。
4. 管理员审批：`POST /api/v1/users/{id}/approve`，或平台所有者发邀请（见路径 C）。

### B. 管理员代建（先建档，后登录）

1. 管理员 `POST /api/v1/users`（username / display_name / email）。
2. 被建用户去 Keycloak 注册或用现有账号登录。
3. 首次登录时按 **已验证邮箱** 或 **用户名** 自动把 OIDC 身份绑到这条记录，不会产生重复账号。
4. 也可以在建号时直接预绑定身份（`issuer` + `subject`），用于批量导入 Keycloak 存量用户。

### C. 平台邀请（推荐给"某个平台的人"）

1. 平台所有者/全局管理员：`POST /api/v1/platform-admin/{id}/invitations`（或 `/api/v1/invitations`），
   填 email + 角色 +（可选）群组 + 有效期，返回一次性 token 和链接 `/?invitation=<token>`。
2. 链接页可匿名调 `GET /api/v1/public/invitations/{token}` 预览：平台名、脱敏邮箱、剩余有效期、状态。
3. 被邀请人用**同一邮箱**注册/登录 → IAM 建档时发现 pending 邀请 →
   自动加入群组、授予角色、把邀请标记 `accepted`、账号直接置为 `active`。
4. 邀请一次性；撤销用 `DELETE /invitations/{id}`（或平台内同名接口）。
5. 配置了 SMTP 时创建邀请会自动发信（纯文本）；未配置则只返回链接，由调用方转发。

## 2.5 抢注与接管：绑定规则的安全边界

"首次登录自动建档"本身不会把账号送人，真正的风险在**绑定到已有账号**这一步：

| 风险 | 现状与防线 |
|---|---|
| 用别人的用户名注册 Keycloak，抢注 IAM 预建账号 | **默认关闭用户名绑定**（`IAM_LINK_BY_USERNAME=false`）。开启后才按用户名匹配，属"Keycloak 用户名已被管理员全量接管"的引导场景 |
| 用别人的邮箱注册，接管 IAM 账号 | 邮箱绑定要求 `email_verified=true`（Keycloak 完成邮箱验证） |
| 两个 Keycloak 账号都绑到同一个 IAM 账号 | 服务端拒绝：目标账号已有**其他** identity 时返回 `403 identity_conflict`，需管理员处理 |
| 未验证邮箱占用唯一索引 / 消耗邀请 | 未验证邮箱不会被写入 IAM，也不会用于匹配邀请（邀请只在已验证邮箱时生效） |
| 抢注用户名导致真实用户无法建档 | 真实用户会得到 `bob-2` 之类的后缀并进入 `pending`，管理员可禁用抢注账号；管理员也能直接改用户名/合并 |

**推荐的生产配置**：

```bash
IAM_REGISTRATION_MODE=invite     # 或 closed（只允许邀请）
IAM_LINK_BY_EMAIL=true
IAM_LINK_BY_USERNAME=false       # 默认值；不要为了省事长期打开
```

并把 Keycloak 设为"邮箱即用户名 + 强制邮箱验证 + 禁止重复邮箱"，同时用 `/users/import`
（带 `issuer`/`subject`）把存量用户预绑定，这样第一次登录只会命中 identity，不会走启发式匹配。

## 3. 身份绑定顺序（决定"会不会建重复账号"）

`ProvisionUser` 在一个事务里按顺序匹配：

1. `iam_identity(issuer, subject)` —— 已经登录过，直接复用，更新 `last_login_at`。
2. 已验证邮箱（`email_verified=true`）且 `IAM_LINK_BY_EMAIL=true` —— 绑定到已有账号（管理员代建的场景）。
3. 用户名（`IAM_LINK_BY_USERNAME=true`）—— 单一可信 Realm 下的兼容路径（现网 alice/bob/carol 靠这个）。
4. 都不匹配 → 按注册策略新建。

### 登录时用 IdP 资料覆盖迁移快照

Keycloak 是资料源，IAM 里的行是**缓存**。每次登录都会把 IdP 拥有的字段写回 IAM：

| 字段 | 规则 |
|---|---|
| username | 与 IAM 现值只有大小写不同 → 直接改大小写；完全不同的名字 → 只有没人占用才改（占用则保留，写 `USERNAME_SYNC_CONFLICT` 审计） |
| email | 只在 `email_verified` 时写，且不能是别的账号已用的地址 |
| employee_id | IdP 有值就覆盖 |
| display_name | IdP 有真实姓名就覆盖；但 IAM 上已有中文名、而 IdP 只有拉丁字母名时保留中文名（Keycloak 只有填了 `chineseName` 才知道中文名） |

所以迁移时写入的占位名/占位工号/旧用户名，会在用户**第一次登录（激活）**时自动被真实资料替换，
不需要手工跑 `sync-profiles.sh`。同步结果记在审计 `PROFILE_SYNCED_FROM_IDP`。

安全约束：

- 只有 `email_verified=true` 才允许邮箱绑定，避免抢注他人邮箱。
- `iam_user.email` 有唯一索引（`lower(email)`）。
- 用户名按 GitHub 规则校验（字母数字与单个连字符，1–39 位），**保留大小写、匹配不区分大小写**；
  新建账号时若已被占用自动加 `-2`、`-3`。
- 关闭策略时返回 403 `registration_closed`，不会"悄悄建号"。

## 4. 用户状态机

```
（无记录） --首次登录 open--> active
（无记录） --首次登录 invite--> pending --管理员审批--> active
（无记录） --首次登录 invite--> pending --邀请命中--> active
active --管理员禁用--> disabled --管理员启用--> active（暂无 enable 接口，见清单）
```

- `pending` / `disabled` 在授权判定里一律 DENY（`userActive`）。
- `pending` 调平台管理接口返回 403 `pending_approval`，`/me/platforms` 返回 `pending=true` 供客户端展示"待审批"。

### 校内自助注册：邮箱域名 + 姓名 + 工号

内部人员不需要加入码，直接用"受限域名"的自助注册：

```bash
IAM_REGISTRATION_MODE=invite
IAM_REGISTRATION_EMAIL_DOMAINS=example.edu   # 逗号分隔；留空=不限制
IAM_REGISTRATION_REQUIRE_EMPLOYEE_ID=false       # 全量有工号后可开
```

- **域名**：新账号的邮箱必须是 `example.edu`（支持子域）。未验证的邮箱不算，直接拒绝（`403 registration_not_allowed`）。存量账号不受影响（ grandfathering）。
- **姓名 / 工号**：由 **Keycloak 用户档案**在注册表单里要求（`firstName`、`lastName`、`employeeId`），
  IAM 首次登录时通过 Admin API 读取并写入 `iam_user.employee_id`（`display_name` 用姓名的组合）。
- **例外**：通过**加入码**登记的邮箱（外部合作方）不受域名限制。
- 配置命令：`sudo bash /home/jet/iam-deploy/configure-registration.sh`
  （开启注册 + 邮箱验证 + 必填姓名/工号档案）。
- 工号会出现在用户列表、CSV 导出、搜索和 `GET /users/{id}` 中；可与 HR 名单核对。

### 存量用户批量导入

```bash
# Keycloak 导出 → IAM 导入（subject 用 Keycloak 用户 id）
kcadm get users -r main --fields id,username,email,firstName,lastName,emailVerified   > kc-users.json
python3 scripts/import/keycloak-users-to-json.py kc-users.json   --issuer https://iam.example.com/auth/realms/main > users.json
curl -s -X POST localhost:8080/api/v1/users/import   -H 'Content-Type: application/json' -d @users.json
```

导入行可选字段：`issuer`、`subject`、`email_verified`；二者必须同时出现。
导入后这些人第一次登录会直接命中 identity，不需要再"建档"。

## 5. 用户能够自己改什么

| 字段 | 谁维护 | 说明 |
|---|---|---|
| display_name | 用户本人 / 管理员 | `PATCH /api/v1/me/profile`，仅供展示 |
| email | IdP | 由 Keycloak 维护；已验证的邮箱在每次登录时同步（不抢占别人已用的地址） |
| username | IdP（Keycloak） | 用户自己在 Keycloak 设置；登录时同步进 IAM，大小写保留，不同大小写视为同一账号 |
| 密码、MFA、找回密码 | Keycloak | IAM 不接触 |
| 群组、角色 | 管理员 / 平台所有者 | 用户不能自授权 |
| 查看自己的权限 | 用户本人 | `/me/memberships`、`/me/groups`、`/me/roles`、`/me/permissions`、`/me/authorization-sources` |

## 6. 配置

```bash
IAM_REGISTRATION_MODE=invite     # open | invite | closed（默认 invite）
IAM_LINK_BY_EMAIL=true           # 已验证邮箱自动绑定已有账号
IAM_LINK_BY_USERNAME=true        # 用户名兜底绑定（单一 Realm 场景）
```

Keycloak 侧：

```bash
sudo bash /home/jet/iam-deploy/enable-self-registration.sh          # 开启（需邮箱验证）
sudo bash /home/jet/iam-deploy/enable-self-registration.sh --disable
```

## 6.5 邀请邮件

```
PUBLIC_BASE_URL=https://iam.example.com
SMTP_ADDR=smtp.example.com:587
SMTP_USER=...
SMTP_PASSWORD=...
SMTP_FROM=IAM <no-reply@example.com>
SMTP_TLS=starttls        # starttls | implicit(465) | none
```

- 邮件内容：平台名、邀请链接 `${PUBLIC_BASE_URL}/?invitation=<token>`、有效期。
- 重发：`POST /invitations/{id}/resend`（轮换 token、延长有效期、重新发信；只允许 pending）。
- 审批通过会发"账号已开通"邮件（收件人为用户邮箱）。
- 发送失败**不会**回滚邀请：接口仍返回 201，并带 `email_sent=false` + `email_error`，调用方可重试或人工转发。
- 未配置 `SMTP_ADDR` 时使用日志 no-op，行为与之前一致。
- 实现：`internal/notify`（`Sender` 接口，便于替换成短信/企业微信/webhook）。

## 7. 接口一览

```text
GET    /api/v1/me/profile                 # 当前用户（首次登录会建档）
PATCH  /api/v1/me/profile                 # 改 display_name
GET    /api/v1/me/platforms               # 建档 + 可管理平台；pending 时返回 pending=true

POST   /api/v1/users                      # 管理员代建
POST   /api/v1/users/{id}/approve         # 审批 pending
POST   /api/v1/users/{id}/disable

GET    /api/v1/invitations?platform_id=   # 管理员
POST   /api/v1/invitations
DELETE /api/v1/invitations/{id}

GET    /api/v1/platform-admin/{pid}/invitations
POST   /api/v1/platform-admin/{pid}/invitations
DELETE /api/v1/platform-admin/{pid}/invitations/{invitationId}

GET    /api/v1/public/invitations/{token} # 匿名预览（脱敏邮箱）
```

审计动作：`USER_PROVISIONED`、`IDENTITY_LINKED`、`USER_APPROVED`、`USER_PROFILE_UPDATED`、`INVITATION_CREATED`、`INVITATION_REVOKED`。

## 8. 迁移

`0009_user_provisioning.sql`：

- `iam_user.status` 允许 `pending`；
- `email_verified`、`provisioned_by`、`last_login_at`；
- `lower(email)` 唯一索引；
- `iam_invitation` 表（token 只存 sha256）。
