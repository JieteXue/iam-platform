# 业务平台接入指南

> 读者：要把自己的系统接到 IAM 上的平台研发同学。
> 目标：30 分钟内跑通"取 token → 判定权限 → 处理失败"，并知道边界在哪。

## 0. 你需要什么

| 项 | 从哪来 |
|---|---|
| 平台编码 `platform` | IAM 管理员建平台时确定（如 `teaching`） |
| 权限码 `action` | 平台角色里定义的权限（如 `course.create`） |
| 服务客户端 `client_id` / `client_secret` | Keycloak 的 `iam-service` 或平台专属客户端 |
| 允许查询的平台列表 | IAM 环境变量 `OIDC_CLIENT_PLATFORMS`（如 `teaching-api=teaching`） |

> **不要**让业务前端直接调 IAM；判定应发生在你的后端，用服务客户端凭证。

## 1. 连通性自检

```bash
curl -s https://iam.example.com/healthz
curl -s https://iam.example.com/api/v1/meta | jq
```

`/api/v1/meta` 返回 `api_version`、`authz_engine`、能力列表和限制（批量上限等）。
建议在启动时打印一次，方便排障。

机器可读的接入契约（给人和 AI 都适用）：

```bash
curl -s https://iam.example.com/api/v1/public/integration | jq '.version, .modes'
curl -s https://iam.example.com/api/v1/public/integration.md   # 同样的内容，Markdown
```

它固定描述三种模式（`sso` 推荐 / `authorization` 过渡 / `directory` 只读）、OIDC 端点、
`/authorization/check` 的请求响应形状、用户名与激活规则、错误码以及 quickstart 示例；
`discovery` 字段指向 `/.well-known/iam-integration.json`。契约版本由 `version` 字段给出，
只做加法演进。

## 2. 取 token（client credentials）

```bash
curl -s -X POST https://iam.example.com/auth/realms/main/protocol/openid-connect/token \
  -d grant_type=client_credentials \
  -d client_id=iam-service \
  -d client_secret="$IAM_SERVICE_SECRET"
```

要点：

- 缓存 token，按 `expires_in` 提前 30–60 秒刷新；**不要**每次请求都取 token。
- token 只用于调用 IAM，不要透传给前端。
- 客户端需要 realm role `iam-service`，否则 `403 missing service role`。

## 2.5 从 JWT 到 IAM `user_id`

业务平台手里通常只有 Keycloak JWT（含 `sub`），而判定接口需要 IAM `user_id`。两种做法：

**A. 服务端解析（推荐，一次调用）**

```bash
curl -s -X POST .../api/v1/identity/resolve \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"issuer":"https://iam.example.com/auth/realms/main","subject":"<JWT sub>"}'
# -> {"user_id":"…","username":"alice","status":"active"}
```

- 只返回最小字段（id/username/display_name/status），不暴露邮箱等资料。
- 未知身份返回 `404`（说明还没在 IAM 建档/邀请）。
- 可在登录成功时解析一次并写入会话，后续直接用 `user_id`。

**B. 直接判定（省一次调用）**

`/authorization/check` 和 `check-batch` 支持用 `issuer` + `subject` 代替 `user_id`：

```json
{"issuer":"https://…/realms/main","subject":"<JWT sub>","platform":"teaching",
 "resource":{"type":"","id":""},"action":"user.manage"}
```

响应里会带回解析后的 `user_id`。两者都传时以 `user_id` 为准。

## 3. 一次判定

```bash
curl -s -X POST https://iam.example.com/api/v1/authorization/check \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "user_id": "a1111111-1111-4111-8111-111111111111",
    "platform": "teaching",
    "resource": {"type": "course", "id": "c-001"},
    "action": "course.create"
  }'
```

```json
{
  "allowed": true,
  "reason": "matched 1 authorization source(s)",
  "decision_id": "…",
  "user_id": "…",
  "platform": "teaching",
  "resource_type": "course",
  "resource_id": "c-001",
  "action": "course.create",
  "policy_version": 12,
  "sources": [
    {"type": "GROUP", "group_name": "研发人员", "role_code": "teacher", "scope_type": "GLOBAL"}
  ]
}
```

约定：

- `user_id` 是 **IAM 用户 id**（不是 Keycloak `sub`）。平台首次接入时用
  `GET /api/v1/users?q=<email|username>`（管理员）或由登录回调拿到映射后的 id。
- `platform` 必须是你被授权的平台编码，否则 `403 this client is not allowed to query platform …`。
- `resource` 可以是 `{"type":"","id":""}` 表示"平台级动作"。
- `policy_version` 用于缓存：值变了说明授权关系已变更。

## 4. 结果怎么用

