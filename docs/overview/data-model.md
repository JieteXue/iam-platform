# 数据模型

数据库：PostgreSQL 14+，所有对象位于 `iam` Schema。迁移文件：`database/migrations/0001_init.sql`。

## 1. ER 图

```mermaid
erDiagram
    IAM_USER ||--o{ IAM_IDENTITY : has
    IAM_USER ||--o{ IAM_GROUP_MEMBER : joins
    IAM_GROUP ||--o{ IAM_GROUP_MEMBER : contains
    IAM_GROUP ||--o{ IAM_GROUP : parent
    IAM_PLATFORM ||--o{ IAM_GROUP : owns
    IAM_PLATFORM ||--o{ IAM_ROLE : defines
    IAM_PLATFORM ||--o{ IAM_PERMISSION : defines
    IAM_ROLE ||--o{ IAM_ROLE_PERMISSION : grants
    IAM_PERMISSION ||--o{ IAM_ROLE_PERMISSION : included
    IAM_GROUP ||--o{ IAM_GROUP_ROLE_BINDING : receives
    IAM_USER ||--o{ IAM_USER_ROLE_BINDING : receives
    IAM_ROLE ||--o{ IAM_GROUP_ROLE_BINDING : role
    IAM_ROLE ||--o{ IAM_USER_ROLE_BINDING : role
    IAM_PLATFORM ||--o{ IAM_GROUP_ROLE_BINDING : target
    IAM_PLATFORM ||--o{ IAM_USER_ROLE_BINDING : target
    IAM_PLATFORM ||--o{ IAM_RESOURCE : contains
    IAM_RESOURCE ||--o{ IAM_RESOURCE : parent
```

## 2. 身份

### iam_user

| 字段 | 类型 | 说明 |
|---|---|---|
| id | uuid PK | 内部用户 ID |
| username | varchar(100) unique | 登录名 / 展示用 |
| display_name | varchar(200) | 显示名称 |
| email | varchar(255) | 联系信息，**不用于身份关联** |
| status | varchar(20) | `active` / `disabled` |
| created_at / updated_at | timestamptz | 时间戳（触发器维护 updated_at） |

### iam_identity

外部身份映射。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | uuid PK | |
| user_id | uuid FK → iam_user | |
| issuer | text | OIDC Issuer |
| subject | text | OIDC `sub` |
| provider | varchar(50) | 默认 `keycloak` |

约束：`UNIQUE(issuer, subject)`。不要仅用 email 关联身份，邮箱可能变化或被重新分配。

## 3. 平台与群组

> 组织模型（`iam_organization*`、`iam_resource.organization_id`、`ORGANIZATION` 作用域）
> 已在迁移 `0024_remove_organizations.sql` 删除；群组是唯一的层级容器。

### iam_platform

| 字段 | 说明 |
|---|---|
| id | uuid PK |
| code | 平台编码，唯一（如 `teaching`） |
| name | 名称 |
| status | active / disabled |

### iam_group

| 字段 | 说明 |
|---|---|
| id | uuid PK |
| code | 唯一 |
| name | 名称 |
| group_type | `GLOBAL` / `PLATFORM` |
| platform_id | 平台群组必填（全局群组为空） |
| parent_group_id | 可选父群组；父子必须同平台，子群组继承父绑定的角色 |
| description | 描述 |
| status | active / disabled / deleted（软删除，code 改名释放） |

数据库 CHECK：

```sql
(group_type = 'GLOBAL'   AND platform_id IS NULL)
OR (group_type = 'PLATFORM' AND platform_id IS NOT NULL)
```

父群组触发器要求父子 `group_type` 与 `platform_id` 完全一致，并拒绝环。

### iam_group_member

| 字段 | 说明 |
|---|---|
| group_id + user_id | 唯一 |
| joined_at | 加入时间 |
| expires_at | 可选有效期 |
| status | active / disabled |

索引：`(user_id, status)`、`(group_id, status)`。

## 5. 角色与权限

### iam_role

| 字段 | 说明 |
|---|---|
| platform_id | 所属平台 |
| code | 平台内唯一：`UNIQUE(platform_id, code)` |
| name / description | 展示信息 |
| status | active / disabled |

### iam_permission

| 字段 | 说明 |
|---|---|
| platform_id | 所属平台 |
| code | 平台内唯一，如 `task.approve` |
| name | 展示名 |
| resource_type | 资源类型（如 `task`） |
| action | 操作（如 `approve`） |

### iam_role_permission

`PRIMARY KEY(role_id, permission_id)`，双方外键均级联删除。

## 6. 资源

### iam_resource

| 字段 | 说明 |
|---|---|
| platform_id | 所属平台 |
| resource_type | `project` / `document` / `course` … |
| code | 平台内同类型唯一：`UNIQUE(platform_id, resource_type, code)` |
| name | 名称 |
| parent_id | 上级资源，自引用；用于范围继承 |

## 7. 授权绑定

### iam_group_role_binding

| 字段 | 说明 |
|---|---|
| id | uuid PK |
| group_id | 授权主体（群组） |
| platform_id | 目标平台 |
| role_id | 授予角色 |
| scope_type | GLOBAL / PROJECT / RESOURCE |
| scope_id | 非 GLOBAL 时必填 |
| effect | 目前仅 ALLOW |
| status | active / revoked |
| valid_from / valid_until | 有效期 |
| created_by / created_at | 审计信息 |

约束：

```sql
CHECK ((scope_type = 'GLOBAL' AND scope_id IS NULL)
    OR (scope_type <> 'GLOBAL' AND scope_id IS NOT NULL))
```

部分唯一索引防止重复生效绑定：

```sql
UNIQUE (group_id, platform_id, role_id, scope_type, COALESCE(scope_id, '00000000-...'))
WHERE status = 'active';
```

### iam_user_role_binding

结构与群组绑定一致，主体字段为 `user_id`。

## 8. 审计与事件

| 表 | 用途 |
|---|---|
| `iam_audit_log` | 操作者、动作、对象、JSON 详情、时间 |
| `iam_outbox_event` | 待同步事件，状态 `pending/processing/done/failed`，尝试次数、错误 |
| `iam_policy_version` | 角色权限变更时递增，用于缓存 key 与决策版本 |
| `iam_sync_checkpoint` | 预留：OpenFGA 同步位点 |

## 9. 授权示例

Alice：

```text
直接授权：
  teaching / auditor / PROJECT project-y

群组 developers（GLOBAL）：
  teaching / admin / GLOBAL
  research / researcher / GLOBAL

群组 tech_department（PLATFORM，project）：
  project / project_admin / PROJECT 项目 X

群组 teaching_ops（PLATFORM，teaching）：
  teaching / viewer / GLOBAL
```

最终权限是四类来源的并集；每个来源都保留 scope，不会因为拥有项目 X 的管理员角色而获得项目 Y 的权限。

## 10. 迁移与演示数据

- 迁移自动执行：`iam-server` / `iam-seed` 启动时按文件名顺序应用 `database/migrations/*.sql`，记录到 `public.schema_migrations`。
- 演示数据：`database/seed/0001_demo.sql`，使用固定 UUID，可重复执行（`ON CONFLICT DO NOTHING`）。

## 群组编码作用域（0007 / 0024）

- 全局群组：`code` 全局唯一（`uq_iam_group_global_code`）。
- 平台群组：`(platform_id, code)` 唯一（`uq_iam_group_platform_code`）。
- 父子关系不能跨作用域：父群组的 `group_type` 与 `platform_id` 必须与子群组一致。
- 平台管理接口只列出该平台的平台群组；全局群组由 IAM 管理员维护。
