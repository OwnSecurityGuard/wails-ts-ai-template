# Wails3 + React + TS + shadcn/ui 模板项目 · 设计

日期：起草 2026-11-03，定稿 2026-11-04
状态：已与用户逐节确认（§1 架构、§2 前端、§3 数据层、§4 AI、§5 错误/测试/构建）
目标目录：`E:\ai_workspace\wails-ts-ai`（当前为空，非 git 仓库 → 本次 `git init`）

## 1. 定位

本项目**是一个模板**，不是产品。验收标准不是"功能多"，而是：别人 clone 之后，能在不读 Go 侧代码的前提下改名、跑起来、照着现有某一屏的路径加出自己的第一屏。

已确认的四个决定：

| 项 | 选择 | 放弃项与理由 |
|---|---|---|
| AI 供应商 | OpenAI 兼容（`eino-ext/components/model/openai`），BaseURL+Key+Model 全可配 | 不写死 Ark/Ollama；模板普适性优先 |
| SQLite 驱动 | `modernc.org/sqlite` 纯 Go | 不用 mattn CGO：别人 clone 后不需装 GCC/MSVC 才能编译 |
| 模板广度 | 完整能力展示（4 页 + 流式 + 工具调用 + 取消 + CRUD） | — |
| API Key | 环境变量 `WAILS_AI_API_KEY` + 设置页内存覆盖，**不入库** | 不存 SQLite 明文：模板会被直接复制，等于教人明文存密钥 |

范围之外（明确不做）：用户账号/权限体系、多窗口、自动更新、代码签名、Eino 多 Agent 编排（Sequential/Parallel/Loop）、CheckPointStore 中断续跑、i18n 的复数/性别形式、Playwright 桌面 E2E、后端服务与 HTTP API。

## 2. 脚手架路线

路线 A：`wails3 init -t react` 打底 + 逐层叠加，并清掉官方 demo（`GreetService`、`App.tsx`、`public/style.css`）。

已核实的 v3.1.0 事实（决定了后续写法）：

- `wails3 init -t react` 生成物 = `main.go`、`greetservice.go`、`go.mod`（`go 1.26.0`）、`go.sum`、`.gitignore`、`README.md`、`Taskfile.yml`、`build/`（含 `build/config.yml` 与各平台 Taskfile）、`frontend/`（`package.json.tmpl` 为 React 18.2 + Vite 8 + TS 5.2，**无 Tailwind**）。
- **实测修正（2026-11-04）**：① `init` 把项目创建在 `<-d 目录>/<项目名>` 子目录里，不会就地铺在现有目录，所以模板落地需要"生成后上移一层"；② 产物里**没有** `wails.yaml`，dev 走的是 `wails3 dev -config ./build/config.yml`（见生成的 `Taskfile.yml:dev`）。`.gitignore` 已忽略 `.wails`/`bin`/`frontend/dist`/`frontend/node_modules`，但**不含** `frontend/bindings`，需自行追加。
- 服务注册形态：`application.Options{Services: []application.Service{application.NewService(&GreetService{})}}`。
- 前端调用形态：`import {GreetService} from "../bindings/{{js .ModulePath}}"`，事件用 `Events.On('time', cb)`，且 Go 侧需 `application.RegisterEvent[T]("name")`。
- `AssetOptions` 只有 `Handler / Middleware / DisableLogging`，**没有 SPA fallback 字段**。
- Go 1.22.9 本机可通过 `GOTOOLCHAIN=auto` 使用 go1.26.10 编译（本次升级 wails3 时已实测走通）。
- 网络坑：全局 `GOSUMDB=sum.golang.google.cn` 在本机连不上；所有 `go get/install` 需临时 `GOSUMDB=sum.golang.org`（走 goproxy.cn 中继，保留校验）。

## 3. 目录结构与边界

