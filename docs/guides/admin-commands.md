# 管理员命令手册（AI 执行版）

> 生成物：由 `internal/iamctl/catalog.json` 经 `make admin-commands-check` 渲染，勿手改。


> 读者：**执行操作的 AI**（以及跟着复核的人）。
> 范围：全局管理员、平台管理员、服务客户端的管理命令，以及用户本人的 `/me/**` 自助命令。
> 机器可读版本：[`admin-commands.json`](./admin-commands.json)（当前 246 条，含路径/请求体/期望状态码，可用脚本校验；条数以 `iamctl commands` 为准）。
> 约定与错误码：[`api-conventions.md`](../reference/api-conventions.md)；任务式流程与排障：`runbook.md`（仅私有仓）。

---

## 0. AI 怎么用这份手册

**优先用 `iamctl`**（读同一份命令目录，带参数校验、危险确认、回读验证）：

```bash
iamctl doctor                                    # 自检
iamctl commands --audience platform              # 我能做什么
iamctl describe pa.group.create                  # 参数与请求体
iamctl call pa.group.create --dry-run --param platformId=$PID --set code=team-a --set name=教研组
iamctl call pa.group.create --param platformId=$PID --set code=team-a --set name=教研组
```

完整用法见 [`iamctl.md`](./iamctl.md)。手工排查时仍可直接照下面的 curl 执行。

1. 先读 `docs/guides/admin-commands.json`，按 `audience`（global / platform / self / service）筛出可用命令。
2. 需要请求体示例、响应字段、注意事项时查本手册对应小节。
3. 执行前先 `GET` 现状；写完回读 + （授权相关）跑一次 `check`。
4. 4xx 不重试；5xx/超时退避重试 2 次；授权类 503 一律按拒绝。

```bash
export IAM=https://iam.example.com
AUTH=(-H "Authorization: Bearer $TOKEN")
JSON=(-H 'Content-Type: application/json')
```

---

## 1. 身份与 token

### 1.1 全局管理员（AI 日常使用）

```bash
set -a; . /etc/iam/ops-client.env; set +a       # 由 create-ops-client.sh 生成
TOKEN=$(curl -s -X POST "$IAM_TOKEN_URL" \
  -d grant_type=client_credentials \
  -d client_id="$IAM_OPS_CLIENT_ID" -d client_secret="$IAM_OPS_CLIENT_SECRET" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
```

- 审计 actor：`service-account-iam-ops`
- 能力：全部 `/api/v1/**`

### 1.2 平台管理员（只在本平台）

```bash
# 在生产上一次性创建（需要 sudo）
ssh -t prod 'sudo bash /home/jet/iam-deploy/create-platform-ops.sh teaching'
# -> /etc/iam/ops-teaching.env（含 IAM_PLATFORM_ID）

set -a; . /etc/iam/ops-teaching.env; set +a
TOKEN=$(curl -s -X POST "$IAM_TOKEN_URL" -d grant_type=client_credentials \
  -d client_id="$IAM_OPS_CLIENT_ID" -d client_secret="$IAM_OPS_CLIENT_SECRET" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
export PID=$IAM_PLATFORM_ID
```

原理：脚本创建 Keycloak 客户端 `iam-ops-<code>` → 取服务账号 `subject` → 建 IAM 用户 `svc-<code>-admin` 并把该身份预绑定 → 加为该平台 owner。之后这个 token 调 `/platform-admin/$PID/**` 就是一个合格平台超管。

### 1.3b 用户本人（`self` audience）

用户用自己的 token 调用 `/api/v1/me/**`：查看自己的会话、全部下线、查看自己的平台/角色/权限。
`iamctl` 里对应 `--audience self` 的命令。

### 1.4 服务客户端（业务平台）

`iam-service` 或平台专属客户端（`OIDC_CLIENT_PLATFORMS` 白名单），只能调用判定与解析接口。

---

## 2. 能力对照表（全局 vs 平台）

