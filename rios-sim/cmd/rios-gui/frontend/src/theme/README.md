# R.I.O.S. GUI 外观设计接口说明

本目录为 GUI 的外观与主题扩展边界，与业务逻辑（`src/features/`）及后端通信（`src/api/`）完全解耦。

## 1. 语义 Token 体系（`types.ts` / `tokens.css`）
所有组件与功能页面只引用语义 Tailwind 类（在 `tailwind.config.js` 中映射到 `--rios-*` CSS 变量）：
- 表面层级：`bg-surface-canvas` / `bg-surface-panel` / `bg-surface-elevated` / `bg-surface-inset`
- 文字层级：`text-ink-primary` / `text-ink-secondary` / `text-ink-muted` / `text-ink-inverse`
- 边框层级：`border-line-subtle` / `border-line-strong`
- 强调色：`accent-primary` / `accent-hover` / `accent-soft`
- 状态色：`status-ok` / `status-warn` / `status-danger` / `status-info`（各自带 `-soft` 背景）
- 排版与形状：`font-sans` / `font-display` / `font-mono`、`rounded-control` / `rounded-panel`、`shadow-panel` / `shadow-elevated`

## 2. 如何接入新皮肤
1. 在 `src/theme/themes.ts` 中新增一个符合 `ThemeDefinition` 的对象并加入 `BUILTIN_THEMES`；或在运行时调用 `useTheme().registerTheme(customTheme)`。
2. 如需自定义材质、网格底纹、扫描线或特殊动效，可直接基于根节点属性 `html[data-theme="your-theme-id"]` 与 `html[data-density="compact|comfortable"]` 编写专属 CSS，无需改动任何业务页面。

## 3. 如何替换外壳与基础控件风格
- 顶层导航与布局壳集中在 `src/shell/AppShell.tsx`，采用插槽化设计。
- 通用 UI 原语集中在 `src/components/`，替换视觉样式时只需调整原语组件，不触碰业务流程。