```
wails-ts-ai/
├─ main.go                  组合根：解析配置 → 开 store → 组装 ai.Deps → 注册 services → 建窗口
├─ go.mod / go.sum          module wails-ts-ai
├─ build/                   init 产物：build/config.yml + 各平台 Taskfile（v3.1.0 的实际构建配置载体）
├─ Taskfile.yml             统一入口：dev/build/run/test/lint（dev 转发 `wails3 dev -config ./build/config.yml`）
├─ internal/
│  ├─ apperr/               错误码字典：Code+Msg，前端按 code 取文案
│  ├─ config/               只在启动时读一次的外部输入：Config{DataDir, DBPath, AIAPIKeyFromEnv}
│  │                        由 main.go 取出后作为参数传给 store.New / ai，其余包不碰 os.Getenv / xdg
│  ├─ store/
│  │  ├─ engine.go          modernc 驱动 + DSN pragma + Sync + Close
│  │  ├─ model/             Setting / ChatSession / ChatMessage / DemoItem（纯结构体 + xorm tag）
│  │  ├─ repo_settings.go
│  │  ├─ repo_chat.go
│  │  └─ repo_demo.go
│  ├─ ai/                   Eino ADK 适配层（不 import store）
│  │  ├─ model.go           ChatModel 工厂
│  │  ├─ agent.go           NewChatModelAgent + Instruction + ToolsConfig
│  │  ├─ tools.go           current_time / demo_stats 两个示例工具
│  │  ├─ runner.go          Runner 生命周期 + runID→cancelFunc + ADK→Wails 事件转译
│  │  └─ events.go          事件 payload 结构体 + RegisterEvent
│  └─ service/              前端唯一可调面
│     ├─ settings_service.go
│     ├─ stats_service.go
│     ├─ demo_service.go
│     └─ chat_service.go    无 eino 类型出现
└─ frontend/
   ├─ src/
   │  ├─ routes/            router.tsx（HashRouter）+ 页面入口
   │  ├─ components/layout/ AppShell / SidebarNav / ThemeToggle / LangSwitch
   │  ├─ components/ui/     shadcn 生成物（改动走 registry 参数，不手改内部实现）
   │  ├─ features/{dashboard,chat,database,settings}/   每页自包含
   │  ├─ lib/               wails.ts（绑定与事件封装）、cn.ts
   │  ├─ i18n/              index.ts + locales/{zh-CN,en-US}/*.json
   │  └─ styles/globals.css Tailwind v4 @theme + shadcn CSS 变量（light/dark）
   └─ bindings/             生成物，写入 .gitignore
```

三条边界规则：

1. **`ai` 不 import `store`**：工具需要数据时由 `main.go` 注入函数 `ai.Deps{DemoStats: demoRepo.Summary}`。
2. **service 之间不互相调用**：`stats_service` 直接持多个 repo，而非借道其他 service。
3. **bindings 不入库**：由 `wails3 generate bindings` 生成，避免"改了 Go 签名、TS 绑定还旧"。代价：纯前端 `npm run dev` 前须先装 `wails3` CLI 并生成一次绑定，README 写明。

## 4. 前端

底座：`tailwindcss@4` + `@tailwindcss/vite`（不建 postcss.config）；`tsconfig` 加 `baseUrl` + `paths: {"@/*": ["./src/*"]}`，vite 配同名 alias（shadcn 硬要求）；`npx shadcn@latest init -b base -p nova` 后 add：`sidebar breadcrumb sheet dropdown-menu dialog field input select button card badge table tooltip separator scroll-area sonner`（实测 19 个名字、20 个文件，`field` 顺带生成 `label`）。数据表用 `@tanstack/react-table`；主题 provider 用 `next-themes`；i18n 用 `i18next + react-i18next + i18next-browser-languagedetector`。

> 修订（2026-11-06，实施后落回）：底座原设计 Radix + `asChild`，实测 shadcn CLI 新默认是 **Base UI**（`init -b base -p nova`），惯用法 `render={<Child/>}`、没有 `asChild`，见 plan §0.9 E1。原设计 `@tanstack/react-table`，实测 v9.3.1 主入口没有 `useReactTable/getCoreRowModel/flexRender/createColumnHelper`，表格**手写**（`features/database/columns.ts` 是能脱机测的纯逻辑列定义），见 E2。原设计装 `i18next-browser-languagedetector`，实测**不装**：语言以库里的设置为准，装了反而多一条"到底谁说了算"的分叉，见 E16。同一理由下，"切语言同时写 `localStorage`（防 FOUC）"这一路也没做：`frontend/src/main.tsx:35` 启动时 `getLanguage()` 读库（读失败回 `""` 走默认语言），`LangSwitch` 只有 `setLanguage` + `applyLanguage` 两步——多存一份 localStorage 正是那个分叉的另一个来源；代价是首帧用 `index.html` 写死的 `zh-CN`、读到设置后才换，实测会闪一下，接受。`form`/`avatar` 两个名字实测没用到（`field` + `FieldLabel` + `FieldError` 够写表单），也见 E16。`next-themes` 按原设计装着并用着，但 jsdom 不实现 `matchMedia` 而它一挂载就调，所以测试侧要桩（见 §8 的实测加注）。

