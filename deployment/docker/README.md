# Docker Compose 本地开发栈

> 只想"一键跑起来看界面"请用 **[`../example`](../example)**（单端口 :8080，已验证
> admin/admin 可登录）。本目录是带 Redis / OpenFGA / 监控 profile 的开发栈，
> API 以 `AUTH_MODE=dev` 启动。

```bash
cd deployment/docker
docker compose up -d --build
```

默认服务：

- PostgreSQL `:5432`
- Keycloak `:8081`
- IAM API `:8080`
- OpenFGA `:8082`
- Redis `:6379`

## OpenFGA + Outbox

```bash
# 创建 store/model，输出 OPENFGA_STORE_ID / OPENFGA_MODEL_ID
OPENFGA_API_URL=http://localhost:8082 ./bootstrap-openfga.sh
```

把输出写入环境变量后启动 Worker：

```bash
export OPENFGA_STORE_ID=...
export OPENFGA_MODEL_ID=...
docker compose --profile outbox up -d iam-outbox
```

## 监控

```bash
docker compose --profile observability up -d
```

- Prometheus: <http://localhost:9090>
- Grafana: <http://localhost:3001>（admin/admin）
- OTLP: `4317` / `4318`

Grafana 手动导入 `deployment/monitoring/grafana-dashboard.json`，数据源 UID 改为 `prometheus`。
