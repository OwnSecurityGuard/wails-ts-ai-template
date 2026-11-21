# 计划三：UI 重设计（双人格主题 + 外壳与页面交互重做）

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 shadcn 默认中性灰的模板 UI 换成"浅色暖调个性 / 深色霓虹玻璃"双人格主题，并重做外壳（Frameless 自定义标题栏 + 命令面板）与页面交互（聊天抽屉化、数据库详情抽屉），功能逻辑与 API 零变更。

**Architecture:** 差异全部承载于 `globals.css` 的 `:root`/`.dark` token + `.dark` 特效层，组件零主题分支。新增 `lib/ui-store.tsx`（Context+useReducer）只管命令面板开关/聊天抽屉折叠/数据库详情选中行/新建会话请求四件事。标题栏拖拽与窗口按钮走 `@wailsio/runtime` 3.1.0 自带的 `--wails-non-client-region` 原生非客户区机制（见 §0.1），不写 JS 窗口调用。

**Tech Stack:** React 19 + TS 5 · Tailwind 4 · shadcn 4.23（base-nova / @base-ui/react）· cmdk（新增）· @fontsource-variable/fraunces（新增）· next-themes · i18next 26 · vitest 5 + jsdom 30 · Wails v3.1.0。

**任务编号从 30 起（接续计划一/二的 1–29）。** 每个任务结束时仓库必须仍是绿的：`npm run typecheck`、`npm run test`、`npm run lint` 都过；涉及 Go 的任务加跑 `go build .`。

---

## 0. 开工输入

> 每条带实测来源。任务正文与这里冲突时以这里为准，除非重新跑过那条实验。

### 0.1 对 spec 的勘误（写计划期间实测，正文按这里写）

spec：`docs/superpowers/specs/2026-11-07-ui-redesign-design.md`（commit `0203072`）。

| # | spec 原文 | 实测修正 | 证据 |
| --- | --- | --- | --- |
| E1 | §2.1 拖拽区用 `app-region: drag` | v3.1.0 的机制是 CSS 自定义属性 `--wails-non-client-region: caption`（拖拽/双击最大化）、`minimize`/`maximize`/`close`（窗口按钮）。runtime 的 `appregion.js` 被 `index.js:17` 自动 import，用 MutationObserver+ResizeObserver 扫描 DOM 并向 Go 报告区域矩形；Windows 侧 `webview_window_windows_nonclient.go:150-172` 把它翻成 `HTCAPTION/HTMINBUTTON/HTMAXBUTTON/HTCLOSE` 原生命中测试。**maximize 区域原生支持 Win11 Snap Layouts 悬停**，这是 JS 调用方案给不了的 | `frontend/node_modules/@wailsio/runtime/dist/appregion.js:14-19`、`dist/index.js:17`；Go 模块缓存 `D:\programLanguage\gomodcache\github.com\wailsapp\wails\v3@v3.1.0\pkg\application\webview_window_windows_nonclient.go` |
| E2 | §2.1 窗口操作"经 lib/api.ts 转发 runtime 绑定" | 用 E1 的原生区域后**不需要任何 JS 窗口调用**，api.ts 不加窗口函数。窗口按钮是带 `aria-label` + 内联 `--wails-non-client-region` 样式的 `<button>`，无 onClick（原生命中测试在 web 内容之前截获点击）。jsdom 只断言渲染与样式；真实窗口行为归真机手测 | 同 E1；`@wailsio/runtime` 的 `Window` API（`types/window.d.ts:65,135,139,267`）存在但本计划不用 |
| E3 | §3.1 会话抽屉"复用 sheet 组件"（§0 范围表写抽屉复用 sheet） | 聊天会话抽屉**不用 Sheet**：base-ui 的 Sheet/Dialog 关闭即卸载（`sheet.tsx` 经 SheetPortal），会击穿 chat.test 全部 8 条（`ready()` 靠 `findByText("会话二")` 等 DOM 存在）。改用 CSS grid 列宽收缩（`16rem` ↔ `2.5rem`）+ `hidden` 属性藏内容，**DOM 始终挂载**，8 条旧用例零改动。数据库详情抽屉是新增交互，用 Sheet 没问题 | `src/test/chat.test.tsx:63-67`；Explore 调研对 sheet.tsx 的卸载语义确认 |
| E4 | §2.1 `Frameless: true` | 字段确认存在（`webview_window_options.go:103`，顶层字段，不在 Windows 子结构里）。Mac 的 `MacTitleBarHiddenInset` 配置保持不动 | Go 模块缓存同上 |

spec 的勘误按仓库惯例（计划文档是实测历史）**加注不删改**：Task 30 Step 1 在 spec §2.1/§3.1 末尾追加勘误注记并单独提交。

### 0.2 测试契约（改 UI 不能击穿的断言）

来自 `src/test/` 现状（59 条用例，计数已核实）：

- **chat.test.tsx（8 条）**：`findByText("会话二")` 作 bootstrap 信号；会话项 `aria-current="true"`；按钮可访问名 `发送`/`停止`/`新会话`/`删除会话 会话一`；placeholder 正则 `/问点什么/`；确认框 `role="dialog"` + 文案 `删除会话？` + 按钮 `删除`；芯片文案 `正在调用 query_items` 等整段精确匹配且 `queryAllByText(/query_items/)` 计数为 1（**芯片文案必须是单一文本节点，不能父子嵌套重复**）；消息内容必须是单一连续文本节点（不做 Markdown）。
- **database.test.tsx（9 条）**：`getAllByRole("row")` 计数（表头+数据行）；`getByRole("row", { name: "item-07" })`；checkbox `选择 {{name}}`；按钮 `名称`/`创建时间`/`搜索`/`新建`/`删除所选`/`下一页`/`保存`/`删除`；`getByLabelText("名称"/"价格"/"数量"/"搜索")`。**用例 6（L142-165）原来点行内"编辑"按钮，Task 35 改为"点行→抽屉→编辑"，是唯一要改的旧用例。**
- **routes.test.tsx（4 条）**：`role="banner"` 里有 `切换侧栏` 按钮；`heading level 1` 文案 = 当前页 nav 文案；四个 `link`。TitleBar 必须保留 `<header>`（banner）+ `<h1>` + SidebarTrigger。
- **theme.test.tsx（3 条）**：ThemeToggle 的 `menuitemradio` 语义与 `aria-label="主题"` 不动（本计划不换 ThemeToggle 形态）。
- **locales.test.ts（6 条）**：新键必须两语言同步、**顶层扁平字符串**（嵌套对象会挂 L48 那条）、新 namespace 必须挂进 i18n（本计划不加 ns，只往 common/chat/demo 加键）。

### 0.3 生成物与依赖事实

- shadcn `base-nova` 的 `command` 组件存在（`npx shadcn@4.23.0 view command` 实测），依赖 `cmdk` + `cn`，registryDependencies 为 `dialog`（已有）+ `input-group`（要装）。生成物 import 写的是 `@/registry/base-nova/ui/dialog` 与 `@/app/(create)/components/icon-placeholder`——CLI 会按 components.json aliases 重写前者，**后者要手修**（Task 32 Step 2 给修法）。
- `src/components/ui/**` 与 `bindings/**` 被 eslint ignore（`eslint.config.mjs`），生成物里的未用 import 不红 lint；tsconfig `noUnusedLocals=false` 同理。
- jsdom 30 **没有 ResizeObserver**（`node_modules/jsdom/lib/jsdom/living/interfaces.js` grep 无命中），cmdk 内部用它 → Task 32 先在 `setup.ts` 补桩。`@wailsio/runtime` 的 appregion.js 自带 `typeof ResizeObserver === "undefined"` 守卫，不受影响。
- `cn` 工具：生成物用 `import { cn } from "cn"`（包），手写组件用 `@/lib/utils`——两者都有，新写的手写组件统一 `@/lib/utils`。
- 绑定是 gitignore 的生成物：跑 typecheck/test 前 `frontend/bindings/` 必须已存在（fresh clone 先 `wails3 generate bindings -ts -d frontend/bindings`）。本计划不改 Go service 签名，**不需要重新生成绑定**。
- Go 模块缓存在 `D:\programLanguage\gomodcache`（`go env GOMODCACHE` 实测），`~/go/pkg/mod` 不可访问。
- 本机 `GOSUMDB=sum.golang.google.cn` 连不上；本计划不 go get 新依赖，不触发这个问题。
- npm 装新依赖：`cd frontend && npm install cmdk @fontsource-variable/fraunces`。engines 警告（EBADENGINE）是已知噪音，不阻断。

### 0.4 文件结构（创建/修改清单）

| 文件 | 责任 | 任务 |
| --- | --- | --- |
| `frontend/src/styles/globals.css` | 双人格 token + `.dark` 特效层（唯一主题差异承载点） | 31 |
| `frontend/src/lib/ui-store.tsx` | UI 全局状态：paletteOpen / chatCollapsed / dbDetailId / chatCreateRequest | 33 |
| `frontend/src/components/CommandPalette.tsx` | 命令面板（routes 表 + 4 动作） | 34 |
| `frontend/src/components/layout/TitleBar.tsx` | 自定义标题栏（吸收 Header，原生非客户区） | 36 |
| `frontend/src/components/layout/Header.tsx` | **删除** | 36 |
| `frontend/src/components/layout/AppShell.tsx` | 挂 UIProvider/TitleBar/CommandPalette/Ctrl+K/侧栏 ⌘K 入口 | 36 |
| `frontend/src/components/layout/NavList.tsx` | 不动（token 自动换呈现） | — |
| `frontend/src/features/chat/SessionList.tsx` | 可折叠抽屉（DOM 常驻） | 37 |
| `frontend/src/features/chat/MessageList.tsx` | 气泡/芯片/光标重画 | 37 |
| `frontend/src/features/chat/ChatPage.tsx` | 抽屉列宽 + 浮动输入卡片 + chatCreateRequest 消费 | 37 |
| `frontend/src/features/database/ItemDetailSheet.tsx` | 行详情抽屉（新文件） | 35 |
| `frontend/src/features/database/DatabasePage.tsx` | 工具栏卡片 + 行点击开抽屉 + 删行内操作列 | 35 |
| `frontend/src/features/dashboard/DashboardPage.tsx` | 指标卡图标/反色卡/复制按钮 | 38 |
| `frontend/src/features/settings/SettingsPage.tsx` | 限宽居中 | 38 |
| `frontend/src/i18n/locales/{zh-CN,en-US}/{common,chat,demo}.json` | 新键（两语言同步） | 32/35/37/38 |
| `frontend/src/test/setup.ts` | ResizeObserver 桩 | 32 |
| `frontend/src/test/{ui-store,command-palette,titlebar,chat,database,dashboard}.test.*` | 新增/修改测试 | 各任务 |
| `main.go` | `Frameless: true` | 36 |
| `README.md` | 改名清单第 4 项 + 已知限制 + 新依赖说明 | 39 |
| `docs/superpowers/specs/2026-11-07-ui-redesign-design.md` | 勘误注记 | 30 |