**导航**：`SidebarProvider` + inset 变体，四项 Dashboard / AI 对话 / 数据示例 / 设置，`NavLink` 驱动 active 态，可折叠；顶栏 `Breadcrumb` + `ThemeToggle` + `LangSwitch`。路由表集中在 `routes/router.tsx`，加页面只改一处。

**路由形态**：`createHashRouter`。因 v3.1.0 的 `AssetOptions` 无 SPA fallback，BrowserRouter 在产物里刷新深层路径会 404；HashRouter 零 Go 代码、不可能 404。已确认接受 URL 带 `#` 的代价。

**主题**：`next-themes` 以 `attribute="class"`、`defaultTheme="system"`、`disableTransitionOnChange` 配置；`globals.css` 写 light/dark 两套 CSS 变量（`@custom-variant dark`）；切换器为 light/dark/system 三态下拉，持久化于 `localStorage['ui-theme']`。主题**不入库**：纯 UI 偏好，入库会让每次重绘多等一次 IPC。

**i18n**：`src/i18n/locales/{zh-CN,en-US}/` 按 namespace 拆 `common nav errors settings demo chat`；检测顺序 localStorage → navigator → 回退 `zh-CN`（**此两句按原设计保留，实测都不成立，见下一条修订**）。切语言同时写 `localStorage`（防 FOUC）与调用 `SettingsService.SetLanguage`（让 Go 侧知当前语言 + 演示 JS↔Go 往返）。`document.title` 跟随路由+i18n；数字/日期走 `Intl` 按当前 locale。