| 场景 | 建议 |
|---|---|
| 单次操作（按钮、接口） | 同步调 `check`，`allowed=false` 直接 403 |
| 列表/批量页面 | `check-batch`（≤100 条）拿一组结果再过滤 |
| 后台任务 | 先取 `effective-permissions`，批处理时按需再校验 |
| 拒绝原因要展示给用户 | 用本平台的文案 + `sources`/`reason` 做解释，不要回显内部 id |
| IAM 返回 503/超时 | **按拒绝处理**（fail closed），记录日志并提示稍后重试 |

## 5. 批量判定

```bash
curl -s -X POST .../api/v1/authorization/check-batch \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"checks":[{"user_id":"…","platform":"teaching","resource":{"type":"","id":""},"action":"course.create"},
                 {"user_id":"…","platform":"teaching","resource":{"type":"course","id":"c-001"},"action":"course.read"}]}'
```

- 结果顺序与请求一致。
- 单批 ≤ 100；服务端内部 8 路并发。
- 任意一行缺字段 → 整批 `422`，不会出现"一半结果"。
- 需要更多，就分批并发（建议每批 ≤ 50，控制在 5 路以内）。

## 6. 解释与自查

| 目的 | 接口 | 谁能调 |
|---|---|---|
| 某用户在某平台的角色 | `GET /users/{id}/effective-roles?platform=` | 服务客户端 |
| 某用户在某平台的权限 | `GET /users/{id}/effective-permissions?platform=` | 服务客户端 |
| 为什么允许/拒绝（含资源） | `GET /users/{id}/authorization-sources?platform=&permission=&resource_type=&resource_id=` | 服务客户端 |
| 我自己有什么 | `GET /me/memberships`、`/me/permissions?platform=` | 已登录用户 |

业务方遇到"为什么没权限"，先查 `authorization-sources`，再对照平台角色配置。

## 7. 错误处理与重试

| 返回 | 处理 |
|---|---|
| 401 | 刷新 token，重试一次；仍失败则告警 |
| 403（平台不在白名单） | 配置问题，联系 IAM 管理员 |
| 422 | 请求构造错误，不要重试 |
| 429 | 目前不限流；如未来出现，按 `Retry-After` 退避 |
| 500 / 503 / 超时 | 退避重试（100ms/300ms/900ms），最终仍失败则**拒绝**并告警 |

超时建议：连接 2s、整体 3–5s；不要用无限等待拖垮自己的请求链路。

## 8. SDK

仓库自带三个平台的轻量 SDK（只封装取 token + check/batch）：

| 语言 | 位置 | 入口 |
|---|---|---|
| Go | `integrations/platform-sdk-go` | `iamclient.New(...).Check(ctx, req)` |
| TypeScript | `integrations/platform-sdk-typescript` | `new IamClient(...)` / `ClientCredentialsTokenSource` |
| Java | `integrations/platform-sdk-java` | `new IamClient(...).check(req)` |

Go 示例：

```go
c, _ := iamclient.New(iamclient.Config{
    BaseURL:     "https://iam.example.com",
    TokenSource: iamclient.NewClientCredentials(tokenURL, "iam-service", secret),
})
d, err := c.Check(ctx, iamclient.CheckRequest{
    UserID:   userID, Platform: "teaching",
    Resource: iamclient.Resource{Type: "course", ID: "c-001"},
    Action:   "course.read",
})
if err != nil || !d.Allowed { /* 拒绝 */ }
```

## 9. 性能建议

- 判定是几次 SQL（+ 可选 OpenFGA），本地 p50 约 8ms；按 3–5s 超时配置即可。
- 高频判定可在业务侧缓存**很短**时间（≤ 10s），并记录 `policy_version`：
  版本变化时清空缓存。不要缓存几十分钟。
- 列表页优先批量判定，避免 N 次单查。

## 10. 安全红线

1. 服务密钥只放后端环境变量，不进前端、不进仓库。
2. 不用 JWT 里的 realm role 判断业务权限。
3. 不直接访问 OpenFGA / IAM 数据库。
4. 不在日志里打印完整 token、邮箱等敏感字段。
5. 判定失败（网络/5xx/超时）一律拒绝。

## 11. 接入验收清单

- [ ] `/api/v1/meta` 可访问，`api_version=v1`
- [ ] 能用 client credentials 取到 token 并缓存
- [ ] 单次 check 返回 `allowed/sources/policy_version`
- [ ] 批量 check 结果顺序正确，>100 会被拒绝
- [ ] 平台编码不在白名单时能识别 403
- [ ] IAM 超时/503 时业务按拒绝处理并有告警
- [ ] `authorization-sources` 能解释一次拒绝
