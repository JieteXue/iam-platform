# 加入码 / 激活通道

> 场景：一个班、一个部门、一次活动，需要**让一批人自己注册进来**，又不想逐个人发邀请邮件。
> 平台发一个"加入码"，人们用它登记邮箱 → 去 Keycloak 注册/登录 → 首次登录自动落入平台
> （或进入待审批），并拿到默认角色/群组。
>
> 与邀请的区别：邀请是**一个人一个邮箱**（管理员指定角色）；加入码是**一个码一批人**
> （管理员预先定好默认角色，谁用谁加入）。

## 1. 流程

```text
平台所有者                     外部人员                       IAM / Keycloak
   │ 创建加入码（角色/群组/次数/有效期/是否审批）
   │ ────────────────────────────────────────────▶ POST /platform-admin/{pid}/join-codes
   │ 分享链接/码  https://iam…/activate?code=AB12CD
   │                              │ 提交邮箱
   │                              │ ─────────────────▶ POST /public/join-codes/{code}/registrations
   │                              │                    （记录 email → 待激活）
   │                              │ 打开登记链接去注册/登录
   │                              │ ─────────────────▶ Keycloak 注册（邮箱验证）
   │                              │                    IAM 首次登录：按已验证邮箱匹配登记
   │                              │                    ├─ 无需审批：发默认角色/群组 → active
   │                              │                    └─ 需审批：账号 pending，等审批
   │ 审批（可选）                  │
   │ ────────────────────────────────────────────▶ POST …/join-registrations/{id}/approve
```

**关键点**：登记的是**邮箱**，不是用户名。只有该邮箱在 Keycloak 完成验证并通过首次登录，
才会真正生效——别人拿到码也无法替你激活。

## 2. 平台管理员接口

```text
POST   /api/v1/platform-admin/{platformId}/join-codes
GET    /api/v1/platform-admin/{platformId}/join-codes
POST   /api/v1/platform-admin/{platformId}/join-codes/{joinCodeId}/disable
GET    /api/v1/platform-admin/{platformId}/join-registrations?status=
POST   /api/v1/platform-admin/{platformId}/join-registrations/{registrationId}/approve
POST   /api/v1/platform-admin/{platformId}/join-registrations/{registrationId}/reject
```

创建示例：

```bash
iamctl call pa.join-code.create --param platformId=$PID \
  --set name=公开招新 \
  --set default_role_ids='["<role-id>"]' \
  --set group_ids='["<group-id>"]' \
  --set require_approval=false \
  --set max_uses=100 \
  --set expires_in_hours=168
# 201 {"join_code":{"code":"AB12CD…"},"hint":"/activate?code=AB12CD…"}
```

- `code` 可选：12–64 位大写字母/数字/短横线（写入时自动转大写）；省略则生成 32 位十六进制（128 bit）随机码。
- `default_role_ids` / `group_ids` 必须属于该平台（否则 422）。
- `max_uses=0` 表示不限次数；`expires_in_hours` 省略则不过期。
- `require_approval=true`（默认）时，首次登录只建 `pending` 账号，审批后才发角色并激活。

## 3. 外部人员（匿名）接口

```text
GET  /api/v1/public/join-codes/{code}
POST /api/v1/public/join-codes/{code}/registrations   {"email":"…","display_name":"…"}
```

`GET` 返回：平台名、剩余次数、是否需要审批、`registration_url`（门户注册入口 `#/login?register=1`，由门户发起 PKCE 注册）、`login_url`。

`POST` 返回：

```json
{
  "registration": {"id":"…","email":"a@b.c","status":"pending"},
  "next": "login",                    // 或 wait_approval
  "message": "请用该邮箱在 Keycloak 注册或登录…",
  "registration_url": "https://…/#/login?register=1",
  "login_url": "https://…/",
  "require_approval": false
}
```

重复提交同一个 `(code, email)` 是幂等的（更新显示名，不重复计数，也不再写第二条审计）。

未知 / 已禁用 / 已过期 / 次数用尽四种情况返回**完全一致**的 404（`not_found`），
不泄露平台名或剩余次数；登记接口对同样四种情况也返回同一个 404。

## 4. 首次登录时发生什么

1. 按 `issuer + subject` 查 identity；没有则按**已验证邮箱**匹配已有账号（用户名绑定默认关闭）。
2. 匹配到待激活的加入登记（`status=pending`）：
   - 记录 `user_id`（方便审批）；
   - 若 `require_approval=false`：加入群组、授予默认角色、`used_count+1`、登记置为 `activated`、账号置为 `active`；
   - 若 `require_approval=true`：账号保持 `pending`，等管理员审批。
3. 审批时：再次校验登记仍为 `pending` 且已有 `user_id`，发角色/群组、置 `activated`、账号 `active`。
   若对方还没登录过（`user_id` 为空）会返回 `409`，提示先让对方登录。

## 5. 安全

| 风险 | 控制 |
|---|---|
| 码被枚举 | 默认 128-bit、自定义码 ≥12 位；四种不可用状态统一 404（匿名端无从区分"真码用尽"） |
| 码被转发给无关的人 | 设置 `max_uses`、`expires_in_hours`，随时 `disable`；敏感场景用 `require_approval=true` |
| 别人用你的邮箱登记 | 登记只是意图；激活要求该邮箱在 Keycloak **验证通过**并完成首次登录 |
| 抢注已有账号 | 用户名绑定默认关闭；一个账号只允许一个登录 identity；详见 `user-provisioning.md` §2.5 |
| 默认角色过权 | 加入码只应授予"最低可用"角色；高敏权限走邀请或审批 |
| 邀请/加入码混用 | 两者可叠加：邀请按邮箱精确授权，加入码发默认角色 |

审计事件：`JOIN_CODE_CREATED`、`JOIN_CODE_DISABLED`、`JOIN_REGISTRATION_CREATED`、
`JOIN_REGISTRATION_APPROVED`、`JOIN_REGISTRATION_REJECTED`。

## 6. 配置

```bash
PUBLIC_BASE_URL=https://iam.example.com   # 用于生成 registration_url / login_url
PUBLIC_LOGIN_CLIENT_ID=iam-admin-web              # Keycloak 浏览器客户端（注册页用）
```

Keycloak 侧需要开启自助注册（`enable-self-registration.sh` 或 `configure-registration.sh`），否则门户的注册入口会落到登录页。

## 6.5 什么时候用加入码，什么时候用域名注册

| 场景 | 用什么 |
|---|---|
| 校内教职工/学生（邮箱 `@example.edu`） | **域名限制的自助注册**（姓名+工号由 Keycloak 档案采集），不需要码 |
| 外部合作方、访问学者（非校内邮箱） | **加入码**（登记邮箱后激活，或再审批） |
| 特定一批人、要发特定角色 | 加入码（默认角色）或邀请（精确到人） |
| 只允许某几个人 | 邀请 |

两者可以并存：域名策略管"校内新人"，加入码管"外部访客"。

## 7. 与"注册策略"的关系

- `IAM_REGISTRATION_MODE` 决定**未知身份**首次登录时的状态（`invite` → pending）。
- 加入码是**已知邀请/登记**的一种：命中加入码且无需审批时，账号会被直接激活（与邀请一致）。
- 平台级"邮箱域名白名单"仍未实现；当前可以用加入码 + 审批 + 邀请组合达到同等效果。
