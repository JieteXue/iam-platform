# OpenFGA 关系投影

IAM Core 的 PostgreSQL 是授权配置的事实来源。OpenFGA 只保存从 IAM 数据投影出来的关系，用于关系型判定；即使 OpenFGA 数据丢失，也可以从 IAM 数据库完整重建。

## 1. 模型映射

`openfga-model/model.fga` 采用通用模型，不为每个平台角色写死 relation：

| IAM 数据 | OpenFGA tuple |
|---|---|
| 用户 Alice | `user:a1111...` |
| 群组 developers | `group:b1111...` |
| 群组成员 | `group:b1111...#member@user:a1111...` |
| 全局角色 teaching/admin | `role:teaching_admin#assignee@user:...` 或 `@group:b1111...#member` |
| 项目范围角色 project/project_admin (project X) | `role:project_project_<projectX>_project_admin#assignee@group:b2222...#member` |
| 角色所属平台 | `role:teaching_admin#platform@platform:teaching` |

判定流程：

1. IAM 根据 `permission.code` 找到该平台包含此权限的角色集合。
2. IAM 校验平台、资源范围、有效期与群组边界。
3. 对候选角色调用 OpenFGA Check：`role:<object>#assignee@user:<id>`。
4. 任一角色命中即允许；否则拒绝。

## 2. 从 IAM 重建关系

当前版本的 `iam-sync` 支持导出/写入全量关系：

```bash
# 打印将要写入的 tuple（默认 dry-run）
DATABASE_URL='postgres://localhost:5432/iam_dev?sslmode=disable' go run ./cmd/iam-sync

# 写入 OpenFGA
OPENFGA_API_URL=http://localhost:8082 \
OPENFGA_STORE_ID=<store-id> \
OPENFGA_MODEL_ID=<model-id> \
DATABASE_URL='postgres://localhost:5432/iam_dev?sslmode=disable' \
go run ./cmd/iam-sync -write
```

建议在授权变更后由 Outbox Worker 增量同步；`iam.iam_outbox_event` 已经记录所有变更事件，Worker 可按事件类型增删 tuple，并支持幂等重试与定期对账。

## 3. 本地运行 OpenFGA

```bash
docker run -p 8082:8080 openfga/openfga run
```

创建 store 并写入模型（需要 [OpenFGA CLI](https://openfga.dev/docs/getting-started/cli)）：

```bash
fga store create --name iam
fga model write --store-id <store-id> --file authorization/openfga-model/model.fga
```

完整开发栈见 `deployment/docker/docker-compose.yml`。

## 4. 当前边界

- v0 的授权判定使用内置 SQL 判定器，语义与上述关系模型一致，便于本地零依赖运行。
- OpenFGA 写入路径已经提供（`iam-sync -write`），但尚未实现基于 Outbox 的增量 Worker。
- 业务平台不应直接调用 OpenFGA，只能调用 IAM 的 `/api/v1/authorization/check`。
