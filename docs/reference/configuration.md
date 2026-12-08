# 配置参考（环境变量）

所有配置都由环境变量提供；`.env.example` 是可运行的最小样例，这里是完整清单。
默认值来自 `internal/config/config.go`，启动时会执行 `Validate()`（缺关键项直接失败）。

## 服务与数据库

| 变量 | 默认 | 说明 |
|---|---|---|
| `ADDR` | `:8080` | API 监听地址 |
| `DATABASE_URL` | `postgres://localhost:5432/iam_dev?sslmode=disable` | PostgreSQL DSN，**必填** |
| `CORS_ORIGINS` | `http://localhost:5173` | 允许调用 API 的门户 origin（逗号分隔） |

## 认证（OIDC）

| 变量 | 默认 | 说明 |
|---|---|---|
| `AUTH_MODE` | `dev` | `dev`（信任本机、`X-IAM-Actor`）或 `oidc` |
| `OIDC_ISSUER` | `http://localhost:8081/realms/main` | token 的 `iss`，也是验签基准 |
| `OIDC_DISCOVERY_URL` | 空 | 分离部署时用内部地址取 discovery（见下） |
| `OIDC_CLIENT_ID` | `iam-service` | 服务客户端；门户客户端见 `PUBLIC_LOGIN_CLIENT_ID` |
| `OIDC_ADMIN_ROLE` | `iam-admin` | realm 角色 → 全局管理员 |
| `OIDC_SERVICE_ROLE` | `iam-service` | realm 角色 → 机器身份 |
| `OIDC_CLIENT_PLATFORMS` | 空 | `client_id=platform` 映射，逗号分隔（兼容旧服务） |

`OIDC_DISCOVERY_URL` 只在容器/分离网络里使用：API 从内网地址取 discovery，但
`iss` 仍按 `OIDC_ISSUER` 校验；`jwks_uri` 的 origin 会被改写为 discovery 的 origin。

## 注册与开号

| 变量 | 默认 | 说明 |
|---|---|---|
| `IAM_REGISTRATION_MODE` | `open` | `open` / `invite` / `closed` |
| `IAM_REGISTRATION_EMAIL_DOMAINS` | 空 | 邮箱后缀白名单，逗号分隔，支持子域 |
| `IAM_REGISTRATION_REQUIRE_EMPLOYEE_ID` | `false` | 新账号必须带工号（且显示名可用） |
| `IAM_LINK_BY_EMAIL` | `true` | 已验证邮箱可绑定既有账号 |
| `IAM_LINK_BY_USERNAME` | `false` | 用户名绑定（仅在全量接管用户名后开启） |
| `PUBLIC_BASE_URL` | 空 | 对外 origin：邮件链接、邀请链接、注册入口 |
| `PUBLIC_LOGIN_CLIENT_ID` | `iam-admin-web` | 门户使用的 OIDC 客户端 |

## 授权引擎

| 变量 | 默认 | 说明 |
|---|---|---|
| `AUTHZ_ENGINE` | `sql` | `sql` / `shadow`（对比）/ `openfga`（权威） |
| `OPENFGA_API_URL` | `http://127.0.0.1:18082` | OpenFGA 地址 |
| `OPENFGA_STORE_ID` / `OPENFGA_MODEL_ID` | 空 | OpenFGA 存储与模型 |
| `REDIS_URL` | 空 | 共享限流计数与缓存；空则回退内存 |
| `AUTHZ_CACHE_TTL` | `30s` | 判定缓存 TTL |

## 邮件

| 变量 | 默认 | 说明 |
|---|---|---|
| `SMTP_ADDR` | 空 | `host:port`；空则不发信（只记录） |
| `SMTP_TLS` | `starttls` | `starttls` / `implicit` / `none` |
| `SMTP_USER` | 空 | 登录名 |
| `SMTP_PASSWORD` / `SMTP_PASSWORD_FILE` | 空 | 口令或口令文件（文件优先，生产用文件） |
| `SMTP_FROM` | `IAM <no-reply@localhost>` | 显示名 + 地址 |
| `NOTIFY_SECRET_KEY_FILE` | `/etc/iam/notify-token.key` | 队列正文 / 平台 SMTP 口令的加密密钥 |
| `EMAIL_WORKER_INTERVAL` | `5s` | 队列轮询间隔 |
| `EMAIL_WORKER_BATCH` | `20` | 每轮取多少封 |
| `EMAIL_MAX_ATTEMPTS` | `5` | 最大投递次数（退避 30s/2m/10m/30m/2h） |
| `EMAIL_METRICS_ADDR` | `127.0.0.1:18084` | worker 自身的指标端口 |
| `EMAIL_MIN_INTERVAL` | `60s` | 同类型 → 同一地址的最小间隔 |
| `EMAIL_DEDUPE_WINDOW` | `1h` | 同主题去重窗口 |
| `EMAIL_DAILY_CAP` | `20` | 每地址每日上限（0 关闭） |

## GitHub

| 变量 | 默认 | 说明 |
|---|---|---|
| `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET` | 空 | 也可用 `*_FILE`（生产用文件） |
| `GITHUB_CLIENT_ID_FILE` | `/etc/iam/github-client-id` | OAuth App client id |
| `GITHUB_CLIENT_SECRET_FILE` | `/etc/iam/github-client-secret` | OAuth App secret |
| `GITHUB_TOKEN_KEY` / `GITHUB_TOKEN_KEY_FILE` | 空 / `/etc/iam/github-token.key` | token 落库加密密钥 |
| `GITHUB_CALLBACK_URL` | 空 | 必须是 OAuth App 里登记的唯一回调 |
| `GITHUB_RETURN_ORIGINS` | 空 | connect 完成后允许跳回的 origin（全局兜底；平台自己的 OIDC `web_origins` 已自动生效，无需改这里） |
| `GITHUB_STAR_ALLOW_ANY` | `true` | `false` 时只允许白名单仓库 |
| `GITHUB_STAR_DAILY_CAP` | `50` | 每用户每日 star 次数 |

## Keycloak Admin（会话管理）

| 变量 | 默认 | 说明 |
|---|---|---|
| `KEYCLOAK_ADMIN_URL` | 空 | 例：`http://127.0.0.1:18081/auth` |
| `KEYCLOAK_REALM` | `main` | 被管理的 realm |
| `KEYCLOAK_ADMIN_REALM` | `master` | 管理账号所在 realm |
| `KEYCLOAK_ADMIN_CLIENT_ID` / `_SECRET` | 空 | 服务账号（优先） |
| `KEYCLOAK_ADMIN_USER` / `_PASSWORD` | 空 | 回退的密码模式 |

## 可观测性与防护

| 变量 | 默认 | 说明 |
|---|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | 空 | 空则关闭 tracing |
| `OTEL_SERVICE_NAME` | `iam-server` | 服务名 |
| `STATUS_PROBES` | 空 | `/api/v1/public/status` 探测清单 |
| `PUBLIC_RATE_LIMIT_RPM` | `60` | 公共接口每分钟限额 |
| `PUBLIC_RATE_LIMIT_BURST` | `20` | 突发额度 |
| `SEED_DEMO` | `false` | 启动时载入演示数据（仅演示环境） |