---

## Task 30: spec 勘误注记

**Files:**
- Modify: `docs/superpowers/specs/2026-11-07-ui-redesign-design.md`

- [x] **Step 1: 在 spec §2.1 末尾（"README 连带"那条之后）追加勘误注记**

```markdown
> **勘误（2026-11-07，计划三 §0.1 E1/E2 实测）**：拖拽与窗口按钮的实际机制是 `--wails-non-client-region: caption/minimize/maximize/close`（runtime appregion.js 自动扫描 + Windows 原生命中测试，maximize 区域带 Snap Layouts），不是 `app-region: drag`；因此不需要 JS 窗口调用，api.ts 不加窗口转发函数。
```

- [x] **Step 2: 在 spec §3.1 末尾追加勘误注记**

```markdown
> **勘误（2026-11-07，计划三 §0.1 E3 实测）**：聊天会话抽屉不用 Sheet（base-ui 关闭即卸载，击穿 chat.test 的 DOM 常驻断言），改 CSS grid 列宽收缩 + hidden 属性，DOM 始终挂载。数据库详情抽屉仍用 Sheet。
```

- [x] **Step 3: Commit**

```bash
git add docs/superpowers/specs/2026-11-07-ui-redesign-design.md
git commit -m "docs: spec 勘误注记（原生非客户区机制、聊天抽屉不用 Sheet）"
```

---

## Task 31: 双人格 token 地基

**Files:**
- Modify: `frontend/src/styles/globals.css`（整体重写）
- Modify: `frontend/package.json`（新增 `@fontsource-variable/fraunces`）

- [x] **Step 1: 安装字体依赖**

Run: `cd frontend && npm install @fontsource-variable/fraunces`
Expected: package.json dependencies 出现 `"@fontsource-variable/fraunces"`；EBADENGINE 警告是已知噪音（§0.3）。

- [x] **Step 2: 整体重写 globals.css**

```css
@import "tailwindcss";
@import "tw-animate-css";
@import "shadcn/tailwind.css";
@import "@fontsource-variable/geist";
@import "@fontsource-variable/fraunces";

@custom-variant dark (&:is(.dark *));

@theme inline {
    --font-heading: var(--font-heading-family);
    --font-sans: 'Geist Variable', sans-serif;
    --color-sidebar-ring: var(--sidebar-ring);
    --color-sidebar-border: var(--sidebar-border);
    --color-sidebar-accent-foreground: var(--sidebar-accent-foreground);
    --color-sidebar-accent: var(--sidebar-accent);
    --color-sidebar-primary-foreground: var(--sidebar-primary-foreground);
    --color-sidebar-primary: var(--sidebar-primary);
    --color-sidebar-foreground: var(--sidebar-foreground);
    --color-sidebar: var(--sidebar);
    --color-chart-5: var(--chart-5);
    --color-chart-4: var(--chart-4);
    --color-chart-3: var(--chart-3);
    --color-chart-2: var(--chart-2);
    --color-chart-1: var(--chart-1);
    --color-ring: var(--ring);
    --color-input: var(--input);
    --color-border: var(--border);
    --color-destructive: var(--destructive);
    --color-accent-foreground: var(--accent-foreground);
    --color-accent: var(--accent);
    --color-accent-warm: var(--accent-warm);
    --color-muted-foreground: var(--muted-foreground);
    --color-muted: var(--muted);
    --color-secondary-foreground: var(--secondary-foreground);
    --color-secondary: var(--secondary);
    --color-primary-foreground: var(--primary-foreground);
    --color-primary: var(--primary);
    --color-popover-foreground: var(--popover-foreground);
    --color-popover: var(--popover);
    --color-card-foreground: var(--card-foreground);
    --color-card: var(--card);
    --color-foreground: var(--foreground);
    --color-background: var(--background);
    --radius-sm: calc(var(--radius) * 0.6);
    --radius-md: calc(var(--radius) * 0.8);
    --radius-lg: var(--radius);
    --radius-xl: calc(var(--radius) * 1.4);
    --radius-2xl: calc(var(--radius) * 1.8);
    --radius-3xl: calc(var(--radius) * 2.2);
    --radius-4xl: calc(var(--radius) * 2.6);
}

:root {
    /* §0.9 E27：@custom-variant dark 只驱动 Tailwind 的 dark: 工具类，
       不管 UA 默认样式。缺这一行的话深色下滚动条、表单控件、select 弹层还是浅色底。 */
    color-scheme: light;
    /* 浅色人格：暖调。衬线标题只在浅色生效（--font-heading-family 随主题换）。 */
    --font-heading-family: 'Fraunces Variable', Georgia, serif;
    --background: oklch(0.977 0.008 85);
    --foreground: oklch(0.27 0.03 60);
    --card: oklch(0.995 0.003 85);
    --card-foreground: oklch(0.27 0.03 60);
    --popover: oklch(0.995 0.003 85);
    --popover-foreground: oklch(0.27 0.03 60);
    --primary: oklch(0.55 0.19 45);
    --primary-foreground: oklch(0.985 0.005 85);
    --secondary: oklch(0.94 0.02 85);
    --secondary-foreground: oklch(0.35 0.04 60);
    --muted: oklch(0.94 0.02 85);
    --muted-foreground: oklch(0.55 0.04 70);
    --accent: oklch(0.94 0.025 80);
    --accent-foreground: oklch(0.35 0.04 60);
    --accent-warm: oklch(0.27 0.03 60);
    --destructive: oklch(0.577 0.245 27.325);
    --border: oklch(0.89 0.03 85);
    --input: oklch(0.89 0.03 85);
    --ring: oklch(0.55 0.19 45);
    --chart-1: oklch(0.55 0.19 45);
    --chart-2: oklch(0.65 0.12 160);
    --chart-3: oklch(0.6 0.1 250);
    --chart-4: oklch(0.7 0.1 85);
    --chart-5: oklch(0.45 0.08 300);
    --radius: 0.75rem;
    --sidebar: oklch(0.955 0.015 85);
    --sidebar-foreground: oklch(0.27 0.03 60);
    --sidebar-primary: oklch(0.55 0.19 45);
    --sidebar-primary-foreground: oklch(0.985 0.005 85);
    --sidebar-accent: oklch(0.92 0.03 80);
    --sidebar-accent-foreground: oklch(0.35 0.04 60);
    --sidebar-border: oklch(0.89 0.03 85);
    --sidebar-ring: oklch(0.55 0.19 45);
}

.dark {
    color-scheme: dark;
    /* 深色人格：霓虹玻璃。标题回无衬线。 */
    --font-heading-family: 'Geist Variable', sans-serif;
    --background: oklch(0.16 0.015 260);
    --foreground: oklch(0.93 0.01 250);
    --card: oklch(0.21 0.02 260);
    --card-foreground: oklch(0.93 0.01 250);
    --popover: oklch(0.21 0.02 260);
    --popover-foreground: oklch(0.93 0.01 250);
    --primary: oklch(0.8 0.13 210);
    --primary-foreground: oklch(0.16 0.02 260);
    --secondary: oklch(0.26 0.02 260);
    --secondary-foreground: oklch(0.93 0.01 250);
    --muted: oklch(0.26 0.02 260);
    --muted-foreground: oklch(0.68 0.02 250);
    --accent: oklch(0.28 0.03 260);
    --accent-foreground: oklch(0.93 0.01 250);
    --accent-warm: oklch(0.75 0.12 300);
    --destructive: oklch(0.704 0.191 22.216);
    --border: oklch(1 0 0 / 10%);
    --input: oklch(1 0 0 / 15%);
    --ring: oklch(0.8 0.13 210);
    --chart-1: oklch(0.8 0.13 210);
    --chart-2: oklch(0.75 0.12 300);
    --chart-3: oklch(0.7 0.12 160);
    --chart-4: oklch(0.75 0.1 85);
    --chart-5: oklch(0.65 0.1 250);
    --radius: 0.625rem;
    --sidebar: oklch(0.19 0.02 260);
    --sidebar-foreground: oklch(0.93 0.01 250);
    --sidebar-primary: oklch(0.8 0.13 210);
    --sidebar-primary-foreground: oklch(0.16 0.02 260);
    --sidebar-accent: oklch(0.26 0.02 260);
    --sidebar-accent-foreground: oklch(0.93 0.01 250);
    --sidebar-border: oklch(1 0 0 / 10%);
    --sidebar-ring: oklch(0.8 0.13 210);
    /* 特效层原料：玻璃底/描边/发光/渐变。只在本文件消费，不进组件 className。 */
    --glass-bg: linear-gradient(160deg, oklch(1 0 0 / 6%), oklch(1 0 0 / 2%));
    --glass-border: oklch(1 0 0 / 12%);
    --glow: 0 0 12px oklch(0.8 0.13 210 / 15%);
    --gradient-primary: linear-gradient(90deg, oklch(0.8 0.13 210), oklch(0.75 0.12 300));
}

@layer base {
  * {
    @apply border-border outline-ring/50;
  }
  body {
    @apply bg-background text-foreground;
  }
  html {
    @apply font-sans;
  }
  h1, h2, h3 {
    font-family: var(--font-heading-family);
  }
}

/* 深色特效层：只给三类大面积元素上玻璃（card/sidebar/titlebar），
   气泡/芯片/按钮不上 blur（WebView2 性能对策，spec §4.3）。
   真机卡顿降级：把 blur 行删掉即回半透明实色，组件零改动。 */
@layer components {
  .dark [data-slot="card"] {
    background-image: var(--glass-bg);
    backdrop-filter: blur(12px);
    border-color: var(--glass-border);
    box-shadow: inset 0 1px 0 oklch(1 0 0 / 8%);
  }
  .dark [data-slot="sidebar-inner"] {
    background-image: var(--glass-bg);
    backdrop-filter: blur(12px);
  }
  .dark [data-slot="titlebar"] {
    background-image: var(--glass-bg);
    backdrop-filter: blur(12px);
    border-color: var(--glass-border);
  }
  .dark [data-slot="sidebar-menu-button"][data-active="true"] {
    background-image: var(--gradient-primary);
    color: var(--sidebar-primary-foreground);
  }
}
```

- [x] **Step 3: 验证现有测试与构建不受 token 层影响**

Run: `cd frontend && npm run typecheck && npm run test && npm run lint`
Expected: 59 条全绿（token 层不动组件逻辑）；lint 绿。

- [x] **Step 4: Commit**

```bash
git add frontend/src/styles/globals.css frontend/package.json frontend/package-lock.json
git commit -m "feat(ui): 双人格 token 地基（浅色暖调/深色霓虹玻璃 + .dark 特效层 + Fraunces）"
```

---

## Task 32: 命令面板组件（cmdk + shadcn command）

