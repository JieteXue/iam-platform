# internal/store

业务规则与 PostgreSQL 持久化的唯一实现。HTTP handler、CLI（`iam-seed` / `iam-sync` /
`iam-maintenance`）和测试都调用这里的函数，避免同一规则写两遍。

## 约定

1. **事务**：多表变更用 `s.withTx`；写操作同时调用 `auditAndOutbox`（领域事件）或
   `writeAudit`（只需审计），它们都会推进 `iam_authz_version`，让缓存失效。
2. **错误**：只返回 `ErrNotFound` / `ErrConflict` / `ErrValidation` / `ErrForbidden`
   （用 `fmt.Errorf("%w: ...")` 包装），由 API 层统一映射成 HTTP 状态码。
3. **作用域**：平台相关查询统一用 `platformGroupScope`（平台群组 + 平台自有组织的组织群组）
   与 `iam_organization.platform_id`，不要在 handler 里手写归属判断。
4. **列表**：一律 `(limit, offset, q)` 并返回 `total`；导出用单独的 `Export*` 方法。
5. **迁移**：`database/migrations/NNNN_*.sql` 只追加，不改历史文件。

## 文件地图

| 文件 | 负责 |
|---|---|
| `users.go` | 用户 CRUD、身份映射、启用/禁用 |
| `provisioning.go` | 首次登录建档、邀请、审批、个人资料 |
| `organizations.go` / `organization_members.go` / `organization_policies.go` / `organization_relations.go` | 组织、成员、策略、关系 |
| `groups.go` | 群组、成员、平台作用域、编码规则 |
| `roles.go` | 平台角色、权限、资源 |
| `bindings.go` | 群组/用户 → 角色绑定与作用域 |
| `authz.go` | 授权判定、生效角色/权限、来源解释 |
| `audit.go` | 审计查询/导出/保留、Outbox 列表 |
| `export.go` | CSV 导出查询 |
| `platform_owners.go` / `platform_admin.go` | 平台所有者与平台管理面 |
| `tuples.go` | OpenFGA 关系投影 |
