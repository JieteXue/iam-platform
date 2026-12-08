# 平台超级管理员与平台管理 API

## 规则

- 新建平台必须至少指定一个 owner。
- 创建平台时自动生成平台内角色 `super_admin`（平台超级管理员）。
- owner 会被绑定到该角色，作用域为平台 `GLOBAL`。
- `super_admin` 可以执行平台内任意权限，包括后续新增的权限；但只限本平台，不能获得其他平台的权限。
- 平台所有者至少保留一个，删除最后一个 owner 会被服务端拒绝（`pg_advisory_xact_lock` + 计数校验）。
- **平台主管理员（primary owner）**：每个平台只有一个，默认是建平台/审批通过的那个人。
  它可以把别人加为**平台管理员**，也可以把主管理员身份**转交**给某个已有管理员 ——
  转交后自己自动降级为普通平台管理员。
- 普通平台管理员只能看管理员名单，不能加人、不能转交。
- 平台的"负责人"（owner 列表）本身仍是 IAM 的全局决定，全局管理员可用
  `/api/v1/platforms/{id}/owners` 增删；平台端 `/platform-admin/{id}/owners` 只读。
- 平台超级管理员不能创建平台或全局用户，也不能修改全局角色与全局群组——这些属于全局 IAM 管理员职责。

## 数据结构

- `iam_platform`
- `iam_role.is_super_admin`
- `iam_user_role_binding`（owner → super_admin，scope=GLOBAL）
- 平台权限创建时自动加入 super_admin 角色

## 全局管理员接口（管理所有平台）

```text
GET    /api/v1/platforms
POST   /api/v1/platforms                      # owner_user_ids 至少一个
GET    /api/v1/platforms/{id}/owners
POST   /api/v1/platforms/{id}/owners
DELETE /api/v1/platforms/{id}/owners/{userId}
```

创建平台：

```json
{
  "code": "teaching",
  "name": "教学平台",
  "owner_user_ids": ["user-uuid"]
}
```

## 平台管理员接口（只作用于自己的平台）

平台超级管理员先调 `/api/v1/me/platforms` 拿到自己可管理的平台，
其余请求全部走 `/api/v1/platform-admin/{platformId}/...`，服务端逐个校验 super_admin 绑定。

```text
GET    /api/v1/me/platforms

GET    /api/v1/platform-admin/{platformId}/summary
GET    /api/v1/platform-admin/{platformId}/audit
GET    /api/v1/platform-admin/{platformId}/owners       # 管理员名单（含 primary 标记）
POST   /api/v1/platform-admin/{platformId}/admins       # 仅主管理员：加管理员
DELETE /api/v1/platform-admin/{platformId}/admins/{userId}   # 仅主管理员：移除
PUT    /api/v1/platform-admin/{platformId}/primary-owner     # 仅主管理员：转交主管理员
GET    /api/v1/platform-admin/{platformId}/requests
POST   /api/v1/platform-admin/{platformId}/requests/{requestId}/approve|reject
GET    /api/v1/platform-admin/{platformId}/oidc          # 主管理员可写
PUT    /api/v1/platform-admin/{platformId}/oidc
POST   /api/v1/platform-admin/{platformId}/oidc/rotate-secret   # 仅主管理员

GET    /api/v1/platform-admin/{platformId}/roles
POST   /api/v1/platform-admin/{platformId}/roles
POST   /api/v1/platform-admin/{platformId}/roles/{roleId}/disable|enable
GET    /api/v1/platform-admin/{platformId}/roles/{roleId}/permissions
PUT    /api/v1/platform-admin/{platformId}/roles/{roleId}/permissions

GET    /api/v1/platform-admin/{platformId}/permissions
POST   /api/v1/platform-admin/{platformId}/permissions
POST   /api/v1/platform-admin/{platformId}/permissions/{permissionId}/disable|enable
GET    /api/v1/platform-admin/{platformId}/resources
POST   /api/v1/platform-admin/{platformId}/resources
POST   /api/v1/platform-admin/{platformId}/resources/{resourceId}/disable|enable

GET    /api/v1/platform-admin/{platformId}/users             # 只读，成员选择器（最小 2 字符查询）

GET    /api/v1/platform-admin/{platformId}/groups?q=&limit=&offset=
POST   /api/v1/platform-admin/{platformId}/groups
PATCH  /api/v1/platform-admin/{platformId}/groups/{groupId}
DELETE /api/v1/platform-admin/{platformId}/groups/{groupId}
POST   /api/v1/platform-admin/{platformId}/groups/{groupId}/move|duplicate
POST   /api/v1/platform-admin/{platformId}/groups/{groupId}/disable|enable
POST   /api/v1/platform-admin/{platformId}/groups/import
GET    /api/v1/platform-admin/{platformId}/groups/export

GET    /api/v1/platform-admin/{platformId}/groups/{groupId}/members?q=&limit=&offset=
POST   /api/v1/platform-admin/{platformId}/groups/{groupId}/members
POST   /api/v1/platform-admin/{platformId}/groups/{groupId}/members/import
GET    /api/v1/platform-admin/{platformId}/groups/{groupId}/members/export
DELETE /api/v1/platform-admin/{platformId}/groups/{groupId}/members/{userId}

GET    /api/v1/platform-admin/{platformId}/group-sources
GET    /api/v1/platform-admin/{platformId}/group-sources/{sourceGroupId}/members
GET    /api/v1/platform-admin/{platformId}/groups/{groupId}/inclusions
POST   /api/v1/platform-admin/{platformId}/groups/{groupId}/inclusions
POST   /api/v1/platform-admin/{platformId}/groups/{groupId}/inclusions/{inclusionId}/freeze|resume|delete
DELETE /api/v1/platform-admin/{platformId}/groups/{groupId}/inclusions/{inclusionId}
POST   /api/v1/platform-admin/{platformId}/groups/member-filter/preview
POST   /api/v1/platform-admin/{platformId}/groups/{groupId}/members/filter
POST   /api/v1/platform-admin/{platformId}/groups/{groupId}/member-filter/impact|diff
GET    /api/v1/platform-admin/{platformId}/filter-templates
POST   /api/v1/platform-admin/{platformId}/filter-templates
PATCH  /api/v1/platform-admin/{platformId}/filter-templates/{id}
DELETE /api/v1/platform-admin/{platformId}/filter-templates/{id}

GET    /api/v1/platform-admin/{platformId}/bindings
POST   /api/v1/platform-admin/{platformId}/bindings
DELETE /api/v1/platform-admin/{platformId}/bindings/{bindingId}
GET    /api/v1/platform-admin/{platformId}/user-bindings
POST   /api/v1/platform-admin/{platformId}/user-bindings        # 批量授予
DELETE /api/v1/platform-admin/{platformId}/user-bindings        # 批量撤销

GET    /api/v1/platform-admin/{platformId}/invitations
POST   /api/v1/platform-admin/{platformId}/invitations
DELETE /api/v1/platform-admin/{platformId}/invitations/{invitationId}
POST   /api/v1/platform-admin/{platformId}/invitations/{invitationId}/resend

GET    /api/v1/platform-admin/{platformId}/notify-providers
POST   /api/v1/platform-admin/{platformId}/notify-providers
GET|PATCH|DELETE /api/v1/platform-admin/{platformId}/notify-providers/{id}
POST   /api/v1/platform-admin/{platformId}/notify-providers/{id}/test

GET    /api/v1/platform-admin/{platformId}/webhooks
POST   /api/v1/platform-admin/{platformId}/webhooks
GET|PATCH|DELETE /api/v1/platform-admin/{platformId}/webhooks/{webhookId}
POST   /api/v1/platform-admin/{platformId}/webhooks/{webhookId}/rotate-secret|test
GET    /api/v1/platform-admin/{platformId}/webhooks/{webhookId}/deliveries
POST   /api/v1/platform-admin/{platformId}/webhooks/{webhookId}/deliveries/{deliveryId}/retry

GET    /api/v1/platform-admin/{platformId}/members/{userId}/sessions   # 只读
```

