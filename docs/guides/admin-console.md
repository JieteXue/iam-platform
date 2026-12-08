# 管理控制台（`#/admin`）

> 目标不是"把所有接口铺成表格"，而是让不同身份的人**只看到自己该看的东西**，
> 首屏回答"我现在要处理什么"，深入操作时再逐层展开（progressive disclosure）。

## 1. 身份与可见范围

| 身份 | 判断依据 | 控制台里能看到 |
|---|---|---|
| 全局管理员 | realm role `iam-admin`（`/me/profile` 的 `identity.global_admin`） | Overview / Users / Platforms / Audit log |
| 平台所有者 | 平台 `super_admin` 绑定（`/me/platforms` 返回的 items） | Overview / Platforms（只含自己管理的平台）与其详情 |
| 普通用户 | 只有 `/me/*` | 不进控制台，只有门户账号页 |

导航项按身份直接裁剪，不展示"点了会 403"的入口。

## 2. 信息架构

```
General    Overview      待办优先：待审批账号、平台数、最近活动
People     Users         搜索 + 状态筛选（All/Active/Pending/Disabled）+ 审批/停用/启用
Access     Platforms     卡片列表 → 平台详情（Overview / Administrators / Sign-in / Access / API integration / Audit）
                         Groups 有独立页面，不在平台详情里重复；角色/权限只属于本平台；
                         Resources 暂不暴露（仅 API），需要时再加
Governance Audit log     按 action 过滤的事件流
```

设计取舍：

- **Overview 只放"需要动作"的数字**（待审批数、平台数），不做仪表盘大屏；
- **Users 行内直接给动作**（Approve / Disable / Enable），不点进详情才能操作；
- **平台详情先给规模**（角色/权限/资源/群组数量），再看清单，避免一进来就是长表；
- 后续：Invitations、Join codes、Reports 按同一套行/区组件追加；组织（Organizations）已从产品移除。

## 3. 视觉（Apple / iOS 26）

- 侧边栏：232px，分组小标题 11px，选中项是填充圆角块 + 蓝色图标，无边框无阴影；
- 内容区：34px 大标题 + 13px 副标题，正文最大宽度 900px；
- **不用彩色图标/头像**：行内是 28px 中性底（白 7%）上的单色字形，避免"每个平台一个渐变色块"的廉价感；
- 分组列表：标题在卡片外（13px 灰），行高 ~56px，分隔线 0.5px 白 5.5% 且左右内缩 16px；
- 数字用一条三列摘要卡（hairline 分隔），不做三个独立卡片；
- 状态是"小圆点 + 文字"（绿/琥珀/红），不是胶囊；
- 二态操作（启用/停用）用 **Switch**，破坏性动作（移除成员/退出）才用红色文字；
- 层级浏览用 **Finder 列视图**：一列一层；群组是文件夹、成员是文件，子结构在
  右侧新列（不缩进），最右侧固定预览列；列区可横向滚动；
- 操作按钮是**胶囊**（26px 高）：初级操作白 8% 底、主操作系统蓝，不用裸文字链接；
- **创建类操作**：平台详情用 30px 玻璃圆形 `+`（随 Roles/Permissions 分段切换）；
  Finder（Groups）里的新建/成员/授权动作全部收进**右键菜单**，工具栏不再放新建按钮；
  列表行内的轻量动作（Approve）和破坏性动作（Remove）仍用 Apple 的彩色文字；
- 搜索框是 macOS 工具栏式**填充圆角框**（28px 高、白 7% 底、无边框），
  聚焦时 2px 蓝色描边；⌘K 提示放在框内右侧，不再单独做成按钮；
- 状态筛选是 iOS **分段控件**（30px 轨道、26px 选中段）；选中段是**透明玻璃** +
  白色细描边，不是灰底；
- 侧栏选中项的玻璃材质关掉 blur 和过渡，避免切页时闪动；
- 时间与 ID 用等宽字体。

### 权限发放（Groups → Access）

权限发放 = 把「角色」绑定到「群组」或「用户」，并限定作用域。控制台负责最常用的一层：

- 选中群组后，详情里的 **Access** 显示该群组当前的绑定（角色 + 作用域）；
  祖先群组的绑定以 `inherited from <群组>` 只读展示，成员实际也继承这些角色；
- **Add** 选择角色（一律平台级），写入
  `POST /platform-admin/{id}/bindings`；群组成员自动继承；
- **Remove** 调用 `DELETE .../bindings/{bid}`，只撤销这个群组贡献的权限，
  用户直接绑定、其他群组贡献的权限不受影响；
- 成员支持 Finder 式多选（⌘/Ctrl 点击、Shift 区间、鼠标拖框；不使用勾选框）：
  - `Remove` 批量移出群组；只撤销这些成员从本群组继承的权限；
  - `Permissions…` 打开成员权限弹窗：勾选/取消角色，等于把这些**直接 user→role
    群组继承的角色不在这里改，仍由 Access 管理；
  平台维护者无法跨平台；跨平台只有全局管理员逐平台操作。
