# 登录门户（Auth Portal）

`web/auth-portal/` 是整个系统**唯一**对普通用户开放的界面，只有三件事：

1. **登录**（跳转 Keycloak，OIDC Authorization Code + PKCE，用户名 / 邮箱 / 工号同一个输入框）
   - Keycloak 原生只认用户名和邮箱，所以**工号就是用户名**：
     `sync-usernames.sh` 会把 Keycloak 用户名同步成 `employeeId` 属性，邮箱登录照常可用
2. **激活加入码**（外部人员登记邮箱，首次登录自动入平台）
3. **账号页**（本人资料、工号、平台与角色；Profile 区右上角 Edit 就地编辑
   Display name / Username / 中文名 / 工号，邮箱只读）

「注册」不是独立页面：门户用和登录相同的 PKCE 参数请求 Keycloak 的
`/protocol/openid-connect/registrations`，直接落到注册表单；姓名、工号在
Keycloak user profile 里是必填，邮箱后缀由 IAM 首次登录时的策略校验。

**注册必须提供真实姓名和工号**：Keycloak user profile 把 firstName/lastName/employeeId
设为必填，IAM 侧 `IAM_REGISTRATION_REQUIRE_EMPLOYEE_ID` 默认也为 true；缺少真实姓名或
工号时 ProvisionUser 拒绝创建账号（不会留下只有用户名的脏数据），API 返回
`403 profile_incomplete`，门户会引导用户到 Keycloak 账号中心补充资料。

姓名/工号有两条来源：Keycloak Admin API（权威）和 access token 里的
`employeeId` / `chineseName` 映射（`configure-registration.sh` 负责创建，
Admin API 不可用时兜底）。邮箱地址和用户名不算真实姓名；历史数据里写进 `lastName`
的邮箱会被忽略并可回填到 email（`repair-profiles.sh`）。

**邮箱必须先验证**：Keycloak 注册时只创建一个未验证的待激活用户，验证邮件点击前
不允许登录；即使有 token 打到 IAM，`provisionCaller` 也会返回 `403 email_not_verified`，
**不会创建 IAM 用户行**。只有 `emailVerified=true` 后才进入 IAM，账号才能找回密码。
因此必须保证 Keycloak SMTP 可用（见 `configure-smtp.sh`）。

注意 Keycloak 26 会把 username 存成小写（上游行为，无 realm 开关），IAM 保留原值、
不再二次转换；门户以姓名/中文名作为主要显示。

用户名采用 GitHub 规则：只允许字母、数字和单个连字符（不能连续、不能开头/结尾），
1–39 位（`^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$`）。Keycloak user profile 和
IAM 的 `ValidUsername`（SCIM / 管理 API / 首次登录）使用同一规则；邮箱、
中文、空格、`@ / ? #` 等一律拒绝。
邀请/加入码邮件里的 `registration_url` 指向 `/#/login?register=1`，打开门户后
自动发起同一个流程。

管理侧（用户、群组、平台、角色、授权、审计）在同一 SPA 的 `#/admin` 控制台里，
与登录/账号页共用会话和设计系统；命令行与 AI 执行见 [`iamctl.md`](./iamctl.md) /
[`admin-commands.md`](./admin-commands.md)，结构见 [`admin-console.md`](./admin-console.md)。

## 路由

单页应用，hash 路由，无需服务端 rewrite（nginx 的 `try_files` 只是兜底）：

| 路由 | 视图 | 说明 |
|---|---|---|
| `#/login` | 登录 | 默认页；已登录时显示「进入账号页」 |
| `#/activate?code=XXXX` | 激活 | 查询加入码 → 显示平台 / 是否需审批 / 剩余次数 → 登记邮箱姓名 |
| `#/account` | 账号 | `/me/profile` + `/me/memberships`，`pending` 时提示待审批 |

## 依赖的匿名接口

| 接口 | 用途 |
|---|---|
| `GET /api/v1/public/registration-info` | 注册策略（模式、邮箱白名单、是否强制工号）；门户不再展示，留给其他客户端/运维查询 |
| `GET /api/v1/public/join-codes/{code}` | 加入码预览（平台、需审批与否、剩余次数） |
| `POST /api/v1/public/join-codes/{code}/registrations` | 登记邮箱，首次登录自动入平台 |

登录后只调用本人接口：`GET /me/profile`、`PATCH /me/profile`、`GET /me/memberships`。
`PATCH` 会先更新 Keycloak 的 username、`chineseName`、`employeeId`，
再同步 IAM 的用户名、显示名和工号。显示名优先级：
`chineseName` → `firstName lastName` → `name` → `username`（没有单独的 displayName 字段）。
用户名只能使用 URL-safe 字符，且必须在 IAM 和 Keycloak 都唯一；邮箱不可在此修改
（变更邮箱需要重新验证）。Keycloak realm 需要 `editUsernameAllowed=true`，并且 user
profile 要包含 `chineseName` 属性（`configure-registration.sh` 会设置）。

## 认证细节

- 公共客户端 `iam-admin-web`，PKCE（S256），无 client secret；
- 「注册」复用登录的授权请求，只把端点换成 `/registrations`（该端点同样校验
  PKCE），所以注册完成后 `code + state` 能直接换取 token；
