# 会话可见性与强制下线

> 身份认证由 Keycloak 负责，所以"会话"也属于 Keycloak。IAM 通过 **Keycloak Admin API**
> 提供只读视图与强制下线能力，并把动作写进审计；离职、账号被盗、设备丢失时用得上。

## 1. 能力

| 场景 | 接口 | 谁可以调用 |
|---|---|---|
| 查看某用户的所有会话 | `GET /api/v1/users/{id}/sessions` | 全局管理员 |
| 强制该用户全部下线 | `POST /api/v1/users/{id}/logout` | 全局管理员 |
| 下线该用户的某一个会话 | `DELETE /api/v1/users/{id}/sessions/{sessionId}` | 全局管理员 |
| 查看自己的会话 | `GET /api/v1/me/sessions` | 已登录用户 |
| 自己全部下线 | `POST /api/v1/me/logout-all` | 已登录用户 |
| 下线自己的某一个会话 | `DELETE /api/v1/me/sessions/{sessionId}` | 已登录用户 |

返回的会话包含：`id`、`username`、`user_id`、`ip_address`、`start`、`last_access`、`clients[]`。

> 会话是 **realm 级**的，不按平台拆分；所以只有全局管理员能看别人的会话，平台所有者不具备该权限。

## 2. 身份映射

IAM 用户 → Keycloak 用户 id 的顺序：

1. 该用户绑定的 `iam_identity`，且 `issuer` 等于配置的 `OIDC_ISSUER`（即 `subject` 就是 Keycloak 用户 id）；
2. 否则按用户名在 Keycloak 中精确查找。

`dev` 模式的合成身份（`issuer=dev`）不会被误用。

## 3. 配置

```bash
KEYCLOAK_ADMIN_URL=http://127.0.0.1:18081/auth
KEYCLOAK_REALM=main
# 推荐：服务账号
KEYCLOAK_ADMIN_CLIENT_ID=iam-session-admin
KEYCLOAK_ADMIN_CLIENT_SECRET=…
# 备选：master 管理员（仅应急）
# KEYCLOAK_ADMIN_REALM=master
# KEYCLOAK_ADMIN_USER=admin
# KEYCLOAK_ADMIN_PASSWORD=…
```

生产上一键创建服务账号（授予 realm-management 的 `view-users` / `manage-users` / `view-clients`）：

```bash
sudo bash /home/jet/iam-deploy/create-keycloak-admin-client.sh
# 凭据写入 /etc/iam/keycloak-admin.env（0600），systemd 自动加载
sudo systemctl restart iam
```

**未配置时**：会话接口返回 `501 not_configured`，其余功能不受影响。

## 4. 审计

| 动作 | 触发 |
|---|---|
| `USER_LOGGED_OUT` | 管理员强制用户全部下线（含 `sessions` 数量、`keycloak_user_id`） |
| `USER_SESSION_LOGGED_OUT` | 管理员下线单个会话 |
| `USER_LOGGED_OUT_SELF` / `USER_SESSION_LOGGED_OUT_SELF` | 用户自己下线 |

这些动作会推进授权版本（缓存失效），并出现在审计导出里。

## 5. 使用

```bash
# 管理员：看 alice 的会话
iamctl call user.sessions.list --param id=<alice-id>

# 管理员：踢掉 alice 的全部会话（危险操作，需要 --yes）
iamctl call user.logout --param id=<alice-id> --yes

# 用户本人（用该用户自己的 token）
iamctl call me.sessions.list
iamctl call me.logout-all
```

离职流程建议顺序：先 `disable` 用户（授权立即失效）→ 再 `logout`（清掉会话）→ 最后撤销绑定。
两者都做，避免"token 还没过期"的窗口。

## 6. 限制与后续

- 不能按平台踢人（Keycloak 会话不区分平台）；如需"只踢某个平台"，要在业务侧配合。
- 会话列表依赖 Keycloak 的 `clients` 信息，展示的是客户端 id（如 `iam-admin-web`）。
- 后续可加：会话异常检测（异地/多 IP）、按设备指纹下线、会话时长策略（Keycloak realm 配置）。