- 绑定/撤销都写审计并推进授权版本，OpenFGA 立即失效缓存。

仍然是 API/CLI 的部分：

| 事项 | 接口 |
|---|---|
| 绑定有效期 | `valid_from` / `valid_until`（控制台暂未提供时间选择） |

### 角色与权限（Platform detail）

- 平台详情分段：**Overview / Administrators / Sign-in / Access / API integration / Audit**；
- **API integration**：登记平台标准适配层（base_url、audience、profile、资源类型×动词），供令牌按平台勾选调用；
- **Access** 区域：分段控件切换 Roles / Permissions，
  右侧玻璃 `+` 随分段切到 New role / New permission；顶部统计为
  Roles / Permissions / Bindings；Resources 不进控制台（仅 API）；
- **Roles**：点角色打开编辑弹窗，逐个 Switch 勾选权限，`Save` 调用
  `PUT /platform-admin/{id}/roles/{rid}/permissions`（整体替换）；
  弹窗顶部 Switch 启用/停用角色；
- **Permissions**：列出平台的权限（code、resource_type/action），玻璃 `+` 创建权限；
- 角色/权限只属于本平台，由平台负责人管理（全局管理员也可在这里操作）；
  页面标题下显示当前平台负责人；群组管理有独立页面，不在平台详情里重复。
- 角色权限变更会推进 policy version 并写审计，OpenFGA 缓存立即失效。

角色→权限、成员批量直接授权、平台 owner 都已经进控制台；仍只在 API/CLI 的是
绑定有效期（valid_from / valid_until）以及邀请/加入码。

### 玻璃材质（Apple 26）

材质不再手写 CSS，直接采用开源项目的实现：

- **glasswork** 的 `glass.css`（MIT）提供 Glass 的 tint / blur / rim light / bevel
  四组声明；控制台在 `data-kind="dark"` 下使用，并按纯黑背景调高 tint 密度
  （`--d-tint` / `--density` / `--d-bri`，相当于它 adapt.js 的思路）；
- 胶囊控件加 `data-pill`，否则 superellipse 会把圆头压平；
- 应用面：卡片、Finder 面板、搜索框、平台下拉、分段控件、弹窗、下拉菜单、
  命令面板、侧栏选中项、toast；背景保持中性深色，不铺彩色壁纸；
- **Konsta UI** 的 `Segmented`（iOS 分段控件，带滑块动画）替换了原先自写的
  ToggleGroup；Konsta 通过 Tailwind v4 的 `@import 'konsta/theme.css'` +
  `@source` 接入，`html.dark` 强制暗色。

### 图层约定

- `.glass` 会创建 stacking context（`isolation: isolate` + `backdrop-filter`）。
  **玻璃里再放玻璃**时必须加 `.glass-inner`（关闭 backdrop-filter）：弹窗输入框、
  弹窗里的 Select、成员搜索、弹窗底部按钮都这样做，否则内层会采样父级玻璃，
  变成死灰块；
- 浮层保留 `z-50`（Dialog overlay/content、Select、Dropdown、Command palette）。
  换皮时不要把 `z-50` 从类名里删掉——Select 曾经因此被弹窗盖住；
- Sonner 的 `[data-sonner-toast]` 自带背景/边框/阴影，toast 用
  `[data-sonner-toast].glass` 以更高优先级恢复玻璃 tint 和 rim；
- 侧栏选中项 `.glass-nav` 关闭模糊与过渡（纯色背景上不需要），避免切页闪动；
- 校验方法：列出所有 `backdrop-filter != none` 的元素，确认没有父级也带
  `backdrop-filter`；对浮层用 `elementFromPoint` 确认点击命中的是浮层本身。

### Finder 列视图的交互（含右键与多选）

Finder 内**屏蔽浏览器默认右键**，并关闭横向 overscroll 触发的浏览器前进/后退
（`overscroll-behavior-x: none` + 列容器 `contain` + 边缘 wheel 拦截），改为
Finder 式上下文菜单：

- 群组：Add member / Add permission / Rename / Delete；
- 成员：Permissions / Remove from group；
- 空白处：New group / Select All（组织已移除，只有群组）。

所有“新建”入口都在右键菜单里，工具栏只保留搜索。多选不使用勾选框：
`⌘/Ctrl` 点击切换、`Shift` 点击区间、在列内空白处按住鼠标拖出选框（rubber band）。
连续选中的行合并成**一个连续的蓝色块**（外圈 8px 圆角，内部直角），不出现逐行胶囊；
遇到 Members 分组标题会断开成两块。预览列在多选时显示选中项清单与批量操作。
成员预览的移除动作放在右上角 `⋯` 菜单里，不再用漂浮的红色按钮。