**Files:**
- Create: `frontend/src/components/ui/command.tsx`（生成）
- Create: `frontend/src/components/ui/input-group.tsx`（生成）
- Modify: `frontend/src/test/setup.ts`
- Modify: `frontend/src/i18n/locales/zh-CN/common.json`、`frontend/src/i18n/locales/en-US/common.json`
- Test: `frontend/src/test/command-palette.test.tsx`（本任务只测生成物冒烟，CommandPalette 本体在 Task 34）

- [x] **Step 1: 生成 command 组件**

Run: `cd frontend && npx --yes shadcn@4.23.0 add command input-group`
Expected: 生成 `src/components/ui/command.tsx` 与 `src/components/ui/input-group.tsx`；package.json 出现 `cmdk`。dialog 已存在会被跳过或覆盖（覆盖也无妨，生成物同源）。

- [x] **Step 2: 手修生成物的 registry 残留 import**

打开 `src/components/ui/command.tsx`：
1. 凡 `@/registry/base-nova/ui/dialog` → `@/components/ui/dialog`；`@/registry/base-nova/ui/input-group` → `@/components/ui/input-group`（CLI 通常已重写，grep 确认：`grep -n "registry/base-nova" src/components/ui/command.tsx src/components/ui/input-group.tsx`，无命中即跳过）。
2. `import { IconPlaceholder } from "@/app/(create)/components/icon-placeholder"` → 删除该行；两处 `<IconPlaceholder lucide="SearchIcon" ... className="size-4 shrink-0 opacity-50" />` → `<SearchIcon className="size-4 shrink-0 opacity-50" />`；`<IconPlaceholder lucide="CheckIcon" ... />`（CommandItem 里那个）→ `<CheckIcon className="ml-auto opacity-0 group-has-data-[slot=command-shortcut]/command-item:hidden group-data-[checked=true]/command-item:opacity-100" />`；文件顶部加 `import { CheckIcon, SearchIcon } from "lucide-react";`。
3. `import { cn } from "cn"` 保留（生成物惯例，§0.3）。

Run: `grep -n "IconPlaceholder\|registry/base-nova\|@/app/" src/components/ui/command.tsx src/components/ui/input-group.tsx`
Expected: 无命中。

- [x] **Step 3: setup.ts 补 ResizeObserver 桩**

在 `frontend/src/test/setup.ts` 的 matchMedia 桩之后、`afterEach(cleanup)` 之前加：

```ts
// jsdom 30 没有 ResizeObserver（interfaces.js 无导出），cmdk 内部用它做滚动定位。
// 桩只需要满足构造与被调用；appregion.js 自带 undefined 守卫，不受这个桩影响。
if (!window.ResizeObserver) {
  window.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
}
```

- [x] **Step 4: 加命令面板 i18n 键（两语言同步，顶层扁平）**

`frontend/src/i18n/locales/zh-CN/common.json` 追加键（保留原有 16 键）：

```json
{
  "palettePlaceholder": "搜索命令或页面…",
  "palettePages": "页面",
  "paletteActions": "动作",
  "paletteNewSession": "新建会话",
  "paletteToggleTheme": "切换主题",
  "paletteToggleLang": "切换语言",
  "paletteEmpty": "没有匹配的命令",
  "paletteHint": "↑↓ 选择 · Enter 执行 · Esc 关闭",
  "paletteOpen": "命令面板",
  "windowMinimize": "最小化",
  "windowMaximize": "最大化",
  "windowClose": "关闭"
}
```

`frontend/src/i18n/locales/en-US/common.json` 追加同形键：

```json
{
  "palettePlaceholder": "Search commands or pages…",
  "palettePages": "Pages",
  "paletteActions": "Actions",
  "paletteNewSession": "New session",
  "paletteToggleTheme": "Toggle theme",
  "paletteToggleLang": "Switch language",
  "paletteEmpty": "No matching commands",
  "paletteHint": "↑↓ select · Enter run · Esc close",
  "paletteOpen": "Command palette",
  "windowMinimize": "Minimize",
  "windowMaximize": "Maximize",
  "windowClose": "Close"
}
```

注意：这是追加，不是整文件替换——原键一个不动（locales.test 的 parity 门）。

- [x] **Step 5: 写生成物冒烟测试**

Create `frontend/src/test/command-palette.test.tsx`：

```tsx
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import "@/i18n";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";

describe("command 生成物冒烟", () => {
  it("cmdk 在 jsdom 里渲染不炸（ResizeObserver 桩就位）", () => {
    render(
      <Command>
        <CommandInput placeholder="搜索" />
        <CommandList>
          <CommandEmpty>空</CommandEmpty>
          <CommandGroup heading="组">
            <CommandItem>条目甲</CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>,
    );
    expect(screen.getByText("条目甲")).toBeInTheDocument();
    expect(screen.getByPlaceholderText("搜索")).toBeInTheDocument();
  });
});
```

- [x] **Step 6: 跑测试验证**

Run: `cd frontend && npm run test -- command-palette && npm run typecheck && npm run lint`
Expected: 新用例 PASS；typecheck/lint 绿（ui/ 被 eslint ignore，手修后的残留 import 由 typecheck 抓）。

- [x] **Step 7: Commit**

```bash
git add frontend/src/components/ui/command.tsx frontend/src/components/ui/input-group.tsx frontend/src/test/setup.ts frontend/src/test/command-palette.test.tsx frontend/src/i18n/locales/zh-CN/common.json frontend/src/i18n/locales/en-US/common.json frontend/package.json frontend/package-lock.json
git commit -m "feat(ui): shadcn command 生成物 + cmdk + ResizeObserver 桩 + 面板/窗口 i18n 键"
```

---

## Task 33: UI store（Context + useReducer）

**Files:**
- Create: `frontend/src/lib/ui-store.tsx`
- Test: `frontend/src/test/ui-store.test.tsx`

- [x] **Step 1: 写失败测试**

Create `frontend/src/test/ui-store.test.tsx`：

```tsx
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { UIProvider, useUI } from "@/lib/ui-store";

function Probe() {
  const { state, dispatch } = useUI();
  return (
    <div>
      <span data-testid="palette">{String(state.paletteOpen)}</span>
      <span data-testid="collapsed">{String(state.chatCollapsed)}</span>
      <span data-testid="detail">{state.dbDetailId ?? "none"}</span>
      <span data-testid="create">{state.chatCreateRequest}</span>
      <button onClick={() => dispatch({ type: "palette/toggle" })}>toggle</button>
      <button onClick={() => dispatch({ type: "chat/toggle-collapse" })}>collapse</button>
      <button onClick={() => dispatch({ type: "db/open-detail", id: 7 })}>detail</button>
      <button onClick={() => dispatch({ type: "db/close-detail" })}>close</button>
      <button onClick={() => dispatch({ type: "chat/request-create" })}>create</button>
    </div>
  );
}

describe("ui-store", () => {
  it("初始态：面板关、抽屉展开、无详情、无新建请求", () => {
    render(<UIProvider><Probe /></UIProvider>);
    expect(screen.getByTestId("palette")).toHaveTextContent("false");
    expect(screen.getByTestId("collapsed")).toHaveTextContent("false");
    expect(screen.getByTestId("detail")).toHaveTextContent("none");
    expect(screen.getByTestId("create")).toHaveTextContent("0");
  });

  it("palette/toggle 翻转开关", async () => {
    const user = userEvent.setup();
    render(<UIProvider><Probe /></UIProvider>);
    await user.click(screen.getByText("toggle"));
    expect(screen.getByTestId("palette")).toHaveTextContent("true");
    await user.click(screen.getByText("toggle"));
    expect(screen.getByTestId("palette")).toHaveTextContent("false");
  });

  it("chat/toggle-collapse 翻转折叠态", async () => {
    const user = userEvent.setup();
    render(<UIProvider><Probe /></UIProvider>);
    await user.click(screen.getByText("collapse"));
    expect(screen.getByTestId("collapsed")).toHaveTextContent("true");
  });

  it("db 详情开/关", async () => {
    const user = userEvent.setup();
    render(<UIProvider><Probe /></UIProvider>);
    await user.click(screen.getByText("detail"));
    expect(screen.getByTestId("detail")).toHaveTextContent("7");
    await user.click(screen.getByText("close"));
    expect(screen.getByTestId("detail")).toHaveTextContent("none");
  });

  it("chat/request-create 是递增计数器（同值两次也要触发消费方）", async () => {
    const user = userEvent.setup();
    render(<UIProvider><Probe /></UIProvider>);
    await user.click(screen.getByText("create"));
    await user.click(screen.getByText("create"));
    expect(screen.getByTestId("create")).toHaveTextContent("2");
  });

  it("Provider 之外调 useUI 当场抛（不留静默 undefined）", () => {
    expect(() => render(<Probe />)).toThrow("useUI must be used within UIProvider");
  });
});
```

- [x] **Step 2: 跑测试验证失败**

Run: `cd frontend && npm run test -- ui-store`
Expected: FAIL，模块 `@/lib/ui-store` 不存在。

- [x] **Step 3: 实现 ui-store**

Create `frontend/src/lib/ui-store.tsx`：

```tsx
import { createContext, useContext, useReducer, type Dispatch, type ReactNode } from "react";

// 只管 UI 全局状态的四件事（spec §3.5）：命令面板开关、聊天抽屉折叠、
// 数据库详情选中行、新建会话请求。主题走 next-themes、语言走 i18next，不搬家；
// 各页业务 state（sessions/messages/query/draft）留在页内。
export type UIState = {
  paletteOpen: boolean;
  chatCollapsed: boolean;
  dbDetailId: number | null;
  // 计数器而不是布尔：面板连点两次"新建会话"也要各触发一次，布尔翻转会把第二次吞掉。
  chatCreateRequest: number;
};

export type UIAction =
  | { type: "palette/toggle" }
  | { type: "palette/close" }
  | { type: "chat/toggle-collapse" }
  | { type: "chat/request-create" }
  | { type: "db/open-detail"; id: number }
  | { type: "db/close-detail" };

const initial: UIState = {
  paletteOpen: false,
  chatCollapsed: false,
  dbDetailId: null,
  chatCreateRequest: 0,
};

function reducer(state: UIState, action: UIAction): UIState {
  switch (action.type) {
    case "palette/toggle":
      return { ...state, paletteOpen: !state.paletteOpen };
    case "palette/close":
      return { ...state, paletteOpen: false };
    case "chat/toggle-collapse":
      return { ...state, chatCollapsed: !state.chatCollapsed };
    case "chat/request-create":
      return { ...state, chatCreateRequest: state.chatCreateRequest + 1 };
    case "db/open-detail":
      return { ...state, dbDetailId: action.id };
    case "db/close-detail":
      return { ...state, dbDetailId: null };
  }
}

const UIContext = createContext<{ state: UIState; dispatch: Dispatch<UIAction> } | null>(null);

export function UIProvider({ children }: { children: ReactNode }) {
  const [state, dispatch] = useReducer(reducer, initial);
  return <UIContext.Provider value={{ state, dispatch }}>{children}</UIContext.Provider>;
}

export function useUI() {
  const ctx = useContext(UIContext);
  if (!ctx) throw new Error("useUI must be used within UIProvider");
  return ctx;
}
```