| 能力 | 全局管理员 | 平台管理员 |
|---|---|---|
| 平台 | `POST/GET /platforms`、`/platforms/{id}` | — |
| 平台停用/启用 | `POST /platforms/{id}/disable|enable` | — |
| 所有者 | `GET/POST /platforms/{id}/owners`、`DELETE …/{userId}` | `GET/POST /platform-admin/{pid}/owners`、`DELETE …/{userId}` |
| 角色 | `GET/POST /platforms/{id}/roles`、`POST /roles/{id}/disable|enable` | `GET/POST /platform-admin/{pid}/roles`、`POST …/roles/{roleId}/disable|enable` |
| 角色权限 | `PUT /roles/{id}/permissions` | `PUT /platform-admin/{pid}/roles/{roleId}/permissions` |
| 权限 | `GET/POST /platforms/{id}/permissions`、`POST /permissions/{id}/disable|enable` | `GET/POST /platform-admin/{pid}/permissions`、`POST …/{permissionId}/disable|enable` |
| 资源 | `GET/POST /platforms/{id}/resources`、`POST /resources/{id}/disable|enable` | `GET/POST /platform-admin/{pid}/resources`、`POST …/{resourceId}/disable|enable` |
| 群组 | `GET/POST /groups`、成员、导入导出、disable | `GET/POST /platform-admin/{pid}/groups`、成员、导入导出、disable |
| 授权绑定 | `POST /group-role-bindings`、`/user-role-bindings` | `POST /platform-admin/{pid}/bindings` |
| 用户 | 搜索/建/导入/审批/禁用/启用/身份绑定 | 只读搜索 `GET /platform-admin/{pid}/users` |
| 邀请 | `POST /invitations`、重发、撤销 | `POST /platform-admin/{pid}/invitations`、重发、撤销 |
| 审计 | `GET /audit-logs`、导出 | —（平台内通过 summary/用户状态自查） |
| 判定与解释 | 服务接口同下 | 服务接口同下 |

---

## 3. 全局管理员命令

### 3.1 平台

```bash
# 列出平台
curl -s "$IAM/api/v1/platforms" "${AUTH[@]}"

# 创建平台（owner_user_ids 至少 1 个）
curl -s -X POST "$IAM/api/v1/platforms" "${AUTH[@]}" "${JSON[@]}" -d '{
  "code":"teaching","name":"教学平台","owner_user_ids":["<user-id>"]
}'
# 201 {"id":"…","code":"teaching","super_admin_role_id":"…"}

# 详情 / 停用 / 启用
curl -s "$IAM/api/v1/platforms/$PID" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/platforms/$PID/disable" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/platforms/$PID/enable"  "${AUTH[@]}"
```

### 3.2 所有者

```bash
curl -s "$IAM/api/v1/platforms/$PID/owners" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/platforms/$PID/owners" "${AUTH[@]}" "${JSON[@]}" -d '{"user_id":"<uid>"}'
curl -s -X DELETE "$IAM/api/v1/platforms/$PID/owners/<uid>" "${AUTH[@]}"   # 204；最后一人 409
```

### 3.3 角色 / 权限 / 资源

```bash
# 权限
curl -s -X POST "$IAM/api/v1/platforms/$PID/permissions" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"code":"course.read","name":"查看课程","resource_type":"course","action":"read"}'

# 角色
curl -s -X POST "$IAM/api/v1/platforms/$PID/roles" "${AUTH[@]}" "${JSON[@]}" -d '{"code":"teacher","name":"教师"}'

# 给角色配权限（覆盖式，全量提交）
curl -s -X PUT "$IAM/api/v1/roles/$RID/permissions" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"permission_ids":["<perm-id>"]}'

# 资源
curl -s -X POST "$IAM/api/v1/platforms/$PID/resources" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"resource_type":"project","code":"proj-001","name":"项目一"}'

# 停用 / 启用（角色、权限、资源同形状）
curl -s -X POST "$IAM/api/v1/roles/$RID/disable" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/permissions/$PERM_ID/disable" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/resources/$RES_ID/disable" "${AUTH[@]}"
```

### 3.5 群组

```bash
curl -s "$IAM/api/v1/groups?q=&group_type=&limit=20&offset=0" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/groups" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"code":"team-a","name":"教研组","group_type":"PLATFORM","platform_id":"<pid>"}'
curl -s -X POST "$IAM/api/v1/groups/$GID/members" "${AUTH[@]}" "${JSON[@]}" -d '{"user_id":"<uid>"}'
curl -s -X POST "$IAM/api/v1/groups/$GID/members/import" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"entries":[{"username":"alice"},{"email":"bob@example.edu"}]}'
curl -s "$IAM/api/v1/groups/$GID/members/export" "${AUTH[@]}" -o roster.csv
curl -s -X POST "$IAM/api/v1/groups/$GID/disable" "${AUTH[@]}"
```

### 3.6 授权绑定

