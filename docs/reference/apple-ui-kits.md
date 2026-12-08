# 苹果风格 UI 开源方案清单

> 用途：以后要给门户/控制台换皮、加控件时先看这里，避免重复调研。
> 星数与状态为 2026-11 调研结果，仅作量级参考。

## 1. 完整 iOS 控件库（Web）

| 项目 | ★ | 许可 | 技术栈 | 适合场景 | 注意 |
|---|---|---|---|---|---|
| [Ionic Framework](https://github.com/ionic-team/ionic-framework) | 53k | MIT | Web Components（React/Vue/Angular 适配层） | 要做"像 App 的完整界面"，导航栈、手势、弹层齐全 | 体量大；默认自带主题色需覆盖；`mode="ios"` 才是苹果观感 |
| [Framework7](https://github.com/framework7io/framework7) | 19k | MIT | 原生 JS + React/Vue/Svelte | 最接近 iOS 原生观感，自带路由 | 更像"做 App 外壳"，和普通网页路由/SSR 配合一般 |
| [Onsen UI](https://github.com/OnsenUI/OnsenUI) | 8.9k | Apache-2.0 | Web Components + React/Vue | 老项目、稳定优先 | 更新放缓，设计语言停在 iOS 13 左右 |
| [Konsta UI](https://github.com/konstaui/konsta) | ~4k | MIT | **Tailwind** + React/Svelte/Vue | 已用 Tailwind 的项目，想要 iOS/Material 两套主题 | 为 Tailwind v3 设计，v4 需要验证；组件偏移动端 |

## 2. Liquid Glass / 玻璃材质

| 项目 | ★ | 许可 | 实现 | 适合场景 | 注意 |
|---|---|---|---|---|---|
| [rdev/liquid-glass-react](https://github.com/rdev/liquid-glass-react) | 6.8k | MIT | SVG filter + backdrop | 想直接拿一个 React 玻璃容器 | 2025-06 后停更；只做材质，不管排版 |
| [iyinchao/liquid-glass-studio](https://github.com/iyinchao/liquid-glass-studio) | 860 | MIT | WebGL2 折射 | 想要真正的液态折射/位移 | 需要 WebGL，移动端与低端机要降级；包体大 |
| [samasante/liquid-glass](https://github.com/samasante/liquid-glass) | 683 | MIT | headless React lens | 只借材质、自己控 DOM | 需自己写样式层 |
| [VII-Cae/hyalite--liquid-glass](https://github.com/VII-Cae/hyalite--liquid-glass) | 277 | MIT | SDF 透镜 + SVG displacement | 折射最真实，可离线生成遮罩 | 参数调试成本高 |
| [kubai087/glasswork](https://github.com/kubai087/glasswork) | 109 | MIT | 纯 CSS | 想拆开看/抄参数，不引依赖 | 只是材质示范，不是组件库 |

## 3. 设计资源

- [Apple Design Resources](https://developer.apple.com/design/resources/)：官方 Figma/Sketch 组件、SF 字体、图标规范。**Logo 与字体不可随意外发**，内部设计参考没问题。
- [shadcn/ui](https://ui.shadcn.com)：不是苹果风，但组件结构（Radix + cva）最适合"换皮不换骨架"，我们门户的 Button/Input 就是它的结构。

## 4. 我们的现状与结论

门户 `web/auth-portal` 目前是：shadcn 结构的 Button/Input + 一套自写 token（
`--iam-control-h 48px`、`--iam-radius-field 12px`、`--iam-gap-label 8px` …），
Keycloak 主题 `deployment/keycloak/themes/iam` 复用同一套数值。

- 想要**更多控件**（列表、开关、分段控件、底部弹层）：优先评估 Konsta UI，其次 Ionic。
- 想要**更强玻璃**：优先 glasswork（抄参数）或 liquid-glass-react（试点），WebGL 方案只在桌面端开。
- 继续自写也行：现在这套只差"控件不全"，视觉已经统一。

## 5. 试点记录

### rdev/liquid-glass-react（2026-11，React 18）

- 安装：`npm i liquid-glass-react`，声明 `peer react>=19`，React 18 需 `--legacy-peer-deps`；
  Vite 运行时可用，无报错。
- 结论：**不适合做卡片**。它是"透镜"式容器，内部按绝对定位排版，
  包一层文本卡片会出现内容溢出玻璃、文字发虚、尺寸不对；
  它的目标场景是按钮/角标这类小元素。
- 另外：我们背景接近纯黑，折射几乎看不出来，需要明显的内容在玻璃后面才有意义。
- 处理：撤掉试点代码和依赖，卡片继续用 CSS 材质（`.glass-panel`）。

### Konsta UI（2026-11，Tailwind v4）

- 安装：`npm i konsta`；`index.css` 里 `@import 'konsta/theme.css'` +
  `@source "../node_modules/konsta"`，`html` 加 `class="dark"` 控制暗色。
- Tailwind v4 可用（Konsta 5.5 自带 `@theme`/`@custom-variant`）。
- 采用：控制台的用户状态筛选换成 `Segmented` + `SegmentedButton`
  （滑动高亮、键盘可达），不再维护自写 ToggleGroup。
- 注意：Konsta 默认是移动端尺寸；桌面工具栏上用内联 style 固定
  26px 高、62px 宽，才和 30px 搜索框对齐。

### glasswork（2026-11，纯 CSS）

- 采用 `glass.css` 的四组声明（背景/backdrop-filter/box-shadow/color），
  `data-kind="dark"` + `data-pill`；
- 原参数假设背后有壁纸；纯黑控制台把 `--d-tint` 提到 #33333a、
  `--density` 提到 0.75–1、`--d-bri` 提到 1–1.02，否则玻璃会比背景更黑；
- 未接 `lens.js`（CDN + SVG displacement），避免生产环境外部依赖；
- 应用面：卡片、搜索、下拉、分段、弹窗、菜单、toast、侧栏选中项。

### 下一步候选

- **Konsta UI**：先验证是否兼容 Tailwind v4（其文档基于 v3 配置），
  通过的话可以直接替换 Button/Input/List。
- **glasswork**：只抄材质参数（镜面高光、内阴影、边缘光），风险最低。
- **liquid-glass-studio**：只在桌面端给按钮试用 WebGL 折射，移动端降级为 CSS。
