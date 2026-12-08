# iamctl（管理员命令执行器）

> 给 AI / 运维用的 CLI：读 `internal/iamctl/catalog.json`（按 audience 分档，覆盖全部可调用路由；以 `iamctl commands` 为准），做参数校验、
> 危险操作确认、请求发送、结果回读。
> 命令语义与请求体见 [`admin-commands.md`](./admin-commands.md)；本页只讲怎么用工具。

## 1. 安装与位置

| 环境 | 位置 |
|---|---|
| 生产 | `/usr/local/bin/iamctl`（`install-helpers.sh` 安装） |
| 本地 | `make build` → `bin/iamctl`，或 `go run ./cmd/iamctl ...` |

二进制内嵌命令目录，生产上无需额外文件。

## 2. 凭据

```bash
# 全局管理员
set -a; . /etc/iam/ops-client.env; set +a
export IAM_BASE=https://iam.example.com

# 平台管理员（只作用于一个平台）
set -a; . /etc/iam/ops-teaching.env; set +a
export IAM_BASE=https://iam.example.com

# 或者直接给一个 token
export IAM_BASE=... IAM_TOKEN=...
```

个人令牌（PAT）按 GitHub 式细粒度 scope 授权（`profile/sessions/tokens/github/platform/admin` 各自 read/write）。
令牌持有者若是全局管理员、且令牌未限定平台，就能用同一枚 `IAM_TOKEN` 调用全局管理接口；否则全局管理面返回 403。
`iamctl whoami` 会显示当前令牌的 scope 与过期时间。

也可用 `--base/--token/--client-id/--client-secret/--token-url` 覆盖。

## 2.5 声明式配置（plan / apply）

把平台基线写进 Git，AI 幂等地应用到任意环境（对标 Casdoor 的 initData，见 `benchmark-casdoor.md`）：

```yaml
# docs/examples/platform-teaching.yaml
platforms:
  - code: teaching
    name: 教学平台
    owners: [alice]                 # IAM 用户名
    permissions: [{code: course.read, name: 查看课程, resource_type: course, action: read}]
    roles: [{code: teacher, name: 教师, permissions: [course.read]}]
    resources: [{resource_type: project, code: p1, name: 项目一}]
    groups:
      - code: teachers
        name: 教师组
        members: [alice, bob]
        roles: [teacher]                   # 群组 -> 角色（GLOBAL）
```

```bash
iamctl plan  -f docs/examples/platform-teaching.yaml    # 只读预演
iamctl apply -f docs/examples/platform-teaching.yaml    # 幂等应用
```

行为：

- 平台/权限/角色/资源/群组按 `code` 匹配；存在即跳过（`ok`）。
- 角色权限做**加法**（只补缺失，不删除手工添加的权限）。
- 群组成员按用户名解析，缺人会明确报错；绑定按 `(group, role)` 去重。
- 只增不删：manifest 里移除某项不会删除线上对象（安全默认）。
- 输出每步 `create / update / ok`，`--json` 可机读。

## 3. 基本用法

```bash
iamctl commands                          # 全部命令
iamctl commands --audience platform      # 只看平台管理员可用的
iamctl commands --audience global --json # 机器可读
iamctl describe group.member.add         # 路径参数、请求体、期望状态码
iamctl whoami                            # 当前 token 对应谁、是否全局管理员
iamctl doctor                            # /meta + /healthz + 当前 token 自检

# 常用自助操作（其余一律 iamctl call <id>）
iamctl me                                # profile + platforms/groups/roles 汇总
iamctl me update --set first_name=Ada     # 改资料（需要 profile:write scope）
iamctl token list                        # 列出我的令牌（含 scope/平台/最近使用/过期）
iamctl token create --name laptop --days 90 --scope profile:read --scope tokens:write
iamctl token regenerate <id>             # 轮换 secret，旧 secret 立即失效
iamctl integrations                      # 哪些平台/动作可用 PAT 调用
iamctl do calendar.event.list --query limit=5   # 通过 IAM 调平台标准动作
iamctl github connection                 # GitHub 连接状态
iamctl github star owner/repo            # 给公开仓库加星（需要 github:write）
```

