# UI 规范（写死的规则）

> 门户（`web/auth-portal`）和 Keycloak 主题（`deployment/keycloak/themes/iam`）
> **必须**共用这一套数值。改这里 = 两边一起改，不允许单边另起一套。

## 1. 尺寸与间距

| Token | 值 | 用途 |
|---|---|---|
| `--iam-control-h` | 48px（≤640px 时 44px） | 输入框、主按钮高度 |
| `--iam-radius-field` | 12px | 输入框圆角 |
| `--iam-radius-card` | 26px | 卡片圆角 |
| `--iam-card-w` | 384px（注册页 600px） | 卡片宽度 |
| `--iam-gap-label` | 8px | 标签 → 输入框 |
| `--iam-gap-field` | 14px | 字段与字段 |
| action gap | 24px | 最后一个字段 → 按钮 |
| **输入框内边距** | **左右 16px，上下 0（垂直居中）** | 文字与边框的最小距离 |
| 输入框字号 | 15px | 与按钮 16px 区分开 |

输入框实现要点（两边一致）：

- 外层是 flex 容器，`align-items: center`，内边距为 0；
- `<input>` 撑满高度，`padding: 0 16px`，`background: transparent`；
- 聚焦态只加 `box-shadow: 0 0 0 3px rgba(10,132,255,.35)`，不加边框；
- 右侧有按钮（如密码眼睛）时，按钮固定 44px 宽并留 8px 右边距，输入框 `padding-right` 相应加大。

## 2. 颜色

| 用途 | 值 |
|---|---|
| 页面底色 | `#050506` |
| 卡片 | `linear-gradient(180deg, rgba(27,33,43,.62), rgba(10,13,18,.84))` |
| 输入框填充 | `rgba(255,255,255,.08)` |
| 主文字 | `#f5f5f7` |
| 次要文字 | `#86868b` |
| 占位符 / 后缀 | `#6e6e73` |
| 主色（按钮、链接） | `#0a84ff` |
| 错误 | `#ff6961` / 背景 `rgba(255,69,58,.12)` |
| 成功 | `#4ade80` / 背景 `rgba(48,209,88,.12)` |

## 3. 字体

- 系统字体栈：`-apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", ...`
- 标题 28px / 600 / `letter-spacing: -0.02em`
- 正文 15px，标签 13px，辅助说明 13px

## 4. 表单反馈

- 注册页不显示「* Required fields」说明，必填靠字段后的 `*` 表达
- 点击提交按钮：按钮立即变灰，随后在 `IAM_TIMING.recover`（默认 3000ms）内渐变回原色，
  这段时间内再次点击无效
- 有必填项没填：底部弹出 snack bar，停留 `IAM_TIMING.snackbar`（默认 2000ms）
- 两个时长都定义在 `js/form-feedback.v1.js` 的 `IAM_TIMING`，也挂在 `window.IAM_TIMING` 上，
  改参数只改这一处

## 5. 文案规则

- 全英文；按钮用动词（`Continue`、`Create account`）
- 标签不带说明性括号（如 `Chinese name`，不写 `Chinese name (optional)`）
- 邮箱域名固定 `@example.edu`：输入框只存本地部分，域名是输入框内右侧的**静态淡色文字**
  （由主题脚本注入 `<span class="iam-email-domain">`，不是输入内容），提交时才拼接完整地址

## 5. 对照实现

- 门户：`web/auth-portal/src/components/ui/{button,input}.tsx`、`src/index.css`
- Keycloak：`deployment/keycloak/themes/iam/login/resources/css/apple.v8.css`
  （**改 CSS 必须同时改文件名里的版本号**，否则浏览器按 30 天缓存继续用旧文件）
