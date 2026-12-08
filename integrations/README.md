# 平台接入 SDK

业务平台只调用 IAM 的统一授权 API：

- 不直接访问 Keycloak 获取业务权限
- 不直接访问 OpenFGA
- 不把全部权限塞进 JWT

| 语言 | 目录 | 状态 |
|---|---|---|
| Go | `platform-sdk-go/` | 可用，含测试 |
| TypeScript | `platform-sdk-typescript/` | 可用，含测试 |
| Java | `platform-sdk-java/` | 可用，含测试 |

## 接入步骤

1. 在 Keycloak 中为平台后端创建 confidential client（例如 `platform-a-api`）。
2. 将该 client 写入 IAM 的 `OIDC_CLIENT_PLATFORMS` 白名单，只允许查询自己的平台。
3. 后端使用 Client Credentials 获取 Token。
4. 调用 `/api/v1/authorization/check` 或 `/api/v1/authorization/check-batch`。
5. 任何错误按拒绝处理，保持默认拒绝。

示例（Go）：

```go
decision, err := client.Check(ctx, iamclient.CheckRequest{
    UserID:   internalUserID,
    Platform: "teaching",
    Resource: iamclient.Resource{Type: "course", ID: courseID},
    Action:   "course.view",
})
if err != nil || !decision.Allowed {
    // deny
}
```

示例（TypeScript）：

```ts
const decision = await client.check({
  user_id: internalUserID,
  platform: 'teaching',
  resource: { type: 'course', id: courseID },
  action: 'course.view',
})
```

`decision.sources` 会返回命中的群组、角色和范围，便于业务平台日志排查。
