# scripts

| 目录 | 脚本 | 用途 |
|---|---|---|
| `dev/` | `dev.sh` | 载入演示数据并启动 IAM API |
| `test/` | `smoke.sh` | 对运行中的 API 做冒烟检查（需干净库） |
| `test/` | `acceptance.py` | 验收套件：平台生命周期、判定、邀请、报告、Provider、SCIM、Webhook、审计 |
| `test/` | `runbook-walkthrough.py` | 按 runbook 走一遍端到端流程 |
| `test/` | `loadtest.py` | 授权判定并发压测 |
| `test/` | `revocation_latency.py` | 群组成员撤销到拒绝的延迟 |
| `docs/` | `render-api-surface.py` | 由 `api/openapi.yaml` 生成 `docs/reference/api-surface.md` |
| `docs/` | `render-admin-catalog.py` | 由 `internal/iamctl/catalog.json` 生成文档副本 |
| `docs/` | `check-admin-commands.py` | 校验命令目录与 OpenAPI 一致 |
| `import/` | `keycloak-users-to-json.py` | Keycloak 用户导出 → `/users/import` 载荷 |

常用入口：`make smoke`、`make acceptance`、`make walkthrough`、`make api-surface`、`make admin-commands-check`。
