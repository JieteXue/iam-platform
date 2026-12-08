# 新平台接入 IAM：准备什么、怎么配置、怎么对齐

本文是给**新平台团队和 IAM 运维**共用的接入手册。接口细节见
[integration-guide.md](integration-guide.md)，登录/账号接管见本文第 4 节。

## 0. 默认方案：全部走 IAM（认证 + 权限）

标准接入就是 **统一登录（SSO）**：OIDC 登录 + 服务端 IAM 授权判定，账号只在 IAM。
**仅授权（保留本地登录）只是账号迁移期间的过渡**，不得用于新平台。决策记录见
[ADR 0001](../decisions/0001-iam-is-the-identity-provider.md)。

## 0.1 接入方式对照

| 方式 | 平台改动 | 账号在哪 | 适用 |
|---|---|---|---|
| **1. 统一登录（SSO）** ✅ 推荐 | 用 OIDC 登录，删除本地账号 | IAM/Keycloak | 标准方案（日历已采用） |
| **2. 仅授权** ⚠️ 过渡 | 保留自己的登录，写操作调 IAM 判定 | 各自 | 仅账号迁移期间 |
| **3. 目录同步** 可选 | 只读 IAM 用户/群组 | IAM | 报表、通讯录类 |

统一登录的迁移路径见第 5 节；仅授权模式不得用于新平台。

## 0.2 自助申请（推荐的新平台入口）

平台负责人不用来找运维，直接在控制台 **Requests → New request** 提交申请：

1. 填 `code`、中文名、用途、**登录回调** `https://<你的域名>/oidc/callback`、登出跳转。
2. 申请人自动成为该平台的**平台超级管理员**，但平台此时还不存在。
3. 全局管理员在 **Requests → Waiting for a decision** 里点 **Approve** 或 **Reject**（可附理由）。
   通过后申请人成为该平台的**主管理员**（每个平台只有一个，掌舵人）。
   - 通过 = 一步创建：平台 + `super_admin` 角色 + 申请人为 owner + Keycloak client `<code>-web`（回调/登出白名单来自申请）。
   - 申请人随后在 **My requests** 里看到 `client_id` 与 `client_secret`，直接填进平台 env 就能接。
   - 驳回 = 什么都不创建，理由对申请人可见。
4. 需要 `/authorization/check` 的，再让运维跑 `sudo bash create-platform-ops.sh <code>`。

### 以后改回调 / 登出地址

平台的登录设置不再"定了就死"：平台管理员在控制台 **平台详情 → Sign-in** 里可以直接改
**登录回调**和**登出跳转**（多个用换行/空格分隔，必须是绝对 URL），也能看到 Client ID、
查看/复制 Client secret、**Rotate** 换新 secret（旧的立即失效）。

接口：`GET|PUT /api/v1/platform-admin/{platformId}/oidc`、
`POST /api/v1/platform-admin/{platformId}/oidc/rotate-secret`。CLI 对应
`pa.oidc.get` / `pa.oidc.set` / `pa.oidc.rotate-secret`。改动直接写进 Keycloak 的
`<code>-web` client，不需要重新审批。

### 已经在运营的平台：申请当管理员

同一张表单切到 **Administer an existing one**，填平台 code 和理由即可。
这类申请**不进全局队列**，而是进那个平台**主管理员**的待办：控制台 Requests 页
「Admin requests for your platforms」，或 `GET /api/v1/me/admin-requests`。
主管理员批准 → 申请人立刻成为平台管理员（`super_admin`）；驳回要写理由。

主管理员自己也可以在平台详情页 **Administrators** 里直接加人（不用走申请），
或者把主管理员身份**转交**给某个已有管理员 —— 转交后自己降级为普通管理员。

接口：`POST /api/v1/me/platform-requests`（申请人，`kind=platform_admin`）、
`GET /api/v1/platform-requests`（全局队列，仅新平台）、
`POST /api/v1/platform-requests/{id}/approve|reject`（全局管理员）、
`/api/v1/platform-admin/{platformId}/admins`、`/primary-owner`、`/requests/*`（主管理员）。
见 OpenAPI `PlatformRequest`。

## 1. 平台方需要准备什么（先填这张表发回）

| 项目 | 说明 | 示例 |
|---|---|---|
| 平台 code | 小写、稳定、URL 安全，建好后不改 | `calendar` |
| 平台名称 | 中文展示名 | 日历平台 |
| 负责人 | IAM 用户名或邮箱，可多个；自动成为**平台超级管理员** | `Jet` |
| 权限码 | 平台内的原子操作，`平台.动作` | `calendar.edit`、`calendar.publish` |
| 角色 → 权限 | 每个角色包含哪些权限码 | `editor → calendar.edit` |
| 登录方式 | A / B / C | B |
| （B）回调地址 | `https://<域名>/oidc/callback`，可多个 | `https://calendar.example.com/oidc/callback` |
| （B）登出后跳转 | 一般回首页 | `https://calendar.example.com/calendar/` |
| （A）服务出口 | 平台后端访问 IAM 的方式（公网/loopback） | loopback `127.0.0.1:18080` |
| 数据分级 | 公开/内部，是否需要按角色过滤 | 公开+内部 |
| 联系人 | 技术 + 业务各一名 | — |

> 用户名规则：字母数字 + 单个连字符，1–39 位；**存储保留大小写、匹配不区分大小写**。
> 新账号必须邮箱已验证并带真实姓名/学号工号，否则 API 返回 `403 profile_incomplete`。

## 2. IAM 运维要做的配置（平台方无需操作）

1. **建平台**（自动创建 `super_admin` 角色并绑定负责人）：
   `POST /api/v1/platforms {"code","name","owner_user_ids":[…]}` — 需全局 ops token。
