# 季度权限复核报告（Access Review）

> 面向《管理手册》§4.5 的季度权限复核：一键导出「平台 × 角色 × 用户 × 来源」的
> 有效授权清单，交给平台所有者逐条确认 `保留 / 调整 / 回收`，安全团队抽查。
> 报告由数据库实时计算，不需要额外建表或定时任务。

## 1. 报告口径

- **一行 = 一个用户在一个平台上通过一个来源获得的一个角色**。
  同一用户同时被直接授权和通过群组授权，会出现两行，`source_type` 分别是
  `USER` 和 `GROUP`；同一用户在同一群组的多个绑定，按 `binding_id` 分行。
- 只包含**当前有效**的授权：
  - 绑定 `status = 'active'` 且 `valid_from <= now()` 且 `valid_until` 为空或未到期；
  - 群组来源额外要求群组 `status = 'active'`、成员 `status = 'active'` 且
    `expires_at` 为空或未到期；
  - 默认只保留用户、角色、平台均为 `active` 的行。
- **不展开作用域**：`scope_type = PROJECT/RESOURCE` 时只给出
  `scope_id`，需要用资源接口再解析名称。
- 撤销、过期、未生效的授权不会出现，所以报告可以直接当作"当前谁能做什么"。

## 2. 接口

| 受众 | 方法与路径 | 说明 |
|---|---|---|
| 全局管理员（`iam-admin`） | `GET /api/v1/reports/access-review` | 默认全部平台，可用 `platform_id` 过滤 |
| 平台超级管理员 | `GET /api/v1/platform-admin/{platformId}/reports/access-review` | 平台固定为路径中的平台，`platform_id` 参数被忽略 |

查询参数：

| 参数 | 取值 | 默认 | 说明 |
|---|---|---|---|
| `platform_id` | UUID | 空（全部平台） | 仅全局接口生效 |
| `include_disabled` | `true` / `false` | `false` | 为 `true` 时保留用户/角色/平台已停用的行，便于审计"停用但仍有绑定"的情况 |
| `format` | `json` / `csv` | `json` | `csv` 直接下载，带 UTF-8 BOM，Excel 可直接打开 |

返回码：`400`（`platform_id` 不是 UUID、`include_disabled` 不是布尔、`format` 非法）、
`403`（平台接口：调用者不是该平台的超级管理员）。

## 3. 字段

字段顺序即 CSV 列顺序，与 `json` 的键一一对应。

| 字段 | 类型 | 说明 |
|---|---|---|
| `platform_code` | string | 平台编码，如 `teaching` |
| `platform_name` | string | 平台名称 |
| `role_code` | string | 角色编码，如 `teacher` |
| `role_name` | string | 角色名称 |
| `user_id` | uuid | 用户 id |
| `username` | string | 登录名 |
| `display_name` | string | 显示名 |
| `email` | string | 邮箱，可为空 |
| `source_type` | `USER` / `GROUP` | 直接绑定还是群组授权 |
| `group_code` | string | `GROUP` 时的群组编码，`USER` 时为空 |
| `group_name` | string | `GROUP` 时的群组名称，`USER` 时为空 |
| `scope_type` | `GLOBAL` / `PROJECT` / `RESOURCE` | 作用域类型 |
| `scope_id` | uuid / null | 作用域对象 id，`GLOBAL` 时为 `null` |
| `binding_id` | uuid | `iam_user_role_binding` 或 `iam_group_role_binding` 的 id，便于定位和回收 |
| `valid_until` | timestamp / null | 绑定到期时间，`null` 表示长期 |
| `last_login_at` | timestamp / null | 最近一次登录；`null` 表示从未登录（重点复核对象） |
| `user_status` | string | 用户状态（`active` / `disabled` / `pending`） |
| `role_status` | string | 角色状态 |

排序：`platform_code`、`role_code`、`username`，再按来源、群组、作用域、绑定 id
保证稳定（同一份数据多次导出顺序一致，便于 diff）。

## 4. JSON 示例

```bash
curl -s -H "Authorization: Bearer $IAM_ADMIN_TOKEN" \
  "https://iam.example.com/api/v1/reports/access-review?platform_id=22222222-2222-4222-8222-000000000001" | jq
```

```json
{
  "items": [
    {
      "platform_code": "teaching",
      "platform_name": "教学平台",
      "role_code": "admin",
      "role_name": "管理员",
      "user_id": "a1111111-1111-4111-8111-111111111111",
      "username": "alice",
      "display_name": "张爱丽",
      "email": "alice@example.edu",
      "source_type": "GROUP",
      "group_code": "developers",
      "group_name": "研发人员",
      "scope_type": "GLOBAL",
      "scope_id": null,
      "binding_id": "f1111111-1111-4111-8111-111111111111",
      "valid_until": null,
      "last_login_at": "2026-11-20T08:31:00Z",
      "user_status": "active",
      "role_status": "active"
    }
  ],
  "total": 1,
  "generated_at": "2026-11-26T03:12:09.481Z"
}
```