```bash
# 群组 -> 角色
curl -s -X POST "$IAM/api/v1/group-role-bindings" "${AUTH[@]}" "${JSON[@]}" -d '{
  "group_id":"<gid>","platform_id":"<pid>","role_id":"<rid>",
  "scope":{"type":"GLOBAL"}
}'
# 其他作用域：{"type":"PROJECT","id":"<resource-id>"} / {"type":"RESOURCE","id":"<res-id>"}
# 临时授权：加 "valid_from"/"valid_until"（RFC3339）

# 用户 -> 角色
curl -s -X POST "$IAM/api/v1/user-role-bindings" "${AUTH[@]}" "${JSON[@]}" -d '{
  "user_id":"<uid>","platform_id":"<pid>","role_id":"<rid>","scope":{"type":"GLOBAL"}
}'

# 撤销
curl -s -X DELETE "$IAM/api/v1/group-role-bindings/<bid>" "${AUTH[@]}"
curl -s -X DELETE "$IAM/api/v1/user-role-bindings/<bid>" "${AUTH[@]}"
```

### 3.7 用户

```bash
curl -s "$IAM/api/v1/users?q=alice&status=active&limit=20" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/users" "${AUTH[@]}" "${JSON[@]}" -d '{
  "username":"dave","display_name":"Dave","email":"dave@example.edu"
}'
# 预绑定 Keycloak 身份（issuer+subject 必须同时给）
curl -s -X POST "$IAM/api/v1/users" "${AUTH[@]}" "${JSON[@]}" -d '{
  "username":"dave","display_name":"Dave","email":"dave@example.edu",
  "issuer":"https://iam.example.com/auth/realms/main","subject":"<kc-user-id>",
  "email_verified":true
}'
curl -s -X POST "$IAM/api/v1/users/import" "${AUTH[@]}" "${JSON[@]}" -d '{"users":[{"username":"eve","display_name":"Eve"}]}'
curl -s -X POST "$IAM/api/v1/users/<uid>/approve" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/users/<uid>/disable" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/users/<uid>/enable"  "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/users/<uid>/identities" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"issuer":"<issuer>","subject":"<subject>","provider":"keycloak"}'
```

### 3.8 邀请

```bash
curl -s -X POST "$IAM/api/v1/invitations" "${AUTH[@]}" "${JSON[@]}" -d '{
  "email":"new@example.edu","platform_id":"<pid>",
  "role_ids":["<rid>"],"group_ids":["<gid>"],"expires_in_hours":168
}'
# 201 {invitation, token, link, email_sent}

curl -s "$IAM/api/v1/invitations?platform_id=$PID" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/invitations/<iid>/resend" "${AUTH[@]}"
curl -s -X DELETE "$IAM/api/v1/invitations/<iid>" "${AUTH[@]}"
```

### 3.9 审计

```bash
curl -s "$IAM/api/v1/audit-logs?q=&action=&actor=&from=&to=&limit=50" "${AUTH[@]}"
curl -s "$IAM/api/v1/audit-logs/export?from=2026-11-01T00:00:00Z" "${AUTH[@]}" -o audit.csv
curl -s "$IAM/api/v1/outbox-events?status=failed&limit=20" "${AUTH[@]}"
```

---

## 4. 平台管理员命令（`platformId = $PID`）

同一套能力，路径换成 `/platform-admin/$PID/...`，数据自动限定在本平台。

```bash
# 概览
curl -s "$IAM/api/v1/platform-admin/$PID/summary" "${AUTH[@]}"

# 角色 / 权限 / 资源
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/roles" "${AUTH[@]}" "${JSON[@]}" -d '{"code":"reader","name":"读者"}'
curl -s -X PUT  "$IAM/api/v1/platform-admin/$PID/roles/$RID/permissions" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"permission_ids":["<perm-id>"]}'
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/roles/$RID/disable" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/permissions" "${AUTH[@]}" "${JSON[@]}" -d '{"code":"doc.read","name":"读文档"}'
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/permissions/$PERM_ID/disable" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/resources" "${AUTH[@]}" "${JSON[@]}" -d '{"resource_type":"project","code":"p1","name":"项目一"}'
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/resources/$RES_ID/disable" "${AUTH[@]}"

# 群组（可嵌套；子群组继承父群组的角色）
curl -s "$IAM/api/v1/platform-admin/$PID/groups?q=&limit=20&offset=0" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/groups" "${AUTH[@]}" "${JSON[@]}" -d '{"code":"team-a","name":"教研组"}'
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/groups/$GID/members" "${AUTH[@]}" "${JSON[@]}" -d '{"user_id":"<uid>"}'
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/groups/$GID/members/import" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"entries":[{"username":"alice"}]}'
curl -s "$IAM/api/v1/platform-admin/$PID/groups/export" "${AUTH[@]}" -o groups.csv
curl -s "$IAM/api/v1/platform-admin/$PID/groups/$GID/members/export" "${AUTH[@]}" -o roster.csv
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/groups/$GID/disable" "${AUTH[@]}"

# 绑定
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/bindings" "${AUTH[@]}" "${JSON[@]}" -d '{
  "group_id":"<gid>","role_id":"<rid>","scope_type":"GLOBAL"
}'
curl -s -X DELETE "$IAM/api/v1/platform-admin/$PID/bindings/<bid>" "${AUTH[@]}"

# 用户检索（只读，用于加成员）
curl -s "$IAM/api/v1/platform-admin/$PID/users?q=alice&limit=20" "${AUTH[@]}"

# 邀请
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/invitations" "${AUTH[@]}" "${JSON[@]}" -d '{
  "email":"new@example.edu","role_ids":["<rid>"],"group_ids":["<gid>"]
}'
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/invitations/<iid>/resend" "${AUTH[@]}"

# 所有者
curl -s "$IAM/api/v1/platform-admin/$PID/owners" "${AUTH[@]}"
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/owners" "${AUTH[@]}" "${JSON[@]}" -d '{"user_id":"<uid>"}'
```