- [x] **Step 4: 跑测试验证通过**

Run: `cd frontend && npm run test -- ui-store && npm run typecheck && npm run lint`
Expected: 6 条 PASS；typecheck/lint 绿。

- [x] **Step 5: Commit**

```bash
git add frontend/src/lib/ui-store.tsx frontend/src/test/ui-store.test.tsx
git commit -m "feat(ui): ui-store（面板开关/聊天折叠/数据库详情/新建请求计数器）"
```

---

## Task 34: CommandPalette 本体

**Files:**
- Create: `frontend/src/components/CommandPalette.tsx`
- Modify: `frontend/src/test/command-palette.test.tsx`（追加用例）

- [x] **Step 1: 写失败测试（追加到 command-palette.test.tsx）**

在文件顶部 import 区追加：

```tsx
import userEvent from "@testing-library/user-event";
import { ThemeProvider } from "next-themes";
import { MemoryRouter } from "react-router-dom";
import { vi } from "vitest";

import { CommandPalette } from "@/components/CommandPalette";
import { UIProvider, useUI } from "@/lib/ui-store";

const api = vi.hoisted(() => ({ setLanguage: vi.fn() }));
vi.mock("@/lib/api", () => api);
```

注意：原文件已有 `import { describe, expect, it } from "vitest"`，把 `vi` 合并进那行而不是重复 import。追加 describe：

```tsx
function OpenProbe() {
  const { state, dispatch } = useUI();
  return (
    <>
      <button onClick={() => dispatch({ type: "palette/toggle" })}>open</button>
      <span data-testid="create-request">{state.chatCreateRequest}</span>
      <CommandPalette />
    </>
  );
}

function renderPalette() {
  return render(
    <ThemeProvider attribute="class" defaultTheme="light" storageKey="ui-theme">
      <MemoryRouter>
        <UIProvider>
          <OpenProbe />
        </UIProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

describe("CommandPalette", () => {
  it("打开后列出四个页面与三个动作；Esc 关闭", async () => {
    const user = userEvent.setup();
    renderPalette();
    await user.click(screen.getByText("open"));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    for (const label of ["概览", "数据演示", "AI 聊天", "设置", "新建会话", "切换主题", "切换语言"]) {
      expect(screen.getByText(label)).toBeInTheDocument();
    }
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("新建会话：递增请求计数器并关闭面板（ChatPage 消费）", async () => {
    const user = userEvent.setup();
    renderPalette();
    await user.click(screen.getByText("open"));
    await user.click(await screen.findByText("新建会话"));
    expect(screen.getByTestId("create-request")).toHaveTextContent("1");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("搜索过滤：输入'数据'只剩数据演示", async () => {
    const user = userEvent.setup();
    renderPalette();
    await user.click(screen.getByText("open"));
    const input = await screen.findByPlaceholderText("搜索命令或页面…");
    await user.type(input, "数据");
    expect(screen.getByText("数据演示")).toBeInTheDocument();
    expect(screen.queryByText("AI 聊天")).toBeNull();
  });
});
```

- [x] **Step 2: 跑测试验证失败**

Run: `cd frontend && npm run test -- command-palette`
Expected: 新 describe FAIL（`@/components/CommandPalette` 不存在）；原冒烟用例仍 PASS。

- [x] **Step 3: 实现 CommandPalette**

Create `frontend/src/components/CommandPalette.tsx`：

```tsx
import { Languages, Moon, Plus } from "lucide-react";
import { useTheme } from "next-themes";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { toast } from "sonner";

import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { applyLanguage } from "@/i18n";
import { setLanguage } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { useUI } from "@/lib/ui-store";
import { routeViews } from "@/routes";

export function CommandPalette() {
  const { t, i18n } = useTranslation();
  const { theme, setTheme } = useTheme();
  const navigate = useNavigate();
  const { state, dispatch } = useUI();

  function close() {
    dispatch({ type: "palette/close" });
  }

  function cycleTheme() {
    const order = ["light", "dark", "system"];
    const index = order.indexOf(theme ?? "system");
    setTheme(order[(index + 1) % order.length]);
    close();
  }

  async function toggleLang() {
    const next = i18n.language === "zh-CN" ? "en-US" : "zh-CN";
    try {
      await setLanguage(next);
      await applyLanguage(next);
    } catch (err) {
      toast.error(errorMessage(err));
    }
    close();
  }

  return (
    <CommandDialog
      open={state.paletteOpen}
      onOpenChange={(open: boolean) => {
        if (!open) close();
      }}
      title={t("common:paletteOpen")}
      description={t("common:palettePlaceholder")}
    >
      <CommandInput placeholder={t("common:palettePlaceholder")} />
      <CommandList>
        <CommandEmpty>{t("common:paletteEmpty")}</CommandEmpty>
        <CommandGroup heading={t("common:palettePages")}>
          {routeViews.map((view) => (
            <CommandItem
              key={view.path}
              value={t(view.labelKey)}
              onSelect={() => {
                void navigate(view.path);
                close();
              }}
            >
              <view.icon />
              {t(view.labelKey)}
            </CommandItem>
          ))}
        </CommandGroup>
        <CommandGroup heading={t("common:paletteActions")}>
          <CommandItem
            value={t("common:paletteNewSession")}
            onSelect={() => {
              dispatch({ type: "chat/request-create" });
              void navigate("/chat");
              close();
            }}
          >
            <Plus />
            {t("common:paletteNewSession")}
          </CommandItem>
          <CommandItem value={t("common:paletteToggleTheme")} onSelect={cycleTheme}>
            <Moon />
            {t("common:paletteToggleTheme")}
          </CommandItem>
          <CommandItem value={t("common:paletteToggleLang")} onSelect={() => void toggleLang()}>
            <Languages />
            {t("common:paletteToggleLang")}
          </CommandItem>
        </CommandGroup>
      </CommandList>
      <p className="border-t px-3 py-2 text-xs text-muted-foreground">{t("common:paletteHint")}</p>
    </CommandDialog>
  );
}
```

- [x] **Step 4: 跑测试验证通过**

Run: `cd frontend && npm run test -- command-palette && npm run typecheck && npm run lint`
Expected: 4 条 PASS（1 冒烟 + 3 新）；typecheck/lint 绿。若 Esc 用例失败，检查 CommandDialog 生成物的 Dialog 是否把 onOpenChange 透传（base-ui Dialog 的 Esc 由 Primitive 处理，应自动触发 onOpenChange(false)）。

- [x] **Step 5: Commit**

```bash
git add frontend/src/components/CommandPalette.tsx frontend/src/test/command-palette.test.tsx
git commit -m "feat(ui): CommandPalette（routes 单一来源 + 新建会话/切主题/切语言）"
```

---

## Task 35: 数据库详情抽屉 + 工具栏卡片化

**Files:**
- Create: `frontend/src/features/database/ItemDetailSheet.tsx`
- Modify: `frontend/src/features/database/DatabasePage.tsx`
- Modify: `frontend/src/i18n/locales/zh-CN/demo.json`、`frontend/src/i18n/locales/en-US/demo.json`
- Modify: `frontend/src/test/database.test.tsx`（用例 6 改路径 + 新增 1 条）

- [x] **Step 1: 加 i18n 键（两语言同步追加）**

zh-CN/demo.json 追加：`"detailTitle": "条目详情"`, `"colUpdatedAt": "更新时间"`
en-US/demo.json 追加：`"detailTitle": "Item details"`, `"colUpdatedAt": "Updated"`
（其余键复用：colId/colName/colPrice/colQuantity/colCreatedAt/edit/delete。）

- [x] **Step 2: 改 database.test.tsx 的用例 6 并新增行点击用例**

把用例 6（L142-165）的开头三行：

```tsx
    const row = screen.getByRole("row", { name: "item-07" });
    await user.click(within(row).getByRole("button", { name: "编辑" }));
    await waitFor(() => expect(api.getDemo).toHaveBeenCalledWith(7));
```

替换为：

```tsx
    // 行内编辑按钮已移进详情抽屉：先点行开抽屉，再点抽屉里的编辑。
    await user.click(screen.getByRole("row", { name: "item-07" }));
    const sheet = await screen.findByRole("dialog");
    await user.click(within(sheet).getByRole("button", { name: "编辑" }));
    await waitFor(() => expect(api.getDemo).toHaveBeenCalledWith(7));
```

注意：点编辑后抽屉关闭（实现里先 close 再 openEdit），所以后续 `const dialog = await screen.findByRole("dialog")` 拿到的唯一 dialog 就是 ItemDialog，原断言不动。

在 describe 末尾追加新用例：

```tsx
  it("点行开详情抽屉：展示全部字段；勾选框不触发抽屉", async () => {
    const user = userEvent.setup();
    renderPage();
    await rowsReady();

    // 勾选框点击 stopPropagation：勾上了但抽屉不开。
    await user.click(screen.getByRole("checkbox", { name: "选择 item-07" }));
    expect(screen.queryByRole("dialog")).toBeNull();

    await user.click(screen.getByText("item-07"));
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByText("条目详情")).toBeInTheDocument();
    expect(within(sheet).getByText("item-07")).toBeInTheDocument();
    expect(within(sheet).getByRole("button", { name: "删除" })).toBeInTheDocument();
  });
```

renderPage 要包 UIProvider（抽屉状态在 store 里）：把 `renderPage` 改为：

```tsx
function renderPage() {
  return render(
    <UIProvider>
      <DatabasePage />
      <Toaster position="top-center" />
    </UIProvider>,
  );
}
```

顶部加 `import { UIProvider } from "@/lib/ui-store";`。

- [x] **Step 3: 跑测试验证失败**

Run: `cd frontend && npm run test -- database`
Expected: 用例 6 与新用例 FAIL（行点击无反应/无抽屉）；其余 7 条仍 PASS。

- [x] **Step 4: 实现 ItemDetailSheet**

Create `frontend/src/features/database/ItemDetailSheet.tsx`：