> 修订（2026-11-06）：namespace 原设计七个（含 `dashboard`/`database`/`validation`），实测**六个** `common nav errors settings demo chat`——页面文案归到 `common`，校验消息是 `errors` 里的码，没有独立的 `validation` 树（E16）。"检测顺序 localStorage → navigator"原设计靠 `i18next-browser-languagedetector`，实测不装 detector（同上），语言以库里的 `ui.language` 为准。"`document.title` 跟随路由+i18n"`这句实测**不成立**并已删掉功能：v3.1.0 的窗口标题只在建窗时取 `options.Title`（`webview_window_windows.go:591`），Go 侧只有主动的 `WebviewWindow.SetTitle`，没有任何地方订阅 WebView2 的 `DocumentTitleChanged`（`grep AddDocumentTitleChanged` 只命中 COM 绑定本身、无调用方）——前端改 `document.title` 在桌面窗口里不可见。要做动态标题就在 Go 侧调 `window.SetTitle(...)`，模板不做，理由与位置写进 README"已知限制"（E11）。

**已知限制（写进 README，不假装覆盖）**：shadcn 少数内置文案硬编码英文（sidebar 折叠 tooltip、combobox 搜索框等）。本项目实际用到的组件逐个传 i18n props，不承诺 100% 覆盖。

> 修订（2026-11-06）：这句实测**只剩一处**，而且第二个例子在本仓库无处可查——`frontend/src/components/ui/sidebar.tsx:287` 与 `:290` 的同一个 `"Toggle Sidebar"`（分别给屏幕阅读器的 `aria-label` 与悬停 `title`）是唯一命中；把 `grep -rn 'aria-label=\|placeholder=' src/components/ui/ | grep -v "{"` 和 `grep -rn 'title="' src/components/ui/` 合起来看也只有那两行。原设计举的"combobox 搜索框"来自对 shadcn 组件库的一般印象，而本项目 `shadcn add` 的 19 个名字里没有 combobox（E43）。"不承诺 100% 覆盖"这句照旧成立，只是范围从"少数文案"缩到"这一处"。

## 5. 数据层

依赖：`xorm.io/xorm v1.4.3`、`modernc.org/sqlite v1.61.1`、`github.com/adrg/xdg v0.5.3`。

已核实的兼容性：`modernc.org/sqlite` 在 `init()` 中执行 `sql.Register("sqlite", ...)`（sqlite.go:56），且 xorm v1.4.3 的方言表把 `"sqlite"`、`"sqlite3"`、`"libsql"` 三个名字都映射到同一 sqlite 方言（dialects/dialect.go:323）→ `xorm.NewEngine("sqlite", dsn)` 直接成立，无需驱动名 hack。xorm 要求 go 1.20、eino 要求 go 1.18，与 go 1.26 线不冲突。

`engine.go`：单例 `*xorm.Engine`；`New(path)` 的 `path` 来自 `config.Config.DBPath`（= `<xdg DataHome>/wails-ts-ai/app.db`，xdg 只在 `config` 内使用一次），DSN 带 `busy_timeout(5000)`、`journal_mode(WAL)`、`foreign_keys(1)` → `Sync` 全部 model → 返回；`Close` 挂 `app.OnShutdown`。建库失败 fail fast（原生错误对话框 + 非零退出）（**括注里的通道按原设计保留，实测弹不出对话框，见下一条修订**），不留半死状态。

> 修订（2026-11-06）：括号里那句实测做不到——`Run()` 之前弹不出原生对话框，非 debug 构建的 wails Logger 是 `io.Discard`，生产构建还是 GUI 子系统（没有控制台），两条常规通道都是黑洞。改成 **stderr + `<DataDir>/startup-error.log` + 退出码 1**，见 plan §0.9 E5 与 README"六、数据位置与启动失败"（那里有三种可复现注入）。"不留半死状态"这句按原设计成立：失败即退出，不带半开的 engine。

> **待实测项（实施第一步就验证，不靠猜）**：modernc 的 pragma DSN 具体转义写法（`?_pragma=` 重复键形式）需在临时库上用真实 xorm 跑通后再定稿到代码里。

四张表：

| 表 | 字段 | 用途 |
|---|---|---|
| `Setting` | `key` PK, `value`, `updated_at` | 语言、AI baseURL/model/temperature、context window |
| `ChatSession` | `id`, `title`, `model`, `created_at`, `updated_at` | 对话侧栏列表 |
| `ChatMessage` | `id`, `session_id`(index), `role`, `content`, `tool_name`, `created_at` | 历史持久化 + 重放给 ADK 当上下文 |

> 加注（2026-11-06）：`tool_name` 列**保留但服务层不写**（原设计"工具调用以 `tool_name` 留痕"，实测服务层只写 user/assistant 两行，见 plan §0.9 E14）。列留着是有意的——它给"以后要把工具调用持久化"留了位置；工具芯片只活在运行期事件里，刷新后看不到，这条写进 README"AI 模块"与"已知限制"。
| `DemoItem` | `id`, `name`, `price`, `quantity`, `created_at`, `updated_at` | CRUD 演示载体，同时是 AI 工具的数据源 |

`Setting` 的键名固定为常量（定义在 `store/model/setting.go`，Go 与前端各自引用同一份字符串）：`ui.language`、`ai.base_url`、`ai.model`、`ai.temperature`、`ai.context_window`。API Key 不在其中（见 §6 密钥三级来源）。默认值：`zh-CN` / `https://api.openai.com/v1` / `gpt-4o-mini` / `0.7` / `20`——模板自带占位值，开箱即可看到设置页有内容，但无 key 时发送会命中 `ai.key_missing`。

仓储只暴露方法，不外泄 `*xorm.Engine`：`repo_settings` Get/Set/All；`repo_chat` ListSessions/CreateSession/RenameSession/DeleteSession(级联删 messages)/AppendMessage/ListMessages(最近 N)；`repo_demo` List(分页/排序/搜索)/Get/Create/Update/Delete/BatchDelete/Summary。

> 修订（2026-11-06，实测的方法名与集合）：`repo_settings` 是 Get/Set/All **+ SeedDefaults/SetAll**（`SetAll` 是设置页一次存多项的入口）；`repo_chat` 里**没有** `ListMessages`，取历史是两个方法——`RecentMessages(sessionID, limit)`（给模型重放，按 `ai.context_window` 截断）与 `AllMessages(sessionID)`（给 UI 显示整段，不被那个默认 20 截），另有 `GetSession`/`CountSessions`/`CountMessages` 供概览页（E3）。两个列表方法在空结果时都返回**空切片**而不是 `Find` 留下的 nil：nil 过 IPC 序列化成 `null`，前端 `.filter` 当场炸（E34、E36 那类"只在空库复现"的问题）。`repo_demo` 那串名字与签名按实测是 List 收 `ListQuery` 返 `*ListResult`、`BatchDelete` 返 `(int64, error)`（调用方拿"实际删掉的行数"才知道有几条早没了）。

## 6. AI 模块

