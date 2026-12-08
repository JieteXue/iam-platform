# SCIM 2.0 服务端（Users / Groups）

> HR 系统、Okta / Entra ID / JumpCloud 之类的 IdP 通常用 **SCIM 2.0**（RFC 7644）主动
> 推送用户与群组。IAM 提供一个最小可用子集：认证走全局管理员 token，创建的用户立即生效，
> 删除是"禁用"而不是物理删除，所有写操作照常写审计与 outbox。

## 1. 端点

挂载在 `/api/v1/scim/v2`，要求 **全局管理员**（realm 角色 `iam-admin`）：

```text
GET    /ServiceProviderConfig
GET    /ResourceTypes
GET    /Schemas

GET    /Users?filter=&startIndex=&count=
POST   /Users
GET    /Users/{id}
PATCH  /Users/{id}
DELETE /Users/{id}

GET    /Groups?filter=&startIndex=&count=
POST   /Groups
GET    /Groups/{id}
PATCH  /Groups/{id}
DELETE /Groups/{id}
```

响应一律是 `Content-Type: application/scim+json`，列表是标准信封：

```json
{
  "schemas": ["urn:ietf:params:scim:api:messages:2.0:ListResponse"],
  "totalResults": 7,
  "startIndex": 1,
  "itemsPerPage": 2,
  "Resources": [ ... ]
}
```

错误是标准错误文档：

```json
{"schemas":["urn:ietf:params:scim:api:messages:2.0:Error"],
 "scimType":"invalidFilter","detail":"...","status":400}
```

> 认证失败/缺少 `iam-admin` 角色由共享中间件返回 IAM 通用错误格式
> （`{"error":{"code":"forbidden",...}}`），这是唯一非 SCIM 格式的响应。

## 2. 认证

- 用 Keycloak `main` realm 的管理员 token：`Authorization: Bearer <access_token>`，
  且 token 含 `iam-admin` 角色。
- 平台所有者**不能**调用 SCIM：SCIM 是全局身份源同步通道；平台内的人员/群组管理走
  `/api/v1/platform-admin/{platformId}/**`。
- 测试环境（`AUTH_MODE=dev`）可直接调用；带 `X-IAM-Dev-User` 头会被当作普通用户，
  返回 403，便于验证边界。

## 3. 字段映射

| SCIM | IAM | 说明 |
|---|---|---|
| `User.id` | `iam_user.id` | UUID |
| `User.userName` | `username` | 必填、全局唯一 |
| `User.displayName` | `display_name` | 缺省回落到 `name.formatted`，再回落到 `userName` |
| `User.emails[0].value` | `email` | 只保留第一个非空值 |
| `User.active` | `status = active / disabled` | `PATCH /active` 与 `DELETE` 都改这里 |
| `User.name.givenName` | — | 接受但忽略（IAM 只有一个显示名） |
| `User.externalId` | — | 不持久化 |
| `Group.id` | `iam_group.id` | UUID |
| `Group.displayName` | `name` | 必填 |
| `Group.members[].value` | `iam_group_member.user_id` | 只能是启用状态的用户 |
| （自动生成） | `iam_group.code` | 由 `displayName` 生成 slug，冲突时加随机后缀 |

SCIM 只读写 **`group_type=GLOBAL`** 的群组：新建固定是 GLOBAL，列出/读取/重命名/改成员
也只对 GLOBAL 生效，平台群组的 id 一律 404。因为 SCIM 的 Group 没有"归属平台"的概念。
若需要平台内群组，请在 `/platform-admin/{platformId}/groups` 上操作，或用 CSV 导入。

## 4. 分页与过滤

- `startIndex`：1 起，默认 1。
- `count`：默认 100，最大 200；超过按 200 截断（RFC 允许返回少于请求的数量）。
  `count=0` 只返回 `totalResults`，`Resources` 为空数组。
- `filter` 只支持 `eq`，且只支持这些属性（属性名与值都大小写不敏感）：
  - `/Users`：`userName eq "..."`、`emails.value eq "..."`
  - `/Groups`：`displayName eq "..."`
- 其它属性/操作符返回 `400 invalidFilter`，**不会静默忽略**——避免 IdP 以为筛选成功。

> 实现细节：SQL 层只有子串搜索（`ILIKE`），所以 `eq` 先在候选页（每页 200，最多 10 页）
> 里做子串筛选，再在内存里做**精确**比较。用户/群组量级上万时建议改成带索引的等值查询
> （见第 8 节）。

## 5. PATCH 支持范围

`Operations` 中每条 `{op, path, value}`：