```tsx
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import type { DemoItem } from "@/lib/api";
import { formatCount, formatDateTime, formatMoney } from "@/lib/format";

export function ItemDetailSheet({
  item,
  onClose,
  onEdit,
  onDelete,
}: {
  item: DemoItem | null;
  onClose: () => void;
  onEdit: (id: number) => void;
  onDelete: (id: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <Sheet
      open={item !== null}
      onOpenChange={(open: boolean) => {
        if (!open) onClose();
      }}
    >
      <SheetContent side="right">
        <SheetHeader>
          <SheetTitle>{t("demo:detailTitle")}</SheetTitle>
          <SheetDescription>{item?.name ?? ""}</SheetDescription>
        </SheetHeader>
        {item ? (
          <dl className="flex flex-col gap-3 px-4 text-sm">
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colId")}</dt>
              <dd className="tabular-nums">{formatCount(item.id)}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colName")}</dt>
              <dd className="text-right">{item.name}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colPrice")}</dt>
              <dd className="tabular-nums">{formatMoney(item.price)}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colQuantity")}</dt>
              <dd className="tabular-nums">{formatCount(item.quantity)}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colCreatedAt")}</dt>
              <dd>{formatDateTime(item.createdAt)}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colUpdatedAt")}</dt>
              <dd>{formatDateTime(item.updatedAt)}</dd>
            </div>
          </dl>
        ) : null}
        <SheetFooter>
          <Button onClick={() => item && onEdit(item.id)}>{t("demo:edit")}</Button>
          <Button variant="destructive" onClick={() => item && onDelete(item.id)}>
            {t("demo:delete")}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}
```

- [x] **Step 5: 改 DatabasePage**

5a. import 区加：

```tsx
import { Card, CardContent } from "@/components/ui/card";
import { ItemDetailSheet } from "@/features/database/ItemDetailSheet";
import { useUI } from "@/lib/ui-store";
```

5b. 组件体顶部（`const { t } = useTranslation();` 之后）加：

```tsx
  const { state, dispatch } = useUI();
  const detailItem = rows?.items.find((item) => item.id === state.dbDetailId) ?? null;
```

5c. 工具栏：把 `<div className="flex flex-wrap items-end gap-3">…</div>`（搜索 form + 按钮组那整块）外面包一层 Card：

```tsx
      <Card>
        <CardContent className="flex flex-wrap items-end gap-3">
          {/* 原 form 与按钮组原样搬进来，一行不改 */}
        </CardContent>
      </Card>
```

5d. 表格行：`<TableRow key={item.id} aria-label={item.name}>` 改为：

```tsx
              <TableRow
                key={item.id}
                aria-label={item.name}
                className="cursor-pointer"
                onClick={() => dispatch({ type: "db/open-detail", id: item.id })}
              >
```

勾选框 TableCell 加 stopPropagation（勾行不开抽屉）：

```tsx
                <TableCell onClick={(event) => event.stopPropagation()}>
```

5e. 删除操作列：表头里 `<TableHead>{t("demo:colActions")}</TableHead>` 整行删；表体里那个含编辑/删除按钮的 `<TableCell>…</TableCell>` 整块删。（`demo:colActions` 键留在 locale 里不删——locales.test 只查 parity 不查使用，删键反而要两语言同步动，不值当。）

5f. 在 `<ItemDialog … />` 之前挂抽屉：

```tsx
      <ItemDetailSheet
        item={detailItem}
        onClose={() => dispatch({ type: "db/close-detail" })}
        onEdit={(id) => {
          // 先关抽屉再开编辑弹窗：两个 dialog 同时在场会让 findByRole("dialog") 歧义。
          dispatch({ type: "db/close-detail" });
          void openEdit(id);
        }}
        onDelete={(id) => {
          dispatch({ type: "db/close-detail" });
          setConfirmIds([id]);
        }}
      />
```

- [x] **Step 6: 跑测试验证通过**

Run: `cd frontend && npm run test -- database && npm run typecheck && npm run lint`
Expected: 10 条 PASS（9 旧含改用例 6 + 1 新）；typecheck/lint 绿。

- [x] **Step 7: Commit**

```bash
git add frontend/src/features/database/ItemDetailSheet.tsx frontend/src/features/database/DatabasePage.tsx frontend/src/test/database.test.tsx frontend/src/i18n/locales/zh-CN/demo.json frontend/src/i18n/locales/en-US/demo.json
git commit -m "feat(ui): 数据库行详情抽屉 + 工具栏卡片化（行内操作移入抽屉）"
```

---

## Task 36: Frameless 标题栏 + AppShell 组装

**Files:**
- Create: `frontend/src/components/layout/TitleBar.tsx`
- Delete: `frontend/src/components/layout/Header.tsx`
- Modify: `frontend/src/components/layout/AppShell.tsx`
- Modify: `main.go:81-92`
- Test: `frontend/src/test/titlebar.test.tsx`（新建）

- [x] **Step 1: 写失败测试**

Create `frontend/src/test/titlebar.test.tsx`：

```tsx
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ThemeProvider } from "next-themes";
import { RouterProvider } from "react-router-dom";

import "@/i18n";
import { TooltipProvider } from "@/components/ui/tooltip";
import { UIProvider } from "@/lib/ui-store";
import { createAppRouter } from "@/routes";

vi.mock("@/lib/api", () => ({
  getLanguage: vi.fn().mockResolvedValue("zh-CN"),
  getOverview: vi.fn().mockResolvedValue({ sessions: 0, messages: 0, itemCount: 0, itemValue: 0, dbDir: "" }),
  listDemo: vi.fn().mockResolvedValue({ items: [], total: 0 }),
  listSessions: vi.fn().mockResolvedValue([]),
  listMessages: vi.fn().mockResolvedValue([]),
  chatBusy: vi.fn().mockResolvedValue(false),
  getAIConfig: vi.fn().mockResolvedValue({ baseUrl: "", model: "", temperature: 0.7, contextWindow: 32 }),
  hasCredential: vi.fn().mockResolvedValue(false),
}));
vi.mock("@/lib/events", () => ({ subscribeAi: vi.fn(() => () => {}) }));

function renderApp() {
  window.location.hash = "#/";
  return render(
    <ThemeProvider attribute="class" defaultTheme="light" storageKey="ui-theme">
      <TooltipProvider>
        <UIProvider>
          <RouterProvider router={createAppRouter()} />
        </UIProvider>
      </TooltipProvider>
    </ThemeProvider>,
  );
}

describe("TitleBar 与外壳", () => {
  it("banner 里有侧栏开关、页面 h1、三个窗口按钮（原生非客户区样式）", () => {
    renderApp();
    const banner = screen.getByRole("banner");
    expect(within(banner).getByRole("button", { name: "切换侧栏" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: "概览" })).toBeInTheDocument();
    for (const name of ["最小化", "最大化", "关闭"]) {
      const button = within(banner).getByRole("button", { name });
      expect(button.style.getPropertyValue("--wails-non-client-region")).toBeTruthy();
    }
    expect(within(banner).getByTestId("drag-region").style.getPropertyValue("--wails-non-client-region")).toBe("caption");
  });

  it("Ctrl+K 打开命令面板，再按关闭", async () => {
    const user = userEvent.setup();
    renderApp();
    await user.keyboard("{Control>}k{/Control}");
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await user.keyboard("{Control>}k{/Control}");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("侧栏底部有命令面板入口，点击打开", async () => {
    const user = userEvent.setup();
    renderApp();
    await user.click(screen.getByRole("button", { name: "命令面板" }));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });
});
```

- [x] **Step 2: 跑测试验证失败**

Run: `cd frontend && npm run test -- titlebar`
Expected: FAIL（窗口按钮/拖拽区/Ctrl+K 都还不存在；第一条可能因 Header 还在而部分通过，后两条必失败）。

- [x] **Step 3: 实现 TitleBar**

Create `frontend/src/components/layout/TitleBar.tsx`：

```tsx
import { Minus, Square, X } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router-dom";
import type { CSSProperties } from "react";

import { LangSwitch } from "@/components/LangSwitch";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Separator } from "@/components/ui/separator";
import { SidebarTrigger } from "@/components/ui/sidebar";
import { activeView } from "@/routes";

// 原生非客户区（计划三 §0.1 E1/E2）：runtime appregion.js 扫描这些内联样式并向 Go 报告，
// Windows 翻成 HTCAPTION/HTMINBUTTON/HTMAXBUTTON/HTCLOSE 原生命中——拖拽、双击最大化、
// Win11 Snap Layouts 全是原生行为，不写 JS 窗口调用。内联而不是 CSS 类：jsdom 算不了
// 样式表里的自定义属性，测试要读 style.getPropertyValue。
const region = (kind: "caption" | "minimize" | "maximize" | "close"): CSSProperties =>
  ({ "--wails-non-client-region": kind }) as CSSProperties;

export function TitleBar() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const view = activeView(pathname);

  return (
    <header
      data-slot="titlebar"
      className="flex h-9 shrink-0 items-center gap-2 border-b bg-sidebar pl-2 text-sm"
    >
      <SidebarTrigger aria-label={t("common:toggleSidebar")} />
      <Separator className="mr-1 h-4" orientation="vertical" />
      <span className="font-semibold">{t("common:appTitle")}</span>
      <span className="text-muted-foreground">/</span>
      <h1 className="truncate text-sm font-medium">{view ? t(view.labelKey) : t("common:appTitle")}</h1>
      <div data-testid="drag-region" className="h-full min-w-8 flex-1" style={region("caption")} />
      <div className="flex items-center gap-1 pr-1">
        <LangSwitch />
        <ThemeToggle />
      </div>
      <div className="flex h-full">
        <button
          type="button"
          aria-label={t("common:windowMinimize")}
          className="flex w-11 items-center justify-center hover:bg-accent"
          style={region("minimize")}
        >
          <Minus className="size-4" />
        </button>
        <button
          type="button"
          aria-label={t("common:windowMaximize")}
          className="flex w-11 items-center justify-center hover:bg-accent"
          style={region("maximize")}
        >
          <Square className="size-3.5" />
        </button>
        <button
          type="button"
          aria-label={t("common:windowClose")}
          className="flex w-11 items-center justify-center hover:bg-destructive hover:text-primary-foreground"
          style={region("close")}
        >
          <X className="size-4" />
        </button>
      </div>
    </header>
  );
}
```

- [x] **Step 4: 重写 AppShell（吸收 Header 职责 + 挂面板/快捷键/侧栏入口）**

Delete `frontend/src/components/layout/Header.tsx`（`git rm` 或直接删）。

整体重写 `frontend/src/components/layout/AppShell.tsx`：

