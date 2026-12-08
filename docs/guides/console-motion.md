# 控制台动效（`web/auth-portal/src/lib/motion.tsx`）

Apple 的动效语言很短：~200ms、快速加速后长时间减速。控制台所有动画用同一条曲线
`cubic-bezier(0.32, 0.72, 0, 1)`，并且都尊重 `prefers-reduced-motion`。

## 两个来源

| 用途 | 实现 |
|---|---|
| 列表增删/重排 | [`@formkit/auto-animate`](https://auto-animate.formkit.com)（~2KB，DOM 层面的 FLIP） |
| 弹层进场/退场 | [`tw-animate-css`](https://github.com/Wombosvideo/tw-animate-css)（shadcn 官方动画工具集） |
| 页面/区块进场 | 同样的工具集，`Enter`/`Fade`/`Stagger` 只是把 class 组合起来的薄包装 |

项目里**没有自己写的 keyframe**；`lib/motion.tsx` 只负责"把工具集的 class 用到对的地方"。
不引入 framer-motion：目前没有手势/物理弹簧/编排需求，40KB+ 的运行时换不来收益。
真需要（拖拽排序、共享元素转场）时再换，接口不变。

## 用法

```tsx
// 列表：把 ref 挂在"直接子元素是行"的容器上
const [listRef] = useListAnimation<HTMLDivElement>()
<Card ref={listRef}>{rows}</Card>

// 页面切换（key 变一次播一次）
<Enter key={view.name}>{page}</Enter>

// 面板/标签页内容
<Fade>{panel}</Fade>

// 依次出现
<Stagger step={40}>{[a, b, c]}</Stagger>
```

`Card` 已经 `forwardRef`，所以列表动画不需要额外包一层 div。

## 约定

- 弹层用 `data-[state=open|closed]:animate-in|animate-out`（tw-animate-css），离开是 Radix 驱动的
- 图标统一用 [lucide](https://lucide.dev)（1.7 描边），分段控件用 Radix ToggleGroup
- 时长不超过 300ms；列表 200ms，页面 260ms，遮罩 180ms
- 不做"弹一下"的弹簧效果；`active:scale-[0.97]` 只用于按压反馈

## 控件外观（2026-11-30 复核）

三处被指出"还不够 Apple"，已按 iOS 26 的实际比例重做：

| 控件 | 之前的毛病 | 现在 |
|---|---|---|
| 侧栏 Find / 搜索框 | 26px 高、`white/6` 太暗、⌘K 贴边 | 32px 高、10px 圆角、`white/8` 填充 + 内阴影、图标 10px 缩进、⌘K 独立小胶囊 |
| 分段控件 | `white/6` 槽 + `white/16` 选中，对比太弱像文字按钮；切换是"跳变"；圆角 10/8 与高度比例不符 | 按 UIKit 尺寸重做：**32 高 / 圆角 8**、内轨 **28 高 / 圆角 7**（都是 0.25×高度）、2pt 内缩、**13px semibold**、段间 1px 发丝线；滑块**会滑过去并回弹** |
| 侧栏 Command line 图标 | `···` 语义不明 | lucide `Terminal` |

概览页"Recent activity"也换成审计时间线的语言：动作图标 + 人类可读标题 + `actor · subject` + 相对时间，点击直达审计页。

### 分段控件的滑块（Apple 的关键细节）

Apple 的 UISegmentedControl 动的是**指示块**，不是文字：块会从旧位置滑到新位置，带一点过冲的弹簧感。
实现：Radix ToggleGroup 只负责语义（单选、方向键、焦点），在其上叠一个绝对定位的滑块，
用 `offsetLeft/offsetWidth` 量出选中项，`translateX + width` 一起补间：

```
transform / width: 320ms cubic-bezier(0.34, 1.4, 0.5, 1)
```

`1.4` 的第二个控制点就是那点"弹性"（会轻微过冲再回正）。`ResizeObserver` 监听根与各项，
窗口缩放/字体加载/选项变化都会重新测量；`prefers-reduced-motion` 下不做过渡。
不要用每个 item 自己的 `data-[state=on]:bg-…` —— 那是"跳变"，不是 Apple。

#### 液态：位移之外还有"挤一下"

iOS 26 的指示块不是刚体平移：移动过程中它会在**高度方向拉长、超出轨道**再回落，
超出部分仍是玻璃（透出后面的模糊）。实现分两层：

```
外层 span   负责位置与宽度（translateX / width，320ms 弹性过渡）
内层 span   负责形变（WAAPI scale，420ms）：
            1 → 1.10×1.34（28%）→ 1.04×1.12（58%）→ 1.02×1.0（82%）→ 1
            （28px 高的玻璃拉到 37.5px，越过 32px 轨道每侧约 2.7px）
```

- 内层是**玻璃**：`bg-white/16 + backdrop-blur + ring-white/25`，所以越界那几像素是磨砂而不是纯色
- 轨道**不能 `overflow-hidden`**，否则越界会被裁掉，效果就没了
- **前缘先到**：横向拉伸的 `transform-origin` 设在**后缘**（向右移动用 `left center`，
  向左用 `right center`），于是领先的那条边先冲出去，后缘跟上
- **松手微拉伸**：82% 处留一个 `scaleX 1.025` 的横向余振，再回到 1，避免"啪"地停住
- 形变用 `element.animate()` 而不是 CSS keyframe：项目里依然没有自写 `@keyframes`
- **位移也必须用 WAAPI**：CSS transition 依赖"上一帧真的画过旧值"，而 React 的同一次提交里
  改 `data-state` 再改滑块样式，浏览器只看到最终值 → 看起来就是**跳过去**
- **重测不能打断动画**：`ResizeObserver → measure()` 若每次都 setState 一个新对象，effect 会再跑一次“从新位置到新位置”的动画，把正在进行的移动顶掉。做法是值没变就返回同一个对象
- **首次测量要直接落位**：`prev === null` 时没有"从哪来"，只写 `width/transform`，不要 return ——
  否则合并后的 effect 会在首帧什么都不画，表现是"第一次进页面没有滑块，点一下才出现"
- **位移与形变必须在同一个 effect 里**：拆成两个 effect 时，位移那个先把 `prevBox.current` 更新掉，形变那个再比较就永远判定“没动过”——症状就是“能滑但没有纵向抖动”
- `prefers-reduced-motion` 时跳过形变，只保留位置切换

### 分段控件的官方尺寸（UIKit）

| 参数 | 值 | 我们的实现 |
|---|---|---|
| 控件高度 | 32pt（紧凑 28pt） | 32px（选项 28px + 上下 2px） |
| 圆角 | 8pt ＝ **0.25 × 高度** | `rounded-[8px]` |
| 内轨（选中块） | 高度 28pt、圆角 7pt、四周 2pt 内缩 | 28px / `rounded-[7px]` / `bottom-top: 2px` |
| 标签字体 | 13pt **Semibold** | 13px / 600 / `leading-16px` / `-0.01em` |
| 段间分隔 | 1px 发丝线，贴着选中块的左右两条**不画** | 每段的左边缘 1px `white/12`，选中项与它右侧一项隐藏 |
| 最小点击高度 | 44pt（HIG） | 行/胶囊另算，控件本身按 32 |

比例法则：**圆角 ≈ 高度的 1/4**。之前用的 10/8 在 28px 高度上偏圆，视觉上"胖"，
这就是"比例不对"的来源。

### 开关（UISwitch）与弹窗按钮

| 控件 | UIKit 参数 | 现状 |
|---|---|---|
| 开关轨道 | 51 × 31pt，`systemGreen`，深色下关闭为 16% 白 | `h-[31px] w-[51px]`，`#30d158` / `white/16` |
| 开关滑块 | 直径 27pt，左右各 2pt 内缩，带投影 | `27px`，`translate-x 2 → 22`，双层投影 |
| 开关动效 | 轻微弹性（约 0.28s） | `280ms cubic-bezier(0.34,1.4,0.5,1)` |
| 弹窗按钮 | iOS sheet 控件约 34–36pt 高，胶囊 | 底部按钮强制 `h-9`（36px）/`px-4`/14px |

弹窗按钮用 `[&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]` 的父级选择器统一，
这样 `PillButton` 的 26/30px 小型变体仍用在工具栏与列表行，只有弹窗底部变大。

## 文案：只留信息

被明确指出的一类问题：「没什么用的字」。规则：
- 说明文字只回答"这是什么 / 会发生什么"，不解释显而易见的机制
- 一句为限（11–12px、一行）；超出的写进文档，不占界面
- 删掉后的示例：
  - 登录页 "Sign-in happens on the 生产 identity service" → 删除（跳转本身就说明了一切）
  - 令牌页三行长说明 → "Acts as you, on the platforms you pick. Treat it like a password."
  - 审批说明"…super administrator role, ownership and the OIDC client in one step" → "Approving creates the platform, its administrators and the login client."

## 图标语义

图标只用来说明"这是什么"，不能拿相近的形状凑数。我们在这一条上踩过：个人控制台的
"Sign out" 用了 `rotate`（刷新），审计里的 token 事件用了 `more`（省略号），导出按钮用了
`copy`（复制）。

- 语义和字形必须一一对应：`logout` / `download` / `device` / `apps` / `alert` / `key` / `shield`
- 缺字形时**先加**（`lucide-react` 里都有），不要借用现成的：
  `LogOut`、`Download`、`MonitorSmartphone`、`AppWindow`、`CircleAlert`、`KeyRound`、`ShieldCheck`
- 同一个动作在任何位置都用同一个字形（Regenerate/Rotate 才用 `rotate`）

## 显示一致性（同一数据在不同界面必须长得一样）

同一份数据只允许一种呈现方式，跨页面/跨 console 都一样：

| 数据 | 规则 |
|---|---|
| 人 | 显示名为主（`display_name`，退化为 username），`@username` 作副行 |
| 平台 | **名称**为主，`code` 用等宽字体作副行；应用列表里平台名后加 `platform` 小标签 |
| 状态 | 首字母大写（Active / Pending / Disabled），控制台用圆点+文字，门户用胶囊，措辞一致 |
| 时间 | 一律 `formatDateTime` / `formatDate` / `relativeTime`（admin/ui.tsx），禁止各页面自己 `toLocaleString` |
| 学号工号 | 标签统一 `Student / Staff ID` |
| 邮箱验证 | `Verified` / `Not verified` |
| 审计动作 | `auditTitle()` 人类可读 + `AUDIT_ICON()` 字形，审计页与概览共用 |
| 空状态 | `No <对象> yet`（没有数据）/ `Nothing matches` 或 `No <对象> match`（筛选无结果），配图标与一句解释 |