依赖 `github.com/cloudwego/eino v0.9.22`（稳定版，非 `v0.10.0-alpha`）+ `github.com/cloudwego/eino-ext/components/model/openai v0.1.13`。后者实际依赖 go-openai 的 fork `meguminnnnnnnnn/go-openai v0.1.2`（`go get` 解析结果），README 需说明以免误认为官方库。

装配（签名均已核实）：

```go
cm, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
    APIKey: key, BaseURL: baseURL, Model: model, Timeout: 60 * time.Second,
})
agent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
    Name: "assistant", Instruction: sysPrompt(lang), Model: cm, MaxIterations: 8,
    ToolsConfig: adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{
        Tools: []tool.BaseTool{clockTool, demoStatsTool},
    }},
})
runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent, EnableStreaming: true})
iter := runner.Run(ctx, historyMsgs) // Query(ctx, text) 是单条便捷包装
```

ADK → Wails 事件转译（`ai/runner.go` 独占此逻辑）：

| ADK 侧 | Wails 事件 | payload |
|---|---|---|
| `Output.MessageOutput.IsStreaming` | `ai:token` | `{runId, text}` — 逐 chunk `MessageStream.Recv()` 到 `io.EOF` |
| 非流式 `Message` | `ai:token` | `{runId, text}` 一条 |
| `Role == schema.Tool` 且 `ToolName != ""` | `ai:tool` | `{runId, toolName}` → 前端"正在调用 xxx" |
| `ev.Err != nil` | `ai:error` | `{runId, code}` |
| 迭代结束且落库成功 | `ai:done` | `{runId, sessionId, messageId}` |
| `ctx` 被取消 | `ai:cancelled` | `{runId}` |

> 修订（2026-11-06 实测；2026-11-18 P3 加了 `sessionId`；原表保留在上面作为决策史）：**四个事件、不带 `runId`**，且 `ai:cancelled` 不存在——取消是 `ai:error` 里的一个码。P3 之前 payload 不带任何会话归属，那是"全局单轮"的隐性假设；现在四类事件一律带 `sessionId`（值来自 `ChatService.Send` 的参数），前端按当前会话过滤，但 Runner 仍是单轮单例——这个字段只是多窗口/后台会话的协议前置，不提供并发能力。
>
> | ADK 侧 | Wails 事件 | payload（`internal/ai/events.go` 的 JSON tag） |
> |---|---|---|
> | 流式 chunk 或非流式 `Message` 的 `Content` 非空 | `ai:token` | `TokenEvent{sessionId,delta}`（P3 前是裸 `string`） |
> | assistant 帧里出现 `ToolCalls`（且这一帧引入了新调用） | `ai:tool` | `ToolEvent{sessionId,callId,name,status,detail}`，`status=calling`；三态是 `calling`/`called`/`failed`（E9：发起与结果是两个时刻，中间有耗时） |
> | 工具结果帧（`Role == schema.Tool`） | `ai:tool` | `status=called`，`detail` 带结果摘要 |
> | `ev.Err != nil`（含 `ctx` 被取消、含工具失败） | `ai:error` | `ErrorEvent{sessionId,code,msg}`；取消的码是 `ai.run_cancelled`。**工具真失败时 ADK 不发结果帧**，Runner 先把还挂在 `pending` 的那枚 `calling` 补成 `failed` 再发这条 |
> | 本轮正常收尾（迭代结束且落库成功） | `ai:done` | `DoneEvent{sessionId}`（P3 前是 `application.Void`）。**失败路径不发**：`drive` 在 `c.fail(err)` 与落库失败两处直接 `return`，所以"DB 写失败绝不发 `ai:done`"这条承诺在事件层成立 |
>
> 三条实测细节值得记：① **空 `Content` 的 chunk 是真实存在的**（工具调用那一帧），不跳过会在前端气泡里多出空串并把"正在调用"的占位挤掉；② 真实端点把一个 `tool_call` **拆帧发**——首帧带 `id`+`name`，续帧的 `id`/`name` 都是空串、只带 `arguments` 增量，照每帧发 `calling` 会长出一枚没有名字、永不落定的幽灵芯片（E35）；③ `EnableStreaming` 只约束模型输出，不保证工具事件永远是流，所以 `variantText` 两条路都走（`internal/ai/runner.go`）。见 E12。

事件经 `application.RegisterEvent[T]("ai:token")` 等注册，bindgen 产出带类型的 `Events` API；payload 结构体集中在 `ai/events.go`。

