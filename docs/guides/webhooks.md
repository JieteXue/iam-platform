# Webhook 订阅与投递

> 业务平台不用轮询：IAM 把"谁被加入群组、谁被停用、谁被授权"等事件推送到你的 HTTPS 端点。
> 管理命令：`iamctl commands --audience platform | grep webhook`，或 `docs/guides/admin-commands.md`。

## 1. 模型

| 概念 | 说明 |
|---|---|
| 订阅（webhook） | 一个 HTTPS URL + 事件列表 + 签名密钥；可属于某个平台，也可全局（`platform_id` 为空） |
| 事件（event） | IAM 写操作产生的 Outbox 事件，带 `platform_id` 归属 |
| 投递（delivery） | 一次"事件 × 订阅"的发送记录，含尝试次数、状态、响应码、错误 |
| 签名密钥 | 创建时返回一次；`rotate-secret` 可轮换；列表/详情永不返回密钥 |

匹配规则：

- **全局订阅**（`platform_id` 为空）：接收所有事件。
- **平台订阅**：只接收 `platform_id` 等于该平台的事件；没有平台归属的事件（如 `USER_CREATED`）不会推给平台订阅。
- `events` 为空数组 = 订阅全部事件；否则只推列表内的事件。

## 2. 事件

`GET /api/v1/webhook-events` 返回完整列表（约 40 个）。常用：

| 分组 | 事件 |
|---|---|
| 用户 | `USER_CREATED` `USER_UPDATED` `USER_DISABLED` `USER_ENABLED` `USER_APPROVED` `USER_PROVISIONED` |
| 群组/成员 | `GROUP_CREATED` `GROUP_UPDATED` `GROUP_STATUS_CHANGED` `GROUP_MEMBER_ADDED` `GROUP_MEMBER_REMOVED` |
| 授权 | `GROUP_ROLE_BOUND` `GROUP_ROLE_REVOKED` `USER_ROLE_BOUND` `USER_ROLE_REVOKED` |
| 平台/角色/权限/资源 | `PLATFORM_*` `ROLE_*` `PERMISSION_*` `RESOURCE_*` |
| 邀请 | `INVITATION_CREATED` `INVITATION_RESENT` `INVITATION_REVOKED` |

## 3. 推送格式

```http
POST https://platform.example/hooks/iam
Content-Type: application/json
X-IAM-Event: GROUP_MEMBER_ADDED
X-IAM-Delivery: 8f0c…
X-IAM-Timestamp: 1795660000
X-IAM-Signature: sha256=5f2c…
```

```json
{
  "id": "9d3a…",
  "type": "GROUP_MEMBER_ADDED",
  "occurred_at": "2026-11-26T10:00:00Z",
  "platform_id": "2222…",
  "aggregate": {"type": "GROUP", "id": "b111…"},
  "data": {"group_id": "b111…", "user_id": "a111…", "username": "alice", "expires_at": null}
}
```

- `id` 是事件 id，可用于**幂等**（同一事件可能因重试到达多次）。
- `data` 是审计事件的原始明细，字段随事件类型不同。

## 4. 签名校验

签名 = `HMAC-SHA256(secret, "<timestamp>.<raw_body>")`，十六进制，前缀 `sha256=`。

```go
// Go
mac := hmac.New(sha256.New, []byte(secret))
mac.Write([]byte(r.Header.Get("X-IAM-Timestamp")))
mac.Write([]byte("."))
mac.Write(body)
expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
ok := hmac.Equal([]byte(expected), []byte(r.Header.Get("X-IAM-Signature")))
```

```ts
// TypeScript (Node)
const expected = 'sha256=' + crypto.createHmac('sha256', secret)
  .update(`${ts}.${rawBody}`).digest('hex')
```

```python
# Python
expected = "sha256=" + hmac.new(secret.encode(), f"{ts}.".encode() + body, hashlib.sha256).hexdigest()
```

建议同时校验 `timestamp` 与当前时间差 ≤ 5 分钟，防止重放。

## 5. 投递语义