快捷键（macOS 用 ⌘，Windows/Linux 用 Ctrl，自动判断）：

| 快捷键 | 行为 |
|---|---|
| `↑` `↓` | 移动选择（`Shift` 扩展区间） |
| `←` / `→` / `Enter` | 父列 / 进入文件夹 / 打开 |
| `⌘A` | 选中当前列全部项目 |
| `⌘⌫` | 移除选中的成员（或删除单个群组） |
| `Esc` | 清空选择 |

### Finder 列视图的交互

`Groups` 完全按 macOS Finder 的列视图语义实现：

- **群组也是文件夹**，下一列 = 子群组（文件夹）+ 成员（文件）；子群组再往右开列；
- 层数不设限，列区横向滚动；最右侧是固定预览列，选中谁预览谁：

成员不再是下方列表：它们是群组列里的“文件”，选中即预览；没有勾选框，
用 ⌘/Ctrl、Shift、拖框多选；批量 `Permissions…` / `Remove` 只在右侧预览列出现。
平台列表来自 `/me/platforms`，
数据接口仍是 `platform-admin/*`，权限由服务端二次校验：

| 操作 | 行为 |
|---|---|
| 点击成员 | 不发生新列，右侧预览该成员资料 |
| `↑` `↓` | 当前列内移动（含群组列里的成员） |
| `←` | 回到父列，右侧列保留 |
| `→` / `Enter` | 进入下一列；成员是叶子，不打开新列 |
| `Home` / `End` | 当前列首项 / 末项 |
| `⌘↑` | 回到上一层（父列） |
| 连续输入字母 | 700ms 内视为同一前缀，跳到名称匹配的行 |
| 点击列内空白 | 取消该列选择并收起右侧列 |

视觉细节：只有**当前焦点列**的选中行是系统蓝；路径上的祖先列是灰底选中。
`N selected · N members`，操作按钮统一放在右侧预览列，避免两处重复。

参考实现：macOS Finder 的原生列视图键位；npm 上没有仍在维护的
column-view 组件（`react-arborist`、`react-complex-tree` 等都是树/列表视图），
因此交互层按 Finder 语义自己实现，行为组件仍复用 Radix / cmdk。

## 4. 接口映射

| 界面 | 接口 |
|---|---|
| Overview 数字 | `GET /users?status=pending`（total）、`GET /me/platforms` |
| 最近活动 | `GET /audit-logs?limit=6` |
| Users 列表 | `GET /users?q=&status=&limit=100` |
| 用户动作 | `POST /users/{id}/approve|disable|enable` |
| Platforms | `GET /me/platforms` |
| 平台详情 | `GET /platform-admin/{id}/summary`、`GET /platform-admin/{id}/groups` |
| 角色/权限 | `GET/POST /platform-admin/{id}/roles`、`POST .../roles/{rid}/enable|disable`、`GET/PUT .../roles/{rid}/permissions`、`GET/POST .../permissions` |
| Groups | `GET/POST /platform-admin/{id}/groups`、`PATCH .../groups/{gid}`（改名）、`.../groups/{gid}/members`（GET/POST/DELETE）、`.../disable|enable`、`.../users?q=` |
| 权限绑定 | `GET/POST /platform-admin/{id}/bindings`、`DELETE .../bindings/{bid}` |
| 成员批量权限 | `GET/POST/DELETE /platform-admin/{id}/user-bindings`（角色必须属于本平台） |
| Audit | `GET /audit-logs?action=` |

## 5. 使用的成熟组件

行为类组件一律用开源库，控制台不再自己实现交互：

| 场景 | 库 | 说明 |
|---|---|---|
| ⌘K 搜索面板 | [`cmdk`](https://github.com/pacocoursey/cmdk) | 命令面板的事实标准，键盘导航/过滤/无障碍开箱即用 |
| 弹层 / 对话框 | `@radix-ui/react-dialog` | shadcn 的 Dialog 实现 |
| 侧边栏账号菜单 | `@radix-ui/react-dropdown-menu` | 键盘可达、点击外部关闭、焦点归还 |
| 平台详情分段 | `@radix-ui/react-tabs` | iOS 分段控件样式由 Tailwind 覆盖 |
| 启用/停用开关 | `@radix-ui/react-switch` | iOS 开关（绿=启用），替代文字按钮 |
| 操作提示 | [`sonner`](https://github.com/emilkowalski/sonner) | toast 队列、动画、堆叠全部现成 |

只有"纯展示"的排版件（卡片、行、状态点、统计条、字形）保留自写样式，
因为它们没有任何交互逻辑，换成谁都得自己排版。

## 6. 后续清单

1. 群组成员（列表 / 导入导出 / 增删）
2. 邀请与加入码（创建、撤销、审批登记）
4. 季度复核报告（导出入口）
5. Webhook / Notify provider / 会话管理