取消：`chat_service` 持 `map[runID]context.CancelFunc` + mutex；`Stop(runID)` 取消并清理；`app.OnShutdown` 遍历取消全部在跑的 run。模板专门演示"不留泄漏 goroutine"。

> 修订（2026-11-06）：原设计是"多轮并发 + 按 runID 取消"，实测口径是**同时只允许一轮**：`Runner` 持一个 `cancel()` 闭包（`internal/ai/runner.go` 的 `start`/`end`/`Cancel`），第二次 `Send` 被前置挡成 `validation.failed`（界面上是 toast，不是排队——写进 README"已知限制"）。因此 `Stop()` **无参数**，空闲时返回 `false` 且不报错（E15）。`app.OnShutdown` 遍历取消那半句改成"进程退出时取消这一轮"。原来那句"演示不留泄漏 goroutine"仍然成立，但证据换了：不是靠 map 清理，而是靠 `drive` 顶部两个 `defer`（`defer cancel()`、`defer r.end()`，`runner.go:119-120`）加三条断言——`TestCancelEmitsRunCancelledAndDoesNotPersist`（取消后既发 `ai.run_cancelled` 也不落库）、`TestStopWhenIdle`（空闲点停止返回 false 不报错）、以及 `Busy()` 在 `Cancel()` 前后各读一次（`internal/ai/runner.go:53/62/109`）。

历史：发送前按 `Setting["ai.context_window"]`（默认 20）取最近 N 条转 `[]*schema.Message` 走 `runner.Run`；最终文本在发 `ai:done` 前落库，工具调用以 `tool_name` 留痕。被中断的 run 已收文本照样落库——README 明确标注这是有意行为。（**后两句实测都不成立，见下一条修订**）

> 修订（2026-11-06）："工具调用以 `tool_name` 留痕"实测**没做**，服务层只写 user/assistant 两行，列保留但不写（E14，与 §5 表格那条加注同一条）。"被中断的 run 已收文本照样落库"原设计**反过来**了：实测是**半截文本不落库**（E13），`TestCancelEmitsRunCancelledAndDoesNotPersist` 钉住这条，端到端也在库里查过——被中断那一轮在 `chat_messages` 里查不到。理由：半截回答会被当作历史重放给模型，下一轮它会把没说完的话当成事实接着编。要改成落库，位置在 `internal/ai/runner.go` 的 `p.Finish` 调用点（`drive` 里 `text != ""` 那一段）。README"AI 模块"与"已知限制"两处都按这个口径写。

两个示例工具：`current_time`（零 IO 的 tool calling 证明）与 `demo_stats`（调注入的 `deps.DemoStats(ctx)` 取计数/总价）。用 `utils.InferTool[T, D](name, desc, fn)` 构造（该函数不接 ctx）。

> 修订（2026-11-06）：第二个工具实测叫 **`query_items`**——按名称片段查 `DemoItem` 的 `name`/`price`/`quantity`（`internal/ai/tools.go:36-62`）。这是计划二 Task 17 的决定而非实测：`demo_stats` 那种聚合值在对话里只能证明"模型调了一次"，换不成"工具真查了库"——`query_items` 可以追问"那第二个多少钱"，链条断没断一眼看得见。入参是 `{name, limit}`，`limit` 带 `omitempty` 才有"缺省 20"的语义：eino 的反射把没带 `omitempty` 的字段一律列进 `required`，`jsonschema:"required"` 是空操作（E18）。"该函数不接 ctx"这句也反了：`InferTool` 的 `fn` **收 `context.Context`** 作为第一个参数（`tools.go` 两处都写作 `func(_ context.Context, in *...)`），工具里要做 IO 就直接能用调用链的 ctx，取消才会传到底。

密钥：三级来源 —— 环境变量 `WAILS_AI_API_KEY` → 设置页当场输入（仅存进程内存，重启失效）→ 均无则 `ChatService.Send` 前置校验返回 `ai.key_missing`，前端引导去设置页。README 写"要持久化请接系统钥匙串，不要明文入库"。

## 7. 错误处理

`apperr.Error{Code, Msg}`；码表固定 `db.init_failed` / `db.not_found` / `settings.invalid_key` / `ai.key_missing` / `ai.model_call_failed` / `ai.run_cancelled` / `ai.tool_failed`。Go 只产码不产自然语言（否则双语永远对不齐）；前端 `t('errors:<code>')`，未命中码回退显示 `Msg`，新增错误不会被静默吞掉。