- Keycloak 的 `kc_action=register` 在这个版本不生效，裸 `/registrations` 链接
  又会因为客户端强制 PKCE 报 `Missing parameter: code_challenge_method`，
  所以注册必须由门户发起；
- token 存 `sessionStorage`（关闭标签页即失效）；过期前用 refresh token 静默续期；
- 退出登录走 Keycloak `end_session_endpoint`；
- 生产 realm（`deployment/keycloak/realm-export.prod.json`）已注册
  `https://<domain>/` 与 `https://<domain>/*` 作为 redirect URI / post-logout URI。

## 配置

| 变量 | 默认 | 说明 |
|---|---|---|
| `VITE_AUTH_MODE` | `oidc` | `oidc` 走 Keycloak；`dev` 用 `X-IAM-Dev-User` 模拟用户 |
| `VITE_OIDC_ISSUER` | `/auth/realms/main` | 相对路径按当前站点解析，生产 为 `/auth/realms/main` |
| `VITE_OIDC_CLIENT_ID` | `iam-admin-web` | 浏览器公共客户端 |
| `VITE_API_BASE` | `/api/v1` | 同源部署无需修改 |

## 本地开发

```bash
# 1) 后端（dev 模式，:8080）
make dev                      # 或 scripts/dev/dev.sh，会自动载入演示数据

# 2) 门户（:5173，代理 /api、/auth、/healthz 到本地服务）
cd web/auth-portal
npm ci
npm run dev                   # 默认 oidc；没有 Keycloak 时用 VITE_AUTH_MODE=dev
```

`VITE_AUTH_MODE=dev` 下可以用浏览器控制台切换身份：

```js
localStorage.setItem('iam.dev.user', 'alice')   // 普通用户 / 平台所有者
localStorage.removeItem('iam.dev.user')         // 全局管理员
```

注册页需要 `IAM_REGISTRATION_*` 才能真正显示白名单，例如：

```bash
IAM_REGISTRATION_MODE=open \
IAM_REGISTRATION_EMAIL_DOMAINS=example.edu \
IAM_REGISTRATION_REQUIRE_EMPLOYEE_ID=true \
PUBLIC_BASE_URL=http://localhost:5173 \
  scripts/dev/dev.sh
```

## 构建与部署（生产）

`deployment/prod/build-and-stage.sh` 会 `npm ci && npm run build` 后把产物放到部署包的
`portal/`；`deployment/prod/deploy-portal.sh` 把它同步到 `/opt/iam/web`（nginx 根）；
`deploy-all.sh` 的第 2 步优先使用门户，找不到 `portal/` 时才回退到 API 说明页。

```bash
make deploy-stage                       # 生成 iam-deploy.tar.gz
scp iam-deploy.tar.gz prod:~/iam-deploy/ && ssh prod
sudo bash ~/iam-deploy/deploy-all.sh
```

首次上线还要把注册策略写进 `iam.env`（老机器可能没有这些键）并开启 Keycloak 注册：

```bash
sudo bash ~/iam-deploy/configure-iam-env.sh      # IAM_REGISTRATION_* / PUBLIC_BASE_URL
sudo bash ~/iam-deploy/configure-registration.sh # Keycloak: registrationAllowed + 姓名/工号必填
```

`repair-cache.sh` 已经在 nginx 里设好缓存策略：`index.html` 为 `no-store`，
`/assets/*` 为一年 immutable，所以重新部署后不会出现「白屏 + 旧资源」。

## 设计

- 按 **Apple HIG** 的控件标准做：50pt 高的主按钮、12pt 圆角、系统蓝 `#0A84FF`、
  系统字体（SF Pro / PingFang）、iOS 深色分组列表（`#1C1C1E` + 0.5px 分隔线）、
  按下缩放 0.985 的反馈；
- 材质用 Apple 的液态玻璃：`.glass-panel` / `.glass-row`（`backdrop-filter: blur(40px) saturate(180%)`、
  顶部高光、1px 内描边），表单输入是 `bg-white/10` 的半透明填充；
- 玻璃需要有东西可以折射：`backdrop.tsx` 从左上角以 115° 斜向打光（无颜色，宽束 + 冷色芯 + 细束），边缘用遮罩淡出，再叠暗角和颗粒；换背景时保留同量级的明暗即可；
- 烟雾在 `components/smoke.tsx`：0.32 倍分辨率的 canvas，14 个白色软斑带拖尾缓慢漂移，`blur(44px)` + `screen` + 中部遮罩，透明度很低；`prefers-reduced-motion` 时只画一帧；
- 账号页用 iOS 设置页的分组列表（圆角玻璃块 + 0.5px 分隔线），退出登录是红色文字行；
- 样式用 **Tailwind v4**；`components/ui/button.tsx`、`input.tsx` 是 shadcn/ui 结构
  （Radix Slot + cva），只是把配色换成了 Apple 的；
- 背景独立在 `src/components/backdrop.tsx`，只是一个中性占位（纯黑 + 顶部柔光），
  想换背景只改这一个文件，不影响表单。
