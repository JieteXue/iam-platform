# IAM Platform SDK for Java

无 Maven/Gradle 依赖，使用 Java 11+ 自带的 `java.net.http.HttpClient`。

> 先读 [`docs/guides/integration-guide.md`](../../docs/guides/integration-guide.md) 了解接入约定，再看本包的类结构。
> 通用约定（分页/错误码/版本）见 [`docs/reference/api-conventions.md`](../../docs/reference/api-conventions.md)。


```java
ClientCredentials creds = new ClientCredentials(
    "https://iam.example.com/auth/realms/main/protocol/openid-connect/token",
    "platform-a-api",
    System.getenv("IAM_CLIENT_SECRET")
);
IamClient client = new IamClient("https://iam.example.com", creds);

CheckRequest req = new CheckRequest("internal-user-id", "teaching", "course.view");
req.resource.type = "course";
req.resource.id = "course-101";
Decision decision = client.check(req);
if (!decision.allowed) {
    // deny
}
```

构建与测试：

```bash
cd integrations/platform-sdk-java
make test
```

业务平台只调用 IAM 授权 API，不直接访问 Keycloak 或 OpenFGA；API 错误按拒绝处理。
