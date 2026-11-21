# UI 重设计 · 双人格主题 + 外壳与页面交互重做 · 设计

日期：2026-11-07
状态：已与用户逐节确认（§1 双主题 token 层、§2 外壳、§3 页面布局与交互重排、§4 实施顺序/验收/风险）
前置：`2026-11-03-wails3-react-shadcn-template-design.md`（模板定位与边界继续有效）

## 0. 定位与范围

现状问题：shadcn 默认中性灰（纯黑白 token、无层次），用户评价"有点丑"。本次是**视觉与交互重设计**，不是功能开发。

已确认的范围决定：

| 项 | 选择 | 放弃项与理由 |
|---|---|---|
| 视觉方向 | 浅色 = 暖调个性（米白/陶土橙/衬线标题），深色 = 霓虹玻璃（冷黑/青紫渐变/blur 特效） | 不做单一风格贯穿两主题；用户明确要"浅色 C + 深色 D" |
| 改造深度 | 最重档：token + 页面布局 + 交互架构（命令面板、自定义标题栏、页面内交互重排、状态层微重构） | 用户明确选择全包含 |
| 主题承载 | token 为主 + `.dark` CSS 特效层；组件零主题分支 | 纯 token 方案压不进 backdrop-blur/渐变描边；组件级 useTheme 分支对模板是维护灾难 |
| Frameless | 常开，不做"深色才无边框"条件分支 | 条件分支违反模板验收的一致性 |
| 功能逻辑 | 路由、API 调用、AI/数据库业务逻辑、流式/IME/锁定守卫全部不动 | 重设计不夹带功能变更 |

范围之外（明确不做）：Markdown 渲染聊天正文（引依赖且改消息逻辑）、"较上周"趋势统计（后端无历史接口，不为 UI 造数据）、多窗口、主题自定义器、动画编排库。

新依赖仅两个：`cmdk`（shadcn command 组件标准底座）、`@fontsource-variable/fraunces`（本地打包衬线字体，不走 CDN）。

## 1. 双主题 token 层

全部差异承载于 `frontend/src/styles/globals.css` 的 `:root` / `.dark` 两组变量 + `.dark` 下的特效层。组件 className 两边完全一致，不含任何 JS 主题判断。

### 1.1 浅色人格（暖调）

| token | 值 | 说明 |
|---|---|---|
| `--background` | `#faf7f2` 米白 | 替代纯白 |
| `--primary` | `#c2410c` 陶土橙 | 主按钮/激活项/用户气泡 |
| `--accent-warm`（新增） | `#3d2f1f` 深棕 | 强调文字/反色卡底 |
| `--font-heading` | Fraunces Variable（衬线） | 仅标题；正文保留 Geist |
| `--radius` | `0.75rem` | 比现在更圆润 |
| 阴影 | 暖棕软阴影 | 卡片/浮动输入区 |
| 边框/侧栏底 | `#e8dcc9` / `#f1e9dd` 系 | 暖色阶 |

### 1.2 深色人格（霓虹玻璃）

| token | 值 | 说明 |
|---|---|---|
| `--background` | `#0b0e14` 冷黑 | |
| `--primary` | `#22d3ee` 青 | 渐变止于 `#a78bfa` 紫 |
| `--glow`（新增） | 青色 12% box-shadow | focus/用户气泡发光 |
| `--glass`（新增） | 半透明白 + 描边色组 | 特效层原料 |
| `--font-heading` | 无衬线（回 Geist） | 衬线只在浅色生效 |
| `--radius` | `0.625rem` | 比浅色收紧 |

特效层（`.dark` 嵌套选择器，只作用于三类大面积元素）：

- `.dark` 下的 card / sidebar / titlebar：`backdrop-filter: blur(12px)` + 半透明渐变底 + inset 高光描边
- 激活导航项：青紫渐变实底、深色文字
- 用户气泡：青紫渐变 16% 底 + 青色 35% 描边 + `--glow`
- 气泡/芯片/按钮等小元素**不上 blur**（性能对策，见 §4）

### 1.3 共用锚点

两套人格共用同一套间距阶梯（4/8/12/16/24）与字号阶梯（text-xs → text-3xl）。性格只体现在颜色、圆角、字体、阴影四个维度——防止两边变成两个产品。