> 修订（2026-11-06）：码表实测是 **8 个**，原设计少列了 `validation.failed`（E4）——必填缺失（会话标题、商品名、消息文本）、没配置 baseURL/model、已经有一轮在跑、设置项越界（temperature、contextWindow）、排序键不在白名单、`Start` 少了 emitter 都归它（实测非测试代码里 16 处调用点，`grep -rn apperr.ValidationFailed internal/ --include='*.go'`）。注意"没凭据"不归它，那是 `ai.key_missing`；`BatchDelete` 传空 id 列表也不报它，是 `repo_demo.go:189-192` 提前返回 `(0, nil)`。两棵语言树的 `errors.json` 必须与这张表逐项相等，正向由 `internal/service/locales_parity_test.go`、反向由 `frontend/src/test/locales.test.ts` 钉住，所以新增码忘了翻译会当场红（这条原设计的承诺实测成立）。

分层：启动期 fail fast；运行期 → JS promise rejection → `sonner` toast；流内 → `ai:error` 且保留已渲染内容。**DB 写失败绝不发 `ai:done`**，前端进入"已生成但未保存"警告态，避免界面与历史表不一致。

约定：service 方法一律 `(T, error)`；`session_id`/`run_id` 全部 Go 生成，前端不可伪造；绑定返回统一 struct/slice，不用 `map`（bindgen 对 map 类型推断会退化）。

## 8. 测试

必做（Go，约 200 行）：`store` 用临时文件跑真实 xorm+modernc（pragma/Sync/CRUD/级联删/窗口截断）；`ai` 的事件转译用假 `model.BaseModel`（不联网）跑通 token 流与 tool 事件；`apperr` 码表与前端 i18n key 对齐。作用是别人换 Go/换依赖时立刻发现回归。

建议（前端 vitest，约 80 行）：两棵 locale 树 key 全等；`ThemeToggle` 写 `localStorage`；四个 HashRouter 路由可渲染。

不做：桌面 E2E（性价比最低）→ 改为 README 手工验收清单。

> 修订（2026-11-06）：三句都要改。**规模**：Go 侧实测 126 个顶层测试函数（`-v` 连子测试一起数是 138 条 PASS），`internal/*/*_test.go` + `failfast_test.go` 合计 3573 行（原设计"约 200 行"差一个数量级）；前端实测 11 个测试文件、59 个用例（E38），mock 缝只有 `@/lib/api` 与 `@/lib/events` 两处，与原设计一致。**"桌面 E2E 不做"这句实测只对一半**：原生窗口确实没法自动化（没有驱动 WebView 的工具），但 `wails3 task common:build:server DEV=true` 出的 server 模式产物能在浏览器里跑同一套前端与同一条 IPC/WebSocket 通道，Task 29 的端到端验收就是这么做的（聊天流式、工具芯片、取消、CRUD、设置、主题、语言全部逐项过）。它是**一次性验收**，不是常驻门禁，所以 README 的手工清单照旧保留。**新增一条**：parity 测试是这套测试里最值钱的——`frontend/src/test/locales.test.ts`、`internal/service/locales_parity_test.go`、`internal/store/sort_keys_parity_test.go`、`internal/store/settings_keys_parity_test.go` 四张网把"码表、排序键、设置键、namespace"钉成跨语言一致，改任何一侧当场红；这几条不在原设计里。

## 9. 脚本

`wails3 dev`（内部为 `wails3 dev -config ./build/config.yml`）/ `wails3 build` / `wails3 generate bindings`；npm 侧 `dev/build/lint/typecheck`；`gofmt` + `go vet`。Windows 前提：Node ≥ 20（本机 24.9 满足）、纯 Go 驱动故无需 GCC；`go` 需 `GOTOOLCHAIN=auto` 以自动取 go1.26.10。若后续启用 `wails.yaml` 原生 YAML 构建，用 `wails3 migrate` 生成草稿并以 `wails3 config check` 校验。

> 修订（2026-11-06）：`Node ≥ 20` 这句在"能不能跑"的意义上成立，但它和项目自己声明的门槛打架：`frontend/package.json:6-8` 的 `engines.node` 是 `^22.22.2 || ^24.15.0 || >=26`（Task 21 抄 jsdom 30 那条线写进去的），本机 v24.9.0 **不在其中**——`npm install` 打 5 个包的 `EBADENGINE` 警告，`engine-strict` 默认 `false` 所以照装照跑、59 用例全绿。两个数字留一个就行：要么把 `engines` 放宽到 `>=22.12`（vitest 5 自己那条），要么把 spec 的门槛抬到 `^24.15.0`；现在的状态是"承诺比要求松，声明比要求紧"。另：`npm run test` 也是实测门之一，README"九、测试与门禁"那一串命令里 `lint` 与 `typecheck` 是分开的两道（`build` 里那条 `tsc` 不再兼管未用变量，见 E7）。