```tsx
import { Command } from "lucide-react";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Outlet } from "react-router-dom";

import { CommandPalette } from "@/components/CommandPalette";
import { NavList } from "@/components/layout/NavList";
import { TitleBar } from "@/components/layout/TitleBar";
import { Button } from "@/components/ui/button";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarProvider,
  SidebarRail,
} from "@/components/ui/sidebar";
import { Toaster } from "@/components/ui/sonner";
import { UIProvider, useUI } from "@/lib/ui-store";

function Shell() {
  const { t } = useTranslation();
  const { dispatch } = useUI();

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        dispatch({ type: "palette/toggle" });
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [dispatch]);

  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader className="border-b">
          <div className="flex h-9 items-center px-2 text-sm font-semibold group-data-[collapsible=icon]:hidden">
            {t("common:appTitle")}
          </div>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupContent>
              <nav aria-label={t("common:navigation")}>
                <NavList />
              </SidebarGroupContent>
            </SidebarGroup>
        </SidebarContent>
        <SidebarFooter>
          <Button
            variant="outline"
            size="sm"
            aria-label={t("common:paletteOpen")}
            onClick={() => dispatch({ type: "palette/toggle" })}
          >
            <Command />
            <span className="group-data-[collapsible=icon]:hidden">⌘K</span>
          </Button>
        </SidebarFooter>
        {/* 可访问名在生成物里硬编码成英文，只能靠 props 覆盖：直接改 ui/ 下次 shadcn 生成就没了。 */}
        <SidebarRail aria-label={t("common:toggleSidebar")} title={t("common:toggleSidebar")} />
      </Sidebar>
      <SidebarInset>
        <TitleBar />
        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          <Outlet />
        </div>
        {/* Toaster 放在壳里：失败提示全走 toast，ui/sonner.tsx 需要 ThemeProvider（main.tsx 已挂）。 */}
        <Toaster position="top-center" />
        <CommandPalette />
      </SidebarInset>
    </SidebarProvider>
  );
}

export function AppShell() {
  return (
    <UIProvider>
      <Shell />
    </UIProvider>
  );
}
```

注意：UIProvider 挂在 AppShell 里（不是 main.tsx），这样 routes.test 的 renderApp 不用改——它渲染的就是 AppShell。Task 35 的 database.test 自己包 UIProvider 是因为它只渲染页面本体。

- [x] **Step 5: main.go 加 Frameless**

`main.go:81-92` 的 `WebviewWindowOptions` 里，`Title:` 行之后加一行：

```go
		Frameless: true,
```

Mac 段不动（spec §2.1：HiddenInset 保持）。`BackgroundColour` 不动（启动闪色归真机验收）。

- [x] **Step 6: 跑测试与 Go 构建验证**

Run: `cd frontend && npm run test && npm run typecheck && npm run lint`
Expected: 全绿——routes.test 4 条不用改（banner/h1/link 契约保住，§0.2）；titlebar 3 条 PASS；chat/database 等不受影响（它们不渲染 AppShell）。
Run: `cd .. && go build .`（仓库根）
Expected: 构建成功。

- [ ] **Step 7: 真机手测（本阶段末第一时间做，spec §4.1）**

Run: `wails3 task dev`（或 `task dev`），Windows 实机验证：
- 拖拽标题栏空白区移动窗口；双击最大化/还原
- 最大化按钮悬停出 Snap Layouts（Win11）；最小化/关闭生效
- 深色下窗口按钮对比度；主题切换无白闪
- Ctrl+K 面板开合、侧栏 ⌘K 入口

任何一条失败：记录现象，单独回退本任务（token 层不受影响），修复后重跑 Step 6/7。jsdom 测不了这些，这是 spec §4.2 的真机清单第一项。

- [x] **Step 8: Commit**

```bash
git add frontend/src/components/layout/TitleBar.tsx frontend/src/components/layout/AppShell.tsx frontend/src/test/titlebar.test.tsx main.go
git rm frontend/src/components/layout/Header.tsx
git commit -m "feat(ui): Frameless 自定义标题栏（原生非客户区）+ Ctrl+K 命令面板接入外壳"
```

---

## Task 37: 聊天页重做（抽屉 + 气泡 + 浮动输入区）

**Files:**
- Modify: `frontend/src/features/chat/SessionList.tsx`（整体重写）
- Modify: `frontend/src/features/chat/MessageList.tsx`（整体重写）
- Modify: `frontend/src/features/chat/ChatPage.tsx`
- Modify: `frontend/src/i18n/locales/zh-CN/chat.json`、`frontend/src/i18n/locales/en-US/chat.json`
- Modify: `frontend/src/test/chat.test.tsx`（追加 2 条，旧 8 条不动）

- [x] **Step 1: 加 i18n 键（两语言同步追加）**

zh-CN/chat.json 追加：`"collapseSessions": "收起会话列表"`, `"expandSessions": "展开会话列表"`
en-US/chat.json 追加：`"collapseSessions": "Collapse sessions"`, `"expandSessions": "Expand sessions"`

- [x] **Step 2: 追加失败测试（chat.test.tsx）**

顶部 import 加 `import { UIProvider } from "@/lib/ui-store";`。
`ready()` 改为包 Provider（旧断言全不动）：

```tsx
async function ready() {
  render(<UIProvider><ChatPage /></UIProvider>);
  // 侧栏出现第二条会话 = bootstrap（列会话 + 读第一个的消息 + 查 busy）都落地了。
  await screen.findByText("会话二");
}
```

用例 1 里的 `render(<ChatPage />)` 同样改为 `render(<UIProvider><ChatPage /></UIProvider>)`。

describe 末尾追加：

```tsx
  it("折叠会话抽屉：内容藏起来但 DOM 还在；展开恢复", async () => {
    const user = userEvent.setup();
    await ready();
    await user.click(screen.getByRole("button", { name: "收起会话列表" }));
    // hidden 属性藏内容：getByText 默认 ignore 隐藏元素，所以 queryByText 为 null；
    // 但 DOM 节点仍在（这是不用 Sheet 的理由，计划三 §0.1 E3）。
    expect(screen.queryByText("会话二")).toBeNull();
    await user.click(screen.getByRole("button", { name: "展开会话列表" }));
    expect(screen.getByText("会话二")).toBeInTheDocument();
  });

  it("ui-store 的新建请求：挂载后消费计数器，自动建会话", async () => {
    function Requester() {
      const { dispatch } = useUI();
      return <button onClick={() => dispatch({ type: "chat/request-create" })}>req</button>;
    }
    const user = userEvent.setup();
    render(
      <UIProvider>
        <ChatPage />
        <Requester />
      </UIProvider>,
    );
    await screen.findByText("会话二");
    await user.click(screen.getByText("req"));
    await waitFor(() => expect(api.createSession).toHaveBeenCalledWith("新会话"));
    expect(await screen.findByText("会话三")).toBeInTheDocument();
  });
```

第二条用例顶部再加 `import { useUI } from "@/lib/ui-store";`（与 UIProvider 合并一行）。

- [x] **Step 3: 跑测试验证失败**

Run: `cd frontend && npm run test -- chat`
Expected: 新 2 条 FAIL（无折叠按钮/不消费请求）；旧 8 条仍 PASS（ready 包了 Provider 但 ChatPage 还没用 useUI，不炸）。

- [x] **Step 4: 重写 SessionList（DOM 常驻的可折叠抽屉）**

Create（覆盖）`frontend/src/features/chat/SessionList.tsx`：

```tsx
import { MessageSquare, PanelLeftClose, PanelLeftOpen, Plus, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import type { ChatSession } from "@/lib/api";
import { cn } from "@/lib/utils";

export function SessionList({
  sessions,
  activeId,
  locked,
  collapsed,
  onToggleCollapse,
  onSelect,
  onCreate,
  onRequestDelete,
}: {
  sessions: ChatSession[];
  activeId: number | null;
  // locked = 这页正有一轮在跑：切换或删除会话会把事件引到错的会话上，先锁住（ChatPage 的 select 里还有一道守卫）。
  locked: boolean;
  collapsed: boolean;
  onToggleCollapse: () => void;
  onSelect: (id: number) => void;
  onCreate: () => void;
  onRequestDelete: (id: number) => void;
}) {
  const { t } = useTranslation();

  if (collapsed) {
    return (
      <aside className="flex min-h-0 flex-col items-center gap-2 border-r py-2">
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label={t("chat:expandSessions")}
          onClick={onToggleCollapse}
        >
          <PanelLeftOpen />
        </Button>
        <MessageSquare className="size-4 text-muted-foreground" aria-hidden="true" />
        {/* 会话内容不卸载只藏起来：chat.test 的 ready() 与删除按钮断言依赖 DOM 常驻（计划三 §0.1 E3）。 */}
        <div hidden>
          <SessionRows
            sessions={sessions}
            activeId={activeId}
            locked={locked}
            onSelect={onSelect}
            onRequestDelete={onRequestDelete}
          />
        </div>
      </aside>
    );
  }

  return (
    <aside className="flex min-h-0 flex-col gap-2 border-r pr-2">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-medium text-muted-foreground">{t("chat:sessionsTitle")}</h2>
        <div className="flex items-center gap-1">
          <Button size="xs" variant="ghost" onClick={onCreate}>
            <Plus />
            {t("chat:newSession")}
          </Button>
          <Button
            size="icon-sm"
            variant="ghost"
            aria-label={t("chat:collapseSessions")}
            onClick={onToggleCollapse}
          >
            <PanelLeftClose />
          </Button>
        </div>
      </div>
      {sessions.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("chat:noSession")}</p>
      ) : (
        <SessionRows
          sessions={sessions}
          activeId={activeId}
          locked={locked}
          onSelect={onSelect}
          onRequestDelete={onRequestDelete}
        />
      )}
    </aside>
  );
}

function SessionRows({
  sessions,
  activeId,
  locked,
  onSelect,
  onRequestDelete,
}: {
  sessions: ChatSession[];
  activeId: number | null;
  locked: boolean;
  onSelect: (id: number) => void;
  onRequestDelete: (id: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <ul className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto">
      {sessions.map((session) => (
        <li
          key={session.id}
          className={cn(
            "flex items-center gap-1 rounded-md border-l-2 border-transparent px-2 py-1",
            session.id === activeId && "border-primary bg-accent",
          )}
        >
          <button
            type="button"
            className="flex-1 truncate text-left text-sm"
            aria-current={session.id === activeId ? "true" : undefined}
            disabled={locked}
            title={locked ? t("chat:runningHint") : undefined}
            onClick={() => onSelect(session.id)}
          >
            {session.title}
          </button>
          <Button
            size="xs"
            variant="ghost"
            aria-label={t("chat:deleteSession", { title: session.title })}
            disabled={locked}
            onClick={() => onRequestDelete(session.id)}
          >
            <Trash2 />
          </Button>
        </li>
      ))}
    </ul>
  );
}
```

- [x] **Step 5: 重写 MessageList（不对称气泡 + 胶囊芯片 + 光标）**

Create（覆盖）`frontend/src/features/chat/MessageList.tsx`：

