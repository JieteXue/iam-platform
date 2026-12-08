# IAM

身份与授权服务，面向多平台场景：**Keycloak 负责登录，IAM 负责档案、组织/分组、邀请与跨平台授权**。
Go 后端 + React 管理门户，PostgreSQL 存储，OpenFGA 做关系授权。

> Status: pre-1.0. The HTTP surface under `/api/v1` is stable; internal packages are
> still being reorganised (see `docs/architecture`).

## What it does

- **登录**：Keycloak (OIDC + PKCE)，IAM 校验 token 并把 Keycloak 用户映射为 IAM 档案。
- **平台目录**：每个接入平台有自己的角色、权限、字段申请、回调地址、SMTP 与成员。
- **分组**：平台组、全局组、基于规则（ID 前缀/区间、邮箱、所属组…）的实时组，带 Finder 式多层浏览。
- **准入**：邀请链接、加入码、自助注册审批，全部走可重试的邮件队列。
- **授权**：`POST /api/v1/authorization/check` 统一判定，OpenFGA 影子模式可对照 SQL 结果。
- **开发者体验**：平台 CLI token、SCIM、Webhook、OpenAPI、Go/TS/Java SDK。
- **GitHub**：连接一次即存加密 token，后续可按用户身份为公开仓库 star/unstar。

## Architecture

```mermaid
flowchart LR
  user[Browser] --> portal[React portal]
  portal -->|OIDC| kc[Keycloak]
  portal -->|Bearer token| api[IAM API]
  api --> db[(PostgreSQL)]
  api -->|admin API| kc
  api -->|check| fga[(OpenFGA)]
  api --> queue[(email queue)]
  worker[iam-email] --> queue
  worker --> smtp[SMTP]
```

| Path | Contents |
| --- | --- |
| `internal/api` | HTTP 路由、中间件、handler（薄层） |
| `internal/{identity,access,groups,onboarding,notify,github,audit}` | 领域逻辑 |
| `internal/store` | pgx 连接池、事务、迁移执行器 |
| `web/auth-portal` | React 门户（账号页 + 管理控制台） |
| `api/openapi.yaml` | 接口契约 |
| `database/migrations` | 顺序迁移，只增不改 |
| `integrations/` | 平台 SDK |

## Quickstart

Requires Docker with Compose.

```bash
cd deployment/example
docker compose up --build
```

Open <http://localhost:8080> and sign in with **admin / admin** (dev only).
On a network that cannot reach Docker Hub or `proxy.golang.org`, run it as
`GOPROXY=https://goproxy.cn,direct docker compose up --build` and configure a
registry mirror for the daemon.
The compose file starts PostgreSQL, Keycloak (realm imported from `realm.json`,
accounts `admin`/`admin`, `alice`/`alice`), the IAM API, the portal and a demo seed.

| URL | What |
| --- | --- |
| `http://localhost:8080/` | Portal |
| `http://localhost:8080/#/admin` | Console (admin) |
| `http://localhost:8080/api/v1/public/registration-info` | Public policy probe |
| `http://localhost:8080/auth/realms/main/account` | Keycloak account console |

## Local development (no Docker)

```bash
# 1. PostgreSQL
createdb iam_dev
export DATABASE_URL='postgres://localhost:5432/iam_dev?sslmode=disable'

# 2. API in dev auth mode (no Keycloak needed)
AUTH_MODE=dev go run ./cmd/iam-server

# 3. Portal
cd web/auth-portal && npm ci && npm run dev   # http://localhost:5173
```

`AUTH_MODE=dev` trusts local requests and reads the actor from `X-IAM-Actor`
(default `dev-admin`). Never use it outside a laptop.

## Configuration

All settings are environment variables; see `.env.example`. The ones you will
touch first:

| Variable | Default | Meaning |
| --- | --- | --- |
| `DATABASE_URL` | – | PostgreSQL DSN |
| `AUTH_MODE` | `dev` | `dev` or `oidc` |
| `OIDC_ISSUER` | – | e.g. `http://localhost:8080/auth/realms/main` |
| `OIDC_CLIENT_ID` | – | public client used by the portal |
| `PUBLIC_BASE_URL` | – | absolute origin used in emails and links |
| `IAM_REGISTRATION_MODE` | `invite` | `open`, `invite`, `closed` |
| `IAM_REGISTRATION_EMAIL_DOMAINS` | empty | comma-separated suffix allowlist |
| `CORS_ORIGINS` | empty | portal origins allowed to call the API |

Every variable, its default and production notes: [`docs/reference/configuration.md`](docs/reference/configuration.md).

## Tests

```bash
bash scripts/check.sh        # gofmt, build, vet, arch rules, Go tests, portal tsc + build
make audit                   # govulncheck + npm audit (needs network)
go test ./internal/... -p 1  # needs TEST_DATABASE_URL
```

## Documentation

- `docs/architecture/modules.en.md` — layering, request lifecycle, extension points
- `docs/guides/` — onboarding a platform, SCIM, webhooks, join codes, iamctl
- `api/openapi.yaml` — the API contract
- `docs/operations/` — internal runbooks (not part of the public repository)

## Security

See `SECURITY.md`. Report vulnerabilities privately to security@westlakehive.com.

## License

Apache-2.0, copyright westlakehive. See `LICENSE` and `NOTICE`.
