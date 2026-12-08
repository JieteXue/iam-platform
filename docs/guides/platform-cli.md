# 平台管理员的命令行（iamctl）

平台负责人不需要进控制台也能管群组、角色、权限、成员绑定。`iamctl` 装了命令目录
（覆盖 `/api/v1/platform-admin/**`，按 audience 分档；用 `iamctl commands --audience platform` 查看当前条数），参数有校验、删除类命令必须 `--yes`、
支持 `plan` 先看再 `apply`。

## 0. 装命令行（每台机器一次）

```bash
curl -fsSL https://iam.example.com/downloads/install.sh | sh
```

脚本会按 `uname` 选 `darwin/arm64`、`darwin/amd64`、`linux/amd64` 或 `linux/arm64`，
校验 `SHA256SUMS` 后装到 `/usr/local/bin`（无写权限时退到 `~/.local/bin` 并提示 PATH）。
Windows 用 WSL2 或自行下载 `downloads/iamctl-*` 里的二进制。

## 1. 拿一个 token（一次性）

控制台 → **Access → Command line → Generate new token**。表单和 GitHub 一样三件事：

| 项 | 说明 |
|---|---|
| Note | 用途备注（`laptop`、`ci`…），列表里显示，随时可改 |
| Expiration | 30 / 60 / 90 天、1 年、不过期；**默认 90 天**，≤30 天会在列表里标黄 |
| Permissions | GitHub 式分类勾选：profile / sessions / tokens / github / platform / admin，各自 读/写 |
| Platform admin access | 令牌可访问 IAM 平台管理接口的范围；默认"我管理的全部平台"，也可以只勾某几个；越界返回 403 |
| Platform API actions | 勾选**已登记 API 集成**的平台的资源动作，令牌即可通过 IAM 调用它们（见 platform-integrations.md） |

生成后 secret 以 `iam_pat_` 开头，**只显示一次**。列表里能看到：名字、平台范围、
最近使用时间（从没用过会写 Never used）、过期状态，以及 **Regenerate**（换新 secret，
旧的立刻失效，名字/过期/范围不变）和 **Delete**。

权限受所选 scope 限制：自助/平台管理面按你勾的读/写放行；**全局管理员**且令牌未限定平台时，
同一枚 PAT 也能调全局管理接口（危险写操作仍需确认并审计）。

```bash
export IAM_BASE=https://iam.example.com
export IAM_TOKEN=iam_pat_xxxxxxxx
export IAM_PLATFORM=rcams          # 之后所有命令不用再写 platformId
```

**Delete** 会真的删掉这条 token（旧 secret 立刻失效，列表里不再出现，审计里留痕），
等价于 `curl -X DELETE -H "Authorization: Bearer $IAM_TOKEN" $IAM_BASE/api/v1/me/api-tokens/<id>`。
（个人资料页不放这些，账号页只管身份信息。）

## 2. 覆盖范围

平台管理员能做的事情，CLI 全都有 —— 有测试守着（`TestCatalogCoversPlatformRoutes`）：
`/api/v1/platform-admin/**` 的**每一条路由**都必须在目录里有对应命令（契约测试 `TestCatalogCoversPlatformRoutes`），
少一条测试就红。所以控制台里能点的、不能点（需要填一堆字段）的操作，CLI 都能做：

| 范围 | 命令前缀 |
|---|---|
| 平台概览、角色、权限码、资源 | `pa.summary` `pa.role.*` `pa.permission.*` `pa.resource.*` |
| 群组、成员、导入导出 | `pa.group.*` `group.*` |
| 角色绑定（群组/按人） | `pa.binding.*` `pa.user-bindings.*` |
| 邀请、加入码、加入审批 | `pa.invitation.*` `pa.join-code.*` `pa.join-registration.*` |
| Webhook、权限复核报告 | `pa.webhook.*` `pa.report.access-review` |
| 成员检索 | `pa.user.search` |
| 管理员：加/移除/转交主管理员 | `pa.admin.add` `pa.admin.remove` `pa.primary-owner.transfer`（仅主管理员） |
| 管理员申请待办 | `me.admin-requests` `pa.admin-request.list/approve/reject` |

不在范围里的是"注册固定信息"（用户名、邮箱、真实姓名、学号工号 —— 由本人和 Keycloak 管）
和全局管理员面（`/users`、`/platforms`、跨平台）。

## 3. 找命令、看参数

```bash
iamctl whoami
iamctl commands --audience platform        # 只看 platform 这一档（按角色分档）
iamctl describe pa.group.create
```

## 4. 常用操作

```bash
# 群组
iamctl call pa.group.create      --set code=editors --set name="编辑组"
iamctl call pa.group.update      --param groupId=<gid> --set name="内容编辑组"
iamctl call group.list
iamctl call pa.group.member.add  --param groupId=<gid> --set user_id=<uid>
iamctl call pa.group.member.remove --param groupId=<gid> --param userId=<uid> --yes
iamctl call pa.group.delete      --param groupId=<gid> --yes

# 权限码与角色
iamctl call pa.permission.create --set code=rcams.edit --set name="编辑" --set resource_type=resource --set action=edit
iamctl call pa.role.create       --set code=rcams_editor --set name="编辑者"
iamctl call pa.role.permissions.set --param roleId=<rid> --set 'permission_ids=["<pid>"]'

# 给群组/用户挂角色
iamctl call pa.binding.create    --set group_id=<gid> --set role_id=<rid> --set scope_type=GLOBAL
iamctl call pa.user-bindings.grant --set 'user_ids=["<uid>"]' --set role_id=<rid> --set scope_type=GLOBAL
iamctl call pa.user-bindings.revoke --set 'user_ids=["<uid>"]' --set role_id=<rid> --set scope_type=GLOBAL --yes

# 查一下现在是什么样
iamctl call pa.summary
iamctl call pa.binding.list
```

`--dry-run` 只打印请求不发送；`--json` 输出机器可读结果；`--yes` 是删除/停用的确认。

## 5. 声明式：把配置写进 Git

```bash
iamctl plan  -f <你的>.yaml      # 只读，列出会创建什么
iamctl apply -f <你的>.yaml      # 幂等应用
```

`plan/apply` 用的是全局管理员命令面（`/api/v1/platforms` 那一组），所以要么运维用
机器身份跑，要么让平台负责人把 manifest 交过来由运维 apply。平台负责人自己的日常改动
用第 3 节的 `iamctl call pa.*`。

manifest 支持 `permissions`、`roles`、`resources`、`groups`（含成员与群组角色绑定），
字段定义见 `internal/iamctl/manifest.go`。仓库里不放"示例平台配置"——平台自己的
权限码和角色语义由平台负责人定，写进各自仓库。

## 6. 运维侧（跨平台）

全局管理员不用 PAT，用机器身份：

```bash
set -a; . /etc/iam/ops-client.env; set +a
iamctl commands --audience global
iamctl call platform.create --body '{"code":"x","name":"X","owner_user_ids":["<uid>"]}'
```

平台专属的判定用 `<code>` 的机器身份（`/etc/iam/ops-<code>.env`），
它只能查自己平台。