## 5. CSV 示例

```bash
# 全局管理员
curl -sS -H "Authorization: Bearer $IAM_ADMIN_TOKEN" -OJ \
  "https://iam.example.com/api/v1/reports/access-review?format=csv"

# 平台所有者（只导出本平台）
curl -sS -H "Authorization: Bearer $IAM_PLATFORM_TOKEN" -OJ \
  "https://iam.example.com/api/v1/platform-admin/$PLATFORM_ID/reports/access-review?format=csv"
```

- 文件名：`access-review-YYYYMMDD-HHMMSS.csv`
- 编码：UTF-8 **带 BOM**（`EF BB BF`），Excel / Numbers 直接打开不乱码
- 表头与字段顺序：

```csv
platform_code,platform_name,role_code,role_name,user_id,username,display_name,email,source_type,group_code,group_name,scope_type,scope_id,binding_id,valid_until,last_login_at,user_status,role_status
teaching,教学平台,admin,管理员,a1111111-1111-4111-8111-111111111111,alice,张爱丽,alice@example.edu,GROUP,developers,研发人员,GLOBAL,,f1111111-1111-4111-8111-111111111111,,2026-11-20 08:31:00,active,active
project,项目管理平台,project_admin,项目管理员,a1111111-1111-4111-8111-111111111111,alice,张爱丽,alice@example.edu,GROUP,tech_department,技术部,PROJECT,e1111111-1111-4111-8111-111111111111,f1111111-1111-4111-8111-111111111113,,,active,active
```

时间列格式为 `YYYY-MM-DD HH:MM:SS`（本地导出时区为 UTC，按需自行转换）。

## 6. 与复核模板的对应关系

`docs/management/templates/access-review.csv` 是人工填写的复核表，报告的列可以直接映射过去：

| 模板列 | 报告字段 | 说明 |
|---|---|---|
| `platform` | `platform_code` | 平台编码 |
| `role_code` | `role_code` | 角色编码 |
| `user` | `email`（为空时用 `username`） | 便于对账到人员名单 |
| `source` | `source_type` + `group_code` | `USER` → `user-binding`；`GROUP` → `group:<group_code>` |
| `scope` | `scope_type` + `scope_id` | `GLOBAL` → `GLOBAL`；其余 → `<TYPE>:<scope_id>` |
| `last_login` | `last_login_at` | 未登录为空，是重点复核信号 |
| `decision` / `reviewer` / `reviewed_at` | — | 由复核人填写 `keep / adjust / revoke` |

转换示例（`jq` + `awk` 一行式）：

```bash
curl -s -H "Authorization: Bearer $IAM_ADMIN_TOKEN" \
  "https://iam.example.com/api/v1/reports/access-review" \
| jq -r '.items[] | [
    .platform_code,
    .role_code,
    (if .email != "" then .email else .username end),
    (if .source_type == "GROUP" then "group:" + .group_code else "user-binding" end),
    (if .scope_type == "GLOBAL" then "GLOBAL" else .scope_type + ":" + .scope_id end),
    (.last_login_at // "")
  ] | @csv' > review.csv
```

## 7. 建议的复核流程

1. **导出**：季度初由 IAM 系统负责人导出全局报告（`include_disabled=false`），
   同时导出一份 `include_disabled=true` 作为对照，找出"人已停用但绑定仍在"的残留。
2. **分派**：按 `platform_code` 拆给各平台所有者，平台所有者也可以自行通过
   `/platform-admin/{platformId}/reports/access-review` 导出本平台清单。
3. **判定**：逐行标记 `keep / adjust / revoke`；`last_login_at` 为空或早于两个季度的行、
   `valid_until` 为空的长期授权、`scope_type=GLOBAL` 的高敏角色优先复核。
4. **执行**：`revoke` 的行用 `binding_id` 调
   `DELETE /api/v1/user-role-bindings/{id}` 或 `DELETE /api/v1/group-role-bindings/{id}`
   （平台版为 `/platform-admin/{platformId}/bindings/{bindingId}`），回收动作写入审计。
5. **归档**：把填好的复核表与当次导出的 CSV 一并归档，报告中的 `binding_id`
   就是审计追溯的锚点；下次复核用同一口径导出即可做差异比对。

## 8. 相关接口

- 授权实际判定：`POST /api/v1/authorization/check`（见 `docs/reference/api.md`）
- 单个用户的授权来源：`GET /api/v1/users/{id}/effective-permissions`
- 绑定列表 / 撤销：`/api/v1/user-role-bindings`、`/api/v1/group-role-bindings`
- 资源名称解析：`/api/v1/platform-admin/{pid}/resources`
