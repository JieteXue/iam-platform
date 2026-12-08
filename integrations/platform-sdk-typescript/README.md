# IAM Platform SDK for TypeScript

业务平台只需要调用 IAM 的统一授权 API，不要直接访问 Keycloak 或 OpenFGA。

> 浏览器/Node 接入的注意事项汇总在 [`docs/guides/integration-guide.md`](../../docs/guides/integration-guide.md)。
> 通用约定（分页/错误码/版本）见 [`docs/reference/api-conventions.md`](../../docs/reference/api-conventions.md)。

连通性自检：

```ts
const meta = await client.meta() // GET /api/v1/meta（匿名）
const user = await client.resolveIdentity(issuer, subject) // JWT sub -> IAM user_id
```


```bash
npm install
npm run build
```

## 使用

```ts
import { IamClient, ClientCredentialsTokenSource } from '@westlakehive/iam-client'

const client = new IamClient({
  baseUrl: 'https://iam.example.com',
  tokenSource: new ClientCredentialsTokenSource({
    tokenUrl: 'https://iam.example.com/auth/realms/main/protocol/openid-connect/token',
    clientId: 'platform-a-api',
    clientSecret: process.env.IAM_CLIENT_SECRET!,
  }),
})

const decision = await client.check({
  user_id: 'a1111111-1111-4111-8111-111111111111',
  platform: 'teaching',
  resource: { type: 'course', id: 'course-101' },
  action: 'course.view',
})

if (!decision.allowed) {
  throw new Error('forbidden')
}
```

- `resource` 为空表示平台级操作。
- 任何 API 错误都应按拒绝处理。
- 浏览器/移动端不要保存客户端 secret，应由后端调用 IAM。
