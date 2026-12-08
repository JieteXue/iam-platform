# 平台 API 集成（PAT 代理）

让一枚个人访问令牌（PAT）代表持有者**调用已接入平台的 API**，而 agent 只需要认识 IAM：
`PAT → IAM 代理 → 平台`。IAM 用 Keycloak 令牌交换换取「该用户 + aud=平台」的短时令牌，
平台的现成 API 几乎不用改鉴权。

## 命名对照

| 界面位置 | 名称 | 管什么 |
|---|---|---|
| 平台详情 | **API integration** | 平台侧暴露的标准适配层（`/iam/v1`） |
| Token 弹窗 | **Platform admin access** | token 可访问 IAM 自己的 `/platform-admin/**` 接口范围 |
| Token 弹窗 | **Platform API actions** | token 可通过 IAM 调平台自己的业务接口 |

> 前两个都和“平台”有关但边界不同：**Platform admin access** 管 IAM 管理面；
> **Platform API actions** 管平台业务面。

## 1. 平台侧要实现什么（标准适配层）

平台在 `{base_url}/iam/v1` 暴露一组**标准动作**的 JSON 接口，并按它实际支持的类型/动词声明能力：

| 动作 | 方法 | 路径 |
|---|---|---|
| profile.read | GET | `/iam/v1/profile` |
| `<type>.list` | GET | `/iam/v1/{type}`（query 透传） |
| `<type>.get` | GET | `/iam/v1/{type}/{id}` |
| `<type>.create` | POST | `/iam/v1/{type}` |
| `<type>.update` | PATCH | `/iam/v1/{type}/{id}` |
| `<type>.delete` | DELETE | `/iam/v1/{type}/{id}` |

IAM 调用时会带：
- `Authorization: Bearer <交换得到的用户令牌>`
- `X-IAM-Platform`, `X-IAM-Action`, `X-IAM-Subject`, `X-IAM-Username`

平台按自己的权限再判一次（可用 IAM `/authorization/check`）。返回 JSON；非 2xx 也会被
IAM 原样包在 `{status, body}` 里返回给调用方。

## 2. 平台管理员登记能力

控制台 → 平台详情 → **API integration** 标签：
- Base URL（https）
- Token audience（Keycloak client，默认 `<code>-web`）
- Profile 端点开关
- 资源类型 × 动词（如 `event`: list/get/create/update/delete）
- **Test** 会用一次真实交换请求 `/iam/v1/profile` 验证连通

接口：`GET|PUT /api/v1/platform-admin/{platformId}/integration`、`POST …/integration/test`。

## 3. 令牌里按平台勾选

控制台 → Command line → **Generate new token** 的 **Platform API actions** 分区：每个已登记的平台
列出它的动作，逐个勾选或一键全选。选中后存入令牌的 `integration_grants`。

命令行等价：

```bash
iamctl integrations                      # 看哪些平台、哪些动作可勾
iamctl token create --name agent --integration calendar:event.list,event.create
```

## 4. 调用

```bash
iamctl do calendar.event.list --query limit=5
iamctl do calendar.event.create --data '{"title":"review","start":"2026-12-08T10:00"}'
```

底层是 `POST /api/v1/integrations/{platformCode}/invoke`，body `{action,id?,query?,data?}`，
返回 `{status, body}`。仅 PAT 可用；未勾选该平台/动作返回 `403 insufficient_grant`。

## 5. 部署要求（一次性）

**a) 开启 Keycloak token-exchange 特性**（`configure-token-exchange.sh` 幂等执行；已写入
`/etc/westlakehive-iam/keycloak.env`：`KC_FEATURES=token-exchange`，会健康检查重启）：

**b) 给交换客户端授权**（控制台，每个目标 `<code>-web` 一次）：
1. Admin Console → **Clients** → 目标平台客户端（如 `calendar-web`）→ **Permissions**；
2. 打开 **token-exchange** 权限，scope 勾选 `exchange` 与 `impersonate`；
3. Policy 选 **Client**，加入交换客户端 `iam-session-admin`；
4. 保存后用 `configure-token-exchange.sh` 再探测，应输出 `exchange works`。

未完成 b 时，集成调用返回 `502 integration_exchange_failed`，其它功能不受影响。

**c) 安全**：`base_url` 必须 https，且通过出站 SSRF 校验（禁止内网/回环/云元数据）。

> 注：`impersonate` 是「代表某用户」的能力，仅授予 IAM 的交换客户端；平台侧按自己的权限再判一次。