`color-scheme: light/dark` 声明保留（现有 E27 勘误：管 UA 默认样式）。`main.go` 的 `BackgroundColour` 已是深色，浅色启动闪色列入真机验收。

## 2. 外壳：自定义标题栏 + 侧栏 + 命令面板

### 2.1 标题栏（Frameless 常开）

- `main.go`：`WebviewWindowOptions` 加 `Frameless: true`（Windows 生效；Mac 已有 `MacTitleBarHiddenInset` 配置保持不动）。已核实 v3.1.0 源码：`webview_window_options.go:103` 有 `Frameless` 字段，Windows 非客户区命中测试支持 app-region 拖拽（`webview_window_windows_nonclient.go:174`）。
- 新建 `frontend/src/components/layout/TitleBar.tsx`，吸收原 `Header.tsx` 全部内容（SidebarTrigger、页面标题、LangSwitch、ThemeToggle），**删除 `Header.tsx`**。结构：36px 高 = 应用标识 + 面包屑（应用名 / 当前页）+ 拖拽区（`app-region: drag`，双击最大化）+ 语言/主题开关 + 窗口按钮（最小化/最大化/关闭，按钮区 `no-drag`）。
- 窗口操作走已生成的 runtime 窗口绑定（`frontend/bindings/github.com/wailsapp/wails/v3/...`），**只经 `lib/api.ts` 转发**，遵守"仅 api.ts / events.ts 直连 bindings"约定。
- 关闭按钮 hover：浅色暖红 / 深色霓虹红发光（token 承载）。
- README 连带：改名清单第 4 项改写（`Title` 不再是"窗口标题栏唯一来源"，应用内顶栏的应用名来自 i18n `common:appTitle`）；"已知限制"更新。

> **勘误（2026-11-07，计划三 §0.1 E1/E2 实测）**：拖拽与窗口按钮的实际机制是 `--wails-non-client-region: caption/minimize/maximize/close`（runtime appregion.js 自动扫描 + Windows 原生命中测试，maximize 区域带 Snap Layouts），不是 `app-region: drag`；因此不需要 JS 窗口调用，api.ts 不加窗口转发函数。

### 2.2 命令面板

- shadcn 生成 `command` 组件（引 `cmdk`）+ 自建 `frontend/src/components/CommandPalette.tsx`。
- 条目两个来源：routes 表（单一来源，页面跳转组）+ 3 个动作（新建会话、切换主题、切换语言）。
- Ctrl+K（Mac ⌘K）全局监听挂在 `AppShell`；↑↓ 选择 / Enter 执行 / Esc 关闭；开关状态进 UI store（§3.5）。
- 不引第三方命令面板库。

### 2.3 侧栏

结构不动（shadcn `collapsible="icon"` 保留），只换 token 呈现；底部加 ⌘K 命令面板入口按钮。

## 3. 页面布局与交互重排

### 3.1 聊天页

- `SessionList` 改为可折叠抽屉：展开 240px / 折叠 40px 图标条，折叠态进 UI store；会话项加时间副行与激活左边条。跑流锁定逻辑（`locked` + ChatPage select 守卫）原样保留。
- `MessageList`：气泡换不对称圆角（用户 `12px 12px 3px 12px` 右对齐陶土橙/青紫渐变，助手 `12px 12px 12px 3px` 左对齐卡片底）；工具芯片改圆角胶囊三态（calling/called/failed，文案键不变）；流式光标保留。
- 输入区升级为浮动卡片：Textarea + 内嵌右下角发送/停止按钮；Enter 发送 / Shift+Enter 换行 / IME `isComposing` 守卫原样保留。

> **勘误（2026-11-07，计划三 §0.1 E3 实测）**：聊天会话抽屉不用 Sheet（base-ui 关闭即卸载，击穿 chat.test 的 DOM 常驻断言），改 CSS grid 列宽收缩 + hidden 属性，DOM 始终挂载。数据库详情抽屉仍用 Sheet。

### 3.2 数据库页

- 工具栏（搜索 + 删除所选 + 新建）收进一张卡片。
- 表格行 hover 高亮；**行点击打开右侧详情抽屉**（复用已有 `sheet` 组件，零新增依赖），含全部字段（ID/名称/价格/数量/创建/更新）+ 编辑/删除入口。
- 原行内编辑/删除按钮移入抽屉；表格行内只留勾选框。排序/搜索/分页/批量删除逻辑不动；`openEdit` 从库重读整行的 AllCols 陷阱守卫不动。

