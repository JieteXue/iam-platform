# 通知渠道（Notify Provider）

IAM 把“如何发信”从部署时的环境变量变成一个可管理的对象。当前支持 SMTP；
表结构用 `type` 字段为以后增加 SMS、Webhook 等渠道留出扩展位。

## 与邀请/审批邮件的关系

邀请邮件会先按平台解析 Provider（平台专属 → 全局），再回退到 `SMTP_*` 环境变量；
审批通过通知使用全局 Provider。也就是说配置了 Provider 后**不需要重启**就能换发信服务器。

## 为什么需要它

在只有 `SMTP_*` 环境变量时，修改发信服务器必须改配置并重启整个服务，而且所有
平台共用一套凭据。数据库化的 Provider 允许：

- 全局管理员维护一个默认发信渠道；
- 为单个平台配置独立渠道（例如学校自己的邮件网关）；
- 在控制台或 `iamctl` 中直接发送测试邮件；
- 审计每一次创建、修改和删除。

## 数据模型

迁移：`database/migrations/0013_notify_providers.sql`

```sql
CREATE TABLE iam.iam_notify_provider (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name varchar(100) NOT NULL UNIQUE,
  type varchar(20) NOT NULL DEFAULT 'smtp' CHECK (type IN ('smtp')),
  platform_id uuid REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
  config jsonb NOT NULL DEFAULT '{}'::jsonb,
  enabled boolean NOT NULL DEFAULT true,
  created_by varchar(200) NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
```

- `name` 全局唯一，便于运维引用。
- `platform_id = NULL` 表示全局默认渠道。
- `platform_id = <uuid>` 表示某个平台的专属渠道；平台删除时渠道级联删除。
- 不存储明文以外的第二份副本；密码只在内部发送路径读取，HTTP 响应永不回显。

## 配置字段

`config` 是 JSON 对象：

| 字段 | 必填 | 说明 |
|---|---|---|
| `host` | 是 | SMTP 主机名或 IP，不带协议、路径或空格 |
| `port` | 是 | 1–65535 |
| `username` | 否 | SMTP 用户名；为空时不执行 AUTH |
| `password` | 否 | SMTP 密码；允许为空 |
| `from` | 是 | 发件人，支持 `Name <addr@example.com>` 或纯地址 |
| `tls` | 否 | `starttls`（默认）、`implicit`（通常 465）或 `none` |

`from` 会做 RFC 5322 地址校验，防止头部换行注入。

## 平台 / 全局优先级

`ResolveNotifyProvider(ctx, platformID)` 的解析顺序：

1. 该平台下 `enabled=true` 的 SMTP 渠道（最近更新的优先）；
2. 全局 `platform_id IS NULL` 且 `enabled=true` 的 SMTP 渠道；
3. 都没有时返回 `nil`，调用方回退到 `SMTP_*` 环境变量，或使用日志 no-op。

因此关闭平台渠道会自动回落到全局渠道，不需要删除记录。

## HTTP API

这些接口位于全局管理员组（realm role `iam-admin`）：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/notify-providers?platform_id=` | 列表；不带参数返回全部，带参数只返回该平台 |
| POST | `/api/v1/notify-providers` | 创建 |
| GET | `/api/v1/notify-providers/{id}` | 查看（密码脱敏） |
| PATCH | `/api/v1/notify-providers/{id}` | 局部更新 |
| DELETE | `/api/v1/notify-providers/{id}` | 删除 |
| POST | `/api/v1/notify-providers/{id}/test` | 同步发送测试邮件 |

列表响应为 `{"items":[...],"total":N}`。每个 Provider 响应含：

```json
{
  "id": "…",
  "name": "global-smtp",
  "type": "smtp",
  "platform_id": null,
  "config": {
    "host": "smtp.example.com",
    "port": 587,
    "username": "iam",
    "from": "IAM <no-reply@example.com>",
    "tls": "starttls"
  },
  "password_set": true,
  "enabled": true,
  "created_by": "admin",
  "created_at": "2026-11-26T00:00:00Z",
  "updated_at": "2026-11-26T00:00:00Z"
}
```

注意 `config` 中没有 `password`，只有顶层 `password_set`。

### 创建

```bash
curl -sS -X POST https://iam.example.com/api/v1/notify-providers \
  -H 'Authorization: Bearer <token>' \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "global-smtp",
    "platform_id": null,
    "enabled": true,
    "config": {
      "host": "smtp.example.com",
      "port": 587,
      "username": "iam",
      "password": "secret",
      "from": "IAM <no-reply@example.com>",
      "tls": "starttls"
    }
  }'
```

### 更新密码语义

PATCH 的 `config` 是局部替换：未提供的字段沿用旧值，但 `config.password` 为空时
**保留**已存密码，避免控制台每次保存都要重新输入凭据。

- 想换密码：在 `config` 中提供新的 `password`。
- 想清除密码：发送 `{"clear_password": true}`（可与 `config` 一起发送）。
- `name`、`type`、`config`、`enabled` 都可单独更新；`platform_id` 不可移动，
  需要换平台时请新建一条。

### 测试发送

```bash
curl -sS -X POST https://iam.example.com/api/v1/notify-providers/<id>/test \
  -H 'Authorization: Bearer <token>' \
  -H 'Content-Type: application/json' \
  -d '{"to":"someone@example.com"}'
```

成功：

```json
{"ok":true,"duration_ms":123}
```

SMTP 失败仍返回 HTTP 200，错误在响应体中（与 webhook test 一致）：

```json
{"ok":false,"error":"smtp dial: connection refused","duration_ms":4}
```

只有“Provider 不存在”（404）、“邮箱格式非法”（422）等请求级问题才使用非 200。

## 审计

写操作在同一事务内记录：

- `NOTIFY_PROVIDER_CREATED`
- `NOTIFY_PROVIDER_UPDATED`
- `NOTIFY_PROVIDER_DELETED`

审计详情包含名称、平台、主机、发件人、TLS、启用状态和 `password_set`，绝不包含
密码本身。

## 与 `SMTP_*` 环境变量的关系

数据库 Provider 是**优先路径**，环境变量是**兜底**：

1. 业务代码先调用 `ResolveNotifyProvider`；
2. 找到渠道时用该渠道的 host/port/credentials 创建 `notify.SMTP`；
3. 找不到时继续使用现有的 `SMTP_ADDR`、`SMTP_USER`、`SMTP_PASSWORD`、
   `SMTP_FROM`、`SMTP_TLS`；
4. 环境变量也未配置时使用 `notify.Noop`，邀请接口仍返回链接，不阻塞流程。

这样可以在测试阶段完全不配置数据库渠道，也不会改变现有部署行为；上线时再逐平台
迁移到 Provider。

## Go 使用方式

```go
p, err := st.ResolveNotifyProvider(ctx, platformID) // *uuid.UUID, nil = 只看全局
if err != nil {
    return err
}
var sender notify.Sender = notify.Noop{}
if p != nil {
    sender = notify.NewSMTP(
        store.NotifyProviderSMTPAddr(*p),
        p.Config.Username, p.Config.Password, p.Config.From, p.Config.TLS,
    )
}
```

`GetNotifyProvider` 返回含密码的内部结构；`ListNotifyProviders` 返回
`NotifyProviderView`，其 `Config.Password` 已被清空。