---

## 5. 服务客户端命令（业务平台）

```bash
# JWT sub -> IAM user_id
curl -s -X POST "$IAM/api/v1/identity/resolve" "${AUTH[@]}" "${JSON[@]}" \
  -d '{"issuer":"https://iam.example.com/auth/realms/main","subject":"<sub>"}'

# 单次判定
curl -s -X POST "$IAM/api/v1/authorization/check" "${AUTH[@]}" "${JSON[@]}" -d '{
  "user_id":"<uid>","platform":"teaching",
  "resource":{"type":"course","id":"c-001"},"action":"course.read"
}'
# 也可以用 issuer+subject 代替 user_id

# 批量（≤100，顺序一致）
curl -s -X POST "$IAM/api/v1/authorization/check-batch" "${AUTH[@]}" "${JSON[@]}" -d '{"checks":[ … ]}'

# 解释
curl -s "$IAM/api/v1/users/<uid>/authorization-sources?platform=teaching&permission=course.read&resource_type=course&resource_id=c-001" "${AUTH[@]}"
```

---

## 6. 常用组合（可直接当脚本骨架）

### 7.1 新平台开箱

```text
1) POST /platforms                       -> pid, super_admin_role_id
3) POST /platform-admin/{pid}/permissions（逐个）
4) POST /platform-admin/{pid}/roles（逐个）
5) PUT  /platform-admin/{pid}/roles/{rid}/permissions
6) POST /platform-admin/{pid}/groups
7) POST /platform-admin/{pid}/groups/{gid}/members/import
8) POST /platform-admin/{pid}/bindings
9) POST /platform-admin/{pid}/invitations（首批用户）
10) 用任一用户做 check 验证
```

### 7.2 批量入职（有名单）

```text
1) POST /users/import                       -> 逐行 status
2) 对失败行：GET /users?q=… 判断是否已存在
3) POST /platform-admin/{pid}/groups/{gid}/members/import
4) GET  …/members/export 复核
```

### 7.3 离职

```text
1) GET  /users?q=<email|username>           -> uid
2) POST /users/{uid}/disable
3) DELETE /user-role-bindings/{bid}（该用户的直接绑定，如需要）
4) 若是平台 owner：先 POST …/owners 补人，再 DELETE …/owners/{uid}
5) GET  /audit-logs?q=<uid>&limit=20        留证
```

---

## 8. 错误速查（管理场景）

| 返回 | 含义 | 处理 |
|---|---|---|
| 401 | token 过期/无效 | 重新取 token |
| 403 `forbidden` | 不是该平台 owner | 检查 `me/platforms` |
| 403 `pending_approval` | 账号待审批 | 审批或发邀请 |
| 409 | 唯一键冲突（code/email 已存在） | 先 GET 查询，改用更新 |
| 409（移除 owner） | 平台必须保留至少一名所有者 | 先加新 owner |
| 422 | 字段缺失/状态非法（如停用 super_admin） | 修正请求，不重试 |
| 404 | 资源不存在或不属于本平台 | 核对 id 与平台 |

---

## 9. 机器可读目录

- `docs/guides/admin-commands.json`：命令目录（`audience`、`method`、`path`、`body`、`expect`、`verify`），条数以 JSON 顶层 `commands` 长度为准。
- `scripts/docs/check-admin-commands.py`：校验目录里的每个方法+路径都存在于 `api/openapi.yaml`。
- CI 会跑该脚本；新增接口必须同时更新规范与目录（或用 `make admin-commands-check` 本地检查）。