```tsx
import { useTranslation } from "react-i18next";

import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import type { StreamState, ToolStatus } from "@/features/chat/reducer";
import type { ChatMessage } from "@/lib/api";
import { cn } from "@/lib/utils";

// E9 的三态文案。key 用 Record<ToolStatus, …> 钉住：加第四个状态而忘了加文案，tsc 当场报。
const STATUS_KEY: Record<ToolStatus, string> = {
  calling: "chat:toolCalling",
  called: "chat:toolCalled",
  failed: "chat:toolFailed",
};

// 芯片三态配色。文案是单一文本节点（chat.test 的 queryAllByText 计数为 1 契约，§0.2）。
const CHIP_CLASS: Record<ToolStatus, string> = {
  calling: "border-border bg-muted text-muted-foreground",
  called: "border-primary/40 bg-primary/10 text-primary",
  failed: "border-destructive/40 bg-destructive/10 text-destructive",
};

export function MessageList({
  messages,
  stream,
}: {
  messages: ChatMessage[];
  stream: StreamState;
}) {
  const { t } = useTranslation();
  const showBubble = stream.text !== "" || stream.tools.length > 0;
  const rows = messages.filter((message) => message.role === "user" || message.role === "assistant");
  const empty = rows.length === 0 && !showBubble;
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto py-2">
      {empty ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t("chat:historyEmptyTitle")}</EmptyTitle>
            <EmptyDescription>{t("chat:historyEmptyHint")}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <>
          {rows.map((message) => (
            <div
              key={message.id}
              className={
                message.role === "user"
                  ? "ml-auto max-w-[80%] whitespace-pre-wrap rounded-2xl rounded-br-sm bg-primary px-3 py-2 text-sm text-primary-foreground"
                  : "mr-auto max-w-[80%] whitespace-pre-wrap rounded-2xl rounded-bl-sm border bg-card px-3 py-2 text-sm"
              }
            >
              {message.content}
            </div>
          ))}
          {showBubble ? (
            <div className="mr-auto flex max-w-[80%] flex-col gap-1">
              <div className="flex flex-wrap gap-1">
                {stream.tools.map((chip) => (
                  <span
                    key={chip.callId}
                    className={cn(
                      "rounded-full border px-2.5 py-0.5 text-xs",
                      CHIP_CLASS[chip.status],
                    )}
                  >
                    {t(STATUS_KEY[chip.status], { name: chip.name })}
                  </span>
                ))}
              </div>
              {stream.text !== "" ? (
                <p className="whitespace-pre-wrap rounded-2xl rounded-bl-sm border bg-card px-3 py-2 text-sm">
                  {stream.text}
                  {stream.running ? (
                    <span aria-hidden="true" className="ml-0.5 inline-block h-3.5 w-1.5 animate-pulse bg-primary align-[-2px]" />
                  ) : null}
                </p>
              ) : null}
            </div>
          ) : null}
        </>
      )}
    </div>
  );
}
```

- [x] **Step 6: 改 ChatPage（抽屉列宽 + 浮动输入卡片 + 消费新建请求）**

6a. import 区加：

```tsx
import { useUI } from "@/lib/ui-store";
```

6b. 组件体顶部加：

```tsx
  const { state, dispatch } = useUI();
```

6c. 消费 chatCreateRequest：在 `useEffect(() => { const unsubscribe = subscribeAi…` 那个大 effect 之后加：

```tsx
  // 命令面板的"新建会话"经计数器进来（布尔会吞连点，§Task 33）。
  // 跳过首挂载：prev 初始等于当前值，只有后续递增才触发。
  const createRequestRef = useRef(state.chatCreateRequest);
  useEffect(() => {
    if (state.chatCreateRequest !== createRequestRef.current) {
      createRequestRef.current = state.chatCreateRequest;
      void addSession();
    }
  }, [state.chatCreateRequest]);
```

注意：`addSession` 是函数声明（hoisted），effect 闭包引用它没问题；eslint react-hooks 插件不在配置里（eslint.config.mjs 只有 recommended），不会报 exhaustive-deps。

6d. 最外层 grid 改为动态列宽：

```tsx
    <div
      className={cn(
        "grid h-full min-h-0 gap-4",
        state.chatCollapsed ? "grid-cols-[2.5rem_1fr]" : "grid-cols-[16rem_1fr]",
      )}
    >
```

顶部加 `import { cn } from "@/lib/utils";`。SessionList 调用加两个 prop：

```tsx
      <SessionList
        sessions={sessions}
        activeId={activeId}
        locked={stream.running}
        collapsed={state.chatCollapsed}
        onToggleCollapse={() => dispatch({ type: "chat/toggle-collapse" })}
        onSelect={select}
        onCreate={() => void addSession()}
        onRequestDelete={(id) => setConfirmId(id)}
      />
```

6e. 输入区：把 `<div className="flex items-end gap-2">…</div>`（Textarea + 按钮整块）替换为浮动卡片：

```tsx
        <div className="rounded-xl border bg-card p-2 shadow-sm">
          <Textarea
            value={draft}
            rows={2}
            className="border-0 bg-transparent shadow-none focus-visible:ring-0"
            placeholder={t("chat:inputPlaceholder")}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              // isComposing 那条是给 Wails 的 webview 用的：中文输入法里"确认候选词"的
              // Enter 也带 key === "Enter"，不挡每次组字都会误发一条。jsdom 不模拟
              // 输入法组合，这条判断在测试里恒假——它是真机上会咬人的守卫。
              if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
                event.preventDefault();
                void send();
              }
            }}
          />
          <div className="flex justify-end gap-2 pt-1">
            {stream.running ? (
              <Button variant="outline" size="sm" onClick={stop}>
                <Square />
                {t("chat:stop")}
              </Button>
            ) : (
              <Button size="sm" disabled={activeId === null || draft.trim() === ""} onClick={() => void send()}>
                <Send />
                {t("chat:send")}
              </Button>
            )}
          </div>
        </div>
```

按钮保留文字可访问名 `发送`/`停止`（§0.2 契约），不做纯图标。

- [x] **Step 7: 跑测试验证通过**

Run: `cd frontend && npm run test -- chat && npm run typecheck && npm run lint`
Expected: 10 条 PASS（8 旧零改动 + 2 新）；typecheck/lint 绿。

- [x] **Step 8: Commit**

```bash
git add frontend/src/features/chat/SessionList.tsx frontend/src/features/chat/MessageList.tsx frontend/src/features/chat/ChatPage.tsx frontend/src/test/chat.test.tsx frontend/src/i18n/locales/zh-CN/chat.json frontend/src/i18n/locales/en-US/chat.json
git commit -m "feat(ui): 聊天抽屉化（DOM 常驻）+ 不对称气泡/胶囊芯片 + 浮动输入卡片"
```

---

## Task 38: 总览指标卡 + 设置限宽

**Files:**
- Modify: `frontend/src/features/dashboard/DashboardPage.tsx`
- Modify: `frontend/src/features/settings/SettingsPage.tsx`
- Modify: `frontend/src/i18n/locales/zh-CN/common.json`、`frontend/src/i18n/locales/en-US/common.json`
- Test: `frontend/src/test/dashboard.test.tsx`（新建）

- [x] **Step 1: 加 i18n 键（两语言同步追加）**

zh-CN/common.json 追加：`"copyDir": "复制"`, `"copied": "已复制数据目录"`
en-US/common.json 追加：`"copyDir": "Copy"`, `"copied": "Data directory copied"`

- [x] **Step 2: 写失败测试**

Create `frontend/src/test/dashboard.test.tsx`：

```tsx
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { Toaster } from "@/components/ui/sonner";
import { DashboardPage } from "@/features/dashboard/DashboardPage";

const api = vi.hoisted(() => ({ getOverview: vi.fn() }));
vi.mock("@/lib/api", () => api);

beforeEach(() => {
  vi.clearAllMocks();
  api.getOverview.mockResolvedValue({
    sessions: 128,
    messages: 2456,
    itemCount: 96,
    itemValue: 18204,
    dbDir: "/data/wails-ts-ai",
  });
});

describe("DashboardPage", () => {
  it("四张指标卡渲染数字；数据目录带复制按钮", async () => {
    render(<><DashboardPage /><Toaster position="top-center" /></>);
    expect(await screen.findByText("128")).toBeInTheDocument();
    expect(screen.getByText("2,456")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "复制" })).toBeInTheDocument();
  });

  it("点复制：clipboard 收到目录路径并出 toast", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.assign(navigator, { clipboard: { writeText } });
    const user = userEvent.setup();
    render(<><DashboardPage /><Toaster position="top-center" /></>);
    await screen.findByText("128");
    await user.click(screen.getByRole("button", { name: "复制" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("/data/wails-ts-ai"));
    expect(await screen.findByText("已复制数据目录")).toBeInTheDocument();
  });
});
```

- [x] **Step 3: 跑测试验证失败**

Run: `cd frontend && npm run test -- dashboard`
Expected: FAIL（无复制按钮）。

- [x] **Step 4: 改 DashboardPage**

4a. import 区加：

```tsx
import { ChartColumn, Copy, Database, MessageSquare, Wallet } from "lucide-react";
```

（`getOverview, type Overview` 那行保留。）

4b. cards 数组改为带图标与强调标记：

```tsx
  const cards = overview
    ? [
        { key: "dashboardSessions", value: formatCount(overview.sessions), icon: MessageSquare, hero: false },
        { key: "dashboardMessages", value: formatCount(overview.messages), icon: ChartColumn, hero: true },
        { key: "dashboardItems", value: formatCount(overview.itemCount), icon: Database, hero: false },
        { key: "dashboardItemValue", value: formatMoney(overview.itemValue), icon: Wallet, hero: false },
      ]
    : null;
```

4c. 卡片渲染替换为：

```tsx
        {cards
          ? cards.map((card) => (
              <Card key={card.key} className={card.hero ? "bg-accent-warm text-background" : undefined}>
                <CardHeader>
                  <CardTitle className={cn("flex items-center justify-between text-sm font-medium", card.hero && "text-background/80")}>
                    {t(`common:${card.key}`)}
                    <card.icon className="size-4" aria-hidden="true" />
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="font-heading text-3xl font-semibold tabular-nums">{card.value}</p>
                </CardContent>
              </Card>
            ))
          : Array.from({ length: 4 }, (_, index) => (
              <Card key={index}>
                <CardHeader>
                  <Skeleton className="h-4 w-20" />
                </CardHeader>
                <CardContent>
                  <Skeleton className="h-8 w-24" />
                </CardContent>
              </Card>
            ))}
```

顶部加 `import { cn } from "@/lib/utils";`。反色卡用 `bg-accent-warm text-background`：浅色是深棕底米白字，深色 token 下 accent-warm 是紫、background 是冷黑——两人格各自成立，组件零分支。

4d. 数据目录卡替换为：

```tsx
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center justify-between text-sm font-medium">
            {t("common:dashboardDataDir")}
            <Button
              variant="ghost"
              size="xs"
              disabled={!overview?.dbDir}
              onClick={() => {
                navigator.clipboard
                  .writeText(overview?.dbDir ?? "")
                  .then(() => toast.success(t("common:copied")))
                  .catch((err: unknown) => toast.error(errorMessage(err)));
              }}
            >
              <Copy />
              {t("common:copyDir")}
            </Button>
          </CardTitle>
          <CardDescription className="break-all font-mono text-xs">{overview?.dbDir || "-"}</CardDescription>
        </CardHeader>
      </Card>
```

- [x] **Step 5: 改 SettingsPage（限宽居中）**