### 为 AI agent 优化（省 token、少调用）

```bash
# 一次性拿机器规格：id/方法/路径/所需 scope/是否危险（可 grep 过滤）
iamctl catalog --json --audience platform --search member.add
iamctl commands --search invite        # 人类可读的简表，带子串过滤

# 按名字寻址，免去先查 UUID；只管理一个平台时免 --platform
iamctl call pa.group.member.add --platform teaching --group teachers --user alice

# 只要数据、不要外壳；只保留需要的字段（列表自动逐条投影）
iamctl call group.list --platform teaching --data --select id,code,name

# 一次进程跑多步（组→加人→绑定），返回紧凑结果数组
iamctl batch --file ops.json
```

`ops.json` 里每一步与 `call` 同形：`{id, platform, group, user, param, set, query, body, yes}`。
危险命令要么在步骤里写 `"yes": true`，要么整体 `--yes`。

### 执行

```bash
# 全局：给群组加成员
iamctl call group.member.add --param id=<gid> --set user_id=<uid>

# 平台：建群组（自动带 $IAM_PLATFORM_ID? 不会，显式传）
iamctl call pa.group.create --param platformId=$IAM_PLATFORM_ID \
  --set code=team-a --set name=教研组

# 用完整 body（覆盖目录里的模板）
iamctl call platform.create --body '{
  "code":"teaching","name":"教学平台","owner_user_ids":["<uid>"]
}'
```

- `--param` 填路径占位符；缺了会直接报错并列出缺哪个。
- `--set` 用点路径覆盖模板字段：`--set scope.type=RESOURCE --set scope.id=<res-id>`。
- 模板里残留 `<...>` 会被拒绝（除非 `--allow-placeholders`），避免把占位符发给服务端。

### 安全与控制

| 选项 | 作用 |
|---|---|
| `--dry-run` | 只打印 method/url/body，不发请求（先看再做） |
| `--yes` | DELETE 与 `*/disable` 必须显式确认 |
| `--verify` | 成功后自动跑目录里的 `verify` 命令（如 `platform.create` → `platform.get`） |
| `--json` | 输出 `{ok, command, result{method,path,status,body}, verify?}` |
| `--header name=value` | 额外请求头（dev 模式：`X-IAM-Dev-User=alice`） |
| `--no-auth` | 不发 Authorization（dev 或匿名探测） |
| `--timeout` | 整体超时，默认 30s |

退出码：`0` 成功 · `1` 用法/配置错误 · `2` API 4xx · `3` API 5xx。

## 4. 典型工作流（AI）

```text
1) iamctl doctor                      确认连通、版本、限额、token 身份
2) iamctl commands --audience <身份>  看有哪些能力
3) iamctl describe <id>               确认路径参数与请求体
4) iamctl call <id> --dry-run …       先看请求
5) iamctl call <id> …                 执行
6) iamctl call <id> … --verify        或手动 GET 回读
```

批处理示例（新平台首批权限与角色）：

```bash
PID=...   # platform id
for p in "doc.read:读文档" "doc.write:写文档"; do
  code=${p%%:*}; name=${p##*:}
  iamctl call pa.permission.create --param platformId=$PID --set code=$code --set name=$name --json
done
```

## 5. 与文档的关系

| 文件 | 作用 |
|---|---|
| `internal/iamctl/catalog.json` | **规范源**：id/audience/method/path/body/expect/verify |
| `docs/guides/admin-commands.json` | 同一内容的可读副本（`make admin-commands` 生成） |
| `docs/guides/admin-commands.md` | 命令语义、响应字段、组合场景 |
| `api/openapi.yaml` | 契约；`make admin-commands-check` 校验目录与规范一致 |

## 6. 扩展新命令

```bash
1) 在 internal/iamctl/catalog.json 增加条目（id 唯一，填 audience/method/path/body/expect）
2) make admin-commands            # 生成 docs 副本
3) make admin-commands-check      # 校验路径存在于 openapi.yaml
4) go test ./internal/iamctl ./internal/api -count=1 -p 1
```

新增 API 时顺序建议：先写 handler + openapi → 再补 catalog → 最后补文档示例。