| 资源 | op | path | 结果 |
|---|---|---|---|
| User | `replace` | `active` | 启用 / 禁用 |
| User | `replace` | `displayName` | 改显示名 |
| User | `replace` | `emails` / `emails[...].value` | 改邮箱 |
| User | `replace` | `name.givenName` 等 | 接受但忽略 |
| User | `replace` | 无 path，value 为对象 | 按对象里出现的 `active/displayName/emails` 更新 |
| User | `add` / `remove` | 任意 | `400`，detail 说明用 `replace` |
| Group | `replace` | `displayName` | 改名 |
| Group | `replace` | `members` | 用给定列表**整体替换**成员 |
| Group | `add` | `members` | 追加成员 |
| Group | `remove` | `members` | 按 value 列表移除成员 |
| Group | `remove` | `members[value eq "<user-id>"]` | 移除单个成员 |
| Group | `replace` | 无 path，value 为对象 | 更新 `displayName` 和/或替换 `members` |

成员 value 接受三种形态：`[{"value":"<uuid>"}]`、`{"value":"<uuid>"}`、`"<uuid>"`。

不支持的路径返回 `400 invalidPath`；值类型不对返回 `400 invalidValue`；全部带 `detail`。

## 6. 删除语义

IAM 不做物理删除：

- `DELETE /Users/{id}` → `status=disabled`，之后再 `GET` 仍返回 200 且 `active=false`
  （方便 IdP 重新启用；`PATCH /active=true` 可恢复）。
- `DELETE /Groups/{id}` → 群组 `status=disabled`，之后 `GET /Groups/{id}` 返回 **404**、
  列表也不再出现（SCIM 的 Group 没有 `active` 字段，只能这样表达）。
- 移除不存在的群组成员是**幂等**的（no-op），避免 IdP 同步漂移时报错。

## 7. 与 CSV 导入的关系

| 场景 | 推荐方式 |
|---|---|
| IdP 持续同步（增删改、禁用） | SCIM（本文档） |
| 一次性批量导入/迁移、带平台归属 | CSV：`POST /users/import`、`POST /groups/import` |
| 导出核对 | CSV 导出：`/users/export`、`/groups/export`、`/groups/{id}/members/export` |

两者写入同一套表，所以可以混用：先用 CSV 铺底，再接 SCIM 增量。注意 CSV 支持
`PLATFORM` 群组，SCIM 只读写 `GLOBAL` 群组：平台群组的 id 在 SCIM 里返回 404，
不会被列出、重命名或改成员（`scim_group_scope_test.go`）。

## 8. 限制与后续

- 不支持 `bulk`（`ServiceProviderConfig.bulk.supported=false`）、`sort`、`etag`。
- 不支持 `filter` 的 `and/or/ne/pr/co/sw/ew/gt/...`，也不支持 `attributes`/`excludedAttributes`。
- 不支持 `/Bulk`、`/Me`、`/Schemas` 之外的自定义资源；企业扩展
  （`urn:...:extension:enterprise:2.0:User`，如 `department`、`manager`）暂不映射。
- `meta.location` 是**相对路径**（`/api/v1/scim/v2/...`）；部分 IdP 会忽略它。
- `Group` 列表不内嵌 `members`（避免 N+1），单个 `GET` 才返回成员。
- 等值过滤目前是"候选页扫描 + 内存精确匹配"，单次最多扫 2000 条候选；`GET /Groups`
  不带 filter 时同样最多枚举 2000 个启用群组。数据量大时建议在 `iam_user.username`、
  `iam_user.email`（lower）、`iam_group.name` 上加 `lower()` 唯一/普通索引并改成直接
  等值 SQL。

## 9. 本地验证

```bash
# 单元测试（协议逻辑，无数据库）
go test ./internal/scim -count=1

# 集成测试（真实 PostgreSQL）
dropdb --if-exists iam_test_scim && createdb iam_test_scim
TEST_DATABASE_URL='postgres://localhost:5432/iam_test_scim?sslmode=disable' \
  go test ./internal/api -run TestSCIM -count=1 -p 1

# 手工冒烟（dev 模式，默认即全局管理员）
curl -s localhost:8080/api/v1/scim/v2/ServiceProviderConfig | jq .
curl -s -X POST localhost:8080/api/v1/scim/v2/Users \
  -H 'Content-Type: application/scim+json' \
  -d '{"userName":"zhangsan","displayName":"张三","emails":[{"value":"zs@example.edu"}]}' | jq .
curl -s 'localhost:8080/api/v1/scim/v2/Users?filter=userName%20eq%20%22zhangsan%22' | jq .
```

在生产上把手动操作换成 `Authorization: Bearer <admin token>` 即可。

## 10. IdP 配置速查

| IdP | 需要的值 |
|---|---|
| Okta（SCIM 2.0 app） | Base URL `https://iam.example.com/api/v1/scim/v2`，认证选 OAuth Bearer Token，粘贴管理员 access token |
| Entra ID（Provisioning） | Tenant URL 同上；Secret Token 填管理员 token；测试连接会请求 `/Users?filter=userName eq "..."` |
| JumpCloud | SCIM 2.0，Base URL 同上 |

首次同步前确认：`GET /ServiceProviderConfig` 返回 200、`GET /Users` 能列出用户。