`SettingsPage.tsx` 的两处返回根 div：
- 骨架屏那个 `<div className="flex flex-col gap-4">` → `<div className="mx-auto flex w-full max-w-2xl flex-col gap-4">`
- 主返回那个 `<div className="flex flex-col gap-4">` → `<div className="mx-auto flex w-full max-w-2xl flex-col gap-4">`

其余不动（CardTitle 的 h3 语义由 Task 31 的 base 层自动换衬线）。

- [x] **Step 6: 跑测试验证通过**

Run: `cd frontend && npm run test && npm run typecheck && npm run lint`
Expected: 全绿——dashboard 2 条新 PASS；settings 7 条旧用例不受限宽影响（断言按 label/role 找，不查 className）。

- [x] **Step 7: Commit**

```bash
git add frontend/src/features/dashboard/DashboardPage.tsx frontend/src/features/settings/SettingsPage.tsx frontend/src/test/dashboard.test.tsx frontend/src/i18n/locales/zh-CN/common.json frontend/src/i18n/locales/en-US/common.json
git commit -m "feat(ui): 总览指标卡（图标/反色强调/复制目录）+ 设置限宽居中"
```

---

## Task 39: README 更新 + 总验收

**Files:**
- Modify: `README.md`（改名清单第 4 项、已知限制、新依赖说明）

- [x] **Step 1: 改 README 改名清单第 4 项**

把第 4 行：

```markdown
| 4 | `main.go:56` `Name` / `:57` `Description` / `:82` `Title` | — | `Title` 是**窗口标题栏唯一来源**（见"已知限制"） |
```

改为：

```markdown
| 4 | `main.go` `Name` / `Description` / `Title` | — | Frameless 后原生标题栏不可见；`Title` 仍是任务栏/原生兜底标题。应用内顶栏的应用名来自 i18n `common:appTitle`（`frontend/src/i18n/locales/*/common.json`），改名要连它一起改 |
```

- [x] **Step 2: 改 README 已知限制第一条**

把"窗口标题不跟路由变"那条替换为：

```markdown
- **自定义标题栏走原生非客户区**。`main.go` 的 `Frameless: true` + 前端 `--wails-non-client-region` 内联样式（`TitleBar.tsx`），由 `@wailsio/runtime` 的 appregion.js 扫描报告、Windows 原生命中测试消费——拖拽/双击最大化/Snap Layouts/窗口按钮都是原生行为，没有 JS 窗口调用。浏览器调试（`npm run dev` 直接开页面）里这些按钮不生效，属预期。原生窗口标题仍不跟路由变（v3.1.0 不订阅 DocumentTitleChanged）；应用内面包屑跟路由。
```

- [x] **Step 3: README 加新依赖说明**

在"跑起来"一节 npm 脚本说明附近加一段：

```markdown
UI 重设计新增两个依赖：`cmdk`（命令面板底座，shadcn command 生成物引入）与 `@fontsource-variable/fraunces`（浅色人格的衬线标题字体，本地打包不走 CDN）。主题差异全部在 `frontend/src/styles/globals.css` 的 `:root`/`.dark` token 与 `.dark` 特效层，组件不含主题分支；改配色只动那一个文件。
```

- [x] **Step 4: 全量自动门**

Run: `cd frontend && npm run typecheck && npm run lint && npm run test && npm run build`
Expected: 全绿；用例总数 = 59 旧 + 新增（ui-store 6 + command-palette 4 + titlebar 3 + database 1 + chat 2 + dashboard 2 = 77），database 用例 6 是改不是增。
Run: `cd .. && go test ./internal/... . && go build .`
Expected: 全绿。

- [ ] **Step 5: 真机总验收（spec §4.2 清单）**

Run: `wails3 task dev`，逐项手测并记录：
- [ ] 复验标题栏拖拽（JS 路径）/最小化/最大化/关闭；Snap Layouts 与原生双击最大化需开 `WebView2CompositionHosting`，本项目未启用（见执行状态第 8 条）
- [ ] 复验浅色/深色启动都不闪错色（用户真机反馈"浅色启动闪深色" → 已改为 Hidden 启动，见执行状态第 7 条；此项留作复验）
- [ ] 主题切换：浅色暖调 ↔ 深色霓虹玻璃，无白闪；深色下 card/sidebar/titlebar 有玻璃质感
- [ ] WebView2 下 backdrop-filter 不卡顿（滚动聊天/数据库长列表）；卡顿则按 Task 31 注释降级（删 blur 行）
- [ ] 命令面板：Ctrl+K 开合、搜索过滤、四个页面跳转、新建会话（在聊天页外触发也要建）、切主题、切语言
- [ ] 聊天：抽屉折叠/展开、跑流时锁定、IME 中文输入不误发、气泡/芯片三态
- [ ] 数据库：行点击开抽屉、抽屉编辑/删除、勾选不触发抽屉、排序/搜索/分页
- [ ] 改名清单演练不回归：`git grep -n "wails-ts-ai" -- ':!docs'` 形态与 README 第一节一致（新增文件里只有 i18n appTitle 是文案不是模块名，不影响 sed 清单）

- [x] **Step 6: Commit**

```bash
git add README.md
git commit -m "docs: README 落回 UI 重设计（Frameless 标题栏/新依赖/主题承载点）+ 总验收记录"
```

---

## 自查记录（写计划时已跑）

1. **Spec 覆盖**：§1 token → Task 31；§2.1 标题栏 → Task 36（含 E1/E2 勘误）；§2.2 命令面板 → Task 32/34/36；§2.3 侧栏 → Task 36；§3.1 聊天 → Task 37（含 E3）；§3.2 数据库 → Task 35；§3.3 总览 → Task 38；§3.4 设置 → Task 38；§3.5 ui-store → Task 33；§4.1 六阶段 → Task 31–39 顺序对应；§4.2 验收 → Task 36 Step 7 + Task 39 Step 4/5；§4.3 风险对策 → Task 31 注释（blur 降级）、Task 36 Step 7（Frameless 回退）、fontsource 本地打包。无遗漏。

## 执行状态（2026-11-07，Task 30–39 自动门全绿）

- 前端 `npm run typecheck / lint / test / build` 全绿：17 个测试文件、94 个用例（59 旧 + 18 UI 重设计 + 13 启动防闪 + 4 窗口控制）；Go `go test ./internal/... .`（7 个包 ok）与 `go build .` 全绿。改名清单 `git grep -l "wails-ts-ai" -- ':!docs'` 形态未回归。
- **真机手测部分执行**：用户实机反馈两条结论——"浅色启动闪深色"（第 7 条已修）与"无法通过窗口关闭程序"（第 8 条已修），两项均改为复验。其余 Task 36 Step 7 / Task 39 Step 5 复选框保留未勾：脚本环境不能操作 Windows 桌面窗口，标题栏拖拽/Snap、WebView2 玻璃性能、主题切换、IME 输入、Hidden 启动的实机观感都待补。
- 实施期实测对计划正文的修正（都已落进代码）：
  1. cmdk 在 jsdom 里除 ResizeObserver 外还需 `Element.prototype.scrollIntoView` 桩（§0.3 只预判了前者）。
  2. `CommandDialog` 的 children 必须包在 `<Command>` root 里，否则 cmdk 组件拿不到 context（`state.subscribe` undefined）。
  3. `UIProvider` 从 Task 35 起就挂进 `AppShell`（DatabasePage 先用上 useUI，否则 routes.test 的深层路由当场红），不是等 Task 36。
  4. `ChatPage` 的 stream reducer 也占着 `dispatch`，UI store 解构要别名 `uiDispatch`；`DatabasePage` 的 `detailItem` 依赖 `rows` state，得放在其声明之后（TDZ）。
  5. 测试桩：`navigator.clipboard` 在 jsdom 30 是只读 getter，要 `defineProperty`；折叠抽屉断言用 `not.toBeVisible()`（`getByText` 不过滤 `[hidden]`，计划里那句 `queryByText → null` 不成立）。
  6. spec §1.1 暖棕软阴影与 §1.2 深色用户气泡渐变 + `--glow`，计划正文未落 CSS，已补进 `globals.css` 特效层（小元素仍不上 blur）。
  7. **启动闪色（用户真机反馈后追加修复，不在原计划内）**：`BackgroundColour` 硬编码深色，浅色主题启动在"窗口创建 → WebView 首帧"之间露深色底。原计划 Step 5 预设的"换成浅色暖底"只是把问题甩给深色用户，改为 `Hidden: true` 隐藏建窗 + `index.html` 同步脚本提前落主题/实底 + `lib/window-theme.ts` 按实际主题同步原生底色 + 前端双路径（双 rAF / 50ms 超时）`Window.Show()` + Go 侧 2s 兜底 Show。隐藏 WebView 的 rAF 可能被节流，所以不能只靠帧回调放行；Go 兜底也不能设太长。新增 `startup-theme.test.tsx` 13 条（含色值/storageKey parity）。README 第八节有完整链路说明与"删任一环就没窗口"的警告。
  8. **窗口关不掉（2026-11-17 用户真机反馈，同样不在原计划内）**：Task 36 把三个窗口按钮写成只有 `--wails-non-client-region` 内联样式、没有 `onClick`，全部寄望 appregion.js 上报 + 原生命中测试。但 v3.1.0 注入的 `flags.nonClientRegionTracking` 取自 `Windows.WebView2CompositionHosting`（默认 false，`main.go` 未开），appregion.js 在 Windows 上根本不启动上报 → 按钮是死的，点 X 关不掉程序；系统级 Alt+F4 走 `Windows.WindowClosing → Common.WindowClosing` 映射，那条链路一直是好的。修法：`lib/window-controls.ts` 给三个按钮接 `Window.Minimise/ToggleMaximise/Close`（复用 `window-theme.ts` 导出的 `callWindowSafely`），caption 另挂 `--wails-draggable: drag` 走无条件启用的 drag.js。原生标记保留：将来开启 composition hosting 时命中测试先拦鼠标，两条路径互斥。Snap Layouts / 原生双击最大化仍只有原生路径能给，需开 `WebView2CompositionHosting: true`（会切 DirectComposition hosting，真机风险高，未擅自启用）。新增 `window-controls.test.ts` 3 条 + `titlebar.test.tsx` 1 条。README 第八节已纠正"窗口按钮都是原生行为"的错误说法。
2. **占位符扫描**：无 TBD/TODO；每个代码步给完整代码；"原样搬进来"仅指 Task 35 Step 5c 的工具栏内容（该块代码在 DatabasePage.tsx:196-227 原文存在，不是未定义内容）。
3. **类型一致**：UIAction 六个成员在 Task 33 定义，Task 34/36/37/35 引用的 `palette/toggle`、`palette/close`、`chat/toggle-collapse`、`chat/request-create`、`db/open-detail`、`db/close-detail` 全部对得上；SessionList 新 props（collapsed/onToggleCollapse）与 ChatPage 调用一致；ItemDetailSheet props 与 DatabasePage 调用一致。