### 群组层级与来源

- 群组是唯一的层级容器：`GLOBAL`（跨平台）或 `PLATFORM`（本平台）；组织模型已在迁移 0024 移除。
- 平台管理员只能维护本平台的 `PLATFORM` 群组；`GLOBAL` 群组由 IAM 管理员维护。
- 父子群组必须同为 `PLATFORM` 且同平台；子群组继承祖先群组的角色绑定（`parent_group_id`）。
- inclusion（把一个组作为成员来源）只能引用**公开的 GLOBAL 组，或本平台已授权的 GLOBAL 组**；
  其余不可见的 GLOBAL 组需要 IAM 管理员代为接线（平台侧返回 403）。
- 成员筛选规则（`member_filter`）只接受至少一条规则，且所有 platform/role/group 引用必须是本平台或可见的；
  空规则会 422，避免导出整个用户目录。

要点：

- 群组导入强制 `group_type=PLATFORM` 且归属当前平台，导入数据里的类型/平台字段会被覆盖。
- 群组列表、群组成员都是服务端搜索 + 分页，不会一次加载全部数据。
- 导出均为 CSV（UTF-8 BOM），可被 Excel 直接打开后再次导入。
- 任何跨平台 id（群组、角色、绑定）都会被拒绝，返回 403。

## 使用方式

控制台的平台详情页与下列 API 一一对应；脚本/CLI 可直接调用 API：

- 概览：`GET /platform-admin/{platformId}/summary`
- 群组 / 角色 / 权限 / 资源 / 授权 / 邀请 / Webhook / 所有者：见上面接口列表
- 列表一律 `?q=&limit=&offset=`，选择器按关键字搜索（不要全量拉取）

### 本地验证平台管理员视图

dev 认证默认是全局管理员。要模拟某个 IAM 用户的平台视图：

```bash
# 模拟 alice（普通用户 / 平台所有者）
curl -H 'X-IAM-Dev-User: alice' localhost:8080/api/v1/me/platforms

# 不带头 = 全局管理员
curl localhost:8080/api/v1/platforms
```

`X-IAM-Dev-User` 只在 `AUTH_MODE=dev` 下生效，OIDC 模式下会被忽略。

## 迁移

`0005_platform_super_admin.sql` 会为已有平台创建 `super_admin` 角色；若平台还没有 owner，会将最早创建的有效用户作为临时 owner。上线后应通过 `/platforms/{id}/owners` 把 owner 调整为真实的平台负责人。