## 10. 模板复用清单（README 顶部，本项目的真正验收物）

1. 改 `go.mod` module path → 重跑 `wails3 generate bindings`
2. 改 `build/config.yml` 与 `Taskfile.yml` 里的 product 元信息（name/identifier/version），以及 `main.go` 的 `application.Options.Name/Description`
3. 改 `frontend/index.html` 标题
4. 换 `styles/globals.css` 主题变量
5. 加一屏的标准路径：`store/model` 一个结构体 + 一个 repo + 一个 service + 一个 `features/<页>` 目录 + `router.tsx` 一条路由

> 修订（2026-11-06）：这五条是骨架，**正文以 README"一、改名清单"的 9 处为准**（E17）——原清单漏了 `internal/config/config.go` 的 `AppID`（它决定数据目录名，漏了会出现"改了名字但库还在旧目录"）、`.gitignore` 里那行产物名、以及"绑定目录名跟着 module path 走，旧目录不自动消失"这一条。批量命令与自检命令也在那一节：`git grep -l "wails-ts-ai" -- ':!docs' | xargs sed -i ...` 之后跑 `git grep -n "wails-ts-ai" -- ':!docs'` 应当归零。第 5 条的"标准路径"同样以 README"四、加你自己的第一屏"那张六步表为准：它还差 `src/lib/api.ts` 的包装函数、i18n 资源树与 `ns` 登记、以及 `nav.json` 两个语言的标签——**只加 `features/` 目录不会红，只会新页面点不进去**，那是这套兜底里唯一的缺口。

## 11. 验收标准

1. `wails3 dev` 起窗口，4 个导航项可切换，刷新后仍停在当前页（HashRouter）。
2. 主题三态切换即时生效且重启保持；切英文后所有自有文案变英文，`errors:*` 有对应译文。
3. 填入有效 baseURL+model+key 后，AI 对话页逐字流式出词；工具调用时出现"正在调用 current_time"；点停止能中断且已出词入库。
4. 数据示例页完成一次增删改查 + 分页 + 搜索 + 批量删，重启后数据仍在（证明 SQLite 纯 Go 链路真通）。
5. 不配 key 时发送返回引导文案而非空白错误；拔掉 DB 路径权限时启动直接对话框失败退出。
6. `go test ./...` 与前端 `vitest run` 全绿。

> 修订（2026-11-06，逐条对应上面的编号）：
>
> 3. "点停止能中断且**已出词入库**"改成 **已出词不落库**（E13）：被中断那一轮在 `chat_messages` 里查不到，理由与改动位置见 §6 历史那条加注。"正在调用 current_time"这句实测要扩成三态芯片 `calling`/`called`/`failed`（E9），且一条 `tool_call` 被拆帧发时只能有一枚 `calling`（E35）。这条以及下面 4/5 的验收都由 README"五、AI 模块"的本地 mock 端点覆盖，**不需要任何密钥**（E10）。
> 4. 仍然成立，实测通过（含重启后数据仍在）。补充：`BatchDelete` 返回"实际删掉的行数"，前端拿它和勾选数比对才知道有几条早没了。
> 5. "启动直接对话框失败退出"实测做不到——`Run()` 之前弹不出原生对话框（E5）。口径改成 **stderr + `<DataDir>/startup-error.log` + 退出码 1**，并且有三种可复现注入（WAL 占位 / 数据目录是普通文件 / 库文件位置是目录），命令在 README"六、数据位置与启动失败"。"不配 key 时发送返回引导文案"成立（`ai.key_missing`）。
> 6. `go test ./...` 要写成 **`go test ./internal/... .`**：模板自带的 `build/ios` 没有 `func main`，`./...` 编不过（`go build ./...` 同一条，README 排查表里解释了"这不是坏了"）。前端那一侧实测是 11 个测试文件、59 个用例（E38）。
> 7.（新增一条）改名演练是这套模板真正的验收物：干净克隆里"一条 sed + 删绑定 + 重生成"之后四道门与 Go 两侧全绿、`git grep -n "wails-ts-ai" -- ':!docs'` 归零（E37）。