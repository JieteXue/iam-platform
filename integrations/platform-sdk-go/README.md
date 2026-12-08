# IAM Platform SDK for Go

业务平台只需要调用 IAM 的统一授权 API，不要直接访问 Keycloak 或 OpenFGA。

> 平台接入的完整流程（token、`sub→user_id`、失败处理）见 [`docs/guides/integration-guide.md`](../../docs/guides/integration-guide.md)。
> 通用约定（分页/错误码/版本）见 [`docs/reference/api-conventions.md`](../../docs/reference/api-conventions.md)。

连通性自检：

```go
meta, err := client.Meta(ctx) // GET /api/v1/meta（匿名）
```

把 JWT 里的 `sub` 换成 IAM 用户：

```go
u, err := client.ResolveIdentity(ctx, issuer, subject)
// u.UserID 之后用于 Check；也可以直接在 CheckRequest 里填 Issuer/Subject
```


## 安装

```bash
go get github.com/westlakehive/iam-sdk-go
```

当前本地开发可在 `go.mod` 中使用 `replace`：

```go
replace github.com/westlakehive/iam-sdk-go => ../iam/integrations/platform-sdk-go
```

## 使用

```go
creds := &iamclient.ClientCredentials{
    TokenURL:     "https://iam.example.com/auth/realms/main/protocol/openid-connect/token",
    ClientID:     "platform-a-api",
    ClientSecret: os.Getenv("IAM_CLIENT_SECRET"),
}

client, err := iamclient.New(iamclient.Config{
    BaseURL:     "https://iam.example.com",
    TokenSource: creds,
})
if err != nil {
    log.Fatal(err)
}

decision, err := client.Check(ctx, iamclient.CheckRequest{
    UserID:   "a1111111-1111-4111-8111-111111111111",
    Platform: "teaching",
    Resource: iamclient.Resource{Type: "course", ID: "course-101"},
    Action:   "course.view",
})
if err != nil {
    log.Fatal(err)
}
if !decision.Allowed {
    // 默认拒绝；不要因为 API 错误而放行
    http.Error(w, "forbidden", http.StatusForbidden)
    return
}
```

批量检查：

```go
decisions, err := client.CheckBatch(ctx, []iamclient.CheckRequest{...})
```

## 约定

- `platform` 必须是当前平台的服务编码，例如 `teaching`。
- `resource` 为空表示平台级操作。
- 任何 API 错误都应该按拒绝处理，保持默认拒绝。
- 生产环境使用 Keycloak Client Credentials；不要把客户端 secret 放进浏览器或移动端。