2. **建权限和角色**：
   `POST /platforms/{id}/permissions {"code":"calendar.edit","name":…}`
   `POST /platforms/{id}/roles {"code":"calendar_editor","name":…}`
   `PUT /roles/{role_id}/permissions {"permission_ids":[…]}`。
3. **建平台机器身份**：`sudo bash create-platform-ops.sh <code>`
   - 生成 Keycloak client `iam-ops-<code>`（service account）
   - IAM 用户 `svc-<code>-admin` 绑定该身份并设为平台 owner
   - 凭据写到 `/etc/iam/ops-<code>.env`（0600）
   - 自动把 `iam-ops-<code>=<code>` 追加到 `OIDC_CLIENT_PLATFORMS` 并重启 IAM
4. **（B）建 OIDC client**：`sudo bash create-oidc-client.sh <code> --name <名称>
   --redirect <回调> --post-logout <登出跳转>`。生成 `<code>-web`（confidential、
   Standard Flow + PKCE S256、无直连/服务账号），回调与登出白名单一次配好并打印
   client id/secret。重复执行只更新白名单，`--rotate` 才换 secret。
5. **投影**：新平台/新角色不会自动进 OpenFGA，跑一次
   `iam-reconcile -repair`（服务器已有每分钟的 `iam-reconcile.timer` 兜底）。

## 3. 平台方要调的接口

### 3.1 鉴权（A、B 都要）

```http
POST /api/v1/authorization/check
Authorization: Bearer <iam-ops-<code> 的 token>
{"user_id":"<IAM user_id>","platform":"calendar",
 "resource":{"type":"calendar","id":""},"action":"calendar.edit"}
→ {"allowed":true,"decision_id":"…","reason":"…","policy_version":4,"sources":[…]}
```

- 批量：`POST /api/v1/authorization/check-batch`（一次最多 200 条）
- token：`POST https://iam…/auth/realms/main/protocol/openid-connect/token`
  `grant_type=client_credentials`，**realm 用目标 realm（main），不是 master**
- 结果缓存 30 秒；平台侧也建议缓存 ≤30 秒
- 平台 scoped client 只能查自己的平台，越界返回 `403 client is not allowed`

### 3.2 获取用户身份 / 建档（B）

- 登录后带用户 access token 调 `GET /api/v1/me/profile`
  → `user{id,username,display_name,email,employee_id,status,email_verified}` +
  `profile{first_name,last_name,chinese_name}` + `identity{issuer,subject}`
- IAM 会在首次调用时自动建档/绑定；`status != active` 时不要放行写操作
- 可选：`GET /api/v1/me/memberships` 拿平台/角色列表

### 3.3 OIDC（B）

| 项 | 值 |
|---|---|
| issuer | `https://iam.example.com/auth/realms/main` |
| authorization | `…/protocol/openid-connect/auth`（PKCE S256） |
| token | `…/protocol/openid-connect/token`（confidential client + secret） |
| logout | `…/protocol/openid-connect/logout` |
| scope | `openid profile email` |
| 账号页 | `https://iam.example.com/#/account` |

实现要点（日历踩过的坑）：
- 回调里校验 `state`，PKCE verifier 存服务端会话
- **服务端调 Keycloak/IAM 用 loopback**（`127.0.0.1:18081 / 18080`），公网域名在沙箱内可能解析不了
- systemd 若限制 `RestrictAddressFamilies`，必须包含 `AF_INET`，否则报 `EAFNOSUPPORT`
- 会话里只存 `subject` + 本地整型 id，角色每次实时问 IAM（或缓存 ≤30s）

## 4. 对齐与验收

### 4.1 常见坑（按出现频率）
1. token 端点用了 `master` realm → `invalid_client`
2. 新角色/owner 没投影到 OpenFGA → 先 `allowed:false`，等 60s 或跑 reconcile
3. 用户名大小写：以为能保留 `Jet`，但旧客户端没接新 token
4. 未验证邮箱/缺学号 -> `403 email_not_verified` / `profile_incomplete`
5. 平台 scoped client 拿去查别的平台 → 403

### 4.2 验收清单（双方一起过）
- [ ] 无 token / 伪造 token → 401
- [ ] 有权限 → `allowed:true`；无权限 → `allowed:false` 且**不报错**
- [ ] 停用账号后 ≤30s 内写操作被拒
- [ ] （B）登录 → 首次调用 /me/profile 建档 → 刷新仍保持登录
- [ ] （B）登出后旧会话失效
- [ ] 大小写不同的用户名都能登录，且不能同时存在两个账号
- [ ] 审计里能看到该平台的判定/变更记录

## 5. 历史账号迁移（B）
参考 `calendar/scripts/migrate_accounts_to_iam.py`：
1. 按邮箱为每个已验证账号建 Keycloak 用户（**不设密码**，`requiredActions=["UPDATE_PASSWORD","UPDATE_PROFILE"]`，占位工号 `migrated-N` 会被 profile 规则拒绝，必须填真实值）
2. 建 IAM 用户并绑定 `subject`，授予平台默认角色
3. 用户通过「忘记密码」或激活邮件设置密码后即可登录

## 6. 接入信息表（复制给平台方）

```text
平台 code：
平台名称：
负责人（IAM 用户名/邮箱，可多个）：
权限码：
角色 → 权限：
接入方式：A 仅鉴权 / B SSO / C 目录
（B）回调地址：
（B）登出跳转：
后端出口：公网 / loopback
是否需要群组继承（父群组角色是否下传）：
数据分级：
技术联系人 / 业务联系人：
期望上线时间：
```
