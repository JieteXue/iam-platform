# 群组与名单批量导入

导入导出以 API 为准（界面暂停维护）：

- 群组列表：`GET /groups?q=&group_type=&limit=&offset=`（服务端搜索 + 分页）
- 新建 / 导入：`POST /groups`、`POST /groups/import`
- 群组成员：`GET/POST /groups/{id}/members`、`POST /groups/{id}/members/import`
- 授权绑定的群组/用户选择：用搜索接口按关键字取前 20 条，不要全量拉取

## 群组 CSV

表头：

```text
code,name,group_type,platform_code,description
```

示例：

```csv
code,name,group_type,platform_code,description
devs,研发人员,GLOBAL,,跨平台研发群组
teaching_ops,教学运营组,PLATFORM,teaching,平台运营
```

- `group_type`：`GLOBAL` / `PLATFORM`（组织类型已在迁移 0024 移除）
- 平台群组使用 `platform_code`

API：

```http
POST /api/v1/groups/import
```

```json
{"groups":[{"code":"devs","name":"研发人员","group_type":"GLOBAL"}]}
```

返回每个条目的 `created` / `exists` / `error`，单条失败不会中断整批。

## 名单 CSV

表头使用以下任意一个或组合：

```text
username,email,user_id
```

示例：

```csv
username,email
alice,
bob,bob@example.edu
```

- 优先使用 `username` 或 `user_id`
- 邮箱匹配到多个用户时会报歧义错误
- 最多 10,000 行

API：

```http
POST /api/v1/groups/{id}/members/import
```

```json
{"entries":[{"username":"alice"},{"email":"bob@example.edu"}]}
```

## 导出

导出接口：

```text
GET /api/v1/groups/export?group_type=&q=
GET /api/v1/groups/{id}/members/export?q=
GET /api/v1/users/export?q=&status=
```

导出文件带 UTF-8 BOM，可直接用 Excel 打开。群组成员导出包含 username/display_name/email/status/joined_at/expires_at，导入时优先使用 username。

## 用户导入

```http
POST /api/v1/users/import
```

```json
{"users":[{"username":"dave","display_name":"Dave","email":"dave@example.edu"}]}
```

用户导入和名单导入都是逐条返回结果，便于前端展示错误行。

## 平台管理员导入

平台超级管理员使用平台内接口，作用域被服务端强制限制在当前平台：

```text
POST /api/v1/platform-admin/{platformId}/groups/import
POST /api/v1/platform-admin/{platformId}/groups/{groupId}/members/import
```

- 群组导入的行内 `group_type`、`platform_id` 会被忽略并强制设为 `PLATFORM` + 当前平台。
- 名单导入与全局接口相同：`username` / `email` / `user_id` 三选一，逐行返回结果。
- 导出对应 `/groups/export` 与 `/groups/{groupId}/members/export`（同为 CSV + BOM），可直接作为再次导入的模板。