### 3.3 总览页

- 四张指标卡加 lucide 图标；"消息总数"做反色强调卡（浅色深棕底/深色渐变描边）；数字用 `--font-heading` 大字号。
- 数据目录卡加"复制"按钮（`navigator.clipboard`，失败走 toast）。
- 不做趋势统计（后端无接口）。

### 3.4 设置页

内容限宽 `max-w-2xl` 居中；AI 配置卡 + 凭据卡分组不变，只调间距与标题层级。`parseNumbers` 前端区间守卫不动。

### 3.5 状态层微重构

新建 `frontend/src/lib/ui-store.tsx`：Context + useReducer，不引第三方库。只管三件事：

1. 命令面板开关
2. 聊天会话抽屉折叠态
3. 数据库详情抽屉选中行

主题继续走 next-themes、语言继续走 i18next，**不搬家**。各页业务 state（sessions/messages/query/draft）留在页内。

## 4. 实施顺序、验收与风险

### 4.1 六阶段（每阶段独立可验证、可提交）

| # | 阶段 | 内容 | 验证门 |
|---|---|---|---|
| 1 | Token 地基 | globals.css 双人格 + 特效层；Fraunces 引入；`--font-heading` 随主题切换 | typecheck + 现有测试全绿（不动组件） |
| 2 | 外壳 | main.go Frameless；TitleBar 吸收并删除 Header；api.ts 窗口转发；command + CommandPalette；侧栏呈现 + ⌘K 入口 | routes/toolchain 测试改断言 + 新增 TitleBar/Palette 用例；go build；**阶段末第一时间真机手测拖拽** |
| 3 | 状态层 + 聊天 | ui-store；SessionList 抽屉化；MessageList 重画；输入区浮动卡片 | chat.test 改断言 + ui-store reducer 单测 |
| 4 | 数据库 | 工具栏卡片化；行点击 → Sheet 详情抽屉 | database.test 增"行点击开抽屉"用例 |
| 5 | 总览 + 设置 | 指标卡/反色卡/复制按钮；设置限宽 | 现有测试回归 |
| 6 | 文档 + 总验收 | README 三处更新；i18n 新键中英补齐 | 全量 typecheck/lint/test/build + go test + 真机清单 |

### 4.2 验收清单

自动门：

- `npm run typecheck / lint / test / build` 全绿；`go test ./internal/... .` 与 `go build .` 全绿
- locales.test 覆盖新增 i18n 键（中英两份）
- 现有 59 条用例中预期仅 routes/toolchain/chat/database 四个文件改动，其余零改动

真机手测（Windows 实机，jsdom 测不了）：

- 标题栏拖拽移动、双击最大化/还原、Snap 贴边、最小化/关闭按钮
- 深色下窗口按钮对比度；主题切换无白闪；浅色启动闪色实测
- WebView2 下 backdrop-filter 渲染与性能

模板验收不回归：

- 改名清单演练仍成立（第 4 项说明更新后）
- "仅 api.ts / events.ts 直连 bindings"约定不破

### 4.3 风险与对策

| 风险 | 对策 |
|---|---|
| Frameless 真机行为（拖拽/Snap 细节） | 源码已确认支持，但只有实机能验；阶段 2 末第一时间手测；出问题可单独回退该阶段（token 层不受影响） |
| backdrop-filter 在 WebView2 的开销 | 特效层只给 card/sidebar/titlebar 三类大面积元素上 blur；真机卡顿降级为半透明实色（token 层一行切换） |
| Fraunces 加载闪烁 | fontsource 本地打包 + font-display: swap；衬线仅标题，正文 Geist 不变 |
| 测试改动面 | 每阶段跑全量，红了当场修不带病前进 |

## 5. 视觉证据

brainstorming 小样存于 `.superpowers/brainstorm/`（已 gitignore）：`visual-style.html`（四方向）、`token-layer.html`（§1 对照）、`shell-titlebar.html`（§2 线框）、`pages-layout.html`（§3 四页）。实施时以本 spec 文字为准，小样是沟通证据不是像素规范。