- **至少一次**：失败会重试，重复投递请按 `id` 幂等处理。
- 重试间隔：30s → 60s → 120s … 上限 1 小时；`max_retries` 默认 5（0–20）。
- 2xx 视为成功；其余（含超时、连接失败）计为失败。
- 状态：`pending`（待投递/重试中）、`delivered`、`failed`（达到最大重试次数）。
- 投递历史：`GET /webhooks/{id}/deliveries?status=failed`，含 `attempts`、`last_error`、`response_status`。
- 死信重放：`POST /webhooks/{id}/deliveries/{deliveryId}/retry` 把投递重置为 `pending`（attempts=0），worker 会立即重试。
- worker 从"订阅创建时的 outbox 位置"开始消费，**不会补发历史事件**。

## 6. 管理 API

全局管理员：

```text
GET    /api/v1/webhook-events
GET    /api/v1/webhooks?platform_id=
POST   /api/v1/webhooks
GET    /api/v1/webhooks/{id}
PATCH  /api/v1/webhooks/{id}          # url/events/enabled/max_retries/description
DELETE /api/v1/webhooks/{id}
POST   /api/v1/webhooks/{id}/rotate-secret
POST   /api/v1/webhooks/{id}/test
POST   /api/v1/webhooks/{id}/deliveries/{deliveryId}/retry
GET    /api/v1/webhooks/{id}/deliveries?status=
```

平台所有者（自动限定本平台）：

```text
GET/POST  /api/v1/platform-admin/{platformId}/webhooks
GET/PATCH/DELETE /api/v1/platform-admin/{platformId}/webhooks/{webhookId}
POST      …/webhooks/{webhookId}/rotate-secret
POST      …/webhooks/{webhookId}/test
GET       …/webhooks/{webhookId}/deliveries
```

创建示例：

```bash
curl -s -X POST "$IAM/api/v1/platform-admin/$PID/webhooks" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{
    "url":"https://platform.example/hooks/iam",
    "events":["GROUP_MEMBER_ADDED","GROUP_MEMBER_REMOVED","USER_DISABLED"],
    "description":"用户同步"
  }'
# 201 {"webhook":{...},"secret":"whsec_…"}  ← secret 只返回这一次
```

## 7. 安全

- 非 localhost 必须使用 **https**（明文 http 会被拒绝）。
- 密钥只返回一次；泄露后立即 `rotate-secret`，旧密钥立刻失效。
- 当前密钥以明文存于 `iam.iam_webhook.secret`（数据库受权限保护）；如需加密，可后续接 KMS/信封加密。
- 建议在接收端做：签名校验 → 时间窗校验 → 事件幂等 → 快速返回 2xx（重活异步做）。
- 平台订阅只能看到本平台事件，跨平台订阅会被 403 拒绝。

## 8. 运行

```bash
# 生产：安装并启动投递 worker（随 finalize.sh 一起执行）
sudo bash /home/jet/iam-deploy/install-webhook.sh
systemctl status iam-webhook
journalctl -u iam-webhook -f

# 可调参数
WEBHOOK_POLL_INTERVAL=5s WEBHOOK_BATCH=100 WEBHOOK_CONCURRENCY=4 WEBHOOK_TIMEOUT=10s
```

## 9. 排障

| 现象 | 检查 |
|---|---|
| 测试发送失败 | `POST /webhooks/{id}/test` 返回的 `status`/`error`；确认 URL 可从服务器访问 |
| 没有收到事件 | 订阅的 `events` 是否包含该类型；`platform_id` 是否匹配；订阅是否 `enabled` |
| 全部失败 | `GET …/deliveries?status=failed` 看 `last_error`（DNS/TLS/4xx） |
| 签名校验失败 | 用**原始请求体**计算，不要用反序列化后再序列化的 JSON；确认没有代理改写 body |
| 重复处理 | 用 `id` 去重；重复是"至少一次"的正常结果 |

> 投递历史目前不自动清理；数据量大后可按 `created_at` 加保留策略（与审计保留同一机制）。
