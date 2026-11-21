# 计划二：前端与 AI 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把计划一的 Go 底座接上一个可交付的模板前端（导航 / 主题 / 中英 / CRUD / 设置）与 Eino ADK 的流式 AI 聊天，标准是"别人克隆、改名、跑起来，然后照着现有某一页的路径加自己的第一页"。

**Architecture:** Go 侧新增 `internal/ai`（模型工厂、工具、Agent、事件转译与取消）与 `internal/service/chat_service.go`；前端全部经 Wails 绑定与注册事件与 Go 通信，HTTP 只出不进。前端以 `src/routes` 的路由表为单一事实源（导航与路由同表），业务代码按 `features/<页>` 分目录，绑定与事件只从 `src/lib/{api,events}.ts` 两个手写出口进来。

**Tech Stack:** wails3 v3.1.0 · Go 1.26 · xorm v1.4.3 + modernc.org/sqlite v1.61.1 · eino v0.9.22 (ADK) + eino-ext openai v0.1.13 · React 19 + TypeScript 5 · Vite 8 + Tailwind v4 · shadcn 4.23（style `base-nova`，底座 `@base-ui/react`）· react-router-dom 7（HashRouter）· next-themes · i18next 26 / react-i18next 17 · sonner · ESLint 10 + vitest 5。

**任务编号接续计划一，从 13 起。** 每个任务结束时仓库必须仍是绿的：`go test ./internal/...`、`npm run typecheck`、`npm run test`、`npm run lint` 都过。

---

## 0. 开工输入

> 下面每一条都带实测来源。任务正文若与这里冲突，以这里为准，除非重新跑过那条实验。
> §0.1–§0.7 是计划一 Task 12 移交的原样内容（只改编号，其中指向本文档内部的旧 §2/§5 引用一并改成 §0.x）；§0.8 是写本计划期间新增的实测；§0.9 是对 spec 的勘误，正文按 §0.9 写。

### 0.1 三条硬性事实（计划一 Task 12 指定必须钉死的）

| 项 | 结论 | 证据 |
| --- | --- | --- |
| SQLite 连接串形式 | **bare**：`file:<路径>?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)`（`internal/store/dsn.go:24`）。`file:///` 三斜线的 uri 形式同样可用，作备选 | Task 5 探针在 `modernc.org/sqlite v1.61.1` + `xorm v1.4.3` 下两种都跑通，`PRAGMA journal_mode` 回 `"wal"`、`PRAGMA foreign_keys` 回 `"1"` |
| 应用关闭钩子 | 就叫 `OnShutdown`，`application.Options` 的字段，类型 `func()`（`application_options.go:81`）；`main.go` 已在里面关库 | Task 10 Step 6 grep 命中；WAL 不关会留下 `-wal`/`-shm` 且 checkpoint 跑不完 |
| bindgen 产出目录 | `frontend/bindings/wails-ts-ai/`（module path 原样带连字符，**不是** `wails_ts_ai`）。service 绑定在 `frontend/bindings/wails-ts-ai/internal/service/{settingsservice,demoservice,statsservice}.ts`，`index.ts` 聚合导出并 `export { AIConfig, Overview }` | Task 11 实跑 `wails3 generate bindings -ts -d frontend/bindings`：`309 Packages, 4 Services, 14 Methods, 0 Enums, 7 Models, 1 Event`，无 error |

### 0.2 生成的绑定怎么用（前端侧的硬约束）

- **`npm run build` 之前必须先生成绑定**：`frontend/src/App.tsx:3` 已经 `import {GreetService} from "../bindings/wails-ts-ai"`，而 `frontend/bindings/` 是 gitignore 的生成物（`.gitignore:7`）——fresh clone 直接 `tsc` 会当场失败。
- 绑定的调用形态是 `$Call.ByID(1770134698, $in)`：**按数字 ID 调用，不是方法名字符串**。改任何 service 的方法集或签名都必须重新生成绑定，否则前端调到旧 ID。
- `@wailsio/runtime` 已在 `frontend/package.json:13`（`"3.1.0"`），生成的每个文件都 import 它；不需要新增依赖。
- 事件：`application.RegisterEvent[string]("time")` 生成 `frontend/bindings/events/index.ts` 里的 `export const Time = "time"`（当前 `main.go` 每秒 emit 一次，计划二换前端时若不再用，记得连 goroutine 一起删 → Task 23）。

### 0.3 类型契约：Go → JS 的实测形状

| Go 侧 | 生成的 TS / 过边界的 JSON | 计划二要怎么接 |
| --- | --- | --- |
| `*model.DemoItem` 作入参 | `Create(item: model$0.DemoItem \| null)` | `null` 在类型上是合法输入。Go 侧已加 nil 守卫返回 `validation.failed`（`fc51d97`），前端仍不该传 null |
| `*store.ListResult` / `*model.DemoItem` 作返回值 | `ListResult \| null` / `DemoItem \| null` | 仓储不会返回 `(nil, nil)`（缺行一律 `db.not_found`），这里的 `\| null` 是 bindgen 对指针的机械映射，按"不可能为 null"接但要写类型守卫 |
| `ListResult.Items` 空结果 | 实测序列化文本含 `"items":[]`（不是 `null`） | **数组**可以直接 `.map`，但**元素不是**——见下一行。这条由 `TestEmptyListSerializesAsJSONArray` 钉着，改仓储时别把预填空切片删掉 |
| Go 的 `[]*T` | bindgen 逐元素映射成 `(T \| null)[]`：实测 `frontend/bindings/wails-ts-ai/internal/store/models.ts:50` 的 `"items": (model$0.DemoItem \| null)[]`、`settingsservice.ts:31` 的 `All(): Promise<(model$0.Setting \| null)[]>`。`frontend/tsconfig.json:19` 是 `strict: true` | Go 侧从不往切片里塞 nil（`Create`/`Get` 拿到 nil 指针会先被 service 层挡成 `validation.failed`），这里的 `\| null` 同样是机械映射。但 `strict` 下 `.map((i) => i.name)` 会当场编译失败，得写 `(i) => i?.name` 或一进表格就收窄成非空数组 |
| `ListQuery.sort` 的取值 | 是**库列名（snake_case）**，不是 JSON 字段名：白名单 `repo_demo.go:36` = `id`/`name`/`price`/`quantity`/`created_at`；同一个字段的 JSON 是 `createdAt`（`model/demo.go:10`） | 列头排序直接把 TS 属性名传过去会吃 `validation.failed`。前端要有一张"列 → 排序键"映射表；`updated_at` 不在白名单里 |
| `DemoService.Create` 的返回 | `Promise<void>`（`demoservice.ts:37`）。Go 侧 `Insert(item)` 会把自增 id 写回入参结构体（`repo_demo.go:151`），但方法只返回 `error`，那个对象不回前端 | 新建之后前端拿不到 id，Task 27 的口径：创建成功后重新 `List` 并回到第 1 页按所选排序刷新，不做"按 name 找回"（重名合法，见 `model/demo.go` 无唯一约束）。**不改 `Create` 的签名**——改签名要重生成全部绑定 ID（§0.2），为一个模板功能不值得 |
| `error` 过边界 | `*apperr.Error` 本体序列化成 `{"Code":"...","Msg":"..."}`；被 `fmt.Errorf("%w")` 包裹后是 `{}` | service 层已全量透传 `*apperr.Error`。前端按 `t('errors:'+Code)` 取文案，未命中回退显示 `Msg`；JS 侧码在 `err.cause.Code`、`message` 只有 `Msg`，完整链路见 §0.8 H |
| `time.Time` | 实测 JSON 是 `"2026-11-05T02:08:39+08:00"`（带偏移的 RFC3339，不是无时区的"裸 UTC"） | JS `new Date(s)` 直接可得；日期/数字展示按 spec §i18n 走 `Intl` |

### 0.4 spec 与代码的分叉（择一修正，别两边都改）

1. spec 第 118 行写 `repo_chat ... ListMessages(最近 N)`，代码里叫 **`RecentMessages(sessionID, limit)`**（`internal/store/repo_chat.go:131`）。改名或改 spec，但计划二所有引用只能有一个名字。
2. spec 第 163 行的码表**缺 `validation.failed`**（`apperr.go:13` 定义了，Task 9 的排序白名单与 Task 10 的 `SetAIConfig`/nil 守卫都会产）。补 locales 时要把这个码带上，否则前端命中未登记码只能显示英文 `Msg`。
3. 另记一条来自 Task 8 评审的决定：写失败统一报 `db.init_failed`，码表冻结不改，改的是计划二的中文文案（写成"数据库操作失败"这种能覆盖写的措辞）。
4. **spec §5 承诺"建库失败 fail fast（原生错误对话框 + 非零退出）"，代码里只有 `log.Fatalf`**（`main.go:36`、`main.go:42`；spec 第 104 行的承诺 + 第 195 行验收项 5"拔掉 DB 路径权限时启动直接对话框失败退出"）。生产构建里这条不只是"没对话框"，是**完全静默**：`build/windows/Taskfile.yml:60` 的非 DEV 分支带 `-ldflags="-w -s -H windowsgui"`，GUI 子系统没有控制台，日志进黑洞（`wails3 task build -dry DEV=true` 实测不带这个 flag，所以 `task dev` 下看得见——只有交付出去的 exe 有问题）。
   - 要按 spec 补对话框，先读这条实测：wails v3.1.0 的 dialog API **在 `App.Run()` 之前弹不出来**——它自己的测试注释写着 "A dialog asked for before Run cannot be shown: main-thread work is queued until Run replays it, and the goroutine asking is usually the one that would have called Run"，调用会立刻返回并经由 `Options.WarningHandler` 报一条警告（`pkg/application/dialogs_before_run_test.go:9-13`、`:48`）。
   - 三个选项：① 降级为"非零退出 + stderr"（最省）；② 启动失败时写一条到 `cfg.DataDir` 的日志文件再退出；③ 真按 spec 做，先起 App 再无窗弹（重，且要验事件循环能自己退出）。**本计划选 ②**（§0.9 E5），理由见 §0.8 F。

### 0.5 计划一明确推迟的项（谁先需要，谁把口径定在服务层）

| 推迟项 | 现状 | 计划二要做的事 |
| --- | --- | --- |
| `SetAIConfig` 四次写不原子 | 已文档化（`settings_service.go` 方法注释），并有"拒绝即不落库"的测试（`554171f`） | 设置页保存路径要事务化；`SettingsRepo` 目前没有多键写接口 → **Task 15** |
| `BatchDelete` 超 SQLite 32766 绑定参数 | 实测 32766 通过、32767 报 `too many SQL variables`，错误码仍是 `db.init_failed`；分批刻意没做（部分失败语义未定义） | 分批仍不做（语义没定就不假装实现）。Task 27 在表格页把单次勾选限制在 500 条以内，超限时前端直接提示，不去撞那条数据库错误 **（2026-11-05 加注：500 守卫不写了。Task 27 的表格是服务端分页、每页 `PAGE_SIZE = 20`，且每次 `query` 变化（翻页/排序/搜索）都清空勾选——单次删除最多 20 个 id，32766 上限结构性够不着，写一条永远触发不了的守卫反而误导。测例 `database.test.tsx` 里"翻页清空勾选"那条钉住这个前提。）** |
| `StatsService.Overview()` 用 `Chat.ListSessions()` + `len()` 数会话 | 服务层重演了一次仓储的 COUNT 语义（模板量级无害） | 加 `ChatRepo.CountSessions`，与 `CountMessages` 对称 → **Task 14** |
| JS 传 `null` 是否真反序列化成 Go nil | **未验证**。已知的是生成的 TS 类型允许 null，且无守卫时 Go 侧 panic（库外副本实测） | Task 20 的验收步骤用 `DemoService.Create(null)` / `Update(null)` 在真前端里量一次：如果 Go 收到的是零值结构体而不是 nil，service 层的 nil 守卫就形同虚设，需要补"零值名"检查。**（2026-11-05 加注：这条已按源码链关闭，见 §0.8 I——Go 收到的就是 nil，不需要补零值检查；另外 Task 20 只做绑定与安全门、没有真前端调用点，所以原文里"Task 20 量一次"这句作废，实测口径改由 §0.8 I 的三段源码承担。）** |
| `SettingsService.Language()` **没有回落** | 直接透传 `Settings.Get`，缺行返回 `("", nil)`（`repo_settings.go:41`）；写路径的 `SetLanguage` 才校验白名单 | i18n 初始化必须自己对 `""` 和非法值兜底：库里的值可能被手工改成任意字符串（例如 `fr-FR`），Go 读路径不校验 → **Task 24** |
| 四张表**没有任何 FK 约束**，`foreign_keys(1)` 当前无约束可管 | `chat_message.session_id` 只是普通 `index` 列（`model/chat.go:16`）；级联删消息靠 `repo_chat.go:47` 的手写事务。DSN 那条 pragma 本身实测生效（`TestNewActuallyAppliesPragmas` 断 `PRAGMA foreign_keys` 回 `"1"`） | 本轮不动：聊天页删会话继续走手写事务。若将来要改数据库级级联，先实测 `engine.Sync` 会不会给**已存在**的表补约束（模板用户的库可能已经建好了），别假设它会 |

### 0.6 环境与构建的坑（每条都实测过）

- **Go 1.26 是硬下限**：`modernc.org/sqlite@v1.61.1/go.mod` 与 wails v3.1.0 都声明 `go 1.26.0`；本机靠 `GOTOOLCHAIN=auto` 自动拉（实测 GOROOT 落在 `GOMODCACHE/golang.org/toolchain@...go1.26.0...`）。离线或代理不可达的 fresh clone 会在拉 toolchain 这步失败，**降低 go.mod 里的 directive 没用**。
- **`go build ./...` 必红不是坏了**：模板的 `build/ios` 里没有 `func main`（`main_ios.go:22` 只是调用 `main()`，且被 `//go:build ios` 排除）。编桌面二进制用 `go build .`；`go test ./internal/...` 与 `go vet ./internal/... .` 实测干净。
- **谁会跑 `go mod tidy`（本条改过两次，这是 `-dry` 实测版）**：`wails3 build`、`task build`、`task dev`、`task generate:bindings` **都会**。实测 `wails3 task build -dry` 打印的第一行即 `task: [windows:common:go:mod:tidy] go mod tidy`（链路：`build/config.yml:54` 的 blocking `wails3 build DEV=true` → 根 `Taskfile.yml:25` `{{.GOOS}}:build` → `build/windows/Taskfile.yml:37` `deps: common:go:mod:tidy` → `build/Taskfile.yml:4`）。**只有单独跑 `wails3 generate bindings` 不 tidy**（Task 11 的 `go.mod`/`go.sum` md5 前后逐字节相同，那条仍成立）。
  - 两个已被推翻的版本都别信：① 计划一原文"`task dev`/`wails3 build`/`task generate:bindings` 会 tidy"（结论碰巧对，当时只看了 `generate:bindings` 一处）；② Task 12 写 README 时的"`task dev`/`wails3 build` 不 tidy"——那次只 grep Go 源码里的 `exec.Command("go", "mod", "tidy")`（唯一命中 `internal/templates/templates.go:732`，调用者同文件 `:592` 即 `wails3 init`），**漏了 Taskfile 这条 shell-out 路径**。教训：查"谁执行了某命令"要同时看 Go 源码和 Taskfile。
  - 对本计划的实际影响：**fresh clone 第一步 `npm install && task dev` 就会联网跑 tidy**，本机 sumdb 不可达时卡死在 `verifying module`，先 `export GOSUMDB=sum.golang.org`。另：go-task 是 wails3 的内置依赖（`github.com/wailsapp/task/v3`），`wails3 task <name>` 进程内执行 Taskfile，**没有 `task` 二进制也能跑**（本机就没装，所以上面用 `wails3 task` 形式实测）。
  - 收尾时 tidy 过一次：`go.mod` 里 xorm/sqlite/xdg 从 `// indirect` 升成直接 require、`go.sum` +48 行——说明计划一期间没人跑过 tidy，也说明**任何前端跑 `task dev` 都可能把工作区弄脏**，提交前先 `git diff go.mod go.sum`。
- **本机 sumdb 不可达**：`GOSUMDB=sum.golang.google.cn` 连不上，命令前加 `GOSUMDB=sum.golang.org` 走 goproxy.cn 中继；**不要**用 `GOSUMDB=off` 或 `GOPRIVATE=*` 绕过校验。
- **`core.autocrlf=true` 的机器上 `gofmt -l` 会假报警（已用 `.gitattributes` 治住）**：仓库里的 `.go` blob 全是 LF，但 checkout 把工作区落成 CRLF，于是 README 那条 `gofmt -l internal/ main.go` 对全新克隆必然列出所有文件。实测：删掉 `.gitattributes` 后 32 个 `.go` 全被列出，加回 `*.go text eol=lf` 并 `git add --renormalize .` 之后 blob 一字未变、gofmt 归零。**别顺手把这条 attribute 删了**，也别在 Windows 上把 `.go` 转成 CRLF 提交。
- **`.gitignore` 两处未锚定**：`:3` 的 `bin` 会连带忽略任意层级的 `bin/`（如 `scripts/bin/deploy.sh`），要引入此类脚本先改成 `/bin`；`*.db` 会吞掉 `internal/store/testdata/*.db` 这类合法 fixture，所以测试一律用 `t.TempDir()`，不要往 testdata 放 `.db`。
- **`npm run build` 会删掉 `frontend/dist/.gitkeep`**：vite 默认 `emptyOutDir`。要么在 build 后置步骤恢复，要么换个不受 emptyOutDir 影响的位置。
- **复用改名清单**：`go.mod` 的 `module`、`internal/config` 的 `AppID`、`frontend/bindings` 的 import 路径三处必须同步，否则 embed 与 bindgen 各指一头。

### 0.7 安全约束（不可协商）

- AI Key 只从环境变量 `WAILS_AI_API_KEY` 读（`internal/config`），计划二可加**内存覆盖**，但**绝不入库**：`settings` 表里没有 key 键，`SettingsService.All()` 由 `repo_settings.go` 的白名单封闭，并有 `TestSettingsDumpCarriesNoCredentials`（正则扫 `api.?key|secret|token|password|credential`）钉着。
- Key **不得**成为任何注册服务的导出字段或返回值——Wails 会把导出字段序列化给前端。`main.go:48` 的注释写明它届时只能作 `ChatService` 的构造参数。
- Task 11 Step 2b 是可机检的守卫：`grep -rniE "AIAPIKey|api_key|apikey|api.?key" frontend/bindings/` 必须无输出。命中就是有服务把 `Config` 或密钥字段暴露成了返回值。**注意这条守卫也会命中注释**：bindgen 把 Go 的类型注释原样抄进生成的 `.ts`（`demoservice.ts` 顶部就是），所以绑定层里的类型与包注释**不能出现 "API Key"/"api_key"/"AIAPIKey" 字样**，一律写"凭据"。
- README 建议用户用操作系统密钥串而不是明文文件存 key。

### 0.8 计划二撰写期间新增的实测（2026-11-05）

> 库外探针：`E:\ai_workspace\probe-shadcn`（前端惯用法与测试链）、`E:\ai_workspace\probe-eino`（ADK 事件形状、取消、工具错误、mock 服务端）、`E:\ai_workspace\probe-init`（fresh-clone 路径上的 shadcn 初始化全流程）。
> 这些实验都在仓库外跑过，正文按这里写；要推翻任何一条，先在对应探针重跑。

#### A. Tailwind / shadcn 的落地顺序是可测的，顺序错了走不动

- `npx shadcn@latest init` 在裸的 wails react 模板上**不会**帮你装 Tailwind：实测（`probe-init/frontend`）依次报 `Validating Tailwind CSS ✖`、`Validating import alias ✖`，然后 `No Tailwind CSS configuration found at ...\frontend` + `Could not find valid path aliases or package imports for init`，**不写任何文件**（`components.json` 都不生成）。所以 Task 21 必须先做：装 `tailwindcss@^4 @tailwindcss/vite@^4` → 建 `src/styles/globals.css`（内容 `@import "tailwindcss";`）→ vite 加 `tailwindcss()` 插件与 `@` alias → tsconfig 加 `baseUrl` + `paths`。
- 非交互参数实测：`npx shadcn@latest init -y -b base -p nova --css-variables` 一次过，不问任何问题。`-b base` 是组件库（base/radix/aria），`-p nova` 是 preset；**`-p base-nova` 会被拒**（`Invalid preset: base-nova. Available presets: nova, vega, maia, lyra, mira, luma, sera, rhea`）；只给 `-b base` 不给 `-p` 会卡在 `? Which preset would you like to use?`。写进 `components.json` 的 `"style": "base-nova"` 是这两个参数组合出来的结果。
- init 自动装依赖并落文件。实测新增进 `dependencies`：`@base-ui/react @fontsource-variable/geist class-variance-authority cn lucide-react shadcn tw-animate-css`；新增文件 `src/lib/utils.ts`，内容就是 `export { cn } from "cn"`——base-nova 的 `cn` 来自 npm 包 `cn`，不是本地 `clsx`+`tailwind-merge` 拼接；同时把 `src/styles/globals.css` 改写成 `@import "tailwindcss"` + `@import "tw-animate-css"` + `@import "shadcn/tailwind.css"` + `@import "@fontsource-variable/geist"` + `@custom-variant dark (&:is(.dark *))` + `@theme inline` 令牌表。
- `components.json` 实测内容（Task 21 的期望产物）：`style: base-nova`、`tailwind.css: src/styles/globals.css`、`tailwind.config: ""`（Tailwind v4 没有配置文件）、`baseColor: neutral`、`cssVariables: true`、`aliases.ui: @/components/ui`、`iconLibrary: lucide`、`menuColor: default`、`menuAccent: subtle`。
- **`globals.css` 生成之后没人 import**：init 只写文件，不改 `main.tsx`/`index.html`。wails 模板的 `index.html` 链的是 `/style.css`（`public/style.css`），于是一个像素都不生效。Task 22 必须在 `src/main.tsx` 里 `import "@/styles/globals.css"`，并删掉 `index.html` 的 `<link rel="stylesheet" href="/style.css">` 与 `<div class="bg">`。
- 组件名实测可加（`npx shadcn@latest add -y <list>`）：`button card badge input textarea select dialog field table tooltip dropdown-menu separator scroll-area sidebar sheet sonner skeleton alert empty` 全部命中，另外 `field` 会顺带生成 `label.tsx`。产物在 `src/components/ui/*.tsx`，实测共 20 个文件。
- **tooltip 有前置条件**：CLI 加完提示 "Remember to wrap your app with the `TooltipProvider` component"。`SidebarMenuButton` 的 `tooltip` 属性依赖它，Task 23 的 provider 树必须有 `<TooltipProvider>`。
- **`noUnusedLocals: true` 与生成物互斥**：`src/components/ui/scroll-area.tsx:3` 有 `import * as React from "react"` 但没用到 `React`，`tsc` 直接 TS6133，于是 fresh clone 的 `npm run build` 必红（不是我们写坏的）。实测把它置 `false` 之后 tsc 与 vite build 全绿，并把"未用变量"这道门挪到 ESLint——用变异验证 ESLint 确实还抓得住：往 `src/` 塞 `const unusedProbeCheck = 1;`，`npx eslint src` 报 `'unusedProbeCheck' is assigned a value but never used`，删掉恢复零输出。
- scratch 全链路基线实测（React 19 + Tailwind v4 + base-nova + 20 个组件 + 仓库生成的 `bindings/` 一起）：`npx tsc -p tsconfig.json --noEmit` 退出 0；`npx vite build --mode production` 成功，`✓ 47 modules transformed`，产物 `dist/index.html 0.52 kB` + `dist/assets/index-*.js 251.02 kB`（gzip 79.04 kB），`✓ built in 162ms`。

#### B. Base UI（`@base-ui/react`）惯用法：`render`，不是 `asChild`

- spec 里所有 Radix 味道（`asChild`）一律换成 Base UI 的 `render={<Child/>}`。实测编译通过的一组（`probe-shadcn/src/IdiomProbe.tsx`，tsc 零错误）：
  - `DropdownMenuTrigger render={<Button variant="outline" size="icon" aria-label="theme" />}`，children 照常写在触发器标签里。
  - `TooltipTrigger render={<span/>}`；`SidebarMenuButton render={<NavLink to={...}/>}` 配 `isActive={...}` 与 `tooltip={...}`。
  - `Select`：导出的 `Select` 就是 `SelectPrimitive.Root`，受控写法 `items={...} value={...} onValueChange={...}`；`onValueChange` 回调参数可能是 `null`（清空），要先收窄再用。
  - `DropdownMenuRadioGroup value / onValueChange` + `DropdownMenuRadioItem value`（主题三选一走这条，实测在 jsdom 里点得动，见 C）。它的类型实测在 `node_modules/@base-ui/react/menu/radio-group/MenuRadioGroup.d.ts`：`onValueChange?: (value: any, eventDetails) => void`——回调拿到的就是被点那个 `DropdownMenuRadioItem` 的 `value`，不会出现"整组被清空"，所以这里**不需要** null 收窄；上一行 Select 的 null 收窄是 Select 自己的实测，别照搬过来。把回调参数标成 `string` 即可（探针 `ProbeThemeToggle.tsx` 就是这么写过并跑通的）。
  - `Dialog open / onOpenChange`；`Field` + `FieldLabel` + `FieldError` + `Input` 组表单。
- 生成的 `components/ui/*.tsx` 里到处是 `data-slot="..."`，样式靠 `data-*` 属性选择器（如 `data-[variant=destructive]`）。自定义时改 `className`，不要覆盖内部结构。
- **React 必须升到 19**：React 18.2 + base-nova 实测控制台炸 `Warning: Function components cannot be given refs. Attempts to access this ref will fail. Check the render method of 'MenuTrigger'. at Button (ui/button.tsx:38)`——Base UI 要往触发器传 ref。升到 `react@19.3.1 @types/react@19.3.0` 后：tsc 过、vitest 5 个用例过、`vite build` 过、警告消失。

#### C. 测试链与它的坑

- `vitest@5` + `jsdom@30` + `@testing-library/react@16` 里 **`@testing-library/dom` 必须显式装**：否则每个 suite 收集阶段就 `Error: Cannot find package '@testing-library/dom' imported from .../@testing-library/jest-dom/dist/vitest.mjs`，实测 3 个 suite 全挂。
- jsdom 不实现 `matchMedia`，而 `next-themes` 依赖它 → `src/test/setup.ts` 打桩（可用的桩见 Task 21），并 `afterEach(cleanup)`。
- **Base UI 的菜单在 jsdom 里点得动**（这是选型依据，不是假设）：`userEvent.click(trigger)` → `await screen.findByRole("menuitemradio", { name: "深色" })` → click → 断 `localStorage.getItem("ui-theme") === "dark"` 且 `document.documentElement.classList.contains("dark")`。probe 里实测通过。所以主题/语言切换写成真交互测试，不退化成"只测纯函数"。
- 路由测试用 `createHashRouter` + `RouterProvider`，每条用例先设 `window.location.hash`：实测 `#/` 渲染概览页、`#/database` 直接渲染数据页（HashRouter 的深层路由不需要服务端回退，这正是模板选它的理由）。
- locale 对齐测试用"摊平两棵树比 key"（递归 `flatten` + `sort()` 比 `toEqual`），实测通过。
- 配置文件别用 `__dirname`：`vitest.config.ts` 在 `configLoader: 'native'` 下报 `__dirname is not available ... Use import.meta.dirname instead`。统一写 `path.resolve(import.meta.dirname, "./src")`（要 `@types/node`）。
- `jsdom@30.1.3` 在本机 Node 24.9.0 上给 `EBADENGINE` 警告（它声明 `^22.22.2 || ^24.15.0 || >=26`），只是警告、测试照跑。README 要写清 `npm run test` 需要 Node ≥ 24.15（或 22.22.2）。
- ESLint 10 用 flat config（`eslint.config.mjs`）：`ignores` 必须含 `bindings/**` 与 `src/components/ui/**`（都是生成物），`js.configs.recommended` + `tseslint.configs.recommended`，`languageOptions.globals: globals.browser`，`@typescript-eslint/no-explicit-any: off`（绑定层要接 `{Code,Msg}` 这种未知形状，禁 any 只会逼人写 `as`）。
- **本机 npm 配置不等于 fresh clone**：`~/.npmrc` 里有 `legacy-peer-deps=true` 与 `registry=https://registry.npmmirror.com`。前者会在本机吞掉所有 peer 依赖冲突，后者只影响速度。**任何"peer 冲突"的结论都不能在本机下**，要在干净环境或加 `--strict-peer-deps` 复现。项目自带的 `frontend/.npmrc` 有 `minimum-release-age=10080`（npm 不认，pnpm/bun 认，留着无害且前瞻，别删）。

#### D. eino v0.9.22 ADK：事件形状、取消、工具错误、假模型

- **一轮带工具的运行产生 3 个事件**（`EnableStreaming: true`，实测打印）：

  | # | `Output.MessageOutput` | 说明 |
  | --- | --- | --- |
  | 1 | `role="assistant" toolName="" IsStreaming=true`，流里 1 条 chunk，`Content` 为空但 `ToolCalls` 非空 | 模型要求调工具 → 发 `ai:tool` 的 `calling` |
  | 2 | `role="tool" toolName="current_time" IsStreaming=false`，`Message.Content` 是工具返回的 JSON 文本 | **工具事件是非流式的**，不用排空/关流 → 发 `ai:tool` 的 `called` |
  | 3 | `role="assistant" IsStreaming=true`，流里 4 条 chunk | 最终回答 → 逐 token 发 `ai:token` |

  `EnableStreaming=false` 时实测同样 3 个事件，只是 1/3 的消息直接在 `mv.Message` 上（`msg=""` / `msg="generated-done"`）。
- **assistant 流里的 chunk 可以是空文本**（工具调用那一帧），拼接时必须跳过 `Content == ""`，否则前端气泡里多空串、还会把"正在调用"的占位挤掉。
- **假模型可以完全离线跑通整条 ADK**（`probe-eino/fake_test.go`，PASS）：实现 `model.ToolCallingChatModel` 的 `WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error)`（返回自己即可）、`Generate`、`Stream`；`Stream` 用 `schema.StreamReaderFromArray([]*schema.Message{...})` 造流。断言"拿到 tool 事件"且 token 拼出 `"库存 42 件"`，实测通过 → spec §8 的"事件翻译层可测"落得了地。
- **工具返回错误的形状**（`probe-eino/apperrshape_test.go`，PASS）：工具里 `return nil, apperr.New(apperr.AIToolFailed, ...)` 会**中断整轮运行**，迭代器给一个 `ev.Err`，文本形如 `[NodeRunError] failed to stream tool call p1: [LocalFunc] failed to invoke tool, toolName=fails_with_apperr, err=sqlite: no such table`；此时 `ev.Output == nil`（错误分支不能读消息），但 **`errors.As(ev.Err, &*apperr.Error)` 是 `true`、`apperr.Code(ev.Err)` 取回 `"ai.tool_failed"`**——错误链被 `%w` 保住了。反过来错误文本里**不含**码字符串（实测 `文本含原码=false`），所以按文本分类必错，只能按码。
- **取消语义两条路可分**（`probe-eino/cancelprobe`，A/B/C/D 四个用例实测）：
  - 普通 `context.WithCancel`（runCtx 传给 `runner.Run(runCtx, msgs)`）：`ev.Err` 一律 `errors.Is(err, context.Canceled)` = **true**、`errors.As(&*adk.CancelError)` = false。流式途中取消时 `MessageStream.Recv()` 先返回 `context canceled`（`is(Canceled)=true`），紧接着 `ev.Err` 为 `[NodeRunError] context canceled`，然后迭代器自己关闭（B 用例：event#1 收到 2 条 chunk 后中断，event#2 报错，`-- iterator closed after 2 events`）。
  - run-option `adk.WithCancel()`：`Recv()` 返回 `stream canceled`（`is(Canceled)=`**false**），错误事件是 `agent canceled: mode=0, escalated=false`，`errors.As(&*adk.CancelError)` = true、`Mode=0`。
  - **本计划选第一条**（普通 ctx）：只需一个 `cancel()` 闭包，不引 run-option，错误分类简单，且实测迭代器会自己收尾。
- **真 SSE 链路不需要密钥就能验收**（`probe-eino/mock/openai-server.mjs` + `mockserver_test.go`，PASS）：`openai.NewChatModel` 指向 `http://127.0.0.1:8791/v1`，mock 用 `text/event-stream` 回 `chat.completion.chunk`，工具调用拆两帧发 `delta.tool_calls`（第一帧带 `index/id/type/function.name`，第二帧带 `function.arguments`），末帧 `finish_reason: "tool_calls"` + `data: [DONE]`。实测：工具真被调到（`search="" limit=5`，参数解析正确）、`toolEvents=[query_items]`、token 拼出 `"库存 42 件"`。Task 29 的端到端验收就靠它。顺带实测：连不上时 `ev.Err` 是 `[NodeRunError] Post "http://...": dial tcp ... connectex: ...`，同样是"错误事件 + `Output=nil`"形状；探针第一版用 `NewChatModel` 当探活是**假阳性**（它不发请求），要 `net.DialTimeout` 等端口。
- `openai.ChatModelConfig` 字段类型实测：`Temperature *float32`（**不是** float64——要 `temp := float32(x); &temp`）、`Timeout time.Duration`、`BaseURL string`、`Model string`、`APIKey string`。
- `utils.InferTool` 对**零字段入参结构体**可用（`emptytool_test.go`，PASS，推出来的 `params` 是 `{}`），所以"无参数工具"（`current_time`）不用改设计。带参入参的 JSON Schema 实测形状：`{"properties":{"text":{"description":"...","type":"string"}},"additionalProperties":false,"required":["text"],"type":"object"}`——描述来自 `jsonschema_description:"..."`。⚠️ 这句里"`required` 来自 tag `jsonschema:"required"`"是当时的误读：探针那个结构体只有一个字段且没带 omitempty，两种规则给出的结果一样，分不出来。执行 Task 17 时用两字段结构体重测，结论见 §0.9 E18（required 实际由"没带 `json:,omitempty`"决定）。

#### E. Wails 事件与 Emitter 的边界

- `Emit` 的签名是 `func (em *EventManager) Emit(name string, data ...any) bool`（`event_manager.go:31`）：1 个参数就是 `event.Data`，0 个参数是 `nil`，多于 1 个变成切片。返回值是"事件是否被 hook 取消"，**不是**成功与否；类型不匹配时错误进 `globalApplication.handleError` 并**取消事件**，不 panic。
- **注册过的事件做严格类型校验**（`events.go:339` 起 `validateCustomEvent`）：`reflect.TypeOf(event.Data) == typ`，官方注释写着 "Data types are matched exactly and no conversion is performed"。`RegisterEvent[ai.ToolEvent]("ai:tool")` 之后 emit 一个 `map[string]any` 是发不出去的。
- **`RegisterEvent` 的事件名可以用别的包里的常量**，实测：`application.RegisterEvent[string](ai.EventProbe)`（`EventProbe = "probe2:evt"` 定义在 `internal/ai`）→ 生成 `export const Probe2Evt = "probe2:evt"`；包内常量同样有效（`probe:evt` → `ProbeEvt`）。于是 Go 侧能保持单一事实源（名字常量放 `internal/ai/events.go`），不用在 `main.go` 重复字面量。
- **但注册调用必须直接写在 `init()` 里**：官方注释 "It is recommended to call RegisterEvent directly, with constant arguments, and only from init functions. Indirect calls or instantiations are not discoverable by the binding generator"（`events.go:317-326`）。
- 生成物实测（探针跑过三轮 `wails3 generate bindings`）：
  - 事件名里的冒号 → 常量按段 PascalCase：`ai:token` → `AiToken`、`ai:tool` → `AiTool`、`ai:done` → `AiDone`、`ai:error` → `AiError`，落在 `frontend/bindings/events/index.ts`。
  - `RegisterEvent[application.Void]("ai:done")` → `eventdata.d.ts` 里 `"ai:done": void`，且 `eventcreate.ts` **不**给它注册 create 函数。
  - 结构体 payload（`internal/ai` 里的）→ 额外生成 `frontend/bindings/wails-ts-ai/internal/ai/{models.ts,index.ts}`，`eventdata.d.ts` 里 `"ai:tool": ai$0.ProbeToolEvent`，`eventcreate.ts` 里 `"ai:tool": $$createType0 = ai$0.ProbeToolEvent.createFrom`。计数从 `7 Models, 1 Event` 变 `9 Models, 5 Events`。
  - 类型增强写进 `declare module "@wailsio/runtime" { namespace Events { interface CustomEvents { ... } } }`，所以前端 `Events.On(AiToken, cb)` 的 `cb` 参数 `.data` 是 `string`、`Events.On(AiTool, cb)` 的是 `ToolEvent`——**不用手写 any**。前端只引用生成的常量，不写事件名字面量。
- **`application.Get()` 在 `application.New()` 之前是 nil**：`Get()` 就是 `return globalApplication`（`application.go:41`），而 `globalApplication` 要到 `New()` 里才赋值（`application.go:54`）；再细一层，`result.customEventProcessor = NewWailsEventProcessor(...)` 是 `New()` 走到 `application.go:71` 才做的，在那之前调 `Event.Emit` 会摸到 nil 处理器。而 `main.go` 现在在 `New()` **之前**就构造服务（`:45-47`）。结论：**给 `internal/ai` 的 Emitter 必须惰性**——`Emit` 在被调用时才 `application.Get()`，不能在构造时抓引用（实现见 Task 20 的 `emitter.go`）。
- `App.Run()` 之前弹不出原生对话框（`dialogs_before_run_test.go:9-13`、`:48`），见 §0.4-4。
- **构建产物没有 index.html 时应用照启动**：实测 `frontend/dist` 只有 `.gitkeep` 时 `go build . && ./app.exe` 窗口能开、事件循环正常，asset server 每个请求打一条 `ERR [AssetFileServerFS] Unable to handle request url=/ err=no 'index.html' could be found in your Assets fs.FS`。也就是说"忘了 `npm run build`"的表现是**白窗 + 日志报错**，不是启动失败——README 排查表要写这条（Task 29）。

#### F. 启动失败路径：两条可复现注入，以及为什么必须有日志文件

- **`XDG_DATA_HOME` 在 Windows 上生效**（`adrg/xdg v0.5.3`：实测把它指到临时目录，`config.Load()` 就在那儿建了 `wails-ts-ai/` 并开出库）→ 故障注入不必碰 `%AppData%`，验收也能全在临时目录里做。
- **注入一（store 打不开）**：`mkdir -p $XDG/wails-ts-ai/app.db-wal`（把 WAL side 文件占成目录）→ 当前 `log.Fatalf` 版本实测输出 `database init failed (db.init_failed): unable to open database file (526)`，**退出码 1**。
- **注入二（config 建目录失败）**：把 `$XDG/wails-ts-ai` 建成普通文件 → 实测 `config: mkdir ...: The system cannot find the path specified.`，**退出码 1**。
- **反例，别用**：把 `app.db` 本身建成目录**不会失败**——实测照常启动。想做建库失败的演示就用上面两种。**（2026-11-06 加注：这条反例已不成立，现在同样非零退出，见 §0.9 E36。）**
- **为什么 stderr 不够**：生产构建带 `-H windowsgui`（§0.4-4）没有控制台；且 wails 自己的 Logger 在非 debug 模式下直接丢弃——实测源码 `application.go:60-64`：`if result.isDebugMode { ... } else { result.Logger = slog.New(slog.NewTextHandler(io.Discard, nil)) }`。两条通道都是黑洞，所以 Task 13 把失败原因同时写进 `<DataDir>/startup-error.log`（spec 的承诺按 §0.9 E5 改）。

#### G. 本机跑不了 `-race`

- **`go test -race` 在这台 Windows 机器上构建失败**：实测报 `runtime/cgo: C:\Program Files\Go\pkg\tool\windows_amd64\cgo.exe: exit status 2`（没装 gcc/mingw），结果是 `FAIL probe-eino [build failed]`——注意它不是测试失败，是**编译不过**，所以别把它误读成"竞态检查抓到了问题"。
- **影响**：Task 19/20 的并发与取消测试一律用 `go test`（不带 `-race`）作主门。`-race` 列成**可选加跑**：谁哪天装了 gcc，就补跑一次 `go test -race ./internal/ai/ ./internal/service/`，跑不过再回来说话。计划正文里凡是提到 `-race` 的地方都按这个口径写。
- **替代手段**：Runner 的状态机测试改成确定性的（Task 19 用 `hangModel` 把 `Start` 卡在运行中，当场断言 `Busy` 为真），不靠调度运气，也不需要 race detector 才能成立。

#### H. 错误过到 JS 之后的形状：码在 `err.cause`，不在 `message` 里

前端要按 `t('errors:<code>')` 取文案，先得能拿到 code。源码链路（wails v3.1.0 + `@wailsio/runtime` 3.1.0 逐段读过）：

- Go 侧：service 返回的 `error` 进 `bindings.go:426-435`，组装成 `CallError{ Message: errors.Join(errorOutputs...).Error(), Cause: b.marshalError(err), Kind: RuntimeError }`；单个错误时 `Cause` 直接是那一块的 `json.RawMessage`。
- `defaultMarshalError` 是 `json.Marshal(&err)`（`bindings.go:466-473`）——`*apperr.Error` 没有 json tag，所以 `Cause` 就是 `{"Code":"db.not_found","Msg":"..."}`（键名大写，和 §0.3 那行一致）。
- JS 侧：`runtime.js:128-148` 读 `!response.ok` 的 JSON，按 `json.kind` 构造 `new RuntimeError(json.message)`，然后 `err.cause = json.cause`，再 `throw`。
- **结论（写进 `src/lib/errors.ts` 的依据）**：捕获到的是 `Error` 子类，`err.name === "RuntimeError"`；`err.message` 等于 apperr 的 `Msg`（`errors.Join` 单个元素不加换行）；**码只能从 `err.cause.Code` 取**。`cause` 可能是 `{}`（被 `%w` 包裹过的错误，§0.3），也可能是参数解析失败的 `TypeError`（`bindings.go:374`，`Cause` 是另一段 marshal）——所以取值一律用 `typeof === "string"` 收窄，取不到就回退显示 `message`。
- 因为 `cause` 的形状来自 Go 的结构体字段名，**改 apperr 的字段名等于改前端契约**，`src/lib/errors.ts` 里那两处 `"Code"`/`"Msg"` 字面量旁边要留着这条说明。

#### I. JS 传 `null` 给 `*T` 入参：Go 收到的确实是 nil 指针（源码三段链，逐段可查）

§0.5 把这条列为"未验证"，现在按源码链关掉，三段都有出处：

1. JS：`internal/runtime/desktop/@wailsio/runtime/src/calls.ts:138` 的 `ByID(methodID, ...args)` 只是把参数原样交给 `Call({ methodID, args })`；整个消息体由 `runtime.ts:158` 的 `JSON.stringify(body)` 序列化——`null` 到 Go 那边就是字面量 `null`。
2. Go 收：`pkg/application/bindings.go:21` 的 `Args []json.RawMessage`，每个参数是一段**未解析的 JSON 文本**，此时还没有任何类型信息。
3. Go 转：`bindings.go:369-380` 对每个参数做 `value := reflect.New(b.Inputs[i].ReflectType)` 再 `json.Unmarshal(arg, value.Interface())`。`Inputs` 取自被绑方法自己的签名，所以 `Create(item *model.DemoItem)` 的 `ReflectType` 是 `*model.DemoItem`，`value.Interface()` 是 `**model.DemoItem`；`encoding/json` 对 `null` 的定义就是"把目标置为零值"，于是指针保持 nil，`value.Elem()` 传进方法即 nil。

⇒ **service 层的 `item == nil` 守卫真的会触发**，`internal/service/service_test.go:341` 钉的 `Create(nil) → validation.failed` 就是这条链的终点。前端不需要为"null 会不会变成零值结构体"额外兜底。

顺带记一个区分方法（不改代码也能验证）：nil 走 service 守卫，Msg 是 `"item is required"`；万一哪天真收到零值结构体，走的是 repo 守卫（`repo_demo.go` 的 `strings.TrimSpace(item.Name) == ""`），Msg 是 `"name is required"`。两者都返 `validation.failed`，**只有 `Msg` 不同**——想跑一次真前端确认，看 toast 里那句英文即可。

**所以 Task 27 的口径**：绑定层的 `Create(item | null)` 只是 bindgen 对指针的机械映射，我们自己的 `src/lib/api.ts` 把入参收成非空 `DemoItem`，null 那条路在类型上就不存在，因此不写"防 null"的运行时代码。§0.5 那条推迟项至此关闭。

### 0.9 勘误（spec 的这里按本节改，正文一律按本节写）

| # | spec 的说法 | 实测结论 | 影响 |
| --- | --- | --- | --- |
| E1 | shadcn 组件用 Radix 底座、`asChild` 传递 | 用户选定 **Base UI（CLI 新默认）**：`init -b base -p nova` 出 `base-nova`，惯用法是 `render={<Child/>}`，没有 `asChild` | Task 21–28 所有组件代码；spec 的组件片段要重写 |
| E2 | 表格用 `@tanstack/react-table` | v9.3.1 主入口**没有** `useReactTable/getCoreRowModel/flexRender/createColumnHelper`（TS2724；`createColumnHelper` 还要 2 个类型参数 TS2558），其自带的 `skills/getting-started/SKILL.md` 写的是新 API（`useTable` + `tableFeatures`），v8 那套只挂在 `/legacy`。数据侧本来就是服务端分页/排序/搜索 | **不装 react-table**，表格手写（Task 27）。少一个依赖、少一套概念 |
| E3 | `repo_chat.ListMessages(最近 N)` | 代码是 `RecentMessages(sessionID, limit)`；聊天页还要一条不限条数的 `AllMessages`（给 UI 显示整段历史） | 命名统一（Task 14），spec 改文字 |
| E4 | 码表 7 个码 | `apperr.go` 有 8 个，含 `validation.failed` | locales `errors.json` 必须 8 项，Task 24 有跨语言 parity 测试 |
| E5 | 建库失败"原生错误对话框 + 非零退出" | 对话框在 `Run()` 前弹不出来（`dialogs_before_run_test.go:9-13`）；非 debug 的 wails Logger 是 `io.Discard`（`application.go:60-64`）；生产构建还是 GUI 子系统 | 改成 **"写 `<DataDir>/startup-error.log` + stderr + 非零退出"**（Task 13）。两条注入路径已实测，给验收用（§0.8 F） |
| E6 | React 18.2（模板自带） | React 18 + base-nova 触发 `Function components cannot be given refs ... 'MenuTrigger'` | 升 React 19.3.1（Task 21），§0.8 B 有全套验证 |
| E7 | `noUnusedLocals: true` 是够用的静态门 | 生成物 `scroll-area.tsx:3` 立刻 TS6133，fresh clone 的 `npm run build` 必红 | 置 `false`，未用变量交给 ESLint（§0.8 A 有变异验证）（Task 21） |
| E8 | 模板 `package.json` 的脚本就够 | 只有 `dev/build:dev/build/preview`，没有 lint/typecheck/test，而 `build` 里的 `tsc` 一跑就撞 E7 | 脚本重排：`dev`、`typecheck`、`lint`、`test`、`build`、`preview`（Task 21） |
| E9 | 工具调用在"发起"时就显示"已调用" | 发起与结果是两个事件（§0.8 D 的形状表），中间有耗时 | 状态字段 `calling`/`called`/`failed`，文案分别是"正在调用 X"/"已调用 X"/"调用失败"（Task 18、Task 28） |
| E10 | AI 验收要真实密钥 | 本地 mock OpenAI 端点能把整条链路跑通（§0.8 D 末条，实测 PASS） | Task 29 的验收自带 `scripts/mock-openai-server.mjs`，不依赖任何密钥；真密钥只在 README 里作为"接真模型"的一步 |
| E11 | `document.title` 跟随路由 + i18n（spec 第 93 行） | 原生窗口标题只在建窗时取 `options.Title`（`webview_window_windows.go:591` 是 Windows 上唯一一次写标题栏文本；Go 侧改它的入口只有 `WebviewWindow.SetTitle` → `impl.setTitle`，`webview_window.go:443`）。整个 v3.1.0 **没有任何地方订阅 WebView2 的 `DocumentTitleChanged`**：`grep -rn AddDocumentTitleChanged` 只命中 `internal/webview2/` 里的 COM 绑定自身，零调用方（`pkg/application/browser_window.go:110` 那个 `SetTitle` 是 dev-browser 模式的空实现，`return b`，别把它当证据） | **不做**（前端改了窗口也不动，写出来是死代码）。README「已知限制」给出口：要动态标题就在 Go 侧调 `window.SetTitle(...)`；spec 那句由 Task 29 Step 8 删 |
| E12 | 事件表六行，payload 一律带 `runId`，另有独立事件 `ai:cancelled` 与 `ai:done {sessionId,messageId}` | 定案是 4 个事件、无 runId：`ai:token` string、`ai:tool` `ToolEvent{callId,name,status,detail}`、`ai:error` `ErrorEvent{code,msg}`、`ai:done` void（`application.Void`，不带货）。取消不是第五个事件，而是 `ai:error` 里 `code = ai.run_cancelled`——`classify()` 第一个分支就是 `errors.Is(err, context.Canceled)`（Task 19） | spec 第 144–149 行整张表重写（Task 29 Step 8）；正文按 Task 18/19/28 |
| E13 | 「被中断的 run 已收文本**照样落库**——README 明确标注这是有意行为」，以及验收第 3 条「点停止能中断且已出词入库」 | 口径相反：`RunParams.Finish` 只在拿到完整文本时调用，取消与出错都不调 ⇒ **半截文本不落库**（Task 19 的注释就写着这条）。理由不是省事：半截回答会被当历史重放给模型，界面上还会留一条"自己没写完"的行 | spec 第 155、193 行改文字；README「已知限制」写这条 + 想改成落库的位置（`internal/ai/runner.go` 的 `Finish` 调用点） |
| E14 | 「工具调用以 `tool_name` 留痕」 | 列和参数都在（`model/chat.go:20` 的 `ToolName`、`repo_chat.go:105` 的 `AppendMessage(..., toolName)`），但服务层只写 user/assistant 两行、toolName 一律空串（Task 20 的 `Send` 与 `Finish` 两处）⇒ 历史表里没有工具行，芯片只活在运行期事件里，刷新就没了 | spec 第 155 行删这半句、第 113 行加注；README 写清"想留痕就在 Runner 的 tool 分支多调一次 AppendMessage，模板不做" |
| E15 | 取消实现：`map[runID]context.CancelFunc` + mutex、`Stop(runID)`、`OnShutdown` 遍历取消全部在跑的 run | 同时只允许一轮（第二次 `Start`/`Send` 直接拿 `validation.failed`，Task 19/20 各有一条测例钉它），所以状态就是一个 `cancel()` 闭包；`Stop()` 无参，空闲时返回 `false` 且不报错。map 版要解决的是"多轮并发"，而模板明确拒绝并发——留着只会让人以为支持并发 | spec 第 153 行改文字；正文按 Task 19/20 |
| E16 | §4 的组件与依赖清单：`... form ... avatar`、`@tanstack/react-table`、namespace 拆 `common nav dashboard chat database settings validation`、`i18next-browser-languagedetector` | 实际 `shadcn add` 命中 19 个名字（§0.8 A 那条清单，产出 20 个文件——`field` 顺带生成 `label.tsx`），没有 `form`/`avatar`（`field` + `FieldLabel` + `FieldError` 够写表单）；react-table 见 E2；namespace 六个 `common nav errors settings demo chat`（页面文案在 `common`，校验消息走 `errors` 的码，没有独立 `validation` 树）；语言以库里的设置为准，不装 detector（Task 23 的理由：装了反而多一条"到底谁说了算"的分叉） | spec 第 85、93 行按实测改文字（Task 29 Step 8） |
| E17 | §10 的改名清单 5 条 | 实测 9 处：`go.mod` 的 module、13 个 `.go` 文件里的 import 路径、`config.go:13` 的 `AppID`、`main.go:52/53/80`、`Taskfile.yml:4` 的 `APP_NAME`、`build/config.yml` 的 `info:` 段（改完要跑 `wails3 task common:update:build-assets`）、`frontend/index.html:8`、`frontend/package.json:2`（现在还是官方模板的 `react-ts-latest`）、重新生成绑定后 `src/lib/{api,events}.ts` 的两处 import | README 顶部按 9 处写，并给一条 `git grep -l \| xargs sed` 的批量命令与 `git grep -n` 自检（Task 29 Step 7） |
| E18 | 工具入参的 required 由 `jsonschema:"required"` 决定（本计划 Task 17 原文） | 实测 `utils.InferTool` 的反射来自 `github.com/eino-contrib/jsonschema`，规则是"**没带 `json:"...,omitempty"` 的字段一律进 required**"（`reflect.go:112`）：给 `Name` 加 `jsonschema:"required"` 是空操作，给 `Limit` 加 `jsonschema:"optional"` 不起作用，两种写法下推出来的都是 `required:["name","limit"]`；只有把 Limit 改成 `json:"limit,omitempty"` 才拿到 `required:["name"]` | Task 17 的实现按 omitempty 写，并由 `TestQueryItemsToolSchemaShape` 钉住（删掉 omitempty 会变红，实测）；`TestCurrentTimeToolHasNoRequiredArguments` 一并从"`json.Marshal(ParamsOneOf)` 非空"改成读 `ToJSONSchema()` 的 properties/required |
| E19 | `json.Marshal(def.ParamsOneOf)` 可以用来断言 schema | 它**恒为 `{}`**（`schema.ParamsOneOf` 没有导出字段），非空断言永远成立——原计划那条测试是空断言 | 走 `def.ParamsOneOf.ToJSONSchema()` 再序列化（Task 17 的 `toolSchema` 助手） |
| E20 | Task 17 测试里 `f.gotName, f.gotLimit, f.err = name, limit, f.err`；实现里 `tools.go` import `encoding/json` | 前者被 `go vet` 判红（`self-assignment of f.err`，且 `-tests=false` 也不豁免），后者未被使用（编译器直接拒） | 已按上面的代码块修正；本表保留原写法是为了记下"计划文本自己过不了门"这件事 |
| E21 | Task 19 原文：`Start` 不校验 `Emitter`；`classify` 只要 `errors.As` 取到码就补一条 failed 芯片；兜底分支无测例 | 评审后的变异实测（仓库外副本，逐条改完即还原）：① 传 nil `Emitter` 时 `drive` 的 goroutine 在 `collector.handle` 里 nil 指针 panic，**当场打死整个进程**（要 sleep 到那条 goroutine 跑起来才复现）；② 删掉 `consume` 里 role=tool 之后的 `c.pending = ToolEvent{}`，原文的 22 条测试全绿——工具已经 called、随后整轮因别的原因失败时，会拿上一轮那条 calling 补出一枚无主的 failed 芯片；③ 把兜底的 `AIModelCall` 改成 `AIKeyMissing`、把 `code == "" → DBInitFailed` 改成别的码，套件同样全绿：这两条分支零覆盖 | 已按上面的代码块修正：`Start` 先挡 nil `Emitter`（转成 `validation.failed` 的返回错误）；`classify` 只在 `pending.Status == calling` 时补 failed；新增 5 条测例（`TestClassifyPlainErrorFallsBackToModelCall`、`TestNoFailedChipAfterCompletedTool`、`TestStartRejectsNilEmitter`、`TestFinishUncodedErrorGetsDBCode`、`TestClipCapsToolDetail`），六处变异逐个复现转红。`internal/ai` 从 22 条到 27 条 |

| E22 | Task 19 阶段二（质量评审后）：`classify` 把 `ae.Msg` 原文塞进芯片的 `detail`；`Start` 原样返回 `NewAgent` 的裸错误；`collector` 只有一条 `pending` | ① `events.go` 把 `detail` 的上限写成载荷契约，而这里塞的是工具/供应商原文，实测可能整段包住响应体；② 实测 `NewAgent` 传 nil 模型 → adk 报 `agent 'Model' is required`，那是裸 error，过 Wails 边界序列化成 `{}`（`apperr.go` 注释那条实测），而 Task 20 的 `Send` 就是 `return svc.runner.Start(...)`——前端只拿到一条 `t('errors:')` 查不到的空消息；③ `compose/tool_node.go:212` 的 `ExecuteSequentially` 缺省 false ⇒ 同一帧多个 tool_calls 并行执行，第二条 calling 芯片没有归属，整轮失败时它停在「正在调用」 | 已修：`classify` 改用 `clip(ae.Msg)` 塞 `detail`（`ai:error` 的 `msg` 保持原文，那是给人看的诊断；芯片只用来认"哪个工具、大概为什么"）；`Start` 把 `NewAgent` 的错误包成 `validation.failed`；README「已知限制」补并行工具芯片这一条。测例：`TestRunEmitsFailedToolEventAndCodedError` 加超长消息断言、新增 `TestStartCodesAgentConstructionFailure`，`internal/ai` 从 27 条到 28 条，两条变异各自转红 |
| E23 | Task 20：守卫正则 `grep -rniE "AIAPIKey|api_key|apikey"`；`Send` 先 `AppendMessage(user)` 再让 `Runner.Start` 挡并发；`envCredential` 直接存进字段 | ① 带空格的 `API Key` 抓不到——实测命中 `frontend/bindings/wails-ts-ai/internal/service/settingsservice.ts:29`（bindgen 把 Go 文档注释原样抄进 `.ts`）；② 并发时用户那一行已经落库，留下一条没有回答的记录，下次整段重放给模型；③ 环境变量里填空格等于没填，`HasCredential` 会报「有凭据」，`Send` 带着纯空白去建模型，错误落到 `ai.model_call_failed` 而不是 `ai.key_missing` | 已修：正则加宽为 `grep -rniE "AIAPIKey|api_key|apikey|api.?key"`，被绑定的注释一律写「凭据」，重生成绑定后窄门宽门都 `grep-exit=1`；`Send` 在任何写库之前先查 `svc.runner.Busy()`（Runner 自己那道口也留着）；`NewChatService` 存 `strings.TrimSpace(envCredential)`。测例：`TestSendWhileRunningIsRejected` 加 `Messages(second.ID)` 长度为 0 的断言、`TestHasAndSetCredential` 加空白环境变量断言；两处变异在仓库外副本各打红一条。评审另提的 6 条（缺 `.Error()`、码被吞成 `db.not_found`、`busy` 在最后一次 Emit 前清、`main.go:39` 不可达、`(bool, error)` 绑成 `Promise<[boolean, error]>`、`Send` 忽略 Temperature/ContextN）逐条复核后**都不在当前代码里复现**（生成绑定实测是 `Promise<boolean>`），未采纳 |

| E24 | Task 21 Step 10 的变异探针 `export const probeExport = unusedProbeCheck;`；`eslint.config.mjs` 的 `ignores` 四项；Files 未列 `package-lock.json`；本任务移交说明里写"本机 Node v24.18.0" | ① 探针**假绿**：那行 `export` 读取了变量，它并非"未用"，ESLint 正确地闭嘴（实测 `lint-exit=0`）——§0.8 A 只塞 `const unusedProbeCheck = 1;` 的写法才对；② 计划给的 `ignores` 让 Step 9 的 `npm run lint` 过不了：`npx eslint --no-ignore src/App.tsx` 在 `58:9` 报 `prefer-const`（`let n = name \|\| 'anonymous'`），而 `src/App.tsx` 要到 Task 23 才删、本任务不许动它；③ `frontend/package-lock.json` 此前**既未跟踪也未忽略**（`git check-ignore` 只命中 `frontend/node_modules`），Step 11 的 `git add` 直接成功、无需 `-f`；④ `node -v` 实测 **v24.9.0**（低于项目 `engines` 的 `^24.15.0`），所以 `EBADENGINE` 的第一条来自项目自己的 engines，不只是 jsdom | 已按实测修正：探针导出行改成 `= 2`，并补两条对照（`const _unused = 1;` → `exit 0` 证明 `^_` 逃生口有效；同一份未用变量在 `npm run typecheck` 下也 `exit 0` 证明这道门真的从 tsc 挪到了 ESLint）；`ignores` 加 `"src/App.tsx"` 并在 Task 23 Step 9 记下"删它时一并删掉这条 ignore"；Files 补 lockfile 一行；Step 9 额外记 `npm run build` 实测退出 0（`vite 8.3.6`、48 modules、`postbuild` 写回 `dist/.gitkeep` 后 `git status` 干净） |

| E25 | Task 21 Step 1 的 `scripts` 没有 `build:dev`（官方模板有）；`tsconfig.json` 的 `"types": ["node"]` / `noImplicitAny: false` / `include: ["src","bindings"]`；`vitest.config.ts` 的 `include: ["src/**/*.test.{ts,tsx}"]` | ① `build/Taskfile.yml:98` 在 `DEV=true` 时把 `SCRIPT` 选成 `build:dev`，`:114` 执行 `npm run {{.SCRIPT}} -q`，而 `build:server DEV=true`（`:251`）与 `run:server`（`:270`）都走这条路——脚本被删掉后 `npm run build:dev` 报 `Missing script: "build:dev"`，四条门全绿照不出这个坑；② `include` 只认 `.test` 时，一个断言必挂的 `src/test/x.spec.ts` 被静默跳过（实测 `1 passed`、exit 0）；③ 两个配置文件不在 `include` 里，往里塞 `const bad: number = "s"` 既不过 `tsc` 也不被 `eslint` 拦（ESLint 不做类型检查）；④ `types: ["node"]` 让 `src/probe_buf.ts` 里的 `Buffer.alloc(1)` 过 typecheck、过 lint、进产物，只在浏览器运行时炸；⑤ `noImplicitAny: false` 是从官方模板继承的（计划未记理由），实测改成 `true` 后 typecheck 仍绿，而注释却写着"strict 保持开" | 已按实测修正：补回 `"build:dev": "npm run typecheck && vite build --minify false --mode development"` 与 `postbuild:dev`（npm 的 post 钩子对带冒号的脚本名同样生效，实测会跑）；`include` 改成 `src/**/*.{test,spec}.{ts,tsx}`；③④ 的两种"显然修法"互相冲突（把配置文件塞进同一个 program 会让 node 的全局声明传染整个 `src`），所以拆成两个 program：新建 `frontend/tsconfig.node.json`（`extends` 本 tsconfig、只改 `types` 与 `include`），`typecheck` 跑两遍，`src` 那个 program 的 `types` 置空；`noImplicitAny` 开回 `true`。Step 10 加了一张四探针表，每条各红一次、还原后回绿。评审同时核实了两件曾被怀疑的事：jsdom 30.1.3 确实没有 `matchMedia`（桩成立），`afterEach(cleanup)` 在未开 `globals` 时仍必需 |

| E26 | Task 21 的 Files 与步骤里没有 `frontend/src/styles/globals.css`（尽管 §0.8 A 写着"Task 21 必须先建它"）；Task 22 Step 3 只数了"20 个 `.tsx`"、Step 6 的 `git add` 清单没有 `frontend/src/hooks/` | 实测：照 Task 21 原样做完再跑 Task 22 Step 1，`npx shadcn@latest init -y -b base -p nova --css-variables` 退出 1，报 `Validating Tailwind CSS. Found v4` + `No Tailwind CSS configuration found at ...\frontend`，而且**一个文件都不写**（`components.json` 也没生成，`git status` 当时为空）——依赖装了不够，CLI 扫的是那个 CSS 入口；补上一行 `@import "tailwindcss";` 后同一条命令各步全 ✔。另一半：`add sidebar` 顺带生成 `src/hooks/use-mobile.ts`，`sidebar.tsx:9` 直接 `import { useIsMobile } from "@/hooks/use-mobile"`，不提交它 fresh clone 的 typecheck/build 当场红 | Task 21 加 Step 4b（一行占位，写明"不要在这里手写令牌"）并把该文件补进 Files 与 Step 11 的 `git add`；Task 22 的 Files、Step 3 Expected、Step 6 清单各补 `src/hooks/` |

| E27 | Task 22 的 Step 5 没提"旧演示页会失去样式"；计划没记录 `shadcn` 这个包名是**运行期样式依赖**；`globals.css` 里没有 `color-scheme`；`cn` 有两个入口 | 实测：产物 CSS 里 `.brand`/`.greet`/`.toast` 命中数 `0`（`public/style.css` 不再被链、Tailwind 的 `.container` 是它自己的工具类），所以 Task 22→23 之间旧页是裸 HTML、toast 变常驻文本块；`globals.css:3` 的 `@import "shadcn/tailwind.css"` 读的是 `node_modules/shadcn/dist/tailwind.css`（16340 字节，提供 `@custom-variant data-open` 等变体）；`grep -c color-scheme dist/assets/index-*.css` → `0`，深色切换后原生滚动条与表单控件底色不跟随；`src/components/ui/` 里 19 个文件 `import { cn } from "cn"`，`src/lib/utils.ts`（`export { cn } from "cn"`）在计划后段只被用一次。**同时证伪两条怀疑**：`is(.dark *)` 在产物里 25 处（dark variant 接线正确），geist 5 个 unicode 子集全进包（约 76 KB，是取舍不是缺陷） | Task 22 Step 5 写明中间态与"不要把 `<link href="/style.css">` 加回去（会和 preflight 打架）"、并记下 `shadcn` 必须留在 `dependencies`；Task 25 开头加"先补 `color-scheme`"一条；`cn` 两种入口维持现状（生成物按 CLI 原样、我们的代码走 `@/lib/utils`），Task 29 的 README 不动它；6 个 ui 文件里的 `"use client"` 是 shadcn 原样生成、Vite 下是死指令，不要手改 |
| E28 | Task 24 Step 9 的 `bootstrap()` 写成 `let stored = ""` 再在 `catch { stored = "" }` 里重赋一次；Step 5 的 Expected 写"资源树已存在但 `errors` 还没挂进 i18n，也会在这一步暴露" | ① catch 里那次赋值被 ESLint `no-useless-assignment` 当场判红（实测 `npm run lint` → `src/main.tsx 33:7 error The value assigned to 'stored' is not used in subsequent statements`，1 problem），而 Step 10 的五道门里 lint 必须过；② `locales.test.ts` 那 4 条资源树用例走 `import.meta.glob` **直接读文件、不经过 i18n 实例**，所以 namespace 忘了挂进 `i18n/index.ts` 时它们照样绿——Step 5 实测就是 `4 passed` + 只有 `applyLanguage` 那条红，"没挂进实例"根本没在这一步暴露 | 已按实测修正：`bootstrap` 改成 `const stored = await getLanguage().catch(() => "")`（语义相同，代码注释写明为什么不用 try/catch）。"挂没挂进实例"这条门实际由 `errors.test.ts` 的 3 条 `errorMessage` 用例守（它们经 `i18n.exists`/`i18n.t`）⇒ Task 26/27/28 若真新增 namespace，得各写一条**经实例取词**的用例，别指望 glob 那 4 条 |
| E29 | Task 25 Step 1 的 `renderToggle()` 内部又清一遍 `localStorage.removeItem("ui-theme")` 和 `<html>` 的 class；Step 2 与 Step 7 的 Expected 分别写成 `Failed to load @/components/ThemeToggle`、`Cannot find module '@/lib/format'` | ① 第三条用例先 `localStorage.setItem("ui-theme", "dark")` 再调 `renderToggle()`，而后者把刚写入的值当场抹掉 ⇒ `theme` 回到 "system"、`aria-checked` 期望 "true" 必红——**这条用例按计划写出来是自我拆台的**。复位只归 `beforeEach` 一处后 3 条全过；再拿变异确认门是活的：`value={theme ?? "system"}` 改成常量 `value="system"` 时**只**红第三条（前两条照过），与计划对这条用例的定性一致。② 实际的失败文案是 vite 的 `Failed to resolve import "@/components/ThemeToggle" from "src/test/theme.test.tsx"`，两条 Expected 的字串都不是计划写的那样（失败点相同，别拿字串去匹配判红） | Step 1 的 `renderToggle` 不再清 storage，注释写明"为什么复位只在 beforeEach"；Step 3 的 color-scheme 修法实测：`:root`/`.dark` 各补一行后 `grep -c color-scheme dist/assets/index-*.css` 从 E27 记的 `0` 变 `1`。Task 25 全门：23 passed、typecheck/lint 无输出、`npm run build` 出 `index-*.css` 与 `index-*.js` |
| E30 | Task 26 Step 3 的 CredentialCard 两条用例：`Array.from(screen.querySelectorAll("input"))`；第二条用例连着两次 `render(<CredentialCard />)` 之后才 `findByRole("button", { name: "清空覆盖" })` | ① RTL 10 的 `screen` 对象**没有** `querySelectorAll`（实测 `TypeError: screen.querySelectorAll is not a function`，注释里那句"返回类型由标签名推成 HTMLInputElement"是对的，错的只是宿主）；② `cleanup` 只跑在用例之间，同一条用例里的第二次 render 会与第一棵树叠在 `document` 上，那条 `findByRole` 实测报 `Found multiple elements with the role "button" and name "清空覆盖"`（两条都活着，各自的"清空覆盖"都在） | ① 改成 `document.querySelectorAll("input")`；② 第一次 `render` 接住返回值，在第二次 render 前 `first.unmount()`，代码注释写明"cleanup 只在用例之间跑"。第一条用例保留两棵树（它要的同时看见"未配置"和"已配置"）。Step 5b 那条新门按计划先红一次（`settings 有资源文件但没挂进 i18n`）、挂上 `ns` 后 6 条全过；Step 8 变异 `ai.model`→`ai.mode` 同时报"缺设置键"和"有库里不存在的键"两条，还原逐字节一致。Task 26 全门：31 passed、typecheck/lint/build 干净、宽守卫 `grep -rniE "AIAPIKey|api_key|apikey|api.?key" frontend/bindings/` 命中 0 |
| E31 | Task 27 Step 3 把 `(T\|null)[]` 的收窄只写在 `api.ts` 的 `onlyItems` 里，Step 8 的 `load` 直接 `setRows(await listDemo(...))`；三条翻页用例先 `render` 再 `api.listDemo.mockResolvedValue({ total: 60 })`；删除用例断 `screen.findByText("已删除 1 条，另有 1 条已不存在")`；断言写作 `api.listDemo.mock.calls.at(-1)?.[0]` | ① 页面测试 mock 的正是 `@/lib/api` 这一层，`onlyItems` 被一起换掉 ⇒ 塞进 `items` 的 null 直达 `rows.items.map`，实测 `TypeError: Cannot read properties of null (reading 'name')` 且 vitest 记一条 Unhandled Error（不是"少渲染一行"，是整页炸）；② `pages` 由**已加载**的 `rows.total` 算，首屏吃的是 `beforeEach` 的 `total: 2` ⇒ `pages === 1` ⇒ "下一页"`disabled`、点击不发请求，实测断言拿到 `{ page: 1, size: 20, sort: 'id', … }`（3 条用例同一个形状）；③ `Toaster` 挂在 `AppShell`，测试只渲染页面本体时 toast 根本不进 DOM ⇒ `findByText` 1000ms 超时；④ `Array.prototype.at` 是 ES2022 而 `tsconfig.json` 的 `lib` 是 `["ES2020","DOM","DOM.Iterable"]` ⇒ typecheck 报 `TS2550: Property 'at' does not exist on type 'any[][]'`（4 处） | ① 页面在 ingest 处再挡一次（`const items: (DemoItem \| null)[] = result.items` 后过滤），注释写明"api.ts 收窄过，但测试绕得过那一层"——`onlyItems` 留在 api.ts，它仍是真实路径的类型来源；② `total: 60` 的 mock 移到 `renderPage()` 之前，注释写明 disabled 条件的算法；③ 加 `renderPage()`（页面 + `<Toaster position="top-center"/>`），保持"断用户看得见的文案"这一意图；④ 测试里写 `lastListQuery()` 取 `calls[calls.length - 1]?.[0]`，**不为测试放宽 `lib`**。计划自己的预测全部命中：Step 1 红在"读 columns.ts 失败"、Step 2 后绿、Step 4 `3 passed`、Step 5 九条全红（占位页）、Step 6 后 `locales.test.ts` 那条注册门按计划红一次（`demo 有资源文件但没挂进 i18n`）再转绿、Step 9 `43 passed`、Step 10 变异报的正是那两条（`缺库里的可排序列：created_at` + `前端有 4 个排序键 [id name price quantity]，库里白名单有 5 个`），还原逐字节一致。另补测反方向：`price: "price"`→`"prize"` 同时报"有库里不许排的列：prize"和"缺 price"两条。Task 27 全门：`go test ./internal/...` 六包 ok、`gofmt -l`/`go vet` 无输出、typecheck/lint 无输出、43 passed、build 出 dist（673 kB 单 chunk 警告是既有现象）、凭据守卫命中 0 |
| E32 | Task 28 Step 1 的 Expected 写 `Cannot find module '@/features/chat/reducer'`；Step 7 的换行用例写作 `user.type(box(), "第一行{Shift>}{/Enter}第二行")`；Step 12 说这次变异只有 `reducer.test.ts` 那条 `toHaveLength(1)` 看得见 | ① 实际的失败串是 vite 的 `Failed to resolve import "@/features/chat/reducer" from "src/test/reducer.test.ts"`（与 E29 同一形状，别拿字串匹配判红）；② `{/Enter}` 是**只放开**、不产生字符，textarea 实测停在"第一行第二行" ⇒ `toHaveValue("第一行\n第二行")` 必红，写全"按下 Shift→按 Enter→放开 Shift"（`{Shift>}{Enter}{/Shift}`）才插进换行，而页面那条 `!event.shiftKey` 守卫本身是对的；③ 把 `findIndex((chip) => chip.callId === action.chip.callId)` 换成 `findIndex(() => false)` 后，红的不是只有 `reducer.test.ts`（`expected [...] to have a length of 1 but got 2`）——`chat.test.tsx` 同时红一条（`1 failed \| 7 passed`） | ① 按"解析不到 import"认定 Step 1 的红；② 测试改用 `{Shift>}{Enter}{/Shift}` 并注释写明 `{/Enter}` 的语义；③ 芯片去重同时在纯函数与页面两缝上有断言，比计划的自评多一道。计划其余预测全部命中：Step 2 的 8 passed、Step 7 的 8 条全红（占位页）、Step 10 的 8 passed；Step 6 之前那条注册门按计划红一次（`chat 有资源文件但没挂进 i18n`）后转绿；Step 11 全门 **59 passed** = 43 + 8 + 8，typecheck/lint 无输出、build 出 dist、`go test ./internal/...` 六包 ok、`gofmt -l`/`go vet` 无输出、凭据守卫命中 0；Step 12 的变异还原逐字节一致 |
| E33 | Task 29 Step 1 的 `mock-openai-server.mjs` 里 `pickTool`（本文档 8014-8020 行）用关键词分派：`时间\|几点` → `current_time`，`库存\|商品\|价格\|查询` → `query_items`，其余 `return null`；Step 2 的验收样例与 README §五、Step 9 的 grep 都用"苹果"这一句，Expected #1 要求出 `query_items` 芯片 | ① "苹果"四个字面关键词一个都不命中 ⇒ 走 `return null` ⇒ 纯流式回答，芯片永远不出——**计划自带的样例触发不了计划自带的验收**，而芯片演示是 Step 3 第 4 行的前置。② Git Bash 的 `curl -d '{"messages":[…]}'` 把内联非 ASCII 按 **GBK 字节**发出（`python -c` 同样中招），mock 侧 JSON 解析出 mojibake，实测回显 `"name":"ƻ??"`、`tool=-`，看起来像"mock 不认工具"，其实是命令行编码。 | ① mock 的规则改成**默认查商品**、只有命中 `随便说说\|闲聊\|别查\|不要查\|不用查` 才 `return null`（`scripts/mock-openai-server.mjs:18-22`，文件头注释写明理由与本文档行号）。这样"两条路径各用一句话触发"的原设计目标仍然成立，只是把触发词从"必须提到商品"挪到否定侧——真模型场景里用户本来就说商品名，不预设关键词更贴近真实。② 端到端所有 `curl` 一律写 UTF-8 到临时文件再 `--data-binary @文件`，不内联非 ASCII；README 的 mock 段落同样按这条写。 |
| E34 | §0.8 与 README 的绑定命令只有一种形状（`wails3 generate bindings -ts -d frontend/bindings`），且 `api.ts` 的 `onlyRows`（E31 时还叫 `onlyItems`）收窄 `(T\|null)[]` 就够——class 模式生成的 `$Create.Array` 会把 `null` 兜成 `[]`，所以"空库返回 nil 切片"看着无害 | `task dev`/`task build`/`task common:build:server` 走的是 `-i`（`build/Taskfile.yml:191`），同一份 Go 代码在 interface 模式下把切片字段生成成**真的可空** `(T\|null)[] \| null`：`DEV=true` 的构建在 `api.ts:81/108/124` 红三条类型错误（本机 `npm run build` 用 class 模式，永远看不见）。同时 `repo_chat.ListSessions` 用 gorm `Find`，空库留 nil 过边界序列化成 `null`，前端 `.filter` 当场炸——**只在零会话的新库里复现**，老库测不出来 | ① `onlyRows`/`onlyItems` 的入参放宽到 `(T\|null)[] \| null`，两种绑定模式下都 typecheck；② Go 侧按 `AllMessages` 已有的口径补 `ListSessions`：`out := make([]*model.ChatSession, len(rows)); copy(out, rows); return out, nil`，配 `TestListSessionsEmptySerializesAsJSONArray`（把这三行还原成裸 `return rows, nil` 会变红，实测过）；③ README 明确区分两条绑定命令，并说明 `-i` 模式才是 `task dev`/`build` 用的那套 |
| E35 | §0.8 D 已实测"真端点把 `tool_calls` 拆帧发"，但 `runner.go` 的 `collector.handle` 仍写成"每帧遍历 `m.ToolCalls` 都发一次 `calling`"（本文档 Task 18 正文） | 续帧的 `tc.ID` 与 `tc.Function.Name` **都是空串**、只带 `arguments` 增量 ⇒ 一次工具调用发 N 条 `calling` 事件，前端多出「正在调用 」无名幽灵芯片（Task 29 端到端当场看见，不是推理） | 只有"引入一次新调用"的帧才发 `calling`（`if tc.ID == "" && tc.Function.Name == "" { continue }`）；`runner_test.go` 加 `splitToolModel`（帧 1 带 ID+Name、帧 2 只带 arguments）+ `TestSplitToolCallFrameEmitsOneCallingChip`，断言事件序列恰为 `calling:current_time, called:current_time` |
| E36 | §0.8 F 的"反例，别用：把 `app.db` 本身建成目录**不会**失败——实测照常启动"（本文档 171 行），README §六 沿用这句 | 2026-11-06 在同一 `XDG_DATA_HOME` 临时目录法下重跑两次 `probe-app.exe`：两次都 `database init failed (db.init_failed): unable to open database file (14)`、**退出码 1**、并写出 `<DataDir>/startup-error.log`（内容与 stderr 同串），目录里只剩那个 `app.db` 目录、没有库文件。反例与当前构建不符的具体成因没有定位到某一次提交（不编因果），能确定的是今天这条不再成立 | README §六 改成"三种可复现的启动失败"（WAL 占位 526 / 数据目录是普通文件 config 失败 / `app.db` 是目录 14），本文档 §0.8 F 那行**保留原文并加本行交叉引用**（勘误不改史）；故障注入验收用这三种 |
| E37 | Step 6/A12 与本任务 README §一 的原稿：名字散在"13 个 `.go` 文件"、"`main.go:52/53/80`"、"`frontend/index.html:8`"，以及"唯一 sed 抓不到的是 `frontend/package.json:2`，那里的 `name` 至今还是官方模板的 `react-ts-latest`，要手改" | 干净克隆实测：module 名出现在 **24** 个 `.go` 文件；`frontend/package.json:2` 早在 Task 21 就改成 `wails-ts-ai-frontend`（含 module 名，**sed 抓得到**），npm 脚本横幅随后变成 `my-app-frontend@0.0.0` 是它被改到的证据；行号漂到 `main.go:56/57/82` 与 `index.html:7`。第 9 步那两处 import 的路径里就写着 module 名，所以也不需要手改——`api.ts` 四行、`events.ts` 一行由同一条 sed 一起换 | A12 演练全绿：`git clone` → `npm install`（466 包，本机 `~/.npmrc` 有 `legacy-peer-deps`，所以"无 peer 冲突"仍不能当成 fresh 环境的结论，§0.8 那条照旧）→ 绑定 `4 Services, 23 Methods, 11 Models, 4 Events` → 四道门（11 文件 59 用例）→ `go test ./internal/... .` 七包 ok → `go build .` 退出 0；改名只跑"一条 sed + `rm -rf frontend/bindings` + 重生成"，`git grep -n "wails-ts-ai" -- ':!docs'` 归零，四道门与 Go 两侧再次全绿。README §一 按实测改数字、改行号，并把"第 9 步不用手改"写进表格 |
| E38 | 本任务 README §九 原稿写"12 个测试文件、59 个用例" | `git ls-files \| grep -E '\.test\.(ts\|tsx)$'` 是 **11** 个（chat columns database errors format locales reducer routes settings theme toolchain），vitest 报 `Test Files 11 passed (11)`；用例数 59 对得上。多出来的那一个最可能是把 `src/test/setup.ts` 数进去了——它不是 `*.test.*`，只被 vitest 的 `setupFiles` 当夹具引用，不成一个 Test File（这一半是推测，实测部分只有"11 个 / 59 个"那两个数字） | README §九 改成 11 个测试文件；A11 的门禁数字（59 passed）不变 |
| E39 | spec §4 的 i18n 那半句"检测顺序 localStorage → navigator → 回退 `zh-CN`"与"切语言同时写 `localStorage`（防 FOUC）与调用 `SettingsService.SetLanguage`" | E16 只记了"不装 detector"，没记 `localStorage` 这一路：**实测整条 localStorage 通道都不存在**——`frontend/src/main.tsx:35` 是 `const stored = await getLanguage().catch(() => "")` 再 `applyLanguage(stored)`，`LangSwitch.tsx:26-27` 是 `setLanguage(code)` + `applyLanguage(code)`，全仓库 `grep -rn "localStorage" src/i18n src/components/LangSwitch.tsx src/main.tsx` 命中 0（主题那一处 `ui-theme` 除外）。代价实测可见：`index.html:2` 写死 `lang="zh-CN"` 是首帧，读到 `en-US` 才由 `applyLanguage` 改 `document.documentElement.lang`（`i18n/index.ts:56`），所以英文用户在 IPC 往返之间会看到一帧中文——换来的是"库与本地两份语言"这个分叉彻底不存在，与原设计不装 detector 是同一条理由 | spec §4 那条修订把两件事一起写清（不装 detector + 不写 localStorage + 闪一帧是接受的代价），README 不提（它不是缺陷也不是承诺，写在"已知限制"反而像覆盖过） |
| E40 | spec §6 的两个示例工具写作 `current_time` 与 `demo_stats`（"调注入的 `deps.DemoStats(ctx)` 取计数/总价"），并写作"`utils.InferTool[T, D](name, desc, fn)` 构造（**该函数不接 ctx**）" | 实测第二个工具是 **`query_items`**（`internal/ai/tools.go:36-62`：按名称片段查 `DemoItem`，入参 `{name, limit}`，`limit` 缺省走 `DefaultToolLimit = 20`），聚合值那种版本根本没进过仓库；而 `InferTool` 的 `fn` **第一个参数就是 `context.Context`**（`tools.go` 两处都写作 `func(_ context.Context, in *...)`），"不接 ctx"这句反了——照它写工具里就没法把取消传到 IO | spec §6 那条加注写明两处（换名字与理由：`query_items` 能被"那第二个多少钱"追问验证，链条断没断一眼看得见；ctx 那句直接纠正，否则下一个人在工具里做 IO 会以为要另开 ctx）；`limit` 的 `omitempty` 语义归 E18，不重复 |
| E41 | spec §8 的测试规模写作"Go 约 200 行 / 前端约 80 行"，并写"不做：桌面 E2E（性价比最低）→ 改为 README 手工验收清单" | 实测规模差一个数量级：Go 侧 **126 个顶层测试函数**（`-v` 连子测试 138 条 PASS），`internal/*/*_test.go` + `failfast_test.go` 合计 **3573 行**；前端 **11 个测试文件、59 个用例**（与 E38 同一条）。"不做 E2E"只对一半：原生 WebView 确实没有驱动工具，但 `wails3 task common:build:server DEV=true` 的 server 产物能在浏览器里跑同一套前端与同一条 IPC/WebSocket，Task 29 的逐项端到端（流式、芯片三态、取消、CRUD、设置、主题、语言、半截不落库）就是这么验的 | spec §8 那条加注区分"一次性验收"与"常驻门禁"：server 模式那次是验收，不进 CI 门，README 手工清单因此照旧保留；同时记下四张 parity 网（`locales.test.ts` + `locales_parity_test.go` + `sort_keys_parity_test.go` + `settings_keys_parity_test.go`）是原设计没有的 |
| E42 | spec §9 与本文档 §0.8 写"Node ≥ 20（本机 24.9 满足）" | `frontend/package.json:6-8` 的 `engines.node` 实测是 `^22.22.2 \|\| ^24.15.0 \|\| >=26`（Task 21 那条 commit `de64ef0`"前端工具链基线"写进去的，抄的是 jsdom 30 的 `engines`），**本机 v24.9.0 不在其中**：`npm install` 打 5 个包的 `EBADENGINE` 警告（`jsdom@30.1.3` 与 `@asamuzakjp/css-color`、`@asamuzakjp/dom-selector`、`w3c-xmlserializer` 三个依赖，加上项目自身），但 `engine-strict` 是 npm 默认的 `false`，所以装得成、59 用例全绿。"Node ≥ 20 满足"这句在 spec 层面没错（能装能跑），错的是它没说出来的一条：项目自己的 `engines` 比 spec 的门槛更严，二者会打架 | README"二、跑起来"按实测写清这条线（分界是"官方不承诺"，不是"跑不起来"），并警告"别在 CI 打开 `--engine-strict` 又留在 24.9"；spec §9 加一条修订说明该 `engines` 值的来历 |
| E43 | spec §4 的"已知限制"写"shadcn 少数内置文案硬编码英文（sidebar 折叠 tooltip、**combobox 搜索框**等）" | 端到端复核后只剩**一处**：`frontend/src/components/ui/sidebar.tsx:287` 与 `:290`，同一个 `"Toggle Sidebar"` 分别落在 `aria-label`（屏幕阅读器）和 `title`（悬停 tooltip）。两条穷举 grep（`grep -rn -e 'aria-label=' -e 'placeholder=' src/components/ui/` 排除插值那几行、`grep -rn 'title="' src/components/ui/`）合起来命中就那两行；本项目 `shadcn add` 的 19 个名字里**没有 combobox**，装进来的 20 个 `components/ui` 文件里查不到第二个例子——它来自写 spec 时对 shadcn 组件库的一般印象，不是对本仓库的实测 | README"八、已知限制"改成"实测只有一处 + 为什么原来那条举错了例子"，spec §4 那句紧跟一条修订；"不承诺 100% 覆盖"照旧成立，只是范围从"少数文案"缩到"这一处" |

---

## 1. 文件结构

### 1.1 Go 侧

| 文件 | 责任 | 任务 |
| --- | --- | --- |
| `failfast.go`（新增，package main） | 启动失败的唯一出口：写 stderr + `<DataDir>/startup-error.log`，退出码 1 | 13 |
| `failfast_test.go`（新增） | 落盘内容含错误码、目录不存在时不炸、dir 为空时跳过文件 | 13 |
| `main.go`（改） | 两个 `log.Fatalf` → `exitFail`；注册 4 个 AI 事件；接 `ChatService`；删 `time` 事件与 GreetService | 13、20、23 |
| `internal/store/repo_chat.go`（改） | `+ CountSessions`、`+ AllMessages` | 14 |
| `internal/service/stats_service.go`（改） | `Overview` 用 `CountSessions`，不再 `len(ListSessions())` | 14 |
| `internal/store/repo_settings.go`（改） | `+ SetAll(map)`：一笔事务，白名单检查在事务内（回滚可测） | 15 |
| `internal/service/settings_service.go`（改） | `SetAIConfig` 改调 `SetAll`，注释随之改写 | 15 |
| `internal/ai/model.go`（新增） | `ModelConfig` + `ModelFactory` + 默认工厂（真 `openai.NewChatModel`） | 16 |
| `internal/ai/tools.go`（新增） | `query_items`（带参）与 `current_time`（零参）两个工具 | 17 |
| `internal/ai/events.go`（新增） | 事件名常量 + `ToolEvent` / `ErrorEvent` payload 类型 | 18 |
| `internal/ai/agent.go`（新增） | `NewAgent`：ChatModelAgent + ToolsConfig + 固定 Instruction | 18 |
| `internal/ai/runner.go`（新增） | `Emitter` 接口、`Runner`（`Start`/`Cancel`/`Busy`）、ADK 事件 → Wails 事件的转译、取消分类、落库 | 19 |
| `internal/service/chat_service.go`（新增） | 会话 CRUD + `Send`/`Stop` + `HasCredential`/`SetCredential`（内存，不入库） | 20 |
| `emitter.go`（新增，package main） | 惰性 Emitter：调用时才 `application.Get()` | 20 |

`internal/ai` 不 import `internal/service`（方向只有 service → ai），外部输入一律以参数进来，跟计划一给 `main.go` 定的组合根规则一致。

### 1.2 前端侧

新增（`frontend/` 下）：

| 路径 | 责任 |
| --- | --- |
| `src/styles/globals.css` | shadcn 令牌与 Tailwind 入口（Task 21 Step 4b 建一行占位，Task 22 的 init 把它改写成令牌表；"让它被 import"才是 Task 22 手写的部分） |
| `src/lib/{api,events,errors,format,settings-keys}.ts` | `api.ts`/`events.ts` 是绑定与事件的**唯一**出口（feature 代码不直连 `bindings/`，测试只 mock 这两个文件）；`errors.ts` 把 `{Code,Msg}` 翻成文案；`format.ts` 放 `Intl`；`settings-keys.ts` 放设置键常量（Go 侧有 parity 测试） |
| `src/i18n/index.ts` + `src/i18n/locales/{zh-CN,en-US}/{common,nav,errors,settings,demo,chat}.json` | i18next 实例与两份资源树 |
| `src/routes/index.tsx` | 路由表 = 导航表的唯一来源 |
| `src/components/layout/{AppShell,NavList,Header}.tsx` | 外壳（Sidebar + Header + `<Outlet/>`） |
| `src/components/{ThemeToggle,LangSwitch}.tsx` | 两个头部控件 |
| `src/features/dashboard/DashboardPage.tsx` | `StatsService.Overview` + `Intl` 展示（路由 `/`，导航文案 `nav:dashboard`） |
| `src/features/database/{DatabasePage.tsx,columns.ts,ItemDialog.tsx}` | 手写表格 + 增删改查。`columns.ts` 存"列 → 库列名"映射与排序键，可脱机测；**没有 `ItemTable.tsx`**——表格直接在 `DatabasePage` 里渲染，多拆一个文件只是把一次读表拆到两处（勘误 E2：不装 `@tanstack/react-table`）。目录名跟路由 `/database` 一致：加一屏时"路由 ↔ 目录 ↔ 组件名"三处同名，是模板要教的路径 |
| `src/features/chat/{ChatPage.tsx,SessionList.tsx,MessageList.tsx,reducer.ts}` | 会话、消息、流式状态；`reducer.ts` 是纯函数，可脱机测 |
| `src/features/settings/{SettingsPage.tsx,CredentialCard.tsx}` | AI 配置 + 凭据内存覆盖 |
| `src/test/{setup.ts,toolchain.test.tsx,routes.test.tsx,locales.test.ts,errors.test.ts,theme.test.tsx,format.test.ts,settings.test.tsx,columns.test.ts,database.test.tsx,reducer.test.ts,chat.test.tsx}` | vitest 用例，Task 21–28 逐个新增；12 个文件、末尾总数 59 passed（Task 29 Step 9 的门） |
| `eslint.config.mjs`、`vitest.config.ts` | 新增配置 |

删除（模板遗留，Task 22/23 分两批删，删之前先确认没人引用）：`frontend/src/App.tsx`、`frontend/public/{style.css,bg-desktop.jpg,bg-mobile.jpg,wails.png,react.svg,Inter-Medium.ttf}`、`frontend/Inter Font License.txt`、`greetservice.go`（Go）。
`index.html` 改：标题、`<div class="bg">` → `<div id="root">`、去掉 `/style.css` 的 link。

---

## 2. 任务清单（依赖顺序）

| # | 任务 | 依赖 |
| --- | --- | --- |
| 13 | 启动失败：`startup-error.log` + 非零退出（E5） | — |
| 14 | `ChatRepo.CountSessions` / `AllMessages` + `StatsService` 收敛 | — |
| 15 | `SettingsRepo.SetAll` 事务化 + `SetAIConfig` 一次写 | — |
| 16 | `internal/ai`：依赖引入与模型工厂 | — |
| 17 | `internal/ai`：两个工具 | 16 |
| 18 | `internal/ai`：事件常量/payload + Agent | 16、17 |
| 19 | `internal/ai`：Runner（流式转译 + 取消 + 落库） | 18 |
| 20 | `ChatService` + `emitter.go` + `main.go` 接线 + 重新生成绑定 + 安全 grep | 14、15、19 |
| 21 | 前端工具链基线：React 19、Tailwind v4、ESLint、vitest、脚本 | — |
| 22 | shadcn 落地 + `globals.css` 接上 + `main.tsx`/`index.html` 重写 | 21 |
| 23 | 路由表 / 布局 / 导航 + 删 GreetService 与 `time` 事件 | 22 |
| 24 | i18n：资源树、Go 语言同步、错误码文案 + 跨语言 parity 测试 | 23 |
| 25 | 主题切换 + 概览页 | 24 |
| 26 | 设置页：AI 配置 + 凭据内存覆盖 | 20、24 |
| 27 | 数据页：手写表格 CRUD | 20、24 |
| 28 | 聊天页：流式 + 工具 + 取消 + 会话管理 | 20、24 |
| 29 | 端到端验收（mock 端点）+ README / 改名清单 | 13–28 |

Task 13/14/15/16/21 之间没有依赖，可任意顺序独立提交；17 之后必须串行。

---

## 3. 任务正文：Go 侧（13–20）

### Task 13: 启动失败的唯一出口（勘误 E5）

**Files:**
- Create: `failfast.go`（package main）
- Test: `failfast_test.go`（package main）
- Modify: `main.go:34-43`（两处 `log.Fatalf`）

**背景（读完再动手）：** spec 第 104 行与第 195 行验收项 5 承诺"建库失败弹原生错误对话框 + 非零退出"。实测三件事使对话框这条不可实现也不必要：① wails v3.1.0 的 dialog 在 `App.Run()` 之前弹不出来（`pkg/application/dialogs_before_run_test.go:9-13`、`:48`）；② 生产构建带 `-H windowsgui`（`build/windows/Taskfile.yml:60`），没有控制台，stderr 进黑洞；③ 非 debug 模式下 wails 自己的 Logger 是 `io.Discard`（`pkg/application/application.go:60-64`）。所以口径改成 **stderr + `<DataDir>/startup-error.log` + 退出码 1**，spec 的文字由 Task 29 改。

- [ ] **Step 1: 写失败的测试**

新建 `failfast_test.go`：

```go
package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"wails-ts-ai/internal/apperr"
)

// 文本形状是实测锚点：注入一（app.db-wal 被占成目录）在当前 log.Fatalf 版本下
// 打出的就是 "database init failed (db.init_failed): unable to open database file (526)"。
// 改成 exitFail 以后这句必须一字不变，否则 README 的排查表就指错了。
func TestFormatStartupErrorWithCode(t *testing.T) {
	got := formatStartupError("database init failed", apperr.New(apperr.DBInitFailed, "boom"))
	want := "database init failed (db.init_failed): boom"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFormatStartupErrorWithoutCode(t *testing.T) {
	got := formatStartupError("config", errors.New("no such dir"))
	if got != "config: no such dir" {
		t.Fatalf("got %q, want %q", got, "config: no such dir")
	}
}

func TestWriteStartupLogLandsInDataDir(t *testing.T) {
	dir := t.TempDir()
	if err := writeStartupLog(dir, "boom (db.init_failed)"); err != nil {
		t.Fatalf("writeStartupLog: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "startup-error.log"))
	if err != nil {
		t.Fatalf("读不回日志: %v", err)
	}
	// 整文件比对而不是 Contains：写进去的就该只有这一句加一个换行。
	// Contains 会让"多写了一条"或"少了换行"这两种回归静默通过。
	if string(raw) != "boom (db.init_failed)\n" {
		t.Errorf("日志内容 = %q, want %q", raw, "boom (db.init_failed)\n")
	}
}

// config.Load() 自己失败时 DataDir 是空串（Config{} 零值）。这不是边缘情况：
// 注入二（$XDG/wails-ts-ai 是普通文件）就走这条路，实测退出码 1。
func TestWriteStartupLogSkipsEmptyDataDir(t *testing.T) {
	if err := writeStartupLog("", "boom"); err != nil {
		t.Fatalf("dataDir 为空应跳过写文件，得到 err = %v", err)
	}
}

// 日志写不下去只降级成"只有 stderr"，不能 panic、不能改退出码。
func TestWriteStartupLogReturnsErrorUnderRegularFile(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("准备阻断文件: %v", err)
	}
	if err := writeStartupLog(filepath.Join(blocker, "sub"), "boom"); err == nil {
		t.Fatal("父路径是普通文件时想要 error，得到 nil")
	}
}
```

- [ ] **Step 2: 跑测试，确认它因缺实现而失败**

Run: `go test . -run 'TestFormatStartupError|TestWriteStartupLog' -v`
Expected: 编译失败，输出含 `undefined: formatStartupError` 与 `undefined: writeStartupLog`。

- [ ] **Step 3: 写实现**

新建 `failfast.go`：

```go
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"wails-ts-ai/internal/apperr"
)

// startupLogName 固定文件名：模板用户的库可能被占、目录可能没权限，
// 排查表要能指着这一个名字说"去看它"。
const startupLogName = "startup-error.log"

// formatStartupError 让 stderr 与日志文件拿到同一句文本，
// 有 apperr 码就附在标签后面（保持 log.Fatalf 时期的形状）。
func formatStartupError(label string, err error) string {
	if code := apperr.Code(err); code != "" {
		return fmt.Sprintf("%s (%s): %v", label, code, err)
	}
	return fmt.Sprintf("%s: %v", label, err)
}

// writeStartupLog 尽力而为。dataDir 为空（config 阶段就失败，还不知道往哪写）时返回 nil 跳过。
// 覆盖而不是追加：文件名固定，读的人要一眼看到"最后一次启动为什么失败"，
// 而不是在一堆历史里挑最近那条。
func writeStartupLog(dataDir, msg string) error {
	if dataDir == "" {
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, startupLogName), []byte(msg+"\n"), 0o600)
}

// exitFail 是启动路径上唯一的失败出口：stderr + 日志文件 + 退出码 1。
// 写日志失败不改变退出码——启动失败的现场不该因为附带的日志再崩一次。
func exitFail(dataDir, label string, err error) {
	msg := formatStartupError(label, err)
	fmt.Fprintln(os.Stderr, msg)
	_ = writeStartupLog(dataDir, msg)
	os.Exit(1)
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test . -run 'TestFormatStartupError|TestWriteStartupLog' -v`
Expected: 5 个 PASS，`ok  	wails-ts-ai	`。

- [ ] **Step 5: 把 main.go 的两处 log.Fatalf 换掉**

`main.go:34-43` 现在是：

```go
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	db, err := store.New(cfg.DBPath)
	if err != nil {
		// fail fast：数据库是其余功能的前提，不留半死状态。
		log.Fatalf("database init failed (%s): %v", apperr.Code(err), err)
	}
```

改成（`apperr` 的 import 可以删了——码的提取挪进 `formatStartupError`；`log` 要留着，`OnShutdown` 和 `app.Run()` 还在用）：

```go
	cfg, err := config.Load()
	if err != nil {
		// config 阶段连 DataDir 都没有，exitFail 只写 stderr。
		exitFail("", "config", err)
	}

	db, err := store.New(cfg.DBPath)
	if err != nil {
		// fail fast：数据库是其余功能的前提，不留半死状态。
		// 不弹对话框——v3.1.0 的 dialog 在 App.Run() 之前弹不出来（计划二 §0.8 E/F 实测）。
		exitFail(cfg.DataDir, "database init failed", err)
	}
```

删掉 import 块里的 `"wails-ts-ai/internal/apperr"`。

- [ ] **Step 6: 全量静态门**

Run: `gofmt -l internal/ main.go failfast.go failfast_test.go && go vet ./internal/... . && go build .`
Expected: gofmt 零输出、vet 零输出、`go build .` 零输出（注意别用 `go build ./...`，`build/ios` 必红，见 §0.6）。

- [ ] **Step 7: 真注入验证（这两条是 §0.8 F 的实测路径，要复现）**

```bash
export XDG_DATA_HOME="$(mktemp -d)"
go build -o "$XDG_DATA_HOME/app.exe" .
# 注入一：把 WAL side 文件占成目录
mkdir -p "$XDG_DATA_HOME/wails-ts-ai/app.db-wal"
"$XDG_DATA_HOME/app.exe" ; echo "exit=$?"
```
Expected: stderr 一行 `database init failed (db.init_failed): unable to open database file (526)`、`exit=1`，且 `cat "$XDG_DATA_HOME/wails-ts-ai/startup-error.log"` 输出同一句（这是新增的部分）。

```bash
# 注入二：数据目录本身是普通文件
export XDG_DATA_HOME="$(mktemp -d)"; touch "$XDG_DATA_HOME/wails-ts-ai"
"$XDG_DATA_HOME/app.exe" ; echo "exit=$?"
```
Expected: stderr 含 `config: mkdir` 与 `The system cannot find the path specified.`、`exit=1`；`startup-error.log` 不存在（DataDir 未知）。

**反例，不要用它做演示**：把 `app.db` 本身建成目录**不会**失败（§0.8 F 实测照常启动）。

- [ ] **Step 8: 提交**

```bash
git add failfast.go failfast_test.go main.go
git commit -m "feat: 启动失败写 startup-error.log 并非零退出"
```

---

### Task 14: ChatRepo.CountSessions / AllMessages + StatsService 收敛

**Files:**
- Modify: `internal/store/repo_chat.go`（在 `CountMessages` 后面追加两个方法）
- Test: `internal/store/repo_chat_test.go`（追加）
- Modify: `internal/service/stats_service.go:25-28`、`:38`
- Test: `internal/service/service_test.go:247`（`TestStatsOverviewCounts`）

计划一 §0.5 记的口径：服务层重演了一次仓储的 COUNT 语义；聊天页另需一条不限条数的历史读取（勘误 E3：`RecentMessages` 是"最近 N 条给 AI"，不是"给 UI 的整段"）。

- [ ] **Step 1: 写失败的测试**

追加到 `internal/store/repo_chat_test.go`（该文件已有 `newTestStore(t)`，见 `testutil_test.go:8`）：

```go
func TestCountSessionsMatchesRows(t *testing.T) {
	s := newTestStore(t)
	n, err := s.Chat.CountSessions()
	if err != nil || n != 0 {
		t.Fatalf("空库想要 0,nil，得到 %d,%v", n, err)
	}
	for i := 0; i < 2; i++ {
		if _, err := s.Chat.CreateSession("s", "m"); err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
	}
	// 消息不能混进会话计数：第三个会话带一条消息。
	sessID, err := s.Chat.CreateSession("s3", "m")
	if err != nil {
		t.Fatalf("CreateSession#3: %v", err)
	}
	if _, err := s.Chat.AppendMessage(sessID, "user", "hi", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if n, err = s.Chat.CountSessions(); err != nil || n != 3 {
		t.Fatalf("CountSessions() = %d,%v, want 3", n, err)
	}
}

// AllMessages 与 RecentMessages 的分工：前者给 UI 显示整段（不限条数、正序），
// 后者给 AI 截断上下文。删掉的会话不能留下可读的孤儿历史。
func TestAllMessagesFullHistoryAscending(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	for i := 0; i < 25; i++ {
		if _, err := s.Chat.AppendMessage(id, "user", "m", ""); err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}
	got, err := s.Chat.AllMessages(id)
	if err != nil {
		t.Fatalf("AllMessages: %v", err)
	}
	if len(got) != 25 {
		t.Fatalf("len = %d, want 25（RecentMessages 的默认截断是 20，这里不能被截）", len(got))
	}
	if got[0].Content != "m" || got[0].ID > got[24].ID {
		t.Errorf("顺序不对：首条 %+v 末条 %+v, want 按 id 正序", got[0], got[24])
	}
}

func TestAllMessagesEmptySerializesAsJSONArray(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	got, err := s.Chat.AllMessages(id)
	if err != nil {
		t.Fatalf("AllMessages: %v", err)
	}
	// nil 切片过 Wails 边界是 null，前端 .map 当场炸；同 repo_demo.List 的 items:[] 约定。
	body, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if string(body) != "[]" {
		t.Fatalf("空历史序列化 = %s, want []", body)
	}
}

func TestAllMessagesMissingSessionIsNotFound(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Chat.AllMessages(4242)
	if apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.DBNotFound)
	}
}

// 会话删掉后它的 id 不再存在，AllMessages 要报 not_found 而不是静默返回空历史。
func TestAllMessagesAfterSessionDeleted(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if _, err := s.Chat.AppendMessage(id, "user", "hi", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := s.Chat.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := s.Chat.AllMessages(id); apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("删掉的会话想要 db.not_found，得到 %v", err)
	}
}
```

若该文件顶部还没有 `encoding/json` 与 `wails-ts-ai/internal/apperr`，补进 import。

- [ ] **Step 2: 跑测试，确认失败**

Run: `go test ./internal/store/ -run 'TestAllMessages|TestCountSessions' -v`
Expected: 编译失败 `s.Chat.AllMessages undefined`（`CountSessions` 同理）。

- [ ] **Step 3: 写实现**

追加到 `internal/store/repo_chat.go` 文件末尾：

```go
// CountSessions 与 CountMessages 对称，给 StatsService 用：
// 不再"取全表再 len()"（计划一 §0.5 记的推迟项）。
func (r *ChatRepo) CountSessions() (int64, error) {
	n, err := r.engine.Count(new(model.ChatSession))
	if err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return n, nil
}

// AllMessages 取整段会话历史，按 id 正序（给聊天页显示）。
// 给 AI 的上下文用 RecentMessages：那条按 limit 截断，这条不截。
func (r *ChatRepo) AllMessages(sessionID int64) ([]*model.ChatMessage, error) {
	exist, err := r.engine.ID(sessionID).Exist(new(model.ChatSession))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	var rows []*model.ChatMessage
	// 必须点名 Asc("id")：无 ORDER BY 时 SQLite 不保证次序，
	// 删过行的库里"按插入顺序返回"会破（同 ListSessions 补 Desc("id") 的理由）。
	if err := r.engine.Where("session_id = ?", sessionID).Asc("id").Find(&rows); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	// 空历史返回空切片而不是 Find 留下的 nil：nil 序列化成 null（见测试）。
	out := make([]*model.ChatMessage, len(rows))
	copy(out, rows)
	return out, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/store/ -v -run 'TestAllMessages|TestCountSessions'`
Expected: 5 个 PASS。

- [ ] **Step 5: StatsService 改计数来源**

`internal/service/stats_service.go:25-28` 现在是：

```go
	sessions, err := svc.store.Chat.ListSessions()
	if err != nil {
		return Overview{}, err
	}
```

改成：

```go
	sessionCount, err := svc.store.Chat.CountSessions()
	if err != nil {
		return Overview{}, err
	}
```

并把 `:38` 的 `Sessions: int64(len(sessions)),` 改成 `Sessions: sessionCount,`。变量名跟着换：`sessions` 曾经是切片，改完是个 int64，留着旧名下一个人会以为还能 `range`。

- [ ] **Step 6: 收紧服务层测试**

`internal/service/service_test.go` 的 `TestStatsOverviewCounts`（`:247`）里，在 `if err := s.Demo.Create(...)` 之前插入第二个会话，让 Sessions 不再等于 1：

```go
	if _, err := s.Chat.CreateSession("s2", "m"); err != nil {
		t.Fatalf("CreateSession#2: %v", err)
	}
```

并把断言 `if ov.Sessions != 1 || ov.Messages != 1 || ov.ItemCount != 1` 改成 `if ov.Sessions != 2 || ov.Messages != 1 || ov.ItemCount != 1`（错误文本 `want 1/1/1` 同步改 `want 2/1/1`）。

- [ ] **Step 7: 全量测试 + 静态门**

Run: `go test ./internal/... && go vet ./internal/... . && gofmt -l internal/ main.go`
Expected: 三个包全 `ok`、vet 与 gofmt 零输出。

- [ ] **Step 8: 提交**

```bash
git add internal/store/repo_chat.go internal/store/repo_chat_test.go internal/service/stats_service.go internal/service/service_test.go
git commit -m "feat: ChatRepo 补 CountSessions/AllMessages，概览改用 SQL 计数"
```

---

### Task 15: SettingsRepo.SetAll（一笔事务）+ SetAIConfig 收口

**Files:**
- Modify: `internal/store/repo_settings.go`（新增 `SetAll`）
- Test: `internal/store/repo_settings_test.go`（追加）
- Modify: `internal/service/settings_service.go:106-139`
- Test: `internal/service/service_test.go`（追加）

计划一 §0.5 记的口径：`SetAIConfig` 四次 `Set` 不原子，中途失败留"半套配置"。这里给仓储加多键写，服务层换过去。

- [ ] **Step 1: 写失败的测试**

追加到 `internal/store/repo_settings_test.go`（该文件已有 `newTestStore(t)`）：

```go
// 事务的回滚要能用"另一笔写真的失败了"来证明。这里用白名单拒绝当失败源：
// 三个键里最后一个非法，前两个已经在事务里写过了——如果 SetAll 不是事务，
// 它们会留在库里。非法键排在最后是 sort 保证的（"ui.languageX" > 两个 "ai.*"），
// 别依赖 map 迭代顺序，那是随机的。
//
// 这条测的是"有没有 Begin"，不是"有没有写 Rollback"：实测把 SetAll 里三处显式
// session.Rollback() 全删掉，这条照样绿——xorm 的 Session.Close() 会对没提交的事务
// 补一次回滚（session.go:158-163）。显式 Rollback 留着是为了读的人一眼看见失败出口，
// 别把这条测试当成"显式回滚被覆盖了"的证据。
func TestSetAllRollsBackOnUnknownKey(t *testing.T) {
	s := newTestStore(t)
	before, err := s.Settings.Get(model.KeyAIBaseURL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if before != model.DefaultBaseURL {
		t.Fatalf("前置条件坏了：默认值 = %q, want %q", before, model.DefaultBaseURL)
	}
	err = s.Settings.SetAll(map[string]string{
		model.KeyAIBaseURL: "https://rolled-back",
		model.KeyAIModel:   "also-rolled-back",
		"ui.languageX":     "zh-CN",
	})
	if apperr.Code(err) != apperr.SettingsInvalid {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.SettingsInvalid)
	}
	for k, want := range map[string]string{model.KeyAIBaseURL: model.DefaultBaseURL, model.KeyAIModel: model.DefaultModel} {
		got, gerr := s.Settings.Get(k)
		if gerr != nil {
			t.Fatalf("Get(%s): %v", k, gerr)
		}
		if got != want {
			t.Errorf("%s = %q, want %q（事务没回滚）", k, got, want)
		}
	}
}

func TestSetAllWritesEveryKey(t *testing.T) {
	s := newTestStore(t)
	if err := s.Settings.SetAll(map[string]string{
		model.KeyAIBaseURL: "https://x", model.KeyAIModel: "m", model.KeyAITemp: "0.1", model.KeyAIContextN: "5",
	}); err != nil {
		t.Fatalf("SetAll: %v", err)
	}
	for k, want := range map[string]string{
		model.KeyAIBaseURL: "https://x", model.KeyAIModel: "m", model.KeyAITemp: "0.1", model.KeyAIContextN: "5",
	} {
		got, err := s.Settings.Get(k)
		if err != nil || got != want {
			t.Errorf("Get(%s) = %q,%v, want %q", k, got, err, want)
		}
	}
}

// 库里那行被手工删掉时 SetAll 要能补插（Set 的 insert-if-missing 语义得跟着继承过来）。
func TestSetAllInsertsMissingRow(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.engine.Where("`key` = ?", model.KeyAIModel).Delete(new(model.Setting)); err != nil {
		t.Fatalf("准备：删行失败 %v", err)
	}
	if err := s.Settings.SetAll(map[string]string{model.KeyAIModel: "fresh"}); err != nil {
		t.Fatalf("SetAll: %v", err)
	}
	got, err := s.Settings.Get(model.KeyAIModel)
	if err != nil || got != "fresh" {
		t.Fatalf("Get = %q,%v, want \"fresh\"", got, err)
	}
}

func TestSetAllEmptyMapIsNoOp(t *testing.T) {
	s := newTestStore(t)
	if err := s.Settings.SetAll(map[string]string{}); err != nil {
		t.Fatalf("空 map 想要 nil，得到 %v", err)
	}
}
```

- [ ] **Step 2: 跑测试，确认失败**

Run: `go test ./internal/store/ -run TestSetAll -v`
Expected: 编译失败 `s.Settings.SetAll undefined`。

- [ ] **Step 3: 写实现**

在 `internal/store/repo_settings.go` 的 `Set` 后面追加（文件顶部 import 补 `"sort"`）：

```go
// SetAll 一笔事务写多个键：任一失败整笔回滚，不留"半套配置"。
//
// 白名单检查也放在事务里，不是顺手：把检查留在外面等于"检查完交给另一段代码去写"，
// 中间没人保证还是同一批键。
// 键先排序再写——map 迭代顺序是随机的，不排序的话同一个非法输入两次运行会
// 在不同位置失败，回滚测试（TestSetAllRollsBackOnUnknownKey）也就成了碰运气。
func (r *SettingsRepo) SetAll(values map[string]string) error {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	session := r.engine.NewSession()
	defer session.Close()
	// 必须显式 Begin，理由同 DeleteSession（repo_chat.go:50 的注释）：
	// NewSession 出来是 isAutoCommit=true，不 Begin 时每条 UPDATE 各自成事务。
	if err := session.Begin(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	for _, k := range keys {
		if _, known := defaults[k]; !known {
			session.Rollback()
			return apperr.New(apperr.SettingsInvalid, "unknown setting key: "+k)
		}
		// 必须点名 Cols("value")：xorm 的 Update 跳过零值字符串字段，
		// 不点名的话 SetAll(key, "") 只刷 updated_at 却返回 nil（Set 里同一条实测）。
		updated, err := session.Where("`key` = ?", k).Cols("value").Update(&model.Setting{Value: values[k]})
		if err != nil {
			session.Rollback()
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
		if updated == 0 {
			if _, err := session.Insert(&model.Setting{Key: k, Value: values[k]}); err != nil {
				session.Rollback()
				return apperr.New(apperr.DBInitFailed, err.Error())
			}
		}
	}
	// Commit 失败不补 Rollback，原因见 repo_chat.go 的 DeleteSession。
	if err := session.Commit(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	return nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/store/ -run TestSetAll -v`
Expected: 4 个 PASS。

- [ ] **Step 5: SetAIConfig 换成一次 SetAll**

`internal/service/settings_service.go` 的 106–139 行整段替换（校验分支一字不动，只换落库那四步；方法注释必须跟着改，别再写"这轮不加事务"）：

```go
// SetAIConfig 一次写四个键，落库走 SettingsRepo.SetAll：一笔事务，要么四个都改，
// 要么一个都不改（回滚由 TestSetAIConfigRejectionLeavesConfigUnchanged 与
// store 层的 TestSetAllRollsBackOnUnknownKey 钉着）。
// 校验先于事务：非法输入根本不开事务。
func (svc *SettingsService) SetAIConfig(in AIConfig) error {
	// 先把首尾空白去掉再校验，校验的和存的就是同一个值。
	// 之前是"校验 TrimSpace、落库存原值"，实测 SetAIConfig(BaseURL:"  https://x  ")
	// 能过校验并把带空格的 URL 存进库——计划二拿它去发 HTTP 请求才炸，
	// 而炸点离写入点隔了一个功能，排查成本全落在下一个人身上。
	// strings.TrimSpace 去的不止空格，还有 \t \n（bindgen 送来的字符串没人保证干净）。
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.Model = strings.TrimSpace(in.Model)
	if in.BaseURL == "" || in.Model == "" {
		return apperr.New(apperr.ValidationFailed, "baseUrl and model are required")
	}
	// 区间判断不列 NaN：JS 侧 JSON.stringify(NaN) 和 JSON.stringify(Infinity) 都得到 null
	// （实测），非有限数进不了这个方法；±Inf 真到了也被 <0 / >2 挡掉。
	// 非有限值的兜底在读路径 floatSetting——库里手工写脏成 "NaN" 由它回落。
	if in.Temperature < 0 || in.Temperature > 2 {
		return apperr.New(apperr.ValidationFailed, "temperature must be within [0,2]")
	}
	if in.ContextN <= 0 || in.ContextN > 200 {
		return apperr.New(apperr.ValidationFailed, "contextWindow must be within (0,200]")
	}
	return svc.store.Settings.SetAll(map[string]string{
		model.KeyAIBaseURL:  in.BaseURL,
		model.KeyAIModel:    in.Model,
		model.KeyAITemp:     strconv.FormatFloat(in.Temperature, 'f', -1, 64),
		model.KeyAIContextN: strconv.Itoa(in.ContextN),
	})
}
```

- [ ] **Step 6: 补一条服务层的回滚断言**

追加到 `internal/service/service_test.go`（沿用该文件已有的 `newStore(t)` 与 `assertWireCode`）：

```go
// 拒绝即不落库要在调用方看得见的地方钉一次：非法输入被校验挡下后，
// 四个键一个都不许变（Task 8 评审时期只有 store 层的"拒绝"断言，服务层没有）。
// AIConfig 可比较是因为它全是可比字段（string/float64/int）——加字段时记得这条还成立。
func TestSetAIConfigRejectionLeavesConfigUnchanged(t *testing.T) {
	s := newStore(t)
	svc := NewSettingsService(s)
	before, err := svc.AIConfig()
	if err != nil {
		t.Fatalf("AIConfig: %v", err)
	}
	err = svc.SetAIConfig(AIConfig{BaseURL: "https://no-write", Model: "", Temperature: 0.5, ContextN: 8})
	assertWireCode(t, err, apperr.ValidationFailed)
	after, err := svc.AIConfig()
	if err != nil {
		t.Fatalf("AIConfig#2: %v", err)
	}
	if after != before {
		t.Errorf("拒绝后配置变了： %+v -> %+v", before, after)
	}
}
```

- [ ] **Step 7: 全量测试 + 静态门**

Run: `go test ./internal/... . && go vet ./internal/... . && gofmt -l internal/ main.go`
Expected: 全绿。`TestAIConfigRoundTrip`、`TestSetAIConfigStoresTrimmedValues`、`TestSetAIConfigValidatesBranches`、`TestSetAIConfigAcceptsBoundaryValues` 必须仍然 PASS——它们是这个改动的回归门。

- [ ] **Step 8: 提交**

```bash
git add internal/store/repo_settings.go internal/store/repo_settings_test.go internal/service/settings_service.go internal/service/service_test.go
git commit -m "feat: SettingsRepo.SetAll 事务化，SetAIConfig 一次写四个键"
```

---
### Task 16: internal/ai —— 依赖引入与模型工厂

**Files:**
- Create: `internal/ai/model.go`
- Test: `internal/ai/model_test.go`
- Modify: `go.mod`、`go.sum`

`internal/ai` 的边界规则（贯穿 16–20，别在中间破）：**不 import `internal/service`**，也不 import `internal/config`。凭据、模型配置、历史消息一律作参数进来。理由跟计划一给 `main.go` 定的组合根规则一致——外部输入只进一次。

- [ ] **Step 1: 引入依赖（sumdb 走中继，见 §0.6）**

```bash
GOSUMDB=sum.golang.org go get github.com/cloudwego/eino@v0.9.22
GOSUMDB=sum.golang.org go get github.com/cloudwego/eino-ext/components/model/openai@v0.1.13
```
Expected: 两条都成功，`go.mod` 的 `require` 出现这两个模块（eino-ext 会带进 `libs/acl/openai v0.1.17` 等 indirect）。**不要**用 `GOSUMDB=off` 或 `GOPRIVATE=*` 绕校验。

- [ ] **Step 2: 写失败的测试**

新建 `internal/ai/model_test.go`：

```go
package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"

	"wails-ts-ai/internal/apperr"
)

// 缺 baseUrl / model 一律挡成 validation.failed：设置页留空是真实场景，
// 让它去撞 openai 客户端的构造错误只会得到一句没有码的英文。
func TestNewOpenAIModelRequiresEndpointAndModel(t *testing.T) {
	cases := []struct {
		name string
		cfg  ModelConfig
	}{
		{"空 baseUrl", ModelConfig{Model: "gpt-4o-mini", APIKey: "k"}},
		{"空 model", ModelConfig{BaseURL: "https://api.openai.com/v1", APIKey: "k"}},
	}
	for _, c := range cases {
		_, err := NewOpenAIModel(context.Background(), c.cfg)
		if apperr.Code(err) != apperr.ValidationFailed {
			t.Errorf("%s: 码 = %q, want %q", c.name, apperr.Code(err), apperr.ValidationFailed)
		}
	}
}

// 构造客户端不联网，所以这条测试离线也过——这是实测出来的性质，不是假设：
// 探针第一版拿 openai.NewChatModel 当"服务端是否活着"的探活，结果对
// 一个没人监听的端口也返回成功（§0.8 D 末条，假阳性）。
// 这里反过来用这个性质：BaseURL 指向 127.0.0.1:1，构造仍应成功，且拿到的
// 实例满足 model.ToolCallingChatModel（能被塞进 ChatModelAgentConfig.Model）。
func TestNewOpenAIModelConstructsOffline(t *testing.T) {
	cm, err := NewOpenAIModel(context.Background(), ModelConfig{
		BaseURL:     "http://127.0.0.1:1/v1",
		Model:       "mock",
		APIKey:      "mock",
		Temperature: 0.7,
		Timeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("离线构造想要成功，得到 %v", err)
	}
	if cm == nil {
		t.Fatal("返回 nil 模型")
	}
}

// Temperature 在 openai.ChatModelConfig 里是 *float32（实测字段类型）。
// 工厂入参用 float64 是因为设置页那条链是 float64（AIConfig.Temperature），
// 转换只准发生在这一处——多一处就多一次精度口径分叉。
//
// 注意上面那两行是为什么存在这个转换，不是这条测试测的东西：构造客户端不联网，
// 所以拿它测不出 temperature 到底有没有发出去（实测删掉 model.go 里的
// `Temperature: &temp`，本文件其他测试一律不变红）。真正钉住这个指针的是下面那条。
func TestTemperatureZeroValueIsPassedExplicitly(t *testing.T) {
	cm, err := NewOpenAIModel(context.Background(), ModelConfig{
		BaseURL: "http://127.0.0.1:1/v1", Model: "mock", APIKey: "mock", Temperature: 0,
	})
	if err != nil || cm == nil {
		t.Fatalf("temperature=0 是合法输入（区间 [0,2] 的下界），得到 %v", err)
	}
}

// 空凭据单独一条码（ai.key_missing），前端才知道该提示"没配凭据"而不是"模型调用失败"。
// 这条不能并进上面那个表驱动用例：实测删掉 model.go 里的 APIKey 分支，
// 表驱动的 case 全都先撞在 ValidationFailed 上，测试照绿——这个分支本来零覆盖。
func TestNewOpenAIModelRequiresCredential(t *testing.T) {
	_, err := NewOpenAIModel(context.Background(), ModelConfig{
		BaseURL: "http://127.0.0.1:1/v1", Model: "mock", APIKey: "",
	})
	if apperr.Code(err) != apperr.AIKeyMissing {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.AIKeyMissing)
	}
}

// 这条才是 `Temperature: &temp`（指针，不是裸 float64）的真正出处：
// 指向本地 mock 服务发一次非流式请求，只看请求体。temperature 是 0，
// 一旦实现写成"0 就不传"或用 omitempty 的裸 float32，字段会整个消失，
// 服务端拿自己的默认值——用户把温度拉到 0 却静默失效。
// 响应回一个合法的 chat.completion，免得客户端重试把这条测试变成网络竞速。
func TestZeroTemperatureReachesTheRequest(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-mock","object":"chat.completion","model":"mock",` +
			`"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()

	cm, err := NewOpenAIModel(context.Background(), ModelConfig{
		BaseURL: srv.URL, Model: "mock", APIKey: "mock", Temperature: 0,
	})
	if err != nil {
		t.Fatalf("构造: %v", err)
	}
	if _, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")}); err != nil {
		t.Fatalf("请求没发出去，测不到请求体: %v", err)
	}
	v, ok := got["temperature"]
	if !ok {
		t.Fatal("请求体里没有 temperature：0 值被丢了，指针转换没生效")
	}
	if f, _ := v.(float64); f != 0 {
		t.Errorf("temperature = %v, want 0", v)
	}
}
```

最后两条是执行本任务时做变异检查补出来的，不是原计划内容：前三条对 `ai.key_missing`
分支和 `*float32` 温度指针都是零覆盖——实测把实现里那两处删掉，前三条全部照绿。
"删掉实现能变红"才算钉住，所以补了空凭据那条和拿 `httptest` 读请求体的那条。

- [ ] **Step 3: 跑测试，确认失败**

Run: `go test ./internal/ai/ -v`
Expected: 编译失败，`undefined: NewOpenAIModel` / `undefined: ModelConfig`。

- [ ] **Step 4: 写实现**

新建 `internal/ai/model.go`：

```go
// Package ai 是 Eino ADK 的封装层：模型工厂、工具、事件转译、取消。
//
// 边界（计划二 §1.1）：本包不 import internal/service，也不 import internal/config。
// 凭据与模型配置一律作参数进来——外部输入只在组合根进一次。
// 凭据（API Key）永远只以参数穿过本包，不导出、不落库、不进任何绑定类型（§0.7）。
package ai

import (
	"context"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"

	"wails-ts-ai/internal/apperr"
)

// ModelConfig 是建一个模型需要的全部输入。没有 Key 字段名以外的秘密：
// APIKey 就叫 APIKey，它是入参、不是任何服务方法的返回值或导出字段。
type ModelConfig struct {
	BaseURL     string
	Model       string
	APIKey      string
	Temperature float64
	Timeout     time.Duration
}

// ModelFactory 是可注入的建模型口子。生产用 NewOpenAIModel；
// 测试与离线验收（Task 29 的 mock 端点）换实现——没有这个口子，ADK 那条链就只能联网测。
type ModelFactory func(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error)

// DefaultTimeout 是给 ChatService 兜底用的：设置里没有 timeout 键，
// 超时不该变成一个需要用户配的东西，但也不该没有。
const DefaultTimeout = 60 * time.Second

// NewOpenAIModel 是默认的 ModelFactory。
// 实测过的坑：openai.ChatModelConfig.Temperature 是 *float32，不是 float64，
// 直接塞 cfg.Temperature 编译不过；Timeout 是 time.Duration。
func NewOpenAIModel(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error) {
	if cfg.BaseURL == "" || cfg.Model == "" {
		return nil, apperr.New(apperr.ValidationFailed, "ai baseUrl and model must be configured")
	}
	if cfg.APIKey == "" {
		return nil, apperr.New(apperr.AIKeyMissing, "credential is not set")
	}
	temp := float32(cfg.Temperature)
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	cm, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:      cfg.APIKey,
		BaseURL:     cfg.BaseURL,
		Model:       cfg.Model,
		Temperature: &temp,
		Timeout:     timeout,
	})
	if err != nil {
		// 不包 fmt.Errorf("%w")：码必须在 Wails 边界上存活（§0.3）。
		return nil, apperr.New(apperr.AIModelCall, err.Error())
	}
	return cm, nil
}
```

- [ ] **Step 5: 跑测试确认通过**

Run: `go test ./internal/ai/ -v`
Expected: 5 个 PASS，`ok  	wails-ts-ai/internal/ai`。

- [ ] **Step 6: 全量门 + 收尾 tidy**

```bash
GOSUMDB=sum.golang.org go mod tidy
go build . && go vet ./internal/... . && gofmt -l internal/ main.go
git diff --stat go.mod go.sum
```
Expected: 编译与静态门全绿；`go diff` 里 go.mod 新增两个直接 require、go.sum 大幅膨胀（eino 依赖树很宽，这是预期的，见 §0.6 同类观察）。

- [ ] **Step 7: 提交**

```bash
git add go.mod go.sum internal/ai/model.go internal/ai/model_test.go
git commit -m "feat: 引入 eino ADK 与 openai 模型工厂"
```

---

### Task 17: internal/ai/tools.go —— 两个工具

**Files:**
- Create: `internal/ai/tools.go`
- Test: `internal/ai/tools_test.go`

工具的数据来源用**接口**而不是 `*store.DemoRepo`：`internal/ai` 因此不需要真库就能测，而"模板用户怎么把工具接到自己的表上"这件事也有一个明确的落点（实现 `ItemSource`）。

- [ ] **Step 1: 写失败的测试**

新建 `internal/ai/tools_test.go`：

```go
package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/tool"

	"wails-ts-ai/internal/apperr"
)

type fakeItems struct {
	gotName  string
	gotLimit int
	rows     []ItemRow
	err      error
}

func (f *fakeItems) QueryItems(name string, limit int) ([]ItemRow, error) {
	// 不回写 f.err：它是测试自己播的假错误，`f.err = ... , f.err` 是空操作，
	// 而且这种自赋值会被 go vet 直接判红（实测）。
	f.gotName, f.gotLimit = name, limit
	return f.rows, f.err
}

// 直接调 InvokableRun：工具函数本身要能脱机测，不必起整条 ADK。
func invoke(t *testing.T, tl tool.BaseTool, args string) (string, error) {
	t.Helper()
	info, ok := tl.(tool.InvokableTool)
	if !ok {
		t.Fatal("InferTool 的产物不是 InvokableTool")
	}
	return info.InvokableRun(context.Background(), args)
}

// 把工具的 JSON schema 拆成 (属性名, required 列表)。走 ToJSONSchema() 再序列化，
// 不要 json.Marshal(def.ParamsOneOf)：实测那样永远是 `{}`（ParamsOneOf 没有导出字段），
// 拿它断言等于什么都没断言。
func toolSchema(t *testing.T, tl tool.BaseTool) (map[string]json.RawMessage, []string) {
	t.Helper()
	def, err := tl.(tool.InvokableTool).Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	sc, err := def.ParamsOneOf.ToJSONSchema()
	if err != nil {
		t.Fatalf("ToJSONSchema: %v", err)
	}
	raw, err := json.Marshal(sc)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	var got struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	return got.Properties, got.Required
}

// 提示词里的参数名和 required 列表就长这样：模型照着它发参数。
// 这条同时钉住两件事——limit 必须可省（否则 tools.go 里的 DefaultToolLimit 兜底
// 永远不会被模型触发），以及名字是 name/limit（Task 29 的 mock 按这两个键发参数，
// 实测探针里用 search 时 query_items 静默返回 0 行，看起来像数据源坏了）。
func TestQueryItemsToolSchemaShape(t *testing.T) {
	tl, err := NewQueryItemsTool(&fakeItems{})
	if err != nil {
		t.Fatalf("NewQueryItemsTool: %v", err)
	}
	props, required := toolSchema(t, tl)
	for _, name := range []string{"name", "limit"} {
		if _, ok := props[name]; !ok {
			t.Errorf("schema 缺属性 %q，实际 = %v", name, props)
		}
	}
	if len(required) != 1 || required[0] != "name" {
		t.Errorf("required = %v, want [name]：limit 可省，见 tools.go 的 omitempty 注释", required)
	}
}

func TestQueryItemsToolParsesArguments(t *testing.T) {
	src := &fakeItems{rows: []ItemRow{{Name: "item-01", Price: 2.5, Quantity: 42}}}
	tl, err := NewQueryItemsTool(src)
	if err != nil {
		t.Fatalf("NewQueryItemsTool: %v", err)
	}
	out, err := invoke(t, tl, `{"name":"item","limit":3}`)
	if err != nil {
		t.Fatalf("InvokableRun: %v", err)
	}
	if src.gotName != "item" || src.gotLimit != 3 {
		t.Errorf("透传 = %q/%d, want item/3", src.gotName, src.gotLimit)
	}
	if !strings.Contains(out, "item-01") || !strings.Contains(out, "42") {
		t.Errorf("返回文本 = %q, want 含行数据", out)
	}
}

// limit<=0 是模型给参数时的常见形状（它不知道你们有默认值）。
// 不能一路传给仓储：DemoRepo.List 的 size 兜底是 20，但这里要的是"工具层的口径"，
// 而且缺省值写死在两个地方迟早分叉。
func TestQueryItemsToolDefaultsLimit(t *testing.T) {
	src := &fakeItems{}
	tl, err := NewQueryItemsTool(src)
	if err != nil {
		t.Fatalf("NewQueryItemsTool: %v", err)
	}
	if _, err := invoke(t, tl, `{"name":"x","limit":0}`); err != nil {
		t.Fatalf("InvokableRun: %v", err)
	}
	if src.gotLimit != DefaultToolLimit {
		t.Errorf("limit = %d, want %d", src.gotLimit, DefaultToolLimit)
	}
}

// 数据源出错时工具必须把带码错误原样抛出：ADK 会中断这一轮并把同一条错误链交给
// Runner 分类（§0.8 D：errors.As 拿得到 *apperr.Error，错误文本里没有码，只能按码分）。
func TestQueryItemsToolPropagatesCodedError(t *testing.T) {
	src := &fakeItems{err: apperr.New(apperr.DBInitFailed, "boom")}
	tl, err := NewQueryItemsTool(src)
	if err != nil {
		t.Fatalf("NewQueryItemsTool: %v", err)
	}
	_, err = invoke(t, tl, `{"name":"x","limit":1}`)
	if apperr.Code(err) != apperr.DBInitFailed {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.DBInitFailed)
	}
}

// 零字段入参结构体可用是实测（探针 TestInferToolEmptyInput：推出来的 params 是 {}）。
// 别因为"看着不像有 schema"就改成传一个假参数。
func TestCurrentTimeToolHasNoRequiredArguments(t *testing.T) {
	tl, err := NewCurrentTimeTool()
	if err != nil {
		t.Fatalf("NewCurrentTimeTool: %v", err)
	}
	props, required := toolSchema(t, tl)
	if len(props) != 0 {
		t.Errorf("无入参工具的 properties = %v, want 空", props)
	}
	if len(required) != 0 {
		t.Errorf("无入参工具的 required = %v, want 空", required)
	}
	out, err := invoke(t, tl, `{}`)
	if err != nil {
		t.Fatalf("InvokableRun: %v", err)
	}
	if !strings.Contains(out, "local") {
		t.Errorf("返回 = %q, want 含 local 字段", out)
	}
}

// 工具名是提示词的一部分，也是前端 chip 上显示的文字：改名要同步 spec/文案。
func TestToolNamesAreStable(t *testing.T) {
	q, err := NewQueryItemsTool(&fakeItems{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewCurrentTimeTool()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tool tool.BaseTool
		want string
	}{{q, "query_items"}, {c, "current_time"}} {
		def, err := tc.tool.(tool.InvokableTool).Info(context.Background())
		if err != nil {
			t.Fatalf("Info: %v", err)
		}
		if def.Name != tc.want {
			t.Errorf("工具名 = %q, want %q", def.Name, tc.want)
		}
	}
}
```

- [ ] **Step 2: 跑测试，确认失败**

Run: `go test ./internal/ai/ -run Tool -v`
Expected: 编译失败，`undefined: NewQueryItemsTool` / `NewCurrentTimeTool` / `ItemRow` / `DefaultToolLimit`。

- [ ] **Step 3: 写实现**

新建 `internal/ai/tools.go`：

```go
package ai

import (
	"context"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"wails-ts-ai/internal/apperr"
)

// ItemRow 是工具看得见的商品形状。为什么不在这里用 model.DemoItem：
// 工具输出会进提示词，字段越少越稳；模板用户接自己的表时实现 ItemSource 即可。
type ItemRow struct {
	Name     string  `json:"name"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
}

// ItemSource 是工具对世界的全部要求。service.ChatService 用 store.DemoRepo 实现它。
type ItemSource interface {
	QueryItems(name string, limit int) ([]ItemRow, error)
}

// DefaultToolLimit：模型省略 limit 时的口径。20 与 DemoRepo.List 的默认页大小一致，
// 少一处的话"工具里的默认"和"表格里看到的默认"会分叉。
const DefaultToolLimit = 20

// queryItemsInput 的 schema 由 json tag 决定，不是 jsonschema tag——实测：
// eino 的反射把"没带 omitempty 的字段"一律列进 required（eino-contrib/jsonschema
// reflect.go:112），所以 `jsonschema:"required"` 是空操作、`jsonschema:"optional"`
// 不起作用（两种写法都实测过，required 列表纹丝不动）。limit 想用"缺省 20"的语义
// 就必须带 omitempty，否则提示词告诉模型"limit 必填"，而 DefaultToolLimit 那段
// 兜底代码永远不会被模型触发。
type queryItemsInput struct {
	Name  string `json:"name" jsonschema_description:"要搜索的商品名称片段，子串匹配"`
	Limit int    `json:"limit,omitempty" jsonschema_description:"返回条数上限，缺省 20"`
}

type queryItemsOutput struct {
	Matched int       `json:"matched"`
	Items   []ItemRow `json:"items"`
}

// NewQueryItemsTool 把商品查询包成工具。入参就叫 name / limit：提示词里的 schema、
// 前端芯片、Task 29 的 mock 服务器三方按同一对名字对齐，改名要三处一起改。
func NewQueryItemsTool(src ItemSource) (tool.BaseTool, error) {
	return utils.InferTool("query_items", "按名称片段查询演示商品的价格与库存",
		func(_ context.Context, in *queryItemsInput) (*queryItemsOutput, error) {
			limit := in.Limit
			if limit <= 0 {
				limit = DefaultToolLimit
			}
			rows, err := src.QueryItems(in.Name, limit)
			if err != nil {
				// 原样抛出：ADK 中断本轮，Runner 按码分类（不要在这里换成文本）。
				return nil, err
			}
			return &queryItemsOutput{Matched: len(rows), Items: rows}, nil
		})
}

type currentTimeInput struct{}

type currentTimeOutput struct {
	Local string `json:"local"`
	UTC   string `json:"utc"`
}

// NewCurrentTimeTool 无入参——空字段结构体经 utils.InferTool 推出 {} 是实测过的。
func NewCurrentTimeTool() (tool.BaseTool, error) {
	return utils.InferTool("current_time", "返回当前时间（本地与 UTC，RFC3339）",
		func(_ context.Context, _ *currentTimeInput) (*currentTimeOutput, error) {
			now := time.Now()
			return &currentTimeOutput{Local: now.Format(time.RFC3339), UTC: now.UTC().Format(time.RFC3339)}, nil
		})
}

// Tools 一次性构造模板自带的两个工具。工具出错时 InferTool 会返回 error，
// 但那是"schema 推不出来"的构造期错误，与运行期工具失败无关。
func Tools(src ItemSource) ([]tool.BaseTool, error) {
	q, err := NewQueryItemsTool(src)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, "build query_items: "+err.Error())
	}
	c, err := NewCurrentTimeTool()
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, "build current_time: "+err.Error())
	}
	return []tool.BaseTool{q, c}, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/ai/ -v`
Expected: 11 个 PASS（Task 16 的 5 条 + 本任务的 6 条）。

- [ ] **Step 5: 静态门 + 提交**

```bash
go vet ./internal/... . && gofmt -l internal/ && go build .
git add internal/ai/tools.go internal/ai/tools_test.go
git commit -m "feat: ai 工具层，query_items 与 current_time"
```

---

### Task 18: internal/ai —— 事件契约与 Agent

**Files:**
- Create: `internal/ai/events.go`
- Create: `internal/ai/agent.go`
- Test: `internal/ai/events_test.go`

事件形状在这一步定死，因为 **bindgen 会从 `internal/ai` 的导出结构体生成 `frontend/bindings/wails-ts-ai/internal/ai/models.ts`**（实测：注册带结构体 payload 的事件后计数从 `7 Models, 1 Event` 变 `9 Models, 5 Events`）。字段名一旦定下来，改它就要重生成全部绑定 ID（§0.2）。

- [ ] **Step 1: 写失败的测试**

新建 `internal/ai/events_test.go`：

```go
package ai

import (
	"encoding/json"
	"testing"
)

// JSON 键名是前端契约的一部分：TS 侧 ToolEvent 的字段就是这个结构体的序列化形状。
// 用 struct 直接 marshal 断言，比读生成物早一步发现问题。
func TestToolEventJSONKeys(t *testing.T) {
	raw, err := json.Marshal(ToolEvent{CallId: "c1", Name: "query_items", Status: ToolStatusCalling, Detail: "d"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"callId":"c1","name":"query_items","status":"calling","detail":"d"}`
	if string(raw) != want {
		t.Fatalf("ToolEvent = %s, want %s", raw, want)
	}
}

func TestErrorEventJSONKeys(t *testing.T) {
	raw, err := json.Marshal(ErrorEvent{Code: "ai.tool_failed", Msg: "boom"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"code":"ai.tool_failed","msg":"boom"}`
	if string(raw) != want {
		t.Fatalf("ErrorEvent = %s, want %s", raw, want)
	}
}

// 事件名常量的字符串值是前端的引用点（生成的常量 AiToken 等映射回它们）。
// 改这里等于改协议，必须同步 locales 与 §0.8 E 的命名规则。
func TestEventNames(t *testing.T) {
	got := []string{EventToken, EventTool, EventError, EventDone}
	want := []string{"ai:token", "ai:tool", "ai:error", "ai:done"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("事件名[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// 工具状态的三个取值也是文案键的一部分（chat.tool.<status>）。
func TestToolStatuses(t *testing.T) {
	got := []string{ToolStatusCalling, ToolStatusCalled, ToolStatusFailed}
	want := []string{"calling", "called", "failed"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("状态[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
```

- [ ] **Step 2: 跑测试，确认失败**

Run: `go test ./internal/ai/ -run 'TestToolEvent|TestErrorEvent|TestEventNames|TestToolStatuses' -v`
Expected: 编译失败 `undefined: ToolEvent` 等。

- [ ] **Step 3: 写实现**

新建 `internal/ai/events.go`：

```go
package ai

// 事件名常量。main.go 用它们在 init() 里注册（Task 20）：注册调用必须直接写在 init()
// 且参数是常量，间接调用 bindgen 扫不到（wails 的 events.go:317-326 注释）。
// 名字里的冒号会翻成 PascalCase 常量：ai:token → 前端 AiToken（§0.8 E 实测）。
const (
	EventToken = "ai:token"
	EventTool  = "ai:tool"
	EventError = "ai:error"
	EventDone  = "ai:done"
)

// 三态而不是两态：模型"发起调用"与"拿到结果"是两个 ADK 事件，中间有耗时
// （§0.8 D 的形状表：事件 1 是 assistant 的 tool_calls 帧，事件 2 才是 role=tool 的结果）。
// spec 原文只有"已调用"，勘误见 §0.9 E9。
const (
	ToolStatusCalling = "calling"
	ToolStatusCalled  = "called"
	ToolStatusFailed  = "failed"
)

// ToolEvent 是 ai:tool 的 payload。字段名即 JSON 键名，也是生成的 TS 类字段名。
//
// 注意：工具真的失败时 ADK 不发 role=tool 事件，而是中断整轮并给出 ev.Err
// （§0.8 D：那条错误里 errors.As 能取回 *apperr.Error）。所以 failed 状态
// 由 Runner 从错误事件反推：它把最后一条 calling 的 CallId 放进 ErrorEvent，
// 前端据此把对应 chip 改成 failed——不要指望这里能发出 failed。
type ToolEvent struct {
	CallId string `json:"callId"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// ErrorEvent 是 ai:error 的 payload。Code 一定是 apperr 码表里的一个，
// 前端按 t('errors:'+code) 取文案（§0.3 的约定在事件上同样成立）。
type ErrorEvent struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
}
```

新建 `internal/ai/agent.go`：

```go
package ai

import (
	"context"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
)

// Instruction 是模板的固定系统提示词。写死它是有意的：模板要展示的是"工具怎么接、
// 流怎么转译"，不是一个提示词工程 playground。
// 提示词里点名了两个工具能干什么，模型才会去调——改名（Task 17 的名字断言）要同步这里。
const Instruction = "你是这个 Wails 模板应用的助手。" +
	"你可以用 query_items 查询演示商品的价格与库存，用 current_time 获取当前时间。" +
	"回答用用户所用的语言。"

// MaxIterations 一轮对话里模型-工具往返的上限。4 够用且可预期；
// 它必须显式设置：默认值由 ADK 决定，不写就等于把行为押在一个库的默认上。
const MaxIterations = 4

// NewAgent 组装 ChatModelAgent。模型与工具都由参数进来（见本包边界）。
func NewAgent(ctx context.Context, cm model.ToolCallingChatModel, tools []tool.BaseTool) (*adk.ChatModelAgent, error) {
	return adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:          "assistant",
		Instruction:   Instruction,
		Model:         cm,
		MaxIterations: MaxIterations,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools},
		},
	})
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/ai/ -v`
Expected: 15 个 PASS（Task 16 的 5 条 + Task 17 的 6 条 + 本任务 4 条）。`NewAgent` 的可编译性由 Task 19 的测试第一次真实使用；这里只保证签名成立（`adk.NewChatModelAgent` 返回 `(*adk.ChatModelAgent, error)`，实测在 `adk/chatmodel.go:503`；`ChatModelAgentConfig` 是 `TypedChatModelAgentConfig[*schema.Message]` 的别名，字段在 `adk/chatmodel.go:260`——执行 Task 18 时核对过，本计划原文写的 `adk/agent.go` 是路径笔误，字段名一个没错）。

- [ ] **Step 5: 静态门 + 提交**

```bash
go vet ./internal/... . && gofmt -l internal/ && go build .
git add internal/ai/events.go internal/ai/agent.go internal/ai/events_test.go
git commit -m "feat: ai 事件契约与 Agent 组装"
```

---
### Task 19: internal/ai/runner.go —— 流式转译、取消与落库回调

**Files:**
- Create: `internal/ai/runner.go`
- Test: `internal/ai/runner_test.go`
- Modify: `internal/ai/events.go`（`ToolEvent` 的注释第二段，Step 3 里给原文）

这是整个 AI 模块唯一"知道 ADK"的地方：把 `adk.AgentEvent` 流转成四个 Wails 事件，把 ADK 的错误分成三类，保证同时只有一轮在跑。**全部离线可测**——假模型 + 记录用的假 emitter，不联网、不需要密钥。

- [ ] **Step 1: 写失败的测试**

新建 `internal/ai/runner_test.go`（四个假件都是模板的一部分，Task 20 的服务层测试照抄这个形状）：

```go
package ai

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"

	"wails-ts-ai/internal/apperr"
)

// recEmitter 记录发出的事件。Emit 必须是并发安全的：drive 在别的 goroutine 里。
type recEmitter struct {
	mu    sync.Mutex
	names []string
	datas []any
}

func (e *recEmitter) Emit(name string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.names = append(e.names, name)
	e.datas = append(e.datas, data)
}

func (e *recEmitter) snapshot() ([]string, []any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.names...), append([]any(nil), e.datas...)
}

// tokens 拼出所有 ai:token 的文本；空串 chunk 会在这里现形。
func (e *recEmitter) tokens() string {
	_, datas := e.snapshot()
	var b strings.Builder
	for _, d := range datas {
		if s, ok := d.(string); ok {
			b.WriteString(s)
		}
	}
	return b.String()
}

// wait 轮询到终态事件（ai:done 或 ai:error）为止。
// 不用 channel：drive 里 done 与 error 都可能一条都不发（早退），超时比死等好诊断。
func wait(t *testing.T, e *recEmitter) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		names, _ := e.snapshot()
		for _, n := range names {
			if n == EventDone || n == EventError {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("5s 内没等到 ai:done 或 ai:error")
}

// fakeToolModel 完全离线：第一轮要工具（工具名由字段决定），第二轮把工具结果复述出来。
// 三个方法的形状是探针里跑通的（probe-eino/fake_test.go），WithTools 返回自己即可。
type fakeToolModel struct {
	toolName string
	reply    string
}

func (f *fakeToolModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return f, nil
}

func (f *fakeToolModel) Generate(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	if hasToolResult(in) {
		return schema.AssistantMessage(f.reply, nil), nil
	}
	return schema.AssistantMessage("", f.calls()), nil
}

func (f *fakeToolModel) Stream(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if hasToolResult(in) {
		// 中间那条空 chunk 是真实存在的（§0.8 D）：collector 必须跳过它。
		// 切片按 rune 走：reply 是中文，按字节切会劈开一个汉字的中间字节。
		r := []rune(f.reply)
		return schema.StreamReaderFromArray([]*schema.Message{
			schema.AssistantMessage(string(r[:2]), nil),
			schema.AssistantMessage("", nil),
			schema.AssistantMessage(string(r[2:]), nil),
		}), nil
	}
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("", f.calls())}), nil
}

func (f *fakeToolModel) calls() []schema.ToolCall {
	return []schema.ToolCall{{ID: "call-1", Function: schema.FunctionCall{Name: f.toolName, Arguments: `{}`}}}
}

func hasToolResult(msgs []*schema.Message) bool {
	for _, m := range msgs {
		if m != nil && m.Role == schema.Tool {
			return true
		}
	}
	return false
}

// toolThenFailModel 第一轮要工具，拿到工具结果的第二轮报错。
// 存在的意义：让"工具已经成功返回、随后整轮因别的原因失败"这个顺序可测——
// 只有这个顺序能看出 pending 有没有在 role=tool 事件后被清空。
type toolThenFailModel struct {
	toolName string
	cause    error
}

func (f *toolThenFailModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return f, nil
}

func (f *toolThenFailModel) call() []schema.ToolCall {
	return []schema.ToolCall{{ID: "call-1", Function: schema.FunctionCall{Name: f.toolName, Arguments: `{}`}}}
}

func (f *toolThenFailModel) Generate(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	if hasToolResult(in) {
		return nil, f.cause
	}
	return schema.AssistantMessage("", f.call()), nil
}

func (f *toolThenFailModel) Stream(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if hasToolResult(in) {
		return nil, f.cause
	}
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("", f.call())}), nil
}

// slowModel 每 200ms 发一条 chunk、一共 20 条，且听 ctx：
// 用来测取消，也用来测"一轮还在跑时第二次 Start 被拒"。
// schema.Pipe + sw.Send(nil, ctx.Err()) 的形状来自探针 cancelprobe/main.go:49-66。
type slowModel struct{}

func (s *slowModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) { return s, nil }

func (s *slowModel) Generate(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	select {
	case <-time.After(200 * time.Millisecond):
		return schema.AssistantMessage("generated-done", nil), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *slowModel) Stream(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		defer sw.Close()
		for i := 0; i < 20; i++ {
			timer := time.NewTimer(200 * time.Millisecond)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				sw.Send(nil, ctx.Err())
				return
			}
			timer.Stop()
			if sw.Send(schema.AssistantMessage("c", nil), nil) {
				return
			}
		}
	}()
	return sr, nil
}

func fakeTools(t *testing.T, src ItemSource) []tool.BaseTool {
	t.Helper()
	tools, err := Tools(src)
	if err != nil {
		t.Fatalf("Tools: %v", err)
	}
	return tools
}

type noItems struct{}

func (noItems) QueryItems(string, int) ([]ItemRow, error) {
	return []ItemRow{{Name: "item-01", Price: 2.5, Quantity: 42}}, nil
}

func TestRunTranslatesToolsAndTokens(t *testing.T) {
	e := &recEmitter{}
	var finished []string
	r := NewRunner()
	err := r.Start(RunParams{
		Model:    &fakeToolModel{toolName: "current_time", reply: "库存 42 件"},
		Tools:    fakeTools(t, noItems{}),
		UserText: "库存多少",
		Emitter:  e,
		Finish:   func(text string) error { finished = append(finished, text); return nil },
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)

	names, datas := e.snapshot()
	var toolStatus []string
	var tokenCount int
	for i, n := range names {
		switch n {
		case EventTool:
			te := datas[i].(ToolEvent)
			toolStatus = append(toolStatus, te.Status+":"+te.Name)
		case EventToken:
			tokenCount++
			if s := datas[i].(string); s == "" {
				t.Errorf("发出了空 token chunk")
			}
		}
	}
	// 实测的形状：calling 与 called 是两个事件（§0.8 D 的形状表，勘误 E9）。
	want := []string{"calling:current_time", "called:current_time"}
	if strings.Join(toolStatus, ",") != strings.Join(want, ",") {
		t.Errorf("工具事件序列 = %v, want %v", toolStatus, want)
	}
	if got := e.tokens(); got != "库存 42 件" {
		t.Errorf("token 拼接 = %q, want %q", got, "库存 42 件")
	}
	if names[len(names)-1] != EventDone {
		t.Errorf("最后一个事件 = %q, want %q", names[len(names)-1], EventDone)
	}
	if len(finished) != 1 || finished[0] != "库存 42 件" {
		t.Errorf("Finish 收到 %v, want [库存 42 件]", finished)
	}
	if r.Busy() {
		t.Error("结束后 Busy 应为 false")
	}
	// 终态事件发完必须能再起一轮：end() 只在 drive 的 defer 里跑，
	// 光看 Busy 断言不出"下一轮真被接受"，第二次 Start 才是那门炮。
	e2 := &recEmitter{}
	if err := r.Start(RunParams{
		Model: &fakeToolModel{toolName: "current_time", reply: "第二轮"}, Tools: fakeTools(t, noItems{}), UserText: "再来", Emitter: e2,
	}); err != nil {
		t.Errorf("结束后第二次 Start 应被接受，得到 %v", err)
	}
	wait(t, e2)
}

// 工具返回带码错误时 ADK 不发 role=tool 事件，而是中断整轮：
// 实测 errors.As 能取回 *apperr.Error，而错误文本里不含码（§0.8 D），
// 所以必须按码分类，并把还挂在 pending 上的 calling chip 补成 failed。
func TestRunEmitsFailedToolEventAndCodedError(t *testing.T) {
	// 长消息：既要钉住"芯片的 detail 也过 clip"，也要证明芯片截断不影响 ai:error 的原文。
	long := strings.Repeat("响", toolDetailLimit+50)
	failing, err := utils.InferTool("boom", "always fails",
		func(_ context.Context, _ *currentTimeInput) (*currentTimeOutput, error) {
			return nil, apperr.New(apperr.AIToolFailed, long)
		})
	if err != nil {
		t.Fatalf("InferTool: %v", err)
	}
	e := &recEmitter{}
	var finished []string
	r := NewRunner()
	if err := r.Start(RunParams{
		// 模型要调 "boom"，而 "boom" 这个工具一定失败——工具名对上才会真的执行它。
		Model:    &fakeToolModel{toolName: "boom", reply: "不该走到这里"},
		Tools:    []tool.BaseTool{failing},
		UserText: "跑一下",
		Emitter:  e,
		Finish:   func(text string) error { finished = append(finished, text); return nil },
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)

	names, datas := e.snapshot()
	if names[len(names)-1] != EventError {
		t.Fatalf("最后事件 = %q, want %q（全量事件 %v）", names[len(names)-1], EventError, names)
	}
	ee := datas[len(datas)-1].(ErrorEvent)
	// 实测 errors.As 能从 ADK 的 [NodeRunError] 包装里取回 *apperr.Error，
	// 而错误文本不含码——所以这里期望的是工具自己的码，不是兜底的 ai.model_call_failed。
	if ee.Code != apperr.AIToolFailed {
		t.Errorf("码 = %q, want %q", ee.Code, apperr.AIToolFailed)
	}
	if ee.Msg != long {
		t.Errorf("ai:error 的 Msg 应原样透传 %d rune，得到 %d rune", len([]rune(long)), len([]rune(ee.Msg)))
	}
	// 还挂在 pending 上的 calling chip 必须被补成 failed，前端才不用自己推断。
	var sawFailed bool
	for i, n := range names[:len(names)-1] {
		te := datas[i].(ToolEvent)
		if n == EventTool && te.Status == ToolStatusFailed {
			sawFailed = true
			// events.go 把 detail 的上限写成载荷契约，failed 分支也得上这道闸。
			if want := toolDetailLimit + 1; len([]rune(te.Detail)) != want {
				t.Errorf("failed 芯片的 detail = %d rune, want %d（含省略号）", len([]rune(te.Detail)), want)
			}
		}
	}
	if !sawFailed {
		t.Errorf("没有发出 status=failed 的工具事件：%v", names)
	}
	if len(finished) != 0 {
		t.Errorf("出错时不该落库，Finish 收到 %v", finished)
	}
}

// 取消口径（§0.8 D）：普通 context.WithCancel 这条路 errors.Is(err, context.Canceled) 为 true，
// 不引 adk.WithCancel()（那条给 *adk.CancelError，还要解释 Mode）。
// 取消不半截落库：Finish 一次都不该被调。
func TestCancelEmitsRunCancelledAndDoesNotPersist(t *testing.T) {
	e := &recEmitter{}
	var finished []string
	r := NewRunner()
	if err := r.Start(RunParams{
		Model:    &slowModel{},
		Tools:    fakeTools(t, noItems{}),
		UserText: "说长一点",
		Emitter:  e,
		Finish:   func(text string) error { finished = append(finished, text); return nil },
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// 等到至少一条 token 再取消：证明"流跑起来了才掐"。
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && len(e.tokens()) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if len(e.tokens()) == 0 {
		t.Fatal("没收到任何 token，取消测试没测到东西")
	}
	if !r.Cancel() {
		t.Fatal("Cancel() 想要 true")
	}
	wait(t, e)

	names, datas := e.snapshot()
	if names[len(names)-1] != EventError {
		t.Fatalf("最后事件 = %q, want %q", names[len(names)-1], EventError)
	}
	ee := datas[len(datas)-1].(ErrorEvent)
	if ee.Code != apperr.AICancelled {
		t.Errorf("码 = %q, want %q", ee.Code, apperr.AICancelled)
	}
	if len(finished) != 0 {
		t.Errorf("取消不该落库，Finish 收到 %v", finished)
	}
	// 迭代器会自己收尾（实测），drive 退出时 end() 已经把 running 清掉。
	deadline2 := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline2) && r.Busy() {
		time.Sleep(10 * time.Millisecond)
	}
	if r.Busy() {
		t.Error("取消后 Busy 应归 false")
	}
}

// 同时只允许一轮：第二次的错误码是 validation.failed，不是"静默忽略"。
// 前端要据此禁用发送按钮，模板也得有个说得过去的行为。
func TestSecondStartWhileRunningIsRejected(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{Model: &slowModel{}, Tools: fakeTools(t, noItems{}), UserText: "第一轮", Emitter: e}); err != nil {
		t.Fatalf("Start#1: %v", err)
	}
	// Start 返回时 running 已经置上（锁内赋值，go 语句在其之后），所以这里不用等。
	if !r.Busy() {
		t.Fatal("Start 返回后 Busy 应立即为 true")
	}
	err := r.Start(RunParams{Model: &slowModel{}, Tools: fakeTools(t, noItems{}), UserText: "第二轮", Emitter: e})
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Errorf("第二次 Start 的码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
	if !r.Cancel() {
		t.Error("Cancel 想要 true")
	}
}

// 没有 Finish 也能跑（Finish 是可选回调，nil 时不落库但不能 panic）。
func TestRunWithoutFinish(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{Model: &fakeToolModel{toolName: "current_time", reply: "无回调"}, Tools: fakeTools(t, noItems{}), UserText: "hi", Emitter: e}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)
}

// Finish 出错（比如库里那行被删了）要变成 ai:error，不能悄悄吞掉、也不能发 ai:done。
func TestFinishErrorBecomesErrorEvent(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model: &fakeToolModel{toolName: "current_time", reply: "要落库的文本"}, Tools: fakeTools(t, noItems{}), UserText: "hi", Emitter: e,
		Finish: func(string) error { return apperr.New(apperr.DBNotFound, "session gone") },
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)
	names, datas := e.snapshot()
	last := datas[len(datas)-1].(ErrorEvent)
	if names[len(names)-1] != EventError || last.Code != apperr.DBNotFound {
		t.Fatalf("想要 db.not_found 的错误事件，得到 %v / %+v", names, last)
	}
}

// classify 的取消判定必须在 apperr 判定之前：工具被掐时返回的正是 ctx.Err()，
// 顺序反了会被归成 ai.model_call_failed。
func TestClassifyOrderPrefersCancel(t *testing.T) {
	wrapped := errors.Join(apperr.New(apperr.AIToolFailed, "x"), context.Canceled)
	ee, _ := classify(wrapped, ToolEvent{CallId: "c1", Name: "boom", Status: ToolStatusCalling})
	if ee.Code != apperr.AICancelled {
		t.Fatalf("码 = %q, want %q", ee.Code, apperr.AICancelled)
	}
}

// 兜底分支（既不是取消也没有码）此前零覆盖：实测把 classify 最后一行的
// AIModelCall 改成 AIKeyMissing，整个套件照绿。供应商返回 4xx/5xx 时走的正是这条，
// 所以 Msg 要原样透传——那是用户唯一能看到的诊断信息。
// failed 必须是 nil：一句普通错误不是工具引起的，乱补芯片会把已完成的 chip 涂红。
func TestClassifyPlainErrorFallsBackToModelCall(t *testing.T) {
	ee, failed := classify(errors.New("HTTP 500 boom"), ToolEvent{CallId: "c1", Name: "current_time", Status: ToolStatusCalling})
	if ee.Code != apperr.AIModelCall {
		t.Errorf("码 = %q, want %q", ee.Code, apperr.AIModelCall)
	}
	if ee.Msg != "HTTP 500 boom" {
		t.Errorf("Msg = %q, want 原样透传 %q", ee.Msg, "HTTP 500 boom")
	}
	if failed != nil {
		t.Errorf("普通错误不该补工具事件，得到 %+v", *failed)
	}
}

// 工具已经 called 之后，pending 必须清空：classify 的 apperr 分支只在还挂着
// calling 时补 failed。这条端到端同时钉住 consume 里的 c.pending = ToolEvent{}
// 和 classify 里的 Status != calling 判断——实测删掉任意一处，本条转红。
func TestNoFailedChipAfterCompletedTool(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model: &toolThenFailModel{toolName: "current_time",
			// 码随便挑一个既不是兜底也不是工具的：本条要区分"apperr 分支取到的码"
			// 和"兜底的 ai.model_call_failed"，用 AIModelCall 就分辨不出来了。
			cause: apperr.New(apperr.DBNotFound, "第二轮炸了")},
		Tools:    fakeTools(t, noItems{}),
		UserText: "先查再报错",
		Emitter:  e,
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)

	names, datas := e.snapshot()
	last := datas[len(datas)-1].(ErrorEvent)
	if names[len(names)-1] != EventError || last.Code != apperr.DBNotFound {
		t.Fatalf("想要 db.not_found 的错误事件，得到 %v / %+v", names, last)
	}
	for i := range names[:len(names)-1] {
		if te, ok := datas[i].(ToolEvent); ok && te.Status == ToolStatusFailed {
			t.Errorf("工具已 called，仍补出 failed 芯片：%+v（全量事件 %v）", te, names)
		}
	}
}

// NewAgent 失败（实测 nil 模型 → adk 的 `agent 'Model' is required`）必须带着码回来：
// 裸错误过 Wails 边界会序列化成 `{}`，前端只拿到一个查不到文案的空码。
func TestStartCodesAgentConstructionFailure(t *testing.T) {
	r := NewRunner()
	err := r.Start(RunParams{Tools: fakeTools(t, noItems{}), UserText: "hi", Emitter: &recEmitter{}})
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("码 = %q, want %q（原文 %v）", apperr.Code(err), apperr.ValidationFailed, err)
	}
	if r.Busy() {
		t.Error("构造失败的一轮不该把 Runner 置成 running")
	}
}

// 空 Emitter 会在 drive 的 goroutine 里 panic，而别的 goroutine 里的 panic 直接打死进程。
// 所以 Start 必须在起 goroutine 之前把它挡成一个返回的错误——本条在缺守卫时是崩溃，不是普通失败。
func TestStartRejectsNilEmitter(t *testing.T) {
	r := NewRunner()
	err := r.Start(RunParams{Model: &fakeToolModel{toolName: "current_time", reply: "没人收事件"}, Tools: fakeTools(t, noItems{}), UserText: "hi"})
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
	if r.Busy() {
		t.Error("被拒的一轮不该把 Runner 置成 running")
	}
}

// Finish 里返回普通错误是真实场景（xorm 写失败给的 sqlite 错误没有码）。
// 无码不能变成空码事件：前端按 t('errors:') 查文案，空串永远查不到。
func TestFinishUncodedErrorGetsDBCode(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model: &fakeToolModel{toolName: "current_time", reply: "要落库的文本"}, Tools: fakeTools(t, noItems{}), UserText: "hi", Emitter: e,
		Finish: func(string) error { return errors.New("disk on fire") },
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)
	names, datas := e.snapshot()
	last := datas[len(datas)-1].(ErrorEvent)
	if names[len(names)-1] != EventError || last.Code != apperr.DBInitFailed {
		t.Fatalf("想要 db.init_failed 的错误事件，得到 %v / %+v", names, last)
	}
	if last.Msg != "disk on fire" {
		t.Errorf("Msg = %q, want 原样透传 %q", last.Msg, "disk on fire")
	}
}

// detail 封顶是事件契约的一部分：工具结果整段进事件太占。
// 按 rune 截：按字节截会把中文劈成半个字，前端拿到乱码。
func TestClipCapsToolDetail(t *testing.T) {
	if got := clip("库存 42 件"); got != "库存 42 件" {
		t.Errorf("短文本不该被改，得到 %q", got)
	}
	exact := strings.Repeat("商", toolDetailLimit)
	if got := clip(exact); got != exact {
		t.Errorf("恰好到上限的文本不该被截，得到 %d rune", len([]rune(got)))
	}
	got := clip(strings.Repeat("商", toolDetailLimit+10))
	if len([]rune(got)) != toolDetailLimit+1 {
		t.Errorf("长度 = %d rune, want %d", len([]rune(got)), toolDetailLimit+1)
	}
	if !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, exact) {
		t.Errorf("截断结果 = %q, want 前 %d 个 rune + 省略号", got, toolDetailLimit)
	}
}
```

- [ ] **Step 2: 跑测试，确认失败**

Run: `go test ./internal/ai/ -v`
Expected: 编译失败，`undefined: NewRunner` / `RunParams` / `Emitter` / `classify`。

- [ ] **Step 3: 写实现**

新建 `internal/ai/runner.go`：

```go
package ai

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"wails-ts-ai/internal/apperr"
)

// Emitter 是本包对"往外发事件"的全部要求。
// 生产实现是 main 里的惰性 emitter（Task 20）；测试实现是 append 到切片的假 emitter。
type Emitter interface {
	Emit(name string, data any)
}

// RunParams 是一次运行的全部输入。历史、模型、工具都由调用方备好——
// ai 层不认识 store，也不认识设置页（§1.1 的边界）。
type RunParams struct {
	Model    model.ToolCallingChatModel
	Tools    []tool.BaseTool
	History  []*schema.Message
	UserText string
	Emitter  Emitter
	// Finish 只在整轮成功且有文本时被调一次；返回 error 就转成 ai:error。
	// 取消与出错都不调它：半截的 assistant 文本不落库（模板口径，README 会写）。
	Finish func(assistantText string) error
}

// toolDetailLimit 给 ai:tool 的 detail 封顶：工具结果整段进事件太占，
// 前端 chip 只需要能看出来"调了什么、大概拿到什么"。
const toolDetailLimit = 200

// Runner 保证同时只有一轮在跑，并持有取消句柄。
// 取消用普通 context（不用 adk.WithCancel()）：实测那条路上 errors.Is(ev.Err, context.Canceled)
// 为 true、分类简单，且迭代器会自己收尾（§0.8 D 的 A/B/C/D 四用例）。
type Runner struct {
	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
}

func NewRunner() *Runner { return &Runner{} }

// Busy 报告是否有轮次在跑。
func (r *Runner) Busy() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// Cancel 取消当前轮次；没有在跑的轮次时返回 false（前端的停止按钮可能点后移一下）。
// 不在这里把 running 置 false：drive 的 defer end() 才是唯一清状态的地方，
// 否则事件还没发完 Busy 就假绿了，第二次 Start 会插进来。
func (r *Runner) Cancel() bool {
	r.mu.Lock()
	cancel := r.cancel
	running := r.running
	r.mu.Unlock()
	if !running || cancel == nil {
		return false
	}
	cancel()
	return true
}

// Start 起一轮运行并立刻返回；结果全部经 Emitter 异步送出。
// 模型/工具/历史是参数，所以"起不来"能在调用方当场报错，不用等事件。
func (r *Runner) Start(p RunParams) error {
	// 先挡空 Emitter：drive 在 goroutine 里调 p.Emitter.Emit，nil 会 panic，
	// 而 panic 在别的 goroutine 里是当场终止整个进程——组合根传错参数不该把应用打死。
	if p.Emitter == nil {
		return apperr.New(apperr.ValidationFailed, "emitter is required")
	}
	runCtx, cancel := context.WithCancel(context.Background())

	agent, err := NewAgent(runCtx, p.Model, p.Tools)
	if err != nil {
		cancel()
		// 必须给码：裸错误过 Wails 边界会序列化成 `{}`（apperr.go 的注释那条实测），
		// 前端只能拿到 t('errors:') 查不到的空串。NewAgent 的失败是配置级
		// （实测 nil 模型 → adk 的 `agent 'Model' is required`），归 validation.failed。
		return apperr.New(apperr.ValidationFailed, "build agent: "+err.Error())
	}
	runner := adk.NewRunner(runCtx, adk.RunnerConfig{Agent: agent, EnableStreaming: true})
	// 复制一份 history 再追加：append 到调用方的切片上会踩它的底层数组。
	msgs := append(append([]*schema.Message{}, p.History...), schema.UserMessage(p.UserText))

	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		cancel()
		return apperr.New(apperr.ValidationFailed, "a run is already in progress")
	}
	r.running, r.cancel = true, cancel
	r.mu.Unlock()

	go r.drive(runCtx, cancel, runner, msgs, p)
	return nil
}

func (r *Runner) end() {
	r.mu.Lock()
	r.running, r.cancel = false, nil
	r.mu.Unlock()
}

// drive 是唯一消费事件循环的地方。
// 注意 runCtx 与 cancel 都传进来：cancel 在早退分支（NewAgent 之后的构造失败）里
// 也必须被调用，否则每轮都泄一个 context（govet 不报，本机又跑不了 -race，见 §0.8 G）。
func (r *Runner) drive(runCtx context.Context, cancel context.CancelFunc, runner *adk.Runner, msgs []*schema.Message, p RunParams) {
	defer cancel()
	defer r.end()

	c := &collector{emitter: p.Emitter}
	iter := runner.Run(runCtx, msgs)
	for {
		ev, ok := iter.Next()
		if !ok {
			break
		}
		if err := c.consume(ev); err != nil {
			c.fail(err)
			return
		}
	}

	text := c.text.String()
	if text != "" && p.Finish != nil {
		if err := p.Finish(text); err != nil {
			code := apperr.Code(err)
			if code == "" {
				code = apperr.DBInitFailed
			}
			c.emitter.Emit(EventError, ErrorEvent{Code: code, Msg: err.Error()})
			return
		}
	}
	c.emitter.Emit(EventDone, nil)
}

func (c *collector) fail(err error) {
	ee, failed := classify(err, c.pending)
	if failed != nil {
		c.emitter.Emit(EventTool, *failed)
	}
	c.emitter.Emit(EventError, ee)
}

// collector 把 ADK 事件流转成 Wails 事件并攒最终文本。
// 不是并发安全的：只被 drive 那一个 goroutine 用。
type collector struct {
	emitter Emitter
	text    strings.Builder
	// pending 是最后一条 calling；工具失败时靠它把 chip 补成 failed。
	// 只留一条是有意的简化：eino 默认并行执行同一帧里的多个 tool_calls
	// （compose/tool_node.go:212 的 ExecuteSequentially 缺省 false），
	// 所以一帧里有两个调用时，先回来的 role=tool 会把 pending 清空，
	// 另一个的芯片会停在 calling。模板不为此上 map——README 的已知限制写这条。
	pending ToolEvent
}

// consume 处理一个事件。返回的 error 一律交给 classify。
//
// 形状是实测的（§0.8 D 的形状表）：assistant 的 tool_calls 帧 Content 为空、
// role=tool 的事件非流式、最终回答才是逐 token 的流。
// 前两个 nil 判断不押"实测形状永远成立"：事件结构是 ADK 对外的类型，
// 逐 token 之外还可能有只带 Action 的帧，这里留空就是一条都不发（§0.8 D 只量了成功路径）。
func (c *collector) consume(ev *adk.AgentEvent) error {
	if ev == nil {
		return nil
	}
	if ev.Err != nil {
		return ev.Err
	}
	if ev.Output == nil || ev.Output.MessageOutput == nil {
		return nil
	}
	mv := ev.Output.MessageOutput

	if mv.Role == schema.Tool {
		detail, err := variantText(mv)
		if err != nil {
			return err
		}
		callId := ""
		if mv.Message != nil {
			callId = mv.Message.ToolCallID
		}
		c.pending = ToolEvent{}
		c.emitter.Emit(EventTool, ToolEvent{
			CallId: callId, Name: mv.ToolName, Status: ToolStatusCalled, Detail: clip(detail),
		})
		return nil
	}

	if mv.IsStreaming {
		defer mv.MessageStream.Close()
		for {
			chunk, err := mv.MessageStream.Recv()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			c.handle(chunk)
		}
	}
	msg, err := mv.GetMessage()
	if err != nil {
		return err
	}
	c.handle(msg)
	return nil
}

func (c *collector) handle(m *schema.Message) {
	if m == nil {
		return
	}
	for _, tc := range m.ToolCalls {
		c.pending = ToolEvent{CallId: tc.ID, Name: tc.Function.Name, Status: ToolStatusCalling}
		c.emitter.Emit(EventTool, c.pending)
	}
	// 空 Content 的 chunk 是真实存在的（工具调用那一帧）。不跳过会在前端气泡里
	// 多出空串，还会把"正在调用"的占位挤掉。
	if m.Role == schema.Assistant && m.Content != "" {
		c.text.WriteString(m.Content)
		c.emitter.Emit(EventToken, m.Content)
	}
}

// variantText 取一个变体里的文本：非流式读 Message，流式排空。
// 实测工具事件是非流式的，但 EnableStreaming 只约束模型输出，
// 押"这里永远不会是流"等于把一次实测当永久保证。
func variantText(mv *adk.TypedMessageVariant[*schema.Message]) (string, error) {
	if !mv.IsStreaming {
		m, err := mv.GetMessage()
		if err != nil {
			return "", err
		}
		if m == nil {
			return "", nil
		}
		return m.Content, nil
	}
	defer mv.MessageStream.Close()
	var b strings.Builder
	for {
		chunk, err := mv.MessageStream.Recv()
		if errors.Is(err, io.EOF) {
			return b.String(), nil
		}
		if err != nil {
			return "", err
		}
		if chunk != nil {
			b.WriteString(chunk.Content)
		}
	}
}

// classify 把 ADK 的错误分三类，顺序是刻意的：
// 先判取消（实测取消路径上 ev.Err 满足 errors.Is(err, context.Canceled)，
// 而工具被掐时返回的正是 ctx.Err()，顺序反了会被误归成模型调用失败），
// 再按 apperr 码判（实测 errors.As 取得回 *apperr.Error，且错误文本里不含码——按文本分必错），
// 剩下的都算模型调用失败。
// pending 还挂着 calling 时才补一条 failed 的工具事件：ADK 在工具出错时不发 role=tool 事件。
// 已经收过 role=tool 的（pending 被清空）不补——那枚 chip 早就是 called 了，再发一条
// 空 CallId 的 failed 会让前端多出一个没有归属的红色芯片。
func classify(err error, pending ToolEvent) (ErrorEvent, *ToolEvent) {
	if errors.Is(err, context.Canceled) {
		return ErrorEvent{Code: apperr.AICancelled, Msg: "run cancelled"}, nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		if pending.Status != ToolStatusCalling {
			return ErrorEvent{Code: ae.Code, Msg: ae.Msg}, nil
		}
		failed := pending
		failed.Status = ToolStatusFailed
		// clip 不是可选项：events.go 把 detail 的上限写成载荷契约，而这里塞的是
		// 工具/供应商的原文（实测可能整段包住响应体）。ai:error 的 msg 保持原文，
		// 那是给用户看的诊断信息；芯片只用来认"哪个工具、大概为什么"。
		failed.Detail = clip(ae.Msg)
		return ErrorEvent{Code: ae.Code, Msg: ae.Msg}, &failed
	}
	return ErrorEvent{Code: apperr.AIModelCall, Msg: err.Error()}, nil
}

func clip(s string) string {
	r := []rune(s)
	if len(r) <= toolDetailLimit {
		return s
	}
	return string(r[:toolDetailLimit]) + "…"
}
```

同一步里把 `internal/ai/events.go` 中 `ToolEvent` 注释的第二段改掉（原文说"由 Runner 从错误事件反推、不要指望这里发 failed"，实测设计是 Runner 直接补发 failed 事件，前端只管渲染）。原文：

```go
// 注意：工具真的失败时 ADK 不发 role=tool 事件，而是中断整轮并给出 ev.Err
// （§0.8 D：那条错误里 errors.As 能取回 *apperr.Error）。所以 failed 状态
// 由 Runner 从错误事件反推：它把最后一条 calling 的 CallId 放进 ErrorEvent，
// 前端据此把对应 chip 改成 failed——不要指望这里能发出 failed。
```

改成：

```go
// 注意：工具真的失败时 ADK 不发 role=tool 事件，而是中断整轮并给出 ev.Err
// （§0.8 D：那条错误里 errors.As 能取回 *apperr.Error，而错误文本不含码）。
// Runner 会把还挂在 pending 上的 calling 补成 failed 再发 ai:error，
// 所以前端只管按 status 渲染三种 chip，不需要自己推断。
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/ai/ -v -count=1`
Expected: 全绿，28 个 PASS（Task 16–18 的 15 条 + 本任务的 13 条：7 条原设计 + 5 条阶段一评审补的覆盖，见 §0.9 E21 + 1 条阶段二补的，见 §0.9 E22）。并发正确性靠 `recEmitter` 的显式锁与 `Cancel` 前后的 `Busy` 断言；**本机加不了 `-race`**（§0.8 G 实测：`go test -race` 在 Windows 上要 cgo/gcc，这里 `runtime/cgo: cgo.exe: exit status 2` 直接 build failed）。装了 mingw-w64 的机器上可以额外跑一遍 `go test ./internal/ai/ -race -count=1` 加强门，但它是可选步骤，不是验收门。

收尾做了六处变异复现（都在仓库外的副本里，改完即还原）：删 `consume` 的 pending 复位、去掉 `classify` 的 `pending.Status != calling` 判断、去掉 `Start` 的空 Emitter 守卫、把兜底码 `ai.model_call_failed` 改成别的码、把 `code == ""` 的兜底改成别的码、把 `clip` 改成按字节截——每一处都能把对应的测试打红。前两条在原设计的 22 条测试下是**绿的**（§0.9 E21）。

- [ ] **Step 5: 静态门 + 提交**

```bash
go vet ./internal/... . && gofmt -l internal/ && go build .
git add internal/ai/runner.go internal/ai/runner_test.go internal/ai/events.go
git commit -m "feat: ai Runner，ADK 事件流转译与取消分类"
```

---

### Task 20: ChatService + 惰性 Emitter + 组合根接线 + 绑定与安全门

**Files:**
- Create: `internal/service/chat_service.go`
- Test: `internal/service/chat_service_test.go`
- Create: `emitter.go`（package main）
- Modify: `main.go`（`init()` 注册事件、服务列表、删 `cfg.AIAPIKey` 那条 TODO 注释）
- 生成物：`frontend/bindings/**`（重新生成，不入库）

- [ ] **Step 1: 写失败的测试**

新建 `internal/service/chat_service_test.go`：

```go
package service

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	eimodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"wails-ts-ai/internal/ai"
	"wails-ts-ai/internal/apperr"
	"wails-ts-ai/internal/store"
	"wails-ts-ai/internal/store/model"
)

// 假件形状照抄 internal/ai/runner_test.go（那个文件是本包的先例）。
// import 别名 eimodel 是必须的：本文件里的 model 指 internal/store/model。
type stubModel struct{}

func (s *stubModel) WithTools([]*schema.ToolInfo) (eimodel.ToolCallingChatModel, error) {
	return s, nil
}

func (s *stubModel) Generate(_ context.Context, _ []*schema.Message, _ ...eimodel.Option) (*schema.Message, error) {
	return schema.AssistantMessage("stub 回答", nil), nil
}

func (s *stubModel) Stream(_ context.Context, _ []*schema.Message, _ ...eimodel.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("stub 回答", nil)}), nil
}

type collectEmitter struct {
	mu    sync.Mutex
	names []string
}

func (e *collectEmitter) Emit(name string, _ any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.names = append(e.names, name)
}

func (e *collectEmitter) has(name string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, n := range e.names {
		if n == name {
			return true
		}
	}
	return false
}

func newChat(t *testing.T, envCredential string) (*ChatService, *collectEmitter, *store.Store) {
	t.Helper()
	s := newStore(t)
	// factory 在这里被换成假模型：没有这个口子，本包的测试就得联网（Task 16 的边界规则）。
	factory := func(context.Context, ai.ModelConfig) (eimodel.ToolCallingChatModel, error) { return &stubModel{}, nil }
	em := &collectEmitter{}
	return NewChatService(s, NewSettingsService(s), envCredential, factory, em), em, s
}

func waitEvent(t *testing.T, em *collectEmitter, name string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if em.has(name) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("5s 内没等到事件 %q", name)
}

func TestCreateSessionRejectsEmptyTitle(t *testing.T) {
	svc, _, s := newChat(t, "env-cred")
	_, err := svc.CreateSession("   ")
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
	// 会话名由前端按当前语言给（locales chat.newSession），Go 不硬编码中文标题。
	_ = s
}

// 凭据一条都没有时 Send 必须报 ai.key_missing，而不是去建模型再撞 openai 的错误。
func TestSendWithoutCredentialIsKeyMissing(t *testing.T) {
	svc, _, s := newChat(t, "")
	sess, err := svc.CreateSession("t")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.Settings.Set(model.KeyAIBaseURL, "https://x"); err != nil {
		t.Fatal(err)
	}
	if err := s.Settings.Set(model.KeyAIModel, "m"); err != nil {
		t.Fatal(err)
	}
	err = svc.Send(sess.ID, "hi")
	if apperr.Code(err) != apperr.AIKeyMissing {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.AIKeyMissing)
	}
}

// HasCredential 是唯一关于凭据的可见信息：一个布尔。
// 名字不叫 HasAPIKey 是有意的——绑定层的守卫会 grep api_key（§0.7），
// 而"凭据"这个词进生成物无害。
func TestHasAndSetCredential(t *testing.T) {
	svc, _, _ := newChat(t, "")
	if has, err := svc.HasCredential(); err != nil || has {
		t.Fatalf("初始 = %v,%v, want false,nil", has, err)
	}
	if err := svc.SetCredential("override"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	if has, err := svc.HasCredential(); err != nil || !has {
		t.Fatalf("覆盖后 = %v,%v, want true,nil", has, err)
	}
	// 空串=清除：环境变量也没有时回到未配置。
	if err := svc.SetCredential(""); err != nil {
		t.Fatalf("清除: %v", err)
	}
	if has, _ := svc.HasCredential(); has {
		t.Fatal("清除后仍报告有凭据")
	}
	// 环境变量里只有空白 = 没配：不这样挡，HasCredential 报"有凭据"、
	// Send 拿着空白凭据去建模型，用户看到的是一条对不上号的 ai.model_call_failed。
	ws, _, _ := newChat(t, "   ")
	if has, err := ws.HasCredential(); err != nil || has {
		t.Fatalf("空白环境变量 = %v,%v, want false,nil", has, err)
	}
}

// 这条是 §0.7 的硬门：内存覆盖之后，设置导出（前端能一次性拿到的那张表）
// 里仍然一个字都不该出现。与 store 层的 TestSettingsDumpCarriesNoCredentials
// 同一套正则；这里多扫两个真值，因为那条测试只查键名、查不出"值被写进来"。
func TestCredentialNeverLeaksThroughSettingsDump(t *testing.T) {
	svc, _, _ := newChat(t, "env-secret-value")
	if err := svc.SetCredential("memory-secret-value"); err != nil {
		t.Fatal(err)
	}
	// 覆盖凭据不能顺带改设置：先把一个键写脏，验证导出里没有凭据字样。
	rows, err := svc.store.Settings.All()
	if err != nil {
		t.Fatalf("Settings.All: %v", err)
	}
	body, err := json.Marshal(rows)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if pat := regexp.MustCompile(`(?i)api.?key|secret|token|password|credential`); pat.Match(body) {
		t.Errorf("设置导出含可疑字样：%s", body)
	}
	for _, leak := range []string{"env-secret-value", "memory-secret-value"} {
		if strings.Contains(string(body), leak) {
			t.Errorf("设置导出泄漏凭据 %q：%s", leak, body)
		}
	}
	// 库里仍然是那五个白名单键——SetCredential 没有偷偷加行。
	if len(rows) != 5 {
		t.Errorf("设置行数 = %d, want 5", len(rows))
	}
	// HasCredential 的返回类型是 bool：编译期就保证了它带不出凭据本身。
	has, err := svc.HasCredential()
	if err != nil || !has {
		t.Fatalf("HasCredential = %v,%v, want true,nil", has, err)
	}
}

func TestSendPersistsUserAndAssistantAndEmitsDone(t *testing.T) {
	svc, em, _ := newChat(t, "env-cred")
	if err := svc.settings.SetAIConfig(AIConfig{BaseURL: "https://x", Model: "m", Temperature: 0.5, ContextN: 8}); err != nil {
		t.Fatal(err)
	}
	sess, err := svc.CreateSession("标题")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := svc.Send(sess.ID, "你好"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitEvent(t, em, ai.EventDone)

	msgs, err := svc.Messages(sess.ID)
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Role != "user" || msgs[1].Role != "assistant" {
		t.Fatalf("消息 = %+v, want user+assistant 两条", msgs)
	}
	if msgs[1].Content != "stub 回答" {
		t.Errorf("assistant 内容 = %q, want %q", msgs[1].Content, "stub 回答")
	}
	if busy, err := svc.Busy(); err != nil || busy {
		t.Errorf("done 之后 Busy = %v,%v, want false,nil", busy, err)
	}
}

// 空文本不发请求：模型调用是要花用户额度的，前端也拦不住手滑的回车。
func TestSendRejectsEmptyText(t *testing.T) {
	svc, _, s := newChat(t, "env-cred")
	sess, err := svc.CreateSession("t")
	if err != nil {
		t.Fatal(err)
	}
	_ = s
	if err := svc.Send(sess.ID, "   "); apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
}

// hangModel 的流一直挂着，直到被取消——用来把 Runner 占住。
// 形状照抄 internal/ai/runner_test.go 的 slowModel（schema.Pipe + ctx.Done）。
type hangModel struct{}

func (h *hangModel) WithTools([]*schema.ToolInfo) (eimodel.ToolCallingChatModel, error) {
	return h, nil
}

func (h *hangModel) Generate(ctx context.Context, _ []*schema.Message, _ ...eimodel.Option) (*schema.Message, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (h *hangModel) Stream(ctx context.Context, _ []*schema.Message, _ ...eimodel.Option) (*schema.StreamReader[*schema.Message], error) {
	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		defer sw.Close()
		<-ctx.Done()
		sw.Send(nil, ctx.Err())
	}()
	return sr, nil
}

// 一轮在跑时第二次 Send 必须被拒，且码原样透传（Runner 给的是 validation.failed）。
// Runner.Start 是"先占位再起 goroutine"，所以 Send 一返回 Busy 就是 true，不用等。
// 取消这一路顺带验三件事：Stop 返回 true、错误事件是 ai.run_cancelled、半截文本不落库。
func TestSendWhileRunningIsRejected(t *testing.T) {
	s := newStore(t)
	hanging := func(context.Context, ai.ModelConfig) (eimodel.ToolCallingChatModel, error) { return &hangModel{}, nil }
	em := &collectEmitter{}
	svc := NewChatService(s, NewSettingsService(s), "env-cred", hanging, em)
	if err := svc.settings.SetAIConfig(AIConfig{BaseURL: "https://x", Model: "m", Temperature: 0.5, ContextN: 8}); err != nil {
		t.Fatal(err)
	}
	first, err := svc.CreateSession("a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateSession("b")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Send(first.ID, "第一条"); err != nil {
		t.Fatalf("Send#1: %v", err)
	}
	if busy, err := svc.Busy(); err != nil || !busy {
		t.Fatalf("Send 之后 Busy = %v,%v, want true,nil", busy, err)
	}
	err = svc.Send(second.ID, "第二条")
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("第二次的码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
	// 被拒的一轮一个字都不该留下：先落库再被 Runner 挡，库里会多出一条没有回答的
	// 用户消息，下次当历史整段重放给模型（Send 的占位检查就是为这条存在）。
	rows, err := svc.Messages(second.ID)
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("被拒的 Send 留下了 %d 条消息：%s", len(rows), rows[0].Content)
	}
	stopped, err := svc.Stop()
	if err != nil || !stopped {
		t.Fatalf("Stop = %v,%v, want true,nil", stopped, err)
	}
	waitEvent(t, em, ai.EventError)
	msgs, err := svc.Messages(first.ID)
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Role != "user" {
		t.Errorf("取消后消息 = %+v, want 只有 1 条 user（半截 assistant 不落库）", msgs)
	}
	if em.has(ai.EventDone) {
		t.Error("取消的路径不该发 ai:done")
	}
}

// 历史映射的口径：只有 user/assistant 且内容非空才进上下文。
// 工具行不回填——那是过程，重放它会让模型以为还能看到那次调用的结果。
func TestToSchemaMessagesFiltersRows(t *testing.T) {
	in := []*model.ChatMessage{
		{Role: "user", Content: "问"},
		{Role: "assistant", Content: ""},
		{Role: "tool", Content: "结果", ToolName: "query_items"},
		{Role: "system", Content: "不该有这行"},
		{Role: "assistant", Content: "答"},
	}
	got := toSchemaMessages(in)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2（%+v）", len(got), got)
	}
	if got[0].Role != schema.User || got[0].Content != "问" || got[1].Content != "答" {
		t.Errorf("映射 = %+v, want 问/答 两条且顺序保持", got)
	}
}

// Stop 在没有轮次时返回 false（前端按钮不报错，只是没东西可停）。
func TestStopWhenIdle(t *testing.T) {
	svc, _, _ := newChat(t, "env-cred")
	stopped, err := svc.Stop()
	if err != nil || stopped {
		t.Fatalf("Stop = %v,%v, want false,nil", stopped, err)
	}
}

// 会话 CRUD 的码必须透传（删两次→db.not_found，不是静默成功）。
func TestSessionLifecycleCodes(t *testing.T) {
	svc, _, _ := newChat(t, "env-cred")
	sess, err := svc.CreateSession("生命周期")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RenameSession(sess.ID, "改名"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSession(sess.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSession(sess.ID); apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("重复删除的码 = %q, want %q", apperr.Code(err), apperr.DBNotFound)
	}
	if _, err := svc.Messages(sess.ID); apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("读已删会话的码 = %q, want %q", apperr.Code(err), apperr.DBNotFound)
	}
}
```

`newChat` 返回 `*store.Store`，所以这个测试文件的 import 里要有 `"wails-ts-ai/internal/store"`（Step 1 的代码块已列全，逐个对照一遍——Go 的未用 import 是编译错误，多写一个同样编不过）。

- [ ] **Step 2: 跑测试，确认失败**

Run: `go test ./internal/service/ -run 'TestCreateSession|TestSend|TestHas|TestCredential|TestToSchema|TestStop|TestSessionLifecycle' -v`
Expected: 编译失败，`undefined: ChatService` / `NewChatService` / `toSchemaMessages`。

- [ ] **Step 3: 写实现**

新建 `internal/service/chat_service.go`：

```go
package service

import (
	"context"
	"strings"
	"sync"

	"github.com/cloudwego/eino/schema"

	"wails-ts-ai/internal/ai"
	"wails-ts-ai/internal/apperr"
	"wails-ts-ai/internal/store"
	"wails-ts-ai/internal/store/model"
)

// ChatService 是前端看到的 AI 入口。两条硬约束（spec §6、计划二 §0.7）：
//  1. 凭据只以构造参数与内存字段存在——不入库、不作任何方法的返回值、
//     不写成导出字段（Wails 会把导出字段序列化给前端）。
//  2. 本文件 import internal/ai，反过来不行：ai 层不认识服务与设置。
type ChatService struct {
	store    *store.Store
	settings *SettingsService
	runner   *ai.Runner
	factory  ai.ModelFactory
	emitter  ai.Emitter

	mu sync.Mutex
	// envCredential 来自环境变量（config.Load 读一次）。credential 是设置页的内存覆盖，
	// 优先于环境变量，进程退出即消失。
	envCredential string
	credential    string
}

func NewChatService(s *store.Store, settings *SettingsService, envCredential string, factory ai.ModelFactory, emitter ai.Emitter) *ChatService {
	return &ChatService{
		store:    s,
		settings: settings,
		runner:   ai.NewRunner(),
		factory:  factory,
		emitter:  emitter,
		// 环境变量里填空格等于没填：不 Trim 的话 HasCredential 报"有凭据"，
		// Send 会带着一个纯空白的凭据去建模型，错误落到 ai.model_call_failed。
		envCredential: strings.TrimSpace(envCredential),
	}
}

func (svc *ChatService) currentCredential() string {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if svc.credential != "" {
		return svc.credential
	}
	return svc.envCredential
}

// HasCredential 只回答"有没有凭据"，绝不把凭据本身返回给前端。
// 方法名里不出现 key/api 字样：绑定层的守卫会 grep 生成物（含注释），"凭据"这个词无害。
func (svc *ChatService) HasCredential() (bool, error) {
	return svc.currentCredential() != "", nil
}

// SetCredential 是内存覆盖，空串表示清除。绝不落库——settings 表白名单里没有相关键，
// 这里也不新开键（TestCredentialNeverLeaksThroughBindingsSurface 钉着行数）。
func (svc *ChatService) SetCredential(credential string) error {
	credential = strings.TrimSpace(credential)
	svc.mu.Lock()
	svc.credential = credential
	svc.mu.Unlock()
	return nil
}

// --- 会话 CRUD：纯转发，但码必须透传（不包 fmt.Errorf("%w")，见包注释）---

func (svc *ChatService) ListSessions() ([]*model.ChatSession, error) {
	return svc.store.Chat.ListSessions()
}

// CreateSession 的 title 由前端按当前语言给（locales 的 chat.newSession），
// Go 不硬编码任何语言的默认标题——那是把 i18n 做反了。
func (svc *ChatService) CreateSession(title string) (*model.ChatSession, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, apperr.New(apperr.ValidationFailed, "session title is required")
	}
	cfg, err := svc.settings.AIConfig()
	if err != nil {
		return nil, err
	}
	id, err := svc.store.Chat.CreateSession(title, cfg.Model)
	if err != nil {
		return nil, err
	}
	return svc.store.Chat.GetSession(id)
}

func (svc *ChatService) RenameSession(id int64, title string) error {
	return svc.store.Chat.RenameSession(id, strings.TrimSpace(title))
}

func (svc *ChatService) DeleteSession(id int64) error { return svc.store.Chat.DeleteSession(id) }

// Messages 取整段历史给 UI（不是 AI 的截断上下文，那条是 RecentMessages）。
func (svc *ChatService) Messages(id int64) ([]*model.ChatMessage, error) {
	return svc.store.Chat.AllMessages(id)
}

// --- 运行 ---

// Send 起一轮对话并立刻返回；token、工具、错误、结束都走注册事件。
// 前置顺序是刻意的：校验文本 → 读设置 → 查凭据 → 建模型 → 落用户消息 → 起 Runner。
// 建模型放在落库之前，因为"没配好就跑"不该在库里留一条没有回答的用户消息。
func (svc *ChatService) Send(sessionID int64, userText string) error {
	text := strings.TrimSpace(userText)
	if text == "" {
		return apperr.New(apperr.ValidationFailed, "message is empty")
	}
	// 占位检查放在任何写库之前：Runner.Start 自己也会挡（它给的也是 validation.failed），
	// 但那时用户消息已经落库了——一条没有回答的行会留在历史里，下次整段重放给模型。
	if svc.runner.Busy() {
		return apperr.New(apperr.ValidationFailed, "a run is already in progress")
	}
	cfg, err := svc.settings.AIConfig()
	if err != nil {
		return err
	}
	if cfg.BaseURL == "" || cfg.Model == "" {
		return apperr.New(apperr.ValidationFailed, "ai baseUrl and model must be configured")
	}
	credential := svc.currentCredential()
	if credential == "" {
		return apperr.New(apperr.AIKeyMissing, "no credential configured")
	}
	cm, err := svc.factory(context.Background(), ai.ModelConfig{
		BaseURL: cfg.BaseURL, Model: cfg.Model, APIKey: credential,
		Temperature: cfg.Temperature, Timeout: ai.DefaultTimeout,
	})
	if err != nil {
		return err
	}
	tools, err := ai.Tools(&demoItemSource{repo: svc.store.Demo})
	if err != nil {
		return err
	}
	history, err := svc.store.Chat.RecentMessages(sessionID, cfg.ContextN)
	if err != nil {
		return err
	}
	if _, err := svc.store.Chat.AppendMessage(sessionID, "user", text, ""); err != nil {
		return err
	}
	return svc.runner.Start(ai.RunParams{
		Model:    cm,
		Tools:    tools,
		History:  toSchemaMessages(history),
		UserText: text,
		Emitter:  svc.emitter,
		Finish: func(assistantText string) error {
			_, err := svc.store.Chat.AppendMessage(sessionID, "assistant", assistantText, "")
			return err
		},
	})
}

// Stop 取消当前轮次；没有在跑时返回 false，不报错。
// 取消后这轮的半截文本不落库（口径在 ai.RunParams.Finish 的注释里）。
func (svc *ChatService) Stop() (bool, error) {
	return svc.runner.Cancel(), nil
}

func (svc *ChatService) Busy() (bool, error) {
	return svc.runner.Busy(), nil
}

// toSchemaMessages 只映 user/assistant 且内容非空的行。
// 工具行不进上下文：那是过程，重放它等于让模型以为那次调用的结果还看得到。
func toSchemaMessages(rows []*model.ChatMessage) []*schema.Message {
	out := make([]*schema.Message, 0, len(rows))
	for _, r := range rows {
		if r == nil || strings.TrimSpace(r.Content) == "" {
			continue
		}
		switch r.Role {
		case "user":
			out = append(out, schema.UserMessage(r.Content))
		case "assistant":
			out = append(out, schema.AssistantMessage(r.Content, nil))
		}
	}
	return out
}

// demoItemSource 把 store.DemoRepo 适配成 ai.ItemSource。
// 这是本包唯一知道"工具的数据从哪来"的地方——模板用户接自己的表时改这一个类型。
type demoItemSource struct{ repo *store.DemoRepo }

func (d *demoItemSource) QueryItems(name string, limit int) ([]ai.ItemRow, error) {
	res, err := d.repo.List(store.ListQuery{Page: 1, Size: limit, Search: name})
	if err != nil {
		return nil, err
	}
	rows := make([]ai.ItemRow, 0, len(res.Items))
	for _, it := range res.Items {
		if it == nil {
			continue
		}
		rows = append(rows, ai.ItemRow{Name: it.Name, Price: it.Price, Quantity: it.Quantity})
	}
	return rows, nil
}
```

两件事属于同一步，别拖到后面：

1. `ChatRepo.GetSession(id int64) (*model.ChatSession, error)`：`CreateSession` 要返回整行（前端新建后立刻要知道 id 和 createdAt，而不是再发一次 List）。加到 `internal/store/repo_chat.go` 末尾：

```go
// GetSession 给 ChatService.CreateSession 用：Insert 会把自增 id 写回行对象，
// 但服务层要的是整行（title/model/created_at 都在库里生成），所以按 id 再读一次。
func (r *ChatRepo) GetSession(id int64) (*model.ChatSession, error) {
	row := &model.ChatSession{}
	ok, err := r.engine.ID(id).Get(row)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !ok {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	return row, nil
}
```

在 `internal/store/repo_chat_test.go` 补两条断言：

```go
func TestGetSessionRoundTrip(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("标题", "模型")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	got, err := s.Chat.GetSession(id)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.ID != id || got.Title != "标题" || got.Model != "模型" {
		t.Errorf("整行 = %+v, want id=%d 标题/模型", got, id)
	}
	if _, err := s.Chat.GetSession(id + 1000); apperr.Code(err) != apperr.DBNotFound {
		t.Errorf("缺行想要 db.not_found，得到 %v", err)
	}
}
```

2. `chat_service.go` 不 import `time`（`ai.DefaultTimeout` 已经是 `time.Duration`，这里不产出时长字面量）。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/... -v -count=1`
Expected: 三个包全 `ok`（`wails-ts-ai/internal/ai`、`.../service`、`.../store`）。

- [ ] **Step 5: 写惰性 Emitter（package main）**

新建 `emitter.go`：

```go
package main

import "github.com/wailsapp/wails/v3/pkg/application"

// lazyEmitter 实现 ai.Emitter。
//
// 惰性是必须的，不是风格：application.Get() 在 application.New() 之前返回 nil
// （Get 就是 return globalApplication，而它到 New() 里才赋值），
// 而组合根在 New() 之前就把服务构造好了（main.go 的顺序 config → store → services → application）。
// 构造时抓引用等于把一个 nil 存进服务里，用到时已经是运行期。
type lazyEmitter struct{}

func (lazyEmitter) Emit(name string, data any) {
	app := application.Get()
	if app == nil {
		// 运行期不可能走到这里：服务方法只有在 App.Run() 之后才会被前端调到。
		// 但启动早期若有代码顺手发一条事件，也不该 panic。
		return
	}
	// Emit 的签名是 Emit(name string, data ...any) bool：0 个数据参数就是 nil payload。
	// ai:done 注册的正是 application.Void，传 nil 进去会被类型校验挡掉（§0.8 E）。
	if data == nil {
		app.Event.Emit(name)
		return
	}
	app.Event.Emit(name, data)
}
```

- [ ] **Step 6: main.go 接线**

`main.go:24-29` 的 `init()` 换成（注册调用必须直接写在 `init()` 里、参数是常量，bindgen 才扫得到；跨包常量实测可用，`internal/ai` 因此保持事件名的单一事实源）：

```go
func init() {
	// Register a custom event whose associated data type is string.
	// This is not required, but the binding generator will pick up registered events
	// and provide a strongly typed JS/TS API for them.
	// time 事件这一步先不动（frontend/src/App.tsx 仍在用，Task 23 才删）。
	application.RegisterEvent[string]("time")
	// 四个 AI 事件。名字常量来自 internal/ai，冒号会翻成前端常量：
	// ai:token → AiToken、ai:tool → AiTool、ai:error → AiError、ai:done → AiDone。
	application.RegisterEvent[string](ai.EventToken)
	application.RegisterEvent[ai.ToolEvent](ai.EventTool)
	application.RegisterEvent[ai.ErrorEvent](ai.EventError)
	application.RegisterEvent[application.Void](ai.EventDone)
}
```

`main.go:45-50` 的服务构造换成：

```go
	settings := service.NewSettingsService(db)
	demo := service.NewDemoService(db)
	stats := service.NewStatsService(db, cfg.DataDir)
	// cfg.AIAPIKey 以值传进 ChatService，只作构造参数：
	// 它不能成为任何导出字段（Wails 会把导出字段序列化给前端）。
	chat := service.NewChatService(db, settings, cfg.AIAPIKey, ai.NewOpenAIModel, lazyEmitter{})
```

`application.Options.Services` 列表里加 `application.NewService(chat)`（放在 `stats` 之后）。`time` 事件与 GreetService 这一步**先不动**（Task 23 删，因为 `frontend/src/App.tsx` 还在用它们）。

- [ ] **Step 7: 重新生成绑定并跑安全守卫**

```bash
go build . && wails3 generate bindings -ts -d frontend/bindings
```
Expected: 计数从计划一的 `4 Services, 14 Methods, 7 Models, 1 Event` 变成 **`5 Services, 24 Methods, 11 Models, 5 Events`**——算法：+1 个服务（ChatService）、+10 个方法（`ListSessions`/`CreateSession`/`RenameSession`/`DeleteSession`/`Messages`/`Send`/`Stop`/`Busy`/`HasCredential`/`SetCredential`）、+4 个模型（`ChatSession`、`ChatMessage` 随 ChatService 的返回值类型进绑定——今天 `internal/store/model/models.ts` 里只有 `DemoItem` 和 `Setting`，实测就是"不可达的 model 不生成"这条规则；`ToolEvent`、`ErrorEvent` 是事件 payload，bindgen 会为本包导出结构体生成 `frontend/bindings/wails-ts-ai/internal/ai/models.ts`）、事件 1→5（`time` 仍在，Task 23 才删）。生成物里 `events/index.ts` 应出现 `AiToken`/`AiTool`/`AiError`/`AiDone`（实测冒号按段翻成 PascalCase，§0.8 E）。**数字对不上就是契约变了**：多了方法/模型是预期的增补，少了或报错先查 `main.go` 的注册与 `init()` 里的常量写法，别改这里的期望值。

Run: `grep -rniE "AIAPIKey|api_key|apikey|api.?key" frontend/bindings/ ; echo "grep-exit=$?"`
Expected: **零输出、`grep-exit=1`**（§0.7 的机检门）。若命中，说明有服务的导出字段或返回值把 `Config` 漏了出去——回到 Step 3 检查字段大小写与方法签名，别改守卫。

Run: `grep -rn "Credential" frontend/bindings/wails-ts-ai/internal/service/chatservice.ts`
Expected: 只有 `HasCredential` / `SetCredential` 两个方法声明，且没有任何返回值含凭据（`HasCredential` 返回 `Promise<boolean>`）。

- [ ] **Step 8: 全量静态门 + 确认工作区没被 tidy 弄脏**

```bash
gofmt -l internal/ main.go emitter.go && go vet ./internal/... . && go build . && go test ./internal/... -count=1
git status --short
```
Expected: 前三条零输出、测试全 `ok`；`git status --short` 里只有预期的改动（`go.mod`/`go.sum` 若被 `go build` 之外的步骤 tidy 过，检查 diff 再决定是否提交）。

- [ ] **Step 9: 提交**

```bash
git add internal/service/chat_service.go internal/service/chat_service_test.go internal/store/repo_chat.go internal/store/repo_chat_test.go emitter.go main.go
git commit -m "feat: ChatService 与 AI 事件接线（凭据只进内存）"
```

---
## 4. 任务正文：前端（21–29）

### Task 21: 前端工具链基线（React 19 / Tailwind v4 / ESLint 10 / vitest 5）

**Files:**
- Modify: `frontend/package.json`（整体重写）
- Modify: `frontend/tsconfig.json`（整体重写，勘误 E6/E7）
- Modify: `frontend/vite.config.ts`（加 tailwind 插件与 `@` alias）
- Create: `frontend/eslint.config.mjs`
- Create: `frontend/vitest.config.ts`
- Create: `frontend/src/test/setup.ts`
- Create: `frontend/src/test/toolchain.test.tsx`
- Create: `frontend/src/styles/globals.css`（一行 `@import "tailwindcss";`，是 Task 22 init 的前置，见 Step 4b 与 §0.9 E26）
- Create: `frontend/tsconfig.node.json`（第二个 typecheck program，见 Step 3b 与 §0.9 E25）
- 生成物：`frontend/package-lock.json`（此前既未被跟踪也未被忽略；本任务按 Step 11 首次提交，见 §0.9 E24）

本任务**不碰 UI**：先把"编译—静态检查—测试"三条门立起来，Task 22 才能拿 shadcn 往上叠。所有版本号与惯用法都来自 §0.8 A/B/C 的实测；顺序错了（先 init 后装 Tailwind）会卡在 `Validating Tailwind CSS ✖`。

- [ ] **Step 1: 重写 `frontend/package.json`**

整体替换（依赖清单 = §0.8 A/B/C 实测的可行组合；`@wailsio/runtime` 保持计划一的 `3.1.0`）：

```json
{
  "name": "wails-ts-ai-frontend",
  "private": true,
  "version": "0.0.0",
  "type": "module",
  "engines": {
    "node": "^22.22.2 || ^24.15.0 || >=26"
  },
  "scripts": {
    "dev": "vite",
    "typecheck": "tsc -p tsconfig.json --noEmit && tsc -p tsconfig.node.json --noEmit",
    "lint": "eslint .",
    "test": "vitest run",
    "build": "npm run typecheck && vite build --mode production",
    "build:dev": "npm run typecheck && vite build --minify false --mode development",
    "postbuild": "node -e \"require('fs').writeFileSync('dist/.gitkeep','')\"",
    "postbuild:dev": "node -e \"require('fs').writeFileSync('dist/.gitkeep','')\"",
    "preview": "vite preview"
  },
  "dependencies": {
    "@wailsio/runtime": "3.1.0",
    "next-themes": "^0.4.6",
    "react": "^19.3.1",
    "react-dom": "^19.3.1"
  },
  "devDependencies": {
    "@eslint/js": "^10.0.1",
    "@tailwindcss/vite": "^4.3.4",
    "@testing-library/dom": "^10.4.2",
    "@testing-library/jest-dom": "^7.0.1",
    "@testing-library/react": "^16.3.3",
    "@testing-library/user-event": "^14.6.8",
    "@types/node": "^24.10.0",
    "@types/react": "^19.3.0",
    "@types/react-dom": "^19.3.0",
    "@vitejs/plugin-react": "^6.0.0",
    "eslint": "^10.14.0",
    "globals": "^17.14.0",
    "jsdom": "^30.1.3",
    "tailwindcss": "^4.3.4",
    "typescript": "^5.2.2",
    "typescript-eslint": "^8.72.1",
    "vite": "^8.2.4",
    "vitest": "^5.1.0"
  }
}
```

三处以上不能省的说明（每条都对应一次实测踩坑）：
- `engines` 用的是 `jsdom@30.1.3` 自己声明的范围（§0.8 C 实测：Node 24.9.0 会给 `EBADENGINE` 警告但测试照跑）。写进 `package.json` 是让下一个人在 `npm install` 时就看懂，而不是跑出错再猜。
- `@testing-library/dom` 必须显式装：`@testing-library/jest-dom/vitest` 在收集阶段 import 它，不装的话每个 suite 都 `Cannot find package '@testing-library/dom'`（§0.8 C）。
- **`next-themes` 放在 `dependencies` 而不是 `devDependencies`**：它既是运行期依赖（Task 25 的主题切换靠它往 `<html>` 挂 `class`，`vite build` 要把打进 bundle），又被 Step 8 的冒烟用例直接 import。放错边会导致"测试全绿、生产构建缺模块"。
- **`postbuild` 是为 §0.6 那条坑写的**：vite 默认 `emptyOutDir` 会删掉 `frontend/dist/.gitkeep`，而 `//go:embed all:frontend/dist` 需要这个目录非空。用 `node -e` 而不是 `touch`——npm 脚本在 Windows 上走 cmd，`touch` 不存在。

- [ ] **Step 2: 装依赖**

Run: `npm install`（在 `frontend/` 下）
Expected: 退出 0。本机 `~/.npmrc` 里有 `legacy-peer-deps=true`，它会**吞掉所有 peer 冲突**（§0.8 C）——所以这一步过了不代表干净环境也过；真要在 CI 上验，加 `--strict-peer-deps` 复现一次，别在本机下结论。
`@tailwindcss/vite` 是 Tailwind v4 的官方接入方式，v4 没有 `tailwind.config.js`（§0.8 A），因此**不要**创建配置文件。

- [ ] **Step 3: 重写 `frontend/tsconfig.json`**

整体替换（`baseUrl` + `paths` 是 shadcn 的 `@/` 别名前提，缺它 `shadcn init` 会报 `Validating import alias ✖`；`noUnusedLocals` 必须置 `false`，理由见勘误 E7）：

```json
{
  "compilerOptions": {
    "target": "ES2020",
    "useDefineForClassFields": true,
    "lib": ["ES2020", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "skipLibCheck": true,
    /* 浏览器这个 program 不该看见 node 全局：置空后 src/** 里写 `Buffer` 或 `__dirname`
       会当场红（实测 TS2591），而不是过了三道门、在浏览器运行时才炸。
       两个 vite/vitest 配置文件需要 node 类型，所以它们归 tsconfig.node.json 那个 program
       —— 不要把那两个文件加回这里的 include：node 的全局声明是程序级的，进来就整包可用。 */
    "types": [],

    /* Bundler mode */
    "moduleResolution": "bundler",
    "allowImportingTsExtensions": true,
    "resolveJsonModule": true,
    "isolatedModules": true,
    "noEmit": true,
    "jsx": "react-jsx",

    /* 路径别名：shadcn 与我们的 feature 代码都用 @/ 指 src/ */
    "baseUrl": ".",
    "paths": {
      "@/*": ["./src/*"]
    },

    /* Linting —— strict 与 noImplicitAny 都开（模板原本把 noImplicitAny 关了，实测开着也过）；
       未用变量交给 ESLint，因为生成物里必有未用 import（见下） */
    "strict": true,
    "noImplicitAny": true,
    "noFallthroughCasesInSwitch": true,
    "noUnusedLocals": false,
    "noUnusedParameters": false
  },
  "include": ["src", "bindings"]
}
```

`noUnusedLocals: false` 的原因（勘误 E7，实测）：shadcn 生成的 `src/components/ui/scroll-area.tsx:3` 有 `import * as React from "react"` 而没用到 `React`，`tsc` 立刻 TS6133，于是 fresh clone 的 `npm run build` 必红——不是我们写坏的。这道门挪到 ESLint（Step 5），并用变异验证过它真的还抓得住。

模板原文件末尾有一个多余的逗号（`"include": [...],`）——正因为 tsconfig 带注释与尾逗号，`node -e "JSON.parse(...)"` 之类的补丁脚本会当场报错，直接整体重写，别打补丁。

- [ ] **Step 3b: 新建 `frontend/tsconfig.node.json`（第二个 program，管两个配置文件）**

`tsconfig.json` 的 `include` 只有 `src` 与 `bindings`，所以 `vite.config.ts` / `vitest.config.ts` **不在任何 typecheck 范围里**：往里写 `const bad: number = "s"` 也不会红（实测 `npm run typecheck` 退出 0）。但把它们直接加进上面那个 `include` 更糟——node 的全局声明是**程序级**的，配置文件一旦被同一个 program 看见，整个 `src/**` 就重新拿得到 `Buffer` / `__dirname`，写进浏览器包里的 node 只有运行时才炸。所以拆成两个 program，各要各的 `types`：

```json
{
  "extends": "./tsconfig.json",
  "compilerOptions": {
    /* 这两个文件由 node 加载（vite/vitest 自己 import 它们），所以只有这个 program 需要 node 全局。
       浏览器代码在 tsconfig.json 那个 program 里，types 是空的——两边各得其所。 */
    "types": ["node"]
  },
  "include": ["vite.config.ts", "vitest.config.ts"]
}
```

`typecheck` 脚本因此跑两遍（已写进 Step 1 的 `package.json`）：`tsc -p tsconfig.json --noEmit && tsc -p tsconfig.node.json --noEmit`。`extends` 让第二个 program 复用全部编译选项，只有 `types` 与 `include` 不同——不留两份会漂移的副本。
实测：这个形状下 `src/probe_buf.ts` 写 `Buffer.alloc(1)` 报 TS2591，`vite.config.ts` 里塞类型错误报 TS2322，两道门同时为真。

- [ ] **Step 4: 重写 `frontend/vite.config.ts`**

```ts
import path from "node:path";

import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import wails from "@wailsio/runtime/plugins/vite";

// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  plugins: [tailwindcss(), react(), wails("./bindings")],
});
```

`import.meta.dirname` 而不是 `__dirname`：vitest 5 用 `configLoader: 'native'` 加载配置，`__dirname` 在那里不可用（§0.8 C 实测报 `__dirname is not available ... Use import.meta.dirname instead`），vite 与 vitest 共用同一种写法才不会一边能跑一边不能。

- [ ] **Step 4b: 新建 `frontend/src/styles/globals.css`（一行，Tailwind 入口）**

```css
@import "tailwindcss";
```

这一行不是给用户看样式，而是 **Task 22 那条 `shadcn init` 的前置**。实测：只装好 `tailwindcss`/`@tailwindcss/vite` 而没有这个文件时，`npx shadcn@latest init -y -b base -p nova --css-variables` 退出 1，报 `Validating Tailwind CSS. Found v4` + `No Tailwind CSS configuration found at ...\frontend`，**一个文件都不写**（连 `components.json` 都不生成）。补上这一行后同一条命令各步全 ✔。Task 22 会把它整体改写成令牌表，所以这里只需要这一行——不要在这里手写令牌。

- [ ] **Step 5: 新建 `frontend/eslint.config.mjs`**

```js
import js from "@eslint/js";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  {
    // 两处生成物：bindings/ 是 wails3 生成的，src/components/ui/ 是 shadcn 生成的。
    // 生成物不归我们审；shadcn 的 ui/ 里必有未用 import（见 tsconfig 的 noUnusedLocals=false），
    // 不 ignore 的话 npm run lint 永远红。
    //
    // src/App.tsx 是 wails 脚手架自带的演示页（:58 的 `let n` 触发 prefer-const），
    // 不归我们审、也不该为它放宽全局规则；Task 23 删掉它之后请把这行一并删除。
    ignores: [
      "bindings/**",
      "src/components/ui/**",
      "src/App.tsx",
      "dist/**",
      "node_modules/**",
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ["src/**/*.{ts,tsx}"],
    languageOptions: {
      ecmaVersion: 2022,
      sourceType: "module",
      globals: globals.browser,
    },
    rules: {
      // 绑定层要接 {"Code","Msg"} 这种未知形状（§0.3），禁 any 只会逼人写 as。
      "@typescript-eslint/no-explicit-any": "off",
      // tsconfig 让开的这道门在这里补上：未用变量/未用参数一律报。
      "@typescript-eslint/no-unused-vars": [
        "error",
        { argsIgnorePattern: "^_", varsIgnorePattern: "^_" },
      ],
    },
  },
);
```

- [ ] **Step 6: 新建 `frontend/vitest.config.ts`**

```ts
import path from "node:path";

import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  plugins: [react()],
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    // 两种后缀都收：只写 .test 的话，别人加一个 *.spec.ts 会得到"1 passed、退出 0"——
    // 一条永远不会执行的测试比一条红的测试更糟（实测）。
    include: ["src/**/*.{test,spec}.{ts,tsx}"],
  },
});
```

不写 `globals: true`：用例一律 `import { describe, it, expect } from "vitest"`，读代码的人不用猜哪些标识符是注入的。

- [ ] **Step 7: 新建 `frontend/src/test/setup.ts`**

```ts
import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";

// jsdom 不实现 matchMedia，而 next-themes 一挂载就调它（§0.8 C 实测）。
// 桩只需要满足被调用：返回一个"不是窄屏、不在深色"的快照。
if (!window.matchMedia) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }));
}

afterEach(cleanup);
```

- [ ] **Step 8: 新建冒烟用例 `frontend/src/test/toolchain.test.tsx`**

```tsx
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ThemeProvider } from "next-themes";

// 这条用例证明四件事一次到位：React 19 能渲染、jsdom 环境起得来、
// setup.ts 的 matchMedia 桩让 next-themes 不炸、vitest 的断言可用。
// 它不测业务，Task 25 才有真正的主题用例。
describe("工具链冒烟", () => {
  it("在 jsdom 里渲染 next-themes 的 Provider 不抛异常", () => {
    render(
      <ThemeProvider attribute="class" defaultTheme="system" enableSystem>
        <p>ok</p>
      </ThemeProvider>,
    );
    expect(screen.getByText("ok")).toBeInTheDocument();
  });

  it("matchMedia 已被打桩（next-themes 依赖它）", () => {
    expect(typeof window.matchMedia).toBe("function");
    expect(window.matchMedia("(prefers-color-scheme: dark)").matches).toBe(false);
  });
});
```

`next-themes` 已经在 Step 1 的 `dependencies` 里、由 Step 2 的 `npm install` 装上，这条冒烟用例因此有东西可渲染。这里只是渲染 Provider 本身，不测主题行为——真正的深浅切换用例在 Task 25。

- [ ] **Step 9: 三道门**

```bash
npm run typecheck
npm run lint
npm run test
```
Expected: 三条都退出 0。`npm run test` 是 `2 passed`。
此时 `frontend/src/App.tsx` 还在（它 import `../bindings/wails-ts-ai` 的 `GreetService`，绑定已存在，所以 typecheck 过）；Task 23 才删它。
实测额外跑 `npm run build` 也退出 0（`vite v8.3.6`、48 modules、`dist/assets/*.js 251.56 kB`），且 `postbuild` 写回 `dist/.gitkeep` 后 `git status` 干净——这条是 `next-themes` 必须在 `dependencies` 的第一个正面证据（Task 22 之后要再验一次，那时才有真正打进 bundle 的 UI 代码）。测试有一条良性 stderr：`Encountered a script tag while rendering React component`（next-themes 往 React 树里插 `<script>`，jsdom 下不执行），不影响断言。

- [ ] **Step 10: 变异检查（证明 lint 那道门是真的门）**

```bash
printf 'const unusedProbeCheck = 1;\nexport const probeExport = 2;\n' > src/probe-lint.ts
npm run lint; echo "lint-exit=$?"
rm src/probe-lint.ts
```
Expected: 报 `'unusedProbeCheck' is assigned a value but never used`（`varsIgnorePattern` 只放过下划线开头的），`lint-exit=1`。删掉后 `npm run lint` 回到零输出。
这一步的意义：`noUnusedLocals` 关了之后，"未用变量"必须有人管——§0.8 A 用同一条变异验过。
探针的导出行**必须写成 `= 2` 而不是 `= unusedProbeCheck`**（勘误 E24）：原写法让那个变量被读取了，于是它并非"未用"，ESLint 正确地闭嘴，`lint-exit=0`——一条什么都不证明的门。执行时还要跑两条对照才叫双向验证：`const _unused = 1;` 应 `exit 0`（`^_` 逃生口有效），同一份未用变量探针在 `npm run typecheck` 下也应 `exit 0`（证明这道门真的从 tsc 挪到了 ESLint，而不是两边都放行）。

本任务立的不止 lint 一道门，四条都得各红一次（下表全部实测复现过；每条跑完立刻删探针，`git status --short` 只剩本任务该改的文件）：

| 探针内容 | 放哪里 | 期望 |
| --- | --- | --- |
| `const unusedProbeCheck = 1;` + `export const probeExport = 2;` | `src/probe-lint.ts` | `npm run lint` → exit 1，报 `no-unused-vars` |
| 一个 `expect(1).toBe(2)` 的用例 | `src/test/x.spec.ts` | `npm run test` → exit 1（`include` 只写 `.test` 时这里是 exit 0，见 §0.9 E25） |
| `const bad: number = "s"; export const bad2 = bad;` | `vite.config.ts` 末尾 | `npm run typecheck` → exit 2，报 `TS2322`（没有 Step 3b 那个 program 时 exit 0） |
| `export const b: number = Buffer.alloc(1).length;` | `src/probe_buf.ts` | `npm run typecheck` → exit 2，报 `TS2591`（`types` 里留着 `"node"` 时 exit 0，且它能一路活到浏览器运行时） |

- [ ] **Step 11: 提交**

```bash
git add frontend/package.json frontend/package-lock.json frontend/tsconfig.json frontend/tsconfig.node.json frontend/vite.config.ts frontend/eslint.config.mjs frontend/vitest.config.ts frontend/src/styles/globals.css frontend/src/test/
git commit -m "build: 前端工具链基线（React 19 / Tailwind v4 / ESLint / vitest）"
```

---

### Task 22: shadcn 落地 + globals.css 接上 + 入口重写

**Files:**
- Create: `frontend/components.json`（CLI 生成）
- Modify: `frontend/package.json`（CLI 追加依赖）
- Create: `frontend/src/lib/utils.ts`、`frontend/src/components/ui/*.tsx`（CLI 生成）
- Create: `frontend/src/hooks/use-mobile.ts`（`sidebar` 带进来的，Step 3）
- Modify: `frontend/src/styles/globals.css`（Task 21 Step 4b 那一行被 CLI 改写成令牌表）
- Modify: `frontend/src/main.tsx`（整体重写）
- Modify: `frontend/index.html`（整体重写）

顺序是实测的（§0.8 A）：**先 Tailwind 后 shadcn**，反了走不动。

- [ ] **Step 1: init**

Run: `npx shadcn@latest init -y -b base -p nova --css-variables`
Expected: 一次跑完、不问任何问题。生成 `components.json`、`src/lib/utils.ts`、`src/styles/globals.css`，并把 `@base-ui/react`、`class-variance-authority`、`cn`、`lucide-react`、`shadcn`、`tw-animate-css`、`@fontsource-variable/geist` 追加进 `dependencies`。

参数为什么长这样（实测，§0.8 A）：
- `-b base` 选组件底座（`base`/`radix`/`aria`），`-p nova` 选 preset。用户选定的 Base UI 就是这条；spec 里 Radix 味道的写法按勘误 E1 作废。
- **`-p base-nova` 会被拒**：`Invalid preset: base-nova. Available presets: nova, vega, maia, lyra, mira, luma, sera, rhea`。`components.json` 里最终写的 `"style": "base-nova"` 是 `-b base` + `-p nova` 组合出来的结果。
- 只给 `-b base` 不给 `-p` 会卡在交互提示 `? Which preset would you like to use?`（非交互环境直接挂住）。

- [ ] **Step 2: 核对生成物（逐项对照，不要只看"没报错"）**

```bash
cat components.json
head -20 src/styles/globals.css
cat src/lib/utils.ts
```
Expected:
- `components.json`：`"style": "base-nova"`、`tailwind.css` 指 `src/styles/globals.css`、`tailwind.config` 是空串（Tailwind v4 没有配置文件）、`baseColor: neutral`、`cssVariables: true`、`aliases.ui: @/components/ui`、`iconLibrary: lucide`。
- `globals.css` 开头是 `@import "tailwindcss";` + `@import "tw-animate-css";` + `@import "shadcn/tailwind.css";` + `@import "@fontsource-variable/geist";`，然后是 `@custom-variant dark (&:is(.dark *))` 与 `@theme inline` 令牌表。
- `src/lib/utils.ts` 内容就一行：`export { cn } from "cn";`——base-nova 的 `cn` 来自 npm 包 `cn`，不是本地 `clsx`+`tailwind-merge` 拼接（§0.8 A）。看到本地实现说明 preset 选错了。

- [ ] **Step 3: 加组件**

Run:
```bash
npx shadcn@latest add -y button card badge input textarea select dialog field table tooltip dropdown-menu separator scroll-area sidebar sheet sonner skeleton alert empty
```
Expected: `src/components/ui/` 下 20 个 `.tsx`（`field` 会顺带生成 `label.tsx`），**外加一个 `src/hooks/use-mobile.ts`**——`sidebar` 组件带 hook，`sidebar.tsx:9` 直接 `import { useIsMobile } from "@/hooks/use-mobile"`，漏提交它 fresh clone 的 typecheck 与 build 当场红（勘误 E26）。CLI 会提示 `Remember to wrap your app with the TooltipProvider component`——Task 23 的 AppShell 负责，`SidebarMenuButton` 的 `tooltip` 属性依赖它。

`add` 会按组件声明自动装运行期依赖（实测 `probe-init/frontend/package.json`）：`sonner@^2.0.8` 进 `dependencies`——`sonner.tsx` 直接 import 它，没装上就是编译失败。顺带两条实测观察，别当成坏了：
- CLI 也会把 `next-themes@^0.4.6` 记进 `dependencies`（`sonner.tsx` 用 `useTheme`）。Task 21 已经写进去了，这条是幂等的，`package.json` 里只会有一份。
- CLI 可能把 `tailwindcss`/`@tailwindcss/vite` 追加进 `dependencies`（Task 21 放在 `devDependencies`）。同名的两处都有时**删 `dependencies` 里那份**、保留 dev 侧——它们只在构建期用，进 `dependencies` 没有任何收益，只会让下一个读 `package.json` 的人以为运行时要用。

- [ ] **Step 4: 把 globals.css 真的接上**

`shadcn init` **只写文件，不改入口**（§0.8 A 实测）。模板的 `index.html` 链的是 `/style.css`，所以不接上的话一个像素都不生效——这是那种"看起来装好了其实没装"的坑。

整体重写 `frontend/src/main.tsx`：

```tsx
import React from "react";
import ReactDOM from "react-dom/client";

import App from "./App";
import "@/styles/globals.css";

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
```

整体重写 `frontend/index.html`（去掉 `/style.css` 的 link 和 `<div class="bg">`——那是模板旧首页的固定背景层，留着会和 shadcn 的令牌打架）：

```html
<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <link rel="icon" type="image/svg+xml" href="/wails.png" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover" />
    <title>wails-ts-ai</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
```

`lang="zh-CN"` 只是初始值；`SettingsService.Language()` 与 `<html>` 的同步在 Task 24 做（Go 的读路径**没有回落**，`""` 和非法值要前端兜底，见 §0.5）。`/wails.png` 这一步还留着（Task 23 决定是否删公共图资产）。

- [ ] **Step 5: 构建门 + 确认 CSS 真的进了产物**

```bash
npm run typecheck && npm run lint && npm run test && npm run build
ls dist/assets
```
Expected: 四道门全绿；`dist/assets/` 里除 `index-*.js` 之外还有一个 `index-*.css`（有 CSS 产物才证明 Tailwind 编译进去了）。`npm run build` 之后 `frontend/dist/.gitkeep` 应该被 `postbuild` 补回来——Run `ls dist` 确认。
**中间态是"旧演示页失去样式"，不是装坏了**：`index.html` 不再链 `/style.css`，而 `src/App.tsx` 的类名（`container/brand/title/greet/btn/footer/toast`）只定义在 `public/style.css` 里。实测产物里 `.brand`、`.greet`、`.toast` 的命中数都是 `0`（Tailwind 自己的 `.container` 工具类跟旧页无关），所以旧页变成裸 HTML、`From Go` 的 toast 从"淡入淡出"变成常驻文本块。Task 23 删掉 `src/App.tsx` 与那批 `public/` 资产就干净了——**不要**为了让旧页好看而把 `<link rel="stylesheet" href="/style.css">` 加回去，它会和 shadcn 的 preflight 打架（preflight 已重置 `button/input/img/hr`）。
**`shadcn` 这个包名必须在 `dependencies` 里留着**：`globals.css` 第 3 行 `@import "shadcn/tailwind.css"` 读的是 `node_modules/shadcn/dist/tailwind.css`（实测 16340 字节，提供 `@custom-variant data-open` 之类的变体定义）。它看起来像 CLI 工具、其实是被样式表在构建期 import 的运行期依赖；谁把它挪进 `devDependencies` 或删除，`npm run build` 立刻红。

- [ ] **Step 6: 提交**

```bash
git add frontend/components.json frontend/package.json frontend/package-lock.json frontend/src/lib/ frontend/src/hooks/ frontend/src/components/ui/ frontend/src/styles/globals.css frontend/src/main.tsx frontend/index.html
git commit -m "build: 接入 shadcn base-nova 组件库与 Tailwind 令牌"
```

---

### Task 23: 路由表 / 外壳 / 导航 + 删掉模板演示（含 `time` 事件与 GreetService）

**Files:**
- Modify: `frontend/package.json`（`npm install` 追加三个运行期依赖）
- Create: `frontend/src/i18n/index.ts`、`frontend/src/i18n/locales/zh-CN/{nav,common}.json`、`frontend/src/i18n/locales/en-US/{nav,common}.json`
- Create: `frontend/src/routes/index.tsx`
- Create: `frontend/src/components/layout/AppShell.tsx`、`NavList.tsx`、`Header.tsx`
- Create: `frontend/src/features/dashboard/DashboardPage.tsx`、`database/DatabasePage.tsx`、`chat/ChatPage.tsx`、`settings/SettingsPage.tsx`（占位，Task 25/27/28/26 各替换自己那份）
- Modify: `frontend/src/main.tsx`、`frontend/index.html`
- Delete: `frontend/src/App.tsx`、`frontend/public/{style.css,bg-desktop.jpg,bg-mobile.jpg,react.svg,wails.png,Inter-Medium.ttf}`、`frontend/Inter Font License.txt`
- Delete: `greetservice.go`（仓库根，package main）
- Modify: `main.go`（删 `time` 事件注册、每秒 emit 的 goroutine、`GreetService` 注册与 `time` import）
- Test: `frontend/src/test/routes.test.tsx`

本任务的边界是"壳 + 导航 + 路由"，不碰任何业务数据。`ThemeProvider` 在这里就挂上：`src/components/ui/sonner.tsx` 的 `Toaster` 一上来就调 `useTheme()`，Provider 不在树上，外壳自己就先炸——深浅切换的**控件**才是 Task 25 的事。i18n 也一样：导航文案必须有资源树才能渲染，所以这里建 `nav`/`common` 两个 namespace 的最小骨架，Task 24 再补完整资源树、语言与 Go 的同步以及 `errors` 文案。

- [ ] **Step 1: 装运行期依赖**

Run（在 `frontend/` 下）：
```bash
npm install react-router-dom@^7.18.5 i18next@^26.7.1 react-i18next@^17.1.12
```
Expected: 退出 0，三个都进 `dependencies`（不是 dev，运行时要用）。

版本号取自 §0.8 探针的实测组合（`probe-shadcn/package.json` 就是这一套跑绿的）。**不装 `i18next-browser-languagedetector`**：模板的语言以库里的设置为准（Task 24），不是浏览器 `navigator.language`；装了反而多一条"到底谁说了算"的分叉。

- [ ] **Step 2: 写失败的测试**

新建 `frontend/src/test/routes.test.tsx`：

```tsx
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { RouterProvider } from "react-router-dom";

import "@/i18n";
import { TooltipProvider } from "@/components/ui/tooltip";
import { createAppRouter, routeViews } from "@/routes";
import zhNav from "@/i18n/locales/zh-CN/nav.json";
import enNav from "@/i18n/locales/en-US/nav.json";

// 每次调用新建一个 router：RouterProvider 内部持有路由状态，
// 复用同一个实例会让第二条用例读到上一条的 location。
function renderApp(hash: string) {
  window.location.hash = hash;
  return render(
    <TooltipProvider>
      <RouterProvider router={createAppRouter()} />
    </TooltipProvider>,
  );
}

describe("路由表与导航", () => {
  it("根路由渲染外壳：四个导航项 + 头部标题", () => {
    renderApp("#/");
    expect(screen.getByRole("heading", { level: 1, name: "概览" })).toBeInTheDocument();
    for (const label of ["概览", "数据演示", "AI 聊天", "设置"]) {
      expect(screen.getByRole("link", { name: label })).toBeInTheDocument();
    }
  });

  it("深层路由直接可渲染（模板选 HashRouter 的理由）", () => {
    renderApp("#/database");
    expect(screen.getByRole("heading", { level: 1, name: "数据演示" })).toBeInTheDocument();
  });

  it("点导航项会换路由：标题跟着走", async () => {
    const user = userEvent.setup();
    renderApp("#/");
    await user.click(screen.getByRole("link", { name: "AI 聊天" }));
    expect(window.location.hash).toBe("#/chat");
    expect(screen.getByRole("heading", { level: 1, name: "AI 聊天" })).toBeInTheDocument();
  });

  // 路由表是导航文案的唯一来源：labelKey 写错一个字符，
  // i18next 会静默回显 key 本身（t() 找不到键不抛异常），这条用例就是来抓它的。
  it("每条路由的 labelKey 在两份 nav 资源树里都有文案", () => {
    for (const view of routeViews) {
      const key = view.labelKey.split(":")[1];
      expect(Object.keys(zhNav)).toContain(key);
      expect(Object.keys(enNav)).toContain(key);
    }
  });
});
```

三条用例的分工：前两条证明"路由表可渲染 + Header 标题取自当前路由"，第三条是真交互（Base UI 的 `SidebarMenuButton` 外面套了 `TooltipTrigger`，但渲染出的 DOM 仍是 `<a>`，所以 `role=link` 找得到——这是 §0.8 B 的 `render` 惯用法的直接后果）。

`Object.keys(...)` 而不是 `toHaveProperty(key)`：`toHaveProperty` 会把 `"db.init_failed"` 这种带点的字符串当**路径**拆开找。`nav` 的键里没有点，看着安全，但 Task 24 的 `errors` 键全是点号——统一按 `Object.keys` 比集合，别在同一份测试里混两种语义。

- [ ] **Step 3: 跑测试，确认失败**

Run: `npm run test -- src/test/routes.test.tsx`
Expected: 收集阶段就失败，`Failed to load @/routes`（或 `@/i18n`）。

- [ ] **Step 4: 建 i18n 骨架**

新建 `frontend/src/i18n/locales/zh-CN/nav.json`：

```json
{
  "dashboard": "概览",
  "database": "数据演示",
  "chat": "AI 聊天",
  "settings": "设置"
}
```

新建 `frontend/src/i18n/locales/en-US/nav.json`：

```json
{
  "dashboard": "Dashboard",
  "database": "Data demo",
  "chat": "AI chat",
  "settings": "Settings"
}
```

新建 `frontend/src/i18n/locales/zh-CN/common.json`：

```json
{
  "appTitle": "Wails 模板",
  "navigation": "导航",
  "toggleSidebar": "切换侧栏"
}
```

新建 `frontend/src/i18n/locales/en-US/common.json`：

```json
{
  "appTitle": "Wails template",
  "navigation": "Navigation",
  "toggleSidebar": "Toggle sidebar"
}
```

新建 `frontend/src/i18n/index.ts`：

```ts
import i18n from "i18next";
import { initReactI18next } from "react-i18next";

import zhCommon from "./locales/zh-CN/common.json";
import zhNav from "./locales/zh-CN/nav.json";
import enCommon from "./locales/en-US/common.json";
import enNav from "./locales/en-US/nav.json";

// 语言清单与 internal/service/settings_service.go 的 supportedLangs 一一对应，
// 由 internal/service/locales_parity_test.go（Task 24）在 Go 侧钉住。
export const SUPPORTED_LANGS = ["zh-CN", "en-US"] as const;
export type Lang = (typeof SUPPORTED_LANGS)[number];

// 默认值要和 model.DefaultLang（"zh-CN"）保持一致；
// Task 24 的 applyLanguage 兜底也用它，两处不同步就会出现"库里说中文、首屏是英文"。
export const DEFAULT_LANG: Lang = "zh-CN";

i18n.use(initReactI18next).init({
  resources: {
    "zh-CN": { nav: zhNav, common: zhCommon },
    "en-US": { nav: enNav, common: enCommon },
  },
  lng: DEFAULT_LANG,
  fallbackLng: DEFAULT_LANG,
  ns: ["common", "nav"],
  defaultNS: "common",
  // 错误码本身就是带点的字符串（db.init_failed）。keySeparator 不关掉的话
  // t("errors:db.init_failed") 会被当成 errors → db → init_failed 的嵌套路径，永远查不到。
  keySeparator: false,
  nsSeparator: ":",
  interpolation: { escapeValue: false },
});

export default i18n;
```

`keySeparator: false` 是本任务唯一一个"看起来可有可无、删掉就出事"的选项：所有资源文件一律**扁平**写（不嵌套），键里允许有点。Task 24 的 `errors` namespace 依赖它。

- [ ] **Step 5: 建路由表**

新建 `frontend/src/routes/index.tsx`：

```tsx
import type { LucideIcon } from "lucide-react";
import { ChartColumn, Database, MessageSquare, Settings } from "lucide-react";
import type { ReactNode } from "react";
import { createHashRouter } from "react-router-dom";

import { AppShell } from "@/components/layout/AppShell";
import { ChatPage } from "@/features/chat/ChatPage";
import { DashboardPage } from "@/features/dashboard/DashboardPage";
import { DatabasePage } from "@/features/database/DatabasePage";
import { SettingsPage } from "@/features/settings/SettingsPage";

export type RouteView = {
  path: string;
  /** i18next 的 "ns:key"；导航和头部标题都从这一条取（见 routes.test.tsx 的对齐用例） */
  labelKey: string;
  icon: LucideIcon;
  element: ReactNode;
};

// 顺序就是侧栏顺序。新增页面只改这张表：NavList、Header 和路由都读它。
export const routeViews: RouteView[] = [
  { path: "/", labelKey: "nav:dashboard", icon: ChartColumn, element: <DashboardPage /> },
  { path: "/database", labelKey: "nav:database", icon: Database, element: <DatabasePage /> },
  { path: "/chat", labelKey: "nav:chat", icon: MessageSquare, element: <ChatPage /> },
  { path: "/settings", labelKey: "nav:settings", icon: Settings, element: <SettingsPage /> },
];

// 精确匹配优先："/" 只在 pathname 就是根时命中，其余按前缀（将来加 /database/xxx 也不会漏高亮）。
export function activeView(pathname: string): RouteView | undefined {
  return routeViews.find((view) =>
    view.path === "/" ? pathname === "/" : pathname === view.path || pathname.startsWith(`${view.path}/`),
  );
}

// 导出工厂而不是单例：测试里每条用例要一个干净的 router（RouterProvider 持有导航状态）。
export function createAppRouter() {
  return createHashRouter([
    { element: <AppShell />, children: routeViews.map((view) => ({ path: view.path, element: view.element })) },
  ]);
}
```

`lucide-react@^1.68` 的导出实测：`ChartColumn`/`Database`/`MessageSquare`/`Settings` 与 `LucideIcon` 类型都在（每个图标同时导出裸名和 `XxxIcon` 别名，`dist/lucide-react.d.ts` 的 export 块里成对出现，所以 `sonner.tsx` 用 `Loader2Icon` 也能过）。

- [ ] **Step 6: 建外壳三件**

新建 `frontend/src/components/layout/NavList.tsx`：

```tsx
import { useTranslation } from "react-i18next";
import { NavLink, useLocation } from "react-router-dom";

import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { routeViews } from "@/routes";

export function NavList() {
  const { t } = useTranslation();
  const { pathname } = useLocation();

  return (
    <SidebarMenu>
      {routeViews.map((view) => {
        const active =
          view.path === "/" ? pathname === "/" : pathname === view.path || pathname.startsWith(`${view.path}/`);
        return (
          <SidebarMenuItem key={view.path}>
            {/* Base UI 用 render 换元素，不是 Radix 的 asChild（§0.8 B）。
                isActive 由 SidebarMenuButton 自己消费成 data-active，样式靠它。 */}
            <SidebarMenuButton isActive={active} tooltip={t(view.labelKey)} render={<NavLink to={view.path} />}>
              <view.icon />
              <span>{t(view.labelKey)}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        );
      })}
    </SidebarMenu>
  );
}
```

`<view.icon />` 能用是因为 `icon` 是 `LucideIcon`（组件类型），小写开头的成员访问在 JSX 里是属性表达式而非标签名——写成 `<Icon>` 得先解构，这里不需要。

新建 `frontend/src/components/layout/Header.tsx`：

```tsx
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router-dom";

import { Separator } from "@/components/ui/separator";
import { SidebarTrigger } from "@/components/ui/sidebar";
import { activeView } from "@/routes";

export function Header() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const view = activeView(pathname);

  return (
    <header className="flex h-14 shrink-0 items-center gap-2 border-b px-4">
      {/* 生成物里那句 <span class="sr-only">Toggle Sidebar</span> 是英文硬编码，
          但 {...props} 会覆盖可访问名，所以传 aria-label；不改 ui/（改了下次生成就丢）。 */}
      <SidebarTrigger aria-label={t("common:toggleSidebar")} />
      <Separator className="mr-1 h-4" orientation="vertical" />
      <h1 className="truncate text-base font-medium">{view ? t(view.labelKey) : t("common:appTitle")}</h1>
      {/* 头部控件槽位：Task 24 放 LangSwitch，Task 25 放 ThemeToggle。 */}
      <div className="ml-auto flex items-center gap-2" data-slot="header-actions" />
    </header>
  );
}
```

新建 `frontend/src/components/layout/AppShell.tsx`：

```tsx
import { useTranslation } from "react-i18next";
import { Outlet } from "react-router-dom";

import { Header } from "@/components/layout/Header";
import { NavList } from "@/components/layout/NavList";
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

export function AppShell() {
  const { t } = useTranslation();

  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader className="border-b">
          <div className="flex h-9 items-center px-2 text-sm font-semibold">{t("common:appTitle")}</div>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupContent>
              <nav aria-label={t("common:navigation")}>
                <NavList />
              </nav>
            </SidebarGroupContent>
          </SidebarGroup>
        </SidebarContent>
        <SidebarFooter className="border-t">
          <p className="px-2 py-1 text-xs text-muted-foreground">{t("common:appTitle")}</p>
        </SidebarFooter>
        <SidebarRail />
      </Sidebar>
      <SidebarInset>
        <Header />
        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          <Outlet />
        </div>
        {/* Toaster 放在壳里：Task 26/27/28 的失败提示全走 toast，
            而 ui/sonner.tsx 的 Toaster 需要 ThemeProvider（Task 23 已挂在 main.tsx）。 */}
        <Toaster position="top-center" />
      </SidebarInset>
    </SidebarProvider>
  );
}
```

`SidebarProvider` 会把开合状态写进 `document.cookie`（生成物里 `SIDEBAR_COOKIE_NAME` 那段），这是它的设计，不用管；`collapsible="icon"` 才是模板要的效果——收起后只剩图标，配合 `tooltip` 显示文案，这也是 CLI 加完 `sidebar` 后提醒要包 `TooltipProvider` 的原因（Task 22 Step 3）。

`useIsMobile`（生成在 `src/hooks/use-mobile.ts`，sidebar 依赖它）第一件事就调 `window.matchMedia` —— 所以 Task 21 `setup.ts` 那个桩是**本任务测试能跑的前提**，不是摆设。

- [ ] **Step 7: 建四个占位页**

`DashboardPage.tsx` 换成下面这段，其余三个文件同构（只改页名和导出名）。

新建 `frontend/src/features/dashboard/DashboardPage.tsx`：

```tsx
import { useTranslation } from "react-i18next";

// 占位页：Task 25 整体替换本文件。
// 文案复用 nav 里的页名，所以不新增 locale key——替换完也不会留下没人引用的死键。
export function DashboardPage() {
  const { t } = useTranslation();
  return <p className="text-sm text-muted-foreground">{t("nav:dashboard")}</p>;
}
```

- `frontend/src/features/database/DatabasePage.tsx`：同上，`t("nav:database")`，`export function DatabasePage()`。
- `frontend/src/features/chat/ChatPage.tsx`：同上，`t("nav:chat")`，`export function ChatPage()`。
- `frontend/src/features/settings/SettingsPage.tsx`：同上，`t("nav:settings")`，`export function SettingsPage()`。

- [ ] **Step 8: 重写入口**

整体替换 `frontend/src/main.tsx`（上一版还 `import App from "./App"`，那个文件这一步就删了）：

```tsx
import "@/styles/globals.css";
import "@/i18n";

import { ThemeProvider } from "next-themes";
import React from "react";
import ReactDOM from "react-dom/client";
import { RouterProvider } from "react-router-dom";

import { TooltipProvider } from "@/components/ui/tooltip";
import { createAppRouter } from "@/routes";

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    {/* ThemeProvider 必须在 RouterProvider 外面：Toaster（ui/sonner.tsx）调 useTheme()，
        它在 Provider 之外拿不到值。深浅切换的控件在 Task 25。
        storageKey="ui-theme" 是 §0.8 C 实测用例断言的键名，别改回默认的 "theme"。 */}
    <ThemeProvider attribute="class" defaultTheme="system" storageKey="ui-theme">
      <TooltipProvider>
        <RouterProvider router={createAppRouter()} />
      </TooltipProvider>
    </ThemeProvider>
  </React.StrictMode>,
);
```

改 `frontend/index.html` 的 favicon 行（`/wails.png` 在 Step 9 就没了，留着每次启动会多一条 asset server 的 `Unable to handle request` 日志，形如 §0.8 E 末条那个白窗报错）：

```html
    <link rel="icon" href="data:," />
```

- [ ] **Step 9: 删模板前端资产**

先确认没人引用，再删——`public/` 那批只被 `public/style.css` 和旧 `App.tsx` 用：

```bash
grep -rn "style.css\|bg-desktop\|bg-mobile\|react.svg\|wails.png\|Inter-Medium\|App.tsx" src index.html || echo "无引用"
git rm -q src/App.tsx public/style.css public/bg-desktop.jpg public/bg-mobile.jpg public/react.svg public/wails.png public/Inter-Medium.ttf "Inter Font License.txt"
```
Expected: `grep` 那行输出 `无引用`（若真打印出引用，先回看 Step 8 是不是漏了 `index.html` 的 favicon）。
字体这块是替换不是删除：`globals.css` 里 `@import "@fontsource-variable/geist"` 已经接管，模板那份 `Inter-Medium.ttf` 只服务于已删的 `style.css`。
**同时删掉 `eslint.config.mjs` 的 `ignores` 里那一项 `"src/App.tsx"` 以及它上面两行注释**（Task 21 为了让脚手架自带的 `App.tsx:58`（`let n` 触发 `prefer-const`）不进 lint 才加的，见 §0.9 E24）；留着就是一条指向不存在文件的 stale ignore。自检：`grep -n "App.tsx" eslint.config.mjs || echo 已清`。

- [ ] **Step 10: 三道门**

```bash
npm run typecheck
npm run lint
npm run test
```
Expected: 全绿；`npm run test` 报 **`6 passed`**（Task 21 的 `toolchain.test.tsx` 2 条 + 本任务 `routes.test.tsx` 4 条）。若只报 2，说明 `src/test/routes.test.tsx` 没被 `vitest.config.ts` 的 `include` 收到（它写的是 `src/**/*.test.{ts,tsx}`，`.tsx` 必须在 brace 里）。

- [ ] **Step 11: 删 Go 侧演示**

`main.go` 三处改动，逐条照做：

1. `init()` 里删掉 `application.RegisterEvent[string]("time")` 和它上面那两行注释（"This is not required..."）。Task 20 注册的 4 条 AI 事件留在原地——`init()` 删完仍有内容。
2. 删掉整个 `go func() { for { ... app.Event.Emit("time", now) ... } }()` 块和它上面的两行英文注释，然后从 import 里删 `"time"`。
3. 删掉 `Services` 列表里的 `application.NewService(&GreetService{})` 以及它上面那段中文注释（"GreetService 是官方 react 模板自带的最小演示…"）。

```bash
git rm -q greetservice.go
```

- [ ] **Step 12: Go 门**

```bash
gofmt -l internal/ main.go
go vet ./internal/... .
go build .
go test ./internal/...
```
Expected: `gofmt -l` 无输出；`vet` 与 `build` 退出 0；测试全绿。
`go build .` 会在仓库根产出 `wails-ts-ai.exe`——`.gitignore` 已经写了 `*.exe` 与 `/wails-ts-ai`（计划一 Task 2 补的），不会污染 `git status`；本机留着或删掉都行。

- [ ] **Step 13: 重新生成绑定并核对**

```bash
rm -rf frontend/bindings
wails3 generate bindings -ts -d frontend/bindings
grep -rn "GreetService" frontend/src frontend/bindings || echo "GreetService 已彻底消失"
```
Expected: 生成计数从上一步的 `5 Services, 24 Methods, 11 Models, 5 Events` 变成 **`4 Services, 23 Methods, 11 Models, 4 Events`**（-1 服务、-1 方法、-1 事件 `time`；模型数不变——`Greet` 只回 string，`ChatSession`/`ChatMessage` 照旧）。
`rm -rf frontend/bindings` 是必要的：bindgen 只覆盖它还认识的东西，**不会删除已消失服务的旧文件**——少这一步，`bindings/` 里会留着一个 Go 侧已经不存在的 `greetservice.ts`，前端 import 它编译得过、运行时按不存在的 ID 调用才炸。

- [ ] **Step 14: 提交**

```bash
git add -A frontend greetservice.go main.go
git commit -m "feat: 路由表 + 侧栏外壳 + i18n 骨架，删除模板演示（GreetService/time 事件）"
```

---

### Task 24: i18n 完整化——错误文案、语言与 Go 同步、切换控件、跨语言 parity 测试

**Files:**
- Create: `frontend/src/i18n/locales/{zh-CN,en-US}/errors.json`
- Modify: `frontend/src/i18n/index.ts`（挂 `errors` namespace + `applyLanguage`）
- Create: `frontend/src/lib/api.ts`、`frontend/src/lib/errors.ts`
- Create: `frontend/src/components/LangSwitch.tsx`
- Modify: `frontend/src/components/layout/Header.tsx`、`frontend/src/main.tsx`
- Test: `frontend/src/test/locales.test.ts`、`frontend/src/test/errors.test.ts`
- Test: `internal/service/locales_parity_test.go`（Go 侧跨语言门）

这一层立的是**接法**：往后 Task 26/27/28 一律 `import { ... } from "@/lib/api"`，不直连 `bindings/`。理由不是洁癖——`bindings/` 是生成物、方法名和调用 ID 都会随 Go 签名变（§0.2），而测试只能 mock 一个稳定的出口（§1.2 定的规则）。

- [ ] **Step 1: 写失败的测试（Go 侧）**

新建 `internal/service/locales_parity_test.go`：

```go
package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"wails-ts-ai/internal/apperr"
)

// locales 目录相对包目录（internal/service）向上两级到仓库根。
// 这条路径本身就是契约：前端资源树挪位置，这个测试会立刻红，
// 而不是等到用户在界面上看到 "errors:db.not_found" 这种裸键。
const localesDir = "../../frontend/src/i18n/locales"

func readFlatLocale(t *testing.T, lang, ns string) map[string]string {
	t.Helper()
	path := filepath.Join(localesDir, lang, ns+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败（前端资源树路径变了吗？）：%v", path, err)
	}
	// keySeparator 在前端被关掉了（Task 24 的 i18n/index.ts），
	// 所以资源文件一律扁平；这里必须解成 map[string]string，
	// 一旦有人嵌套，解 "db" 会拿到对象而不是字符串，当场失败。
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s 不是扁平的字符串表：%v", path, err)
	}
	return out
}

func TestEveryErrorCodeHasLocaleText(t *testing.T) {
	codes := apperr.AllCodes()
	for _, lang := range []string{"zh-CN", "en-US"} {
		table := readFlatLocale(t, lang, "errors")
		for _, code := range codes {
			if table[code] == "" {
				t.Errorf("%s 缺错误码文案：%s", lang, code)
			}
		}
		// 反向也要比：留着的死键会让人以为"这个码还在用"。
		for key := range table {
			if !contains(codes, key) {
				t.Errorf("%s 的 errors.json 有不在码表里的键：%s", lang, key)
			}
		}
		if len(table) != len(codes) {
			t.Errorf("%s errors.json 有 %d 键，码表有 %d 个", lang, len(table), len(codes))
		}
	}
}

// 语言目录必须与 supportedLangs 一一对应：多一个目录 = 前端能切到一个 Go 不认的语言，
// 少一个目录 = Go 允许 SetLanguage 到一个没有资源的前端。两种都是白屏级故障。
func TestLocaleDirsMatchSupportedLangs(t *testing.T) {
	entries, err := os.ReadDir(localesDir)
	if err != nil {
		t.Fatalf("读 %s 失败：%v", localesDir, err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)

	var want []string
	for lang := range supportedLangs {
		want = append(want, lang)
	}
	sort.Strings(want)

	if len(dirs) != len(want) {
		t.Fatalf("locales 目录 %v 与 supportedLangs %v 数量不一致", dirs, want)
	}
	for i := range dirs {
		if dirs[i] != want[i] {
			t.Errorf("第 %d 个不匹配：目录 %q，Go %q", i, dirs[i], want[i])
		}
	}
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}
```

- [ ] **Step 2: 跑测试，确认失败**

Run: `go test ./internal/service/ -run 'TestEveryErrorCodeHasLocaleText|TestLocaleDirsMatchSupportedLangs' -v`
Expected: `读 ../../frontend/src/i18n/locales/zh-CN/errors.json 失败`。

- [ ] **Step 3: 写错误码文案（两种语言）**

8 个码 = `apperr.AllCodes()` 的全集（勘误 E4：spec 的码表少了 `validation.failed`）。键名逐字对上码，**不要改成驼峰**——`errors.ts` 拿到的就是 Go 结构体字段序列化的码串。

新建 `frontend/src/i18n/locales/zh-CN/errors.json`：

```json
{
  "db.init_failed": "数据库操作失败",
  "db.not_found": "记录不存在",
  "settings.invalid_key": "设置项不认识",
  "validation.failed": "填写的内容不符合要求",
  "ai.key_missing": "没有可用的凭据，请在设置页填写或先设环境变量",
  "ai.model_call_failed": "模型调用失败",
  "ai.run_cancelled": "已取消本次生成",
  "ai.tool_failed": "工具调用失败"
}
```

新建 `frontend/src/i18n/locales/en-US/errors.json`：

```json
{
  "db.init_failed": "Database operation failed",
  "db.not_found": "Record not found",
  "settings.invalid_key": "Unknown setting key",
  "validation.failed": "Input did not pass validation",
  "ai.key_missing": "No credential available — fill it in on the Settings page or set the environment variable",
  "ai.model_call_failed": "Model call failed",
  "ai.run_cancelled": "Generation cancelled",
  "ai.tool_failed": "Tool call failed"
}
```

`db.init_failed` 的中文写成"数据库操作失败"而不是"数据库初始化失败"——计划一 Task 8 评审定的是**写失败也复用这个码**（§0.4-3），措辞要能覆盖写。

- [ ] **Step 4: 写前端失败测试**

新建 `frontend/src/test/locales.test.ts`：

```ts
import { describe, expect, it } from "vitest";

import i18n, { applyLanguage, SUPPORTED_LANGS } from "@/i18n";
import { routeViews } from "@/routes";

// eager glob：新增 namespace（Task 26 的 settings、27 的 demo、28 的 chat）自动进这条门，
// 不用每加一页就改一次测试——那是最容易被忘掉的parity。
const modules = import.meta.glob("../i18n/locales/*/*.json", { eager: true }) as Record<
  string,
  { default: Record<string, string> }
>;

function flatten(value: unknown, prefix = ""): string[] {
  if (value === null || typeof value !== "object") return [prefix];
  return Object.entries(value as Record<string, unknown>).flatMap(([k, v]) =>
    flatten(v, prefix === "" ? k : `${prefix}.${k}`),
  );
}

// "../i18n/locales/zh-CN/nav.json" → { lang: "zh-CN", ns: "nav" }
function parse(path: string): { lang: string; ns: string } {
  const parts = path.split("/");
  const lang = parts[parts.length - 2];
  const ns = parts[parts.length - 1].replace(/\.json$/, "");
  return { lang, ns };
}

const byNs = new Map<string, Map<string, Record<string, string>>>();
for (const [path, mod] of Object.entries(modules)) {
  const { lang, ns } = parse(path);
  const group = byNs.get(ns) ?? new Map<string, Record<string, string>>();
  group.set(lang, mod.default);
  byNs.set(ns, group);
}

describe("资源树", () => {
  it("每个 namespace 的两种语言键集合完全相同", () => {
    for (const [ns, perLang] of byNs) {
      const langs = [...perLang.keys()];
      expect(langs.sort()).toEqual([...SUPPORTED_LANGS].sort(), `${ns} 少一种语言`);
      const baseline = flatten(perLang.get(langs[0])!).sort();
      for (const lang of langs.slice(1)) {
        expect(flatten(perLang.get(lang)!).sort(), `${ns} 在 ${lang} 的键不一致`).toEqual(baseline);
      }
    }
  });

  it("所有值都是非空字符串（空串会让界面显示空白而不是回退）", () => {
    for (const [ns, perLang] of byNs) {
      for (const [lang, table] of perLang) {
        for (const key of Object.keys(table)) {
          expect(typeof table[key], `${ns}/${lang}/${key} 不是字符串`).toBe("string");
          expect(table[key].trim(), `${ns}/${lang}/${key} 是空串`).not.toBe("");
        }
      }
    }
  });

  // 语言清单和目录的一致性由 Go 侧的 TestLocaleDirsMatchSupportedLangs 守（Step 1）；
  // 这里守另一头：SUPPORTED_LANGS 里每个语言都得有目录，否则 applyLanguage 会切到空资源。
  it("SUPPORTED_LANGS 每个语言都有 nav 与 common 资源", () => {
    for (const lang of SUPPORTED_LANGS) {
      expect(byNs.get("nav")?.has(lang), `${lang} 缺 nav`).toBe(true);
      expect(byNs.get("common")?.has(lang), `${lang} 缺 common`).toBe(true);
    }
  });

  it("导航 labelKey 在两种语言的 nav 树里都存在", () => {
    const nav = byNs.get("nav")!;
    for (const view of routeViews) {
      const [ns, key] = view.labelKey.split(":");
      expect(ns).toBe("nav");
      for (const lang of SUPPORTED_LANGS) {
        expect(Object.keys(nav.get(lang)!), `${lang} 缺 ${key}`).toContain(key);
      }
    }
  });
});

describe("applyLanguage", () => {
  it("非法值与空串都回落默认语言，并同步 <html lang>", async () => {
    expect(await applyLanguage("fr-FR")).toBe("zh-CN");
    expect(document.documentElement.lang).toBe("zh-CN");
    expect(await applyLanguage("")).toBe("zh-CN");
    expect(await applyLanguage("en-US")).toBe("en-US");
    expect(i18n.language).toBe("en-US");
    await applyLanguage("zh-CN"); // 收尾复位，别把默认中文的状态留给后面的用例
  });
});
```

新建 `frontend/src/test/errors.test.ts`：

```ts
import { describe, expect, it } from "vitest";

import { applyLanguage } from "@/i18n";
import { errorMessage, toAppError } from "@/lib/errors";

// 形状来源见 §0.8 H：runtime 抛 RuntimeError，message 是 Msg，码在 cause.Code。
describe("toAppError", () => {
  it("从 cause 取码（正常路径）", () => {
    const err = Object.assign(new Error("记录不存在"), {
      name: "RuntimeError",
      cause: { Code: "db.not_found", Msg: "记录不存在" },
    });
    expect(toAppError(err)).toEqual({ code: "db.not_found", msg: "记录不存在" });
  });

  it("cause 是 {} 时（被 %w 包裹过的错误，§0.3）码为空、不崩", () => {
    const err = Object.assign(new Error("boom"), { name: "RuntimeError", cause: {} });
    expect(toAppError(err)).toEqual({ code: "", msg: "boom" });
  });

  it("cause 缺字段或压根没有 cause 都能兜住", () => {
    expect(toAppError(new Error("plain"))).toEqual({ code: "", msg: "plain" });
    expect(toAppError({ cause: { Code: 123 } })).toEqual({ code: "", msg: "[object Object]" });
    expect(toAppError("a string")).toEqual({ code: "", msg: "a string" });
  });
});

describe("errorMessage", () => {
  it("命中码表就取文案", () => {
    const err = Object.assign(new Error("no such row"), {
      cause: { Code: "db.not_found", Msg: "no such row" },
    });
    expect(errorMessage(err)).toBe("记录不存在");
  });

  it("码不在表里（新增码忘了补文案）回退显示 Msg，不显示裸键", () => {
    const err = Object.assign(new Error("brand new failure"), {
      cause: { Code: "db.future_code", Msg: "brand new failure" },
    });
    expect(errorMessage(err)).toBe("brand new failure");
  });

  it("按当前语言取", async () => {
    await applyLanguage("en-US");
    const err = Object.assign(new Error("x"), { cause: { Code: "validation.failed", Msg: "x" } });
    expect(errorMessage(err)).toBe("Input did not pass validation");
    await applyLanguage("zh-CN");
  });
});
```

`toAppError({ cause: { Code: 123 } })` 那条断言写的是 `"[object Object]"`——它看着别扭，但正因为别扭才说明"取不到 `message`/`Msg` 时一律 `String(err)` 兜底"这条路是真的存在。**别为了让断言好看把它改成 `""`**：空串会让 toast 里出现一条空白消息，比 `[object Object]` 更难查。

- [ ] **Step 5: 跑两条测试，确认失败**

Run: `npm run test -- src/test/locales.test.ts src/test/errors.test.ts`
Expected: 失败在 `Cannot find module '@/lib/errors'` 与 `applyLanguage` 不存在（资源树已存在但 `errors` 还没挂进 i18n，也会在这一步暴露）。

- [ ] **Step 6: 写 i18n 的完整实例**

整体替换 `frontend/src/i18n/index.ts`：

```ts
import i18n from "i18next";
import { initReactI18next } from "react-i18next";

import zhCommon from "./locales/zh-CN/common.json";
import zhErrors from "./locales/zh-CN/errors.json";
import zhNav from "./locales/zh-CN/nav.json";
import enCommon from "./locales/en-US/common.json";
import enErrors from "./locales/en-US/errors.json";
import enNav from "./locales/en-US/nav.json";

// 语言清单与 internal/service/settings_service.go 的 supportedLangs 一一对应，
// 一致性由 internal/service/locales_parity_test.go 钉住（Go→前端方向），
// 反方向由 src/test/locales.test.ts 钉（前端资源树里每个语言都得有目录）。
export const SUPPORTED_LANGS = ["zh-CN", "en-US"] as const;
export type Lang = (typeof SUPPORTED_LANGS)[number];

// 必须等于 model.DefaultLang（"zh-CN"）。
export const DEFAULT_LANG: Lang = "zh-CN";

i18n.use(initReactI18next).init({
  resources: {
    "zh-CN": { nav: zhNav, common: zhCommon, errors: zhErrors },
    "en-US": { nav: enNav, common: enCommon, errors: enErrors },
  },
  lng: DEFAULT_LANG,
  fallbackLng: DEFAULT_LANG,
  ns: ["common", "nav", "errors"],
  defaultNS: "common",
  // 错误码本身就是带点的字符串（db.init_failed）。keySeparator 不关掉的话
  // t("errors:db.init_failed") 会被当成嵌套路径，永远查不到，界面显示裸键。
  keySeparator: false,
  nsSeparator: ":",
  interpolation: { escapeValue: false },
});

export function isSupportedLang(value: string): value is Lang {
  return (SUPPORTED_LANGS as readonly string[]).includes(value);
}

// 回落必须发生在这一层：Go 的读路径没有回落（§0.5），
// 缺行返回 ""，而库里的值还可能被手工改成任意字符串（比如 fr-FR）。
// 返回实际生效的语言，调用方（main.tsx / LangSwitch）据此再同步一次。
export async function applyLanguage(value: string): Promise<Lang> {
  const next = isSupportedLang(value) ? value : DEFAULT_LANG;
  if (i18n.language !== next) {
    await i18n.changeLanguage(next);
  }
  // index.html 里写死的 lang 只是首帧；真正跟着设置走的是这里。
  document.documentElement.lang = next;
  return next;
}

export default i18n;
```

- [ ] **Step 7: 写 `errors.ts` 与 `api.ts`**

新建 `frontend/src/lib/errors.ts`：

```ts
import i18n from "@/i18n";

export type AppErrorShape = { code: string; msg: string };

// Wails 边界抛的是 RuntimeError：message = apperr 的 Msg，code 在 cause.Code（§0.8 H）。
// cause 是 Go 结构体 json.Marshal 的结果，键名就是 Go 的字段名 "Code"/"Msg"（没有 json tag）。
// 所以这两个字面量属于跨语言契约：改 apperr.Error 的字段名要同时改这里。
export function toAppError(err: unknown): AppErrorShape {
  const e = err as { cause?: unknown; message?: unknown } | null | undefined;
  const cause = e?.cause as { Code?: unknown; Msg?: unknown } | null | undefined;
  const code = typeof cause?.Code === "string" ? cause.Code : "";
  const msgFromCause = typeof cause?.Msg === "string" ? cause.Msg : "";
  const msg = msgFromCause || (typeof e?.message === "string" ? e.message : String(err));
  return { code, msg };
}

// 文案优先按码取（双语一致由 locales parity 测试保证），取不到退回后端原文。
// 未登记的码不许显示裸键：i18next 找不到键会原样返回 "errors:xxx"，
// 用户看到的就是一串内部标识——exists 先判一下，不判等于放弃了这条兜底。
// 两处都不传 keySeparator：实例级已经关了（Step 6），再传一遍是给下一个读代码的人埋问号。
export function errorMessage(err: unknown): string {
  const { code, msg } = toAppError(err);
  if (!code) return msg;
  const key = `errors:${code}`;
  return i18n.exists(key) ? i18n.t(key) : msg;
}
```

这里**不建** `src/lib/settings-keys.ts`：设置键常量只有在设置页才第一次被引用，提前建一个没人 import 的文件等于把"键名写错"的风险留到 Task 26 才发现。Task 26 Step 2 建它，并同步加一条 Go 侧的键名 parity 测试。

新建 `frontend/src/lib/api.ts`：

```ts
// 绑定层的唯一出口。feature 代码不 import bindings/，测试只 mock 这个文件。
// 之所以值得多这一层：bindings/ 是生成物，方法集和调用 ID 随 Go 签名变（§0.2）；
// 而这里的签名是我们自己的，页面代码不会被一次重新生成打散。
import { SettingsService } from "../../bindings/wails-ts-ai/internal/service";

export async function getLanguage(): Promise<string> {
  return SettingsService.Language();
}

export async function setLanguage(code: string): Promise<void> {
  await SettingsService.SetLanguage(code);
}
```

本任务只放语言这两个函数——Task 26 加 AI 配置与凭据、Task 27 加 demo 表格、Task 28 加聊天与事件。每加一个页面才补一组，是为了让"导出了但没人用的函数"当场可见；一次性把九个函数铺在这儿，到 Task 28 才知道哪个签名写错了。

生成的 `SettingsService.Language()` 返回 `$CancellablePromise<string>`（它是个 thenable，`await` 直接可用），`SetLanguage` 返回 `Promise<void>`。语言这两条不 catch：调用方要么是自己（main.tsx 的 bootstrap 有兜底），要么是用户操作（失败进 toast）。

- [ ] **Step 8: 语言切换控件**

新建 `frontend/src/components/LangSwitch.tsx`：

```tsx
import { Languages } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { setLanguage } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { applyLanguage, SUPPORTED_LANGS } from "@/i18n";

// 选项名用各自语言写死（简体中文 / English），不进 locale 文件：
// 切错了语言时，这个控件正是唯一还能看懂的东西。
const LABELS: Record<string, string> = { "zh-CN": "简体中文", "en-US": "English" };

export function LangSwitch() {
  const { i18n } = useTranslation();

  async function pick(code: string) {
    try {
      await setLanguage(code); // 落库：下次启动仍是这个语言
      await applyLanguage(code); // 当前会话立刻生效
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" size="icon-sm" aria-label="语言 / Language" />}>
        <Languages />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup
          value={i18n.language}
          onValueChange={(value: string) => void pick(value)}
        >
          {SUPPORTED_LANGS.map((code) => (
            <DropdownMenuRadioItem key={code} value={code}>
              {LABELS[code]}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
```

`setLanguage` 先于 `applyLanguage`：写库失败就不动界面，避免"看着切了、重启又回来"。库写成功而 `changeLanguage` 失败几乎不可能（纯内存操作），真发生了也就是提示一次、下次渲染自然更新。

- [ ] **Step 9: 接到 Header 与启动流程**

`frontend/src/components/layout/Header.tsx`：`import { LangSwitch } from "@/components/LangSwitch";`，并把 Step 8 留的那个空槽换成实际内容——

```tsx
      <div className="ml-auto flex items-center gap-2" data-slot="header-actions">
        {/* Task 25 在这一行前面插 ThemeToggle（顺序：语言在左、主题在右）。 */}
        <LangSwitch />
      </div>
```

整体替换 `frontend/src/main.tsx`（改成先同步语言再挂载，避免"中文闪一帧再变英文"）：

```tsx
import "@/styles/globals.css";
import "@/i18n";

import { ThemeProvider } from "next-themes";
import React from "react";
import ReactDOM from "react-dom/client";
import { RouterProvider } from "react-router-dom";

import { TooltipProvider } from "@/components/ui/tooltip";
import { applyLanguage } from "@/i18n";
import { getLanguage } from "@/lib/api";
import { createAppRouter } from "@/routes";

function mount() {
  ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
    <React.StrictMode>
      <ThemeProvider attribute="class" defaultTheme="system" storageKey="ui-theme">
        <TooltipProvider>
          <RouterProvider router={createAppRouter()} />
        </TooltipProvider>
      </ThemeProvider>
    </React.StrictMode>,
  );
}

// 语言以库里的设置为准（不是浏览器语言，所以没装 languagedetector）。
// 读失败也必须渲染：这里是本地 HTTP 调用，只会 resolve 或 reject，不会挂着不返回；
// reject 时 applyLanguage("") 走回落，界面用默认语言出现。
async function bootstrap() {
  let stored = "";
  try {
    stored = await getLanguage();
  } catch {
    stored = "";
  }
  await applyLanguage(stored);
  mount();
}

void bootstrap();
```

`catch { stored = "" }` 而不是重新抛出：模板的白屏比一次语言闪动严重得多，这里也是全项目唯一一处"读失败照样跑"的例外——其他读路径一律把错误交给 toast。

- [ ] **Step 10: 五道门（Go + 前端）**

```bash
go test ./internal/... 
npm run typecheck && npm run lint && npm run test
```
Expected: Go 侧 `TestEveryErrorCodeHasLocaleText`、`TestLocaleDirsMatchSupportedLangs` 通过；前端 **`17 passed`** = 工具链 2 + 路由 4 + `locales.test.ts` 5 + `errors.test.ts` 6。数字对不上先跑 `npm run test -- --reporter=verbose` 看是哪个文件没被收进来，别改这里的期望值。

变异检查（证明 Step 1 那两条 Go 门是真的门）：临时把 `zh-CN/errors.json` 里 `"db.not_found"` 整行删掉，跑 `go test ./internal/service/ -run TestEveryErrorCodeHasLocaleText`，Expected 报 `zh-CN 缺错误码文案：db.not_found`；再改回，跑一次 Expected 绿。**另试一条**：把 `en-US/errors.json` 的 `ai.tool_failed` 改成 `ai_tool_failed`，Expected 报"有不在码表里的键"或"缺…文案"——两种都算门生效。

- [ ] **Step 11: 提交**

```bash
git add frontend/src internal/service/locales_parity_test.go
git commit -m "feat(i18n): 完整资源树、错误码文案、语言与 Go 同步 + 跨语言 parity 测试"
```

---

### Task 25: 主题切换 + 概览页

**Files:**
- Create: `frontend/src/components/ThemeToggle.tsx`
- Create: `frontend/src/lib/format.ts`
- Modify: `frontend/src/lib/api.ts`（加 `getOverview` 与 `Overview` 别名）
- Modify: `frontend/src/features/dashboard/DashboardPage.tsx`（整体替换占位页）
- Modify: `frontend/src/components/layout/Header.tsx`（挂 ThemeToggle）
- Modify: `frontend/src/i18n/locales/zh-CN/common.json`、`frontend/src/i18n/locales/en-US/common.json`
- Test: `frontend/src/test/theme.test.tsx`、`frontend/src/test/format.test.ts`

**开工先补一行 CSS（Task 22 的评审实测，§0.9 E27）**：`src/styles/globals.css` 里没有 `color-scheme`（`grep -c color-scheme dist/assets/index-*.css` → `0`）。后果是切成深色后 shadcn 的令牌跟着变，但原生滚动条、表单控件、`<select>` 弹层的底色仍是浅色——`@custom-variant dark (&:is(.dark *))` 只驱动 Tailwind 的 `dark:` 工具类，管不了 UA 默认样式。修法是在已有的两个块各加一行：`:root {` 里 `color-scheme: light;`，`.dark {` 里 `color-scheme: dark;`。

`ThemeProvider` 在 Task 23 就挂到树上了（Toaster 要用 `useTheme`），这里补的是**控件**：三选一（浅色/深色/跟随系统）走 `DropdownMenuRadioGroup`，不是开关——这条实测在 §0.8 C：Base UI 的下拉在 jsdom 里点得动，所以写成真交互，不退化成"断言 `setTheme` 被调用"。

- [ ] **Step 1: 写失败的主题测试**

新建 `frontend/src/test/theme.test.tsx`：

```tsx
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";
import { ThemeProvider } from "next-themes";

import "@/i18n";
import { ThemeToggle } from "@/components/ThemeToggle";

// storageKey 与 main.tsx 用的是同一个键名（"ui-theme"，§0.8 C 实测的断言点）。
// 每条用例都从干净状态开始：<html> 上的 class 是全局的，上一条留下的 .dark
// 会让"选深色"那条变成永真断言。
function renderToggle() {
  document.documentElement.classList.remove("dark", "light");
  localStorage.removeItem("ui-theme");
  return render(
    <ThemeProvider attribute="class" defaultTheme="system" storageKey="ui-theme">
      <ThemeToggle />
    </ThemeProvider>,
  );
}

describe("ThemeToggle", () => {
  beforeEach(() => {
    document.documentElement.classList.remove("dark", "light");
    localStorage.removeItem("ui-theme");
  });

  it("选深色：写 storageKey 并给 <html> 挂 .dark", async () => {
    const user = userEvent.setup();
    renderToggle();
    await user.click(screen.getByRole("button", { name: "主题" }));
    await user.click(await screen.findByRole("menuitemradio", { name: "深色" }));
    expect(localStorage.getItem("ui-theme")).toBe("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("选跟随系统：记下选择，且不留在深色", async () => {
    const user = userEvent.setup();
    renderToggle();
    await user.click(screen.getByRole("button", { name: "主题" }));
    await user.click(await screen.findByRole("menuitemradio", { name: "跟随系统" }));
    expect(localStorage.getItem("ui-theme")).toBe("system");
    // setup.ts 的 matchMedia 桩对任何查询都回 matches:false，所以"系统"在这里解析成浅色。
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });

  it("当前主题就是 radio 的选中项（用户打开菜单能看见自己在哪）", async () => {
    const user = userEvent.setup();
    localStorage.setItem("ui-theme", "dark");
    renderToggle();
    await user.click(screen.getByRole("button", { name: "主题" }));
    const dark = await screen.findByRole("menuitemradio", { name: "深色" });
    expect(dark).toHaveAttribute("aria-checked", "true");
  });
});
```

第三条用例是防"控件写成了无状态图标"：`DropdownMenuRadioGroup value={theme}` 漏写或写成常量时，前两条照样能过（`setTheme` 仍被调），只有这条会红。

- [ ] **Step 2: 跑测试，确认失败**

Run: `npm run test -- src/test/theme.test.tsx`
Expected: `Failed to load @/components/ThemeToggle`。

- [ ] **Step 3: 补 common 文案**

`frontend/src/i18n/locales/zh-CN/common.json` 整体替换（新增 `theme*` 与概览页那批键；`errors:`/`nav:` 的键不动）：

```json
{
  "appTitle": "Wails 模板",
  "navigation": "导航",
  "toggleSidebar": "切换侧栏",
  "theme": "主题",
  "themeLight": "浅色",
  "themeDark": "深色",
  "themeSystem": "跟随系统",
  "loadFailed": "加载失败",
  "retry": "重试",
  "dashboardSessions": "会话数",
  "dashboardMessages": "消息数",
  "dashboardItems": "条目数",
  "dashboardItemValue": "库存价值",
  "dashboardDataDir": "数据目录",
  "dashboardHint": "这些数字读自本地 SQLite；去数据页改完再切回来会重新读一次。"
}
```

`frontend/src/i18n/locales/en-US/common.json` 整体替换：

```json
{
  "appTitle": "Wails template",
  "navigation": "Navigation",
  "toggleSidebar": "Toggle sidebar",
  "theme": "Theme",
  "themeLight": "Light",
  "themeDark": "Dark",
  "themeSystem": "System",
  "loadFailed": "Failed to load",
  "retry": "Retry",
  "dashboardSessions": "Sessions",
  "dashboardMessages": "Messages",
  "dashboardItems": "Items",
  "dashboardItemValue": "Stock value",
  "dashboardDataDir": "Data directory",
  "dashboardHint": "These numbers come from the local SQLite file; edit items and come back to re-read them."
}
```

两份键数必须相同——`src/test/locales.test.ts` 的 glob 会自动比这两棵树，少一个键立刻红。

- [ ] **Step 4: 写 ThemeToggle**

新建 `frontend/src/components/ThemeToggle.tsx`：

```tsx
import { Moon, Sun } from "lucide-react";
import { useTheme } from "next-themes";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

export function ThemeToggle() {
  const { t } = useTranslation();
  // theme（用户选择，可能是 "system"）与 resolvedTheme（实际生效的明/暗）是两件事。
  // radio 的 value 必须是 theme，否则"跟随系统"会显示成"浅色"，用户看不出自己选的是跟随。
  const { theme, setTheme } = useTheme();

  const options = [
    { value: "light", label: t("common:themeLight") },
    { value: "dark", label: t("common:themeDark") },
    { value: "system", label: t("common:themeSystem") },
  ];

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" size="icon-sm" aria-label={t("common:theme")} />}>
        {/* 图标对调（浅色时显月亮）比写死一个太阳信息量大：一眼能看出当前是明还是暗。 */}
        <Sun className="hidden size-4 dark:block" />
        <Moon className="size-4 dark:hidden" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup
          value={theme ?? "system"}
          onValueChange={(value: string) => setTheme(value)}
        >
          {options.map((option) => (
            <DropdownMenuRadioItem key={option.value} value={option.value}>
              {option.label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
```

- [ ] **Step 5: 挂进 Header**

`frontend/src/components/layout/Header.tsx`：加 `import { ThemeToggle } from "@/components/ThemeToggle";`，把语言那一步留下的槽换成：

```tsx
      <div className="ml-auto flex items-center gap-2" data-slot="header-actions">
        <LangSwitch />
        <ThemeToggle />
      </div>
```

顺序固定"语言在左、主题在右"，Task 29 的截图验收按这个读。

- [ ] **Step 6: 跑主题测试**

Run: `npm run test -- src/test/theme.test.tsx`
Expected: 3 条全过。若 `menuitemradio` 找不到，先确认测试里点了 `aria-label` 为"主题"的按钮——那是 `common:theme` 的值，改文案要同步改用例。

- [ ] **Step 7: 写失败的展示层测试**

新建 `frontend/src/test/format.test.ts`：

```ts
import { describe, expect, it } from "vitest";

import { applyLanguage } from "@/i18n";
import { formatCount, formatDateTime, formatMoney } from "@/lib/format";

// Node 24 带完整 ICU，分隔符这些断言在本机是确定的；
// 若哪天 CI 用 tiny-icu 建 Node，formatCount 会退回不带分组——那时该改的是 CI 镜像，不是这里的期望值。
describe("Intl 展示", () => {
  it("按当前语言分组，金额固定两位", async () => {
    await applyLanguage("en-US");
    expect(formatCount(1234567)).toBe("1,234,567");
    expect(formatMoney(1234.5)).toBe("1,234.50");
    expect(formatMoney(0)).toBe("0.00");

    await applyLanguage("zh-CN");
    expect(formatCount(1234567)).toBe("1,234,567");
    expect(formatMoney(1234.5)).toBe("1,234.50");
  });

  it("带偏移的 RFC3339（§0.3 实测的 Go 序列化形状）能格式化", () => {
    const text = formatDateTime("2026-11-05T02:08:39+08:00");
    expect(text).not.toContain("Invalid");
    expect(text.length).toBeGreaterThan(0);
  });

  it("脏值原样显示，绝不出现 Invalid Date", () => {
    expect(formatDateTime("not-a-time")).toBe("not-a-time");
    expect(formatDateTime("")).toBe("");
  });
});
```

`formatDateTime("")` 期望空串：`new Date("")` 是 Invalid，而界面上时间列为空比"显示一个空串再套一层 Invalid Date"干净——这条把兜底顺序钉住（先判空，再判解析失败）。

Run: `npm run test -- src/test/format.test.ts`
Expected: 失败，`Cannot find module '@/lib/format'`。

- [ ] **Step 8: 写 format.ts**

新建 `frontend/src/lib/format.ts`：

```ts
import i18n from "@/i18n";

// 数字与日期一律走 Intl，语言取 i18n.language（用户设定、存在库里的那个），
// 不是 navigator.language——后者会让设置页切了语言而数字没切。
export function formatCount(value: number): string {
  return new Intl.NumberFormat(i18n.language).format(value);
}

// 不带币种符号：demo 表的 price 没有货币单位，写 $ 或 ¥ 都是替模板用户做决定。
// 固定两位是把"金额"这个视觉约定给出来，不是精度处理——库裡 float64 的精度另说。
export function formatMoney(value: number): string {
  return new Intl.NumberFormat(i18n.language, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(value);
}

export function formatDateTime(iso: string): string {
  if (iso === "") return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso; // 库里是脏值就原样显示，别抛 "Invalid Date"
  return new Intl.DateTimeFormat(i18n.language, { dateStyle: "medium", timeStyle: "short" }).format(date);
}
```

- [ ] **Step 9: 概览页的数据入口**

`frontend/src/lib/api.ts` 追加（不重排已有的语言两个函数）：

```ts
import { StatsService } from "../../bindings/wails-ts-ai/internal/service";
import type { Overview as GeneratedOverview } from "../../bindings/wails-ts-ai/internal/service/models";

// 别名而不是重新声明形状：字段真源在 Go 的 service.Overview（json tag 见 stats_service.go），
// 手抄一份字段名就成了第二份事实源，改 Go 那边时这边会静默落后。
export type Overview = GeneratedOverview;

export async function getOverview(): Promise<Overview> {
  // bindgen 对这个方法生成的是 Promise<Overview>（值类型返回，不带 | null），
  // 所以这里不需要类型守卫——区别于返回指针的 DemoService.List（Task 27 要收窄）。
  return StatsService.Overview();
}
```

`internal/service/index.ts` 里 `export { AIConfig, Overview } from "./models.js"`（计划一 Task 11 实测过的聚合形态），但类型走 `models` 那条路径 import，是为了让"这个类型来自生成物"写在 import 行上。

- [ ] **Step 10: 写概览页**

整体替换 `frontend/src/features/dashboard/DashboardPage.tsx`：

```tsx
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { getOverview, type Overview } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { formatCount, formatMoney } from "@/lib/format";

export function DashboardPage() {
  const { t } = useTranslation();
  const [overview, setOverview] = useState<Overview | null>(null);
  const [failed, setFailed] = useState(false);

  async function load() {
    setFailed(false);
    try {
      setOverview(await getOverview());
    } catch (err) {
      // 失败要能被重试，所以这里既进 toast（瞬时提示）也留一份 inline 状态（可操作）。
      setFailed(true);
      setOverview(null);
      toast.error(errorMessage(err));
    }
  }

  useEffect(() => {
    void load();
    // 只挂载时读一次：切走再切回来会重新挂载本页，数字自然是新的。
  }, []);

  if (failed) {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="alert" className="text-sm text-destructive">
          {t("common:loadFailed")}
        </p>
        <Button variant="outline" size="sm" onClick={() => void load()}>
          {t("common:retry")}
        </Button>
      </div>
    );
  }

  // state 存原始 Overview，格式化只发生在 JSX 里：切语言时 useTranslation 订阅了
  // languageChanged，本页重渲染、数字立刻换分隔符。
  // 反过来（把已格式化的字符串存进 state）会留一个"切完语言数字还是旧格式"的 bug，
  // 而且只有跑起来、手点一次才看得见——模板最不该带这种坑。
  const cards = overview
    ? [
        { key: "dashboardSessions", value: formatCount(overview.sessions) },
        { key: "dashboardMessages", value: formatCount(overview.messages) },
        { key: "dashboardItems", value: formatCount(overview.itemCount) },
        { key: "dashboardItemValue", value: formatMoney(overview.itemValue) },
      ]
    : null;

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {cards
          ? cards.map((card) => (
              <Card key={card.key}>
                <CardHeader>
                  <CardTitle className="text-sm font-medium">{t(`common:${card.key}`)}</CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="text-2xl font-semibold tabular-nums">{card.value}</p>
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
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="text-sm font-medium">{t("common:dashboardDataDir")}</CardTitle>
          <CardDescription className="break-all font-mono text-xs">{overview?.dbDir || "-"}</CardDescription>
        </CardHeader>
      </Card>

      <p className="text-xs text-muted-foreground">{t("common:dashboardHint")}</p>
    </div>
  );
}
```

三个刻意的决定：
1. **state 存原始 `Overview`，格式化发生在渲染时**（上面代码里 `cards` 那一块）。`Intl` 的结果依赖当时语言，而切语言时 `useTranslation` 会让本页重渲染——数字自动跟着换格式。若把已格式化的字符串存进 state，切完语言旧分隔符还留在屏幕上，是个要跑起来、手点一次才看得见的小 bug，正是模板最不该留的那种。
2. `Overview.dbDir` 直接显示：这是**本机路径**，模板就该显眼（用户要知道库在哪）。
3. 失败态和加载态互斥，`failed` 优先返回——半套 UI 比一次错误提示更难读。

- [ ] **Step 11: 五道门**

```bash
npm run typecheck
npm run lint
npm run test
npm run build
ls dist/assets
```
Expected: `npm run test` 报 **`23 passed`** = 工具链 2 + 路由 4 + 资源树 5 + 错误形状 6 + 主题 3 + Intl 3（概览页本身没有独立用例，它靠 `format.test.ts` 与 `npm run build` 兜）。`dist/assets/` 里有 `index-*.js` 与 `index-*.css`。

- [ ] **Step 12: 提交**

```bash
git add frontend/src
git commit -m "feat: 主题切换（Base UI 下拉三选一）与概览页（Intl 数字展示）"
```

---

### Task 26: 设置页——AI 配置 + 凭据内存覆盖

**Files:**
- Create: `frontend/src/lib/settings-keys.ts`
- Create: `internal/store/settings_keys_parity_test.go`
- Modify: `frontend/src/lib/api.ts`（加 `getAIConfig`/`saveAIConfig`/`hasCredential`/`setCredential`）
- Create: `frontend/src/features/settings/CredentialCard.tsx`
- Modify: `frontend/src/features/settings/SettingsPage.tsx`（整体替换占位页）
- Create: `frontend/src/i18n/locales/zh-CN/settings.json`、`frontend/src/i18n/locales/en-US/settings.json`
- Modify: `frontend/src/i18n/index.ts`（挂上 `settings` 命名空间）
- Modify: `frontend/src/test/locales.test.ts`（加"资源树里的每个 namespace 都注册进了 i18n"）
- Test: `frontend/src/test/settings.test.tsx`

安全边界在这页最吃紧（§0.7）：凭据**只进不出**——`ChatService` 只暴露 `HasCredential()`（bool）与 `SetCredential(string)`，永返回值里没有凭据本身；页面上也不回显已存的值，只显示"已配置/未配置"。

- [ ] **Step 1: 写失败的 Go parity 测试**

新建 `internal/store/settings_keys_parity_test.go`：

```go
package store

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 前端 src/lib/settings-keys.ts 里的键串必须与 defaults 白名单逐条对上。
// 少一条：设置页存进去被 SettingsRepo.Set 挡成 settings.invalid_key（运行期才看得见）；
// 多一条：前端持有一个库根本不认的键，哪天白名单放宽就静默写错地方。
// 这条比前端测试便宜，是因为 defaults 是包内私有变量——只有 package store 的自己看得见。
func TestFrontendSettingKeysMatchWhitelist(t *testing.T) {
	const path = "../../frontend/src/lib/settings-keys.ts"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败（前端文件改名或挪走了？）：%v", path, err)
	}
	text := string(raw)

	start := strings.Index(text, "export const SettingKeys")
	if start < 0 {
		t.Fatalf("%s 里找不到 export const SettingKeys —— 常量名或组织方式变了要同步改这个测试", path)
	}
	// 只看 SettingKeys 这一块：SettingDefaults 放的是默认值不是键，扫进来会把
	// "https://api.openai.com/v1" 里的点当键名分隔符误判。
	end := strings.Index(text[start:], "export const SettingDefaults")
	if end < 0 {
		t.Fatalf("%s 里 SettingKeys 之后找不到 SettingDefaults，截取范围失败", path)
	}
	block := text[start : start+end]

	for key := range defaults {
		if !strings.Contains(block, `"`+key+`"`) {
			t.Errorf("前端 settings-keys.ts 缺设置键：%s", key)
		}
	}

	// 反方向：TS 里出现的每个 "xxx.yyy" 形状都得在白名单里。
	pattern := regexp.MustCompile(`"([a-z_]+\.[a-z_]+)"`)
	found := map[string]bool{}
	for _, m := range pattern.FindAllStringSubmatch(block, -1) {
		found[m[1]] = true
		if _, known := defaults[m[1]]; !known {
			t.Errorf("前端 settings-keys.ts 有库里不存在的键：%s", m[1])
		}
	}

	// 数量相等才算对上：上面两个循环各自能漏（重复键、或者少一个又被正则吞掉）。
	var keys []string
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) != len(defaults) {
		t.Errorf("前端有 %d 个键 %v，库里白名单有 %d 个", len(keys), keys, len(defaults))
	}
}
```

Run: `go test ./internal/store/ -run TestFrontendSettingKeysMatchWhitelist -v`
Expected: 失败在 `读 ../../frontend/src/lib/settings-keys.ts 失败`。

- [ ] **Step 2: 建 settings-keys.ts**

新建 `frontend/src/lib/settings-keys.ts`：

```ts
// 与 internal/store/model/setting.go 的键常量逐条对齐；白名单本身是
// internal/store/repo_settings.go 的 defaults（写错的键会被 SettingsRepo.Set 挡成
// settings.invalid_key）。两边的一致性由 internal/store/settings_keys_parity_test.go 钉。
export const SettingKeys = {
  Language: "ui.language",
  AIBaseURL: "ai.base_url",
  AIModel: "ai.model",
  AITemperature: "ai.temperature",
  AIContextWindow: "ai.context_window",
} as const;

// 与 model.DefaultBaseURL / DefaultModel / DefaultTemp / DefaultContext 对齐。
// 只当 placeholder 用：真实值一律从库里读（getAIConfig），别拿这里的常量当初始值——
// 那会让"用户存过的配置"在页面上显示成默认值，看着像数据丢了。
export const SettingDefaults = {
  baseURL: "https://api.openai.com/v1",
  model: "gpt-4o-mini",
  temperature: "0.7",
  contextWindow: "20",
} as const;
```

Run: `go test ./internal/store/ -run TestFrontendSettingKeysMatchWhitelist`
Expected: PASS。

- [ ] **Step 3: 写失败的前端测试**

新建 `frontend/src/test/settings.test.tsx`：

```tsx
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { CredentialCard } from "@/features/settings/CredentialCard";
import { SettingsPage } from "@/features/settings/SettingsPage";

// mock 的是 @/lib/api 而不是 bindings/：前者是我们自己的签名，后者全是生成物（Task 24 定的接法）。
// vi.mock 的工厂会被提前求值，所以假件必须经 vi.hoisted 拿，不能在工厂里直接引用顶层 import。
const api = vi.hoisted(() => ({
  getAIConfig: vi.fn(),
  saveAIConfig: vi.fn(),
  hasCredential: vi.fn(),
  setCredential: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

const STORED = { baseUrl: "https://stored.example/v1", model: "stored-model", temperature: 0.4, contextWindow: 12 };

describe("SettingsPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getAIConfig.mockResolvedValue(STORED);
    api.saveAIConfig.mockResolvedValue(undefined);
  });

  it("打开时把库里的配置读进输入框（不是 placeholder 的默认值）", async () => {
    render(<SettingsPage />);
    expect(await screen.findByDisplayValue("https://stored.example/v1")).toBeInTheDocument();
    expect(screen.getByDisplayValue("stored-model")).toBeInTheDocument();
    expect(screen.getByDisplayValue("0.4")).toBeInTheDocument();
    expect(screen.getByDisplayValue("12")).toBeInTheDocument();
    expect(api.getAIConfig).toHaveBeenCalledTimes(1);
  });

  it("温度越界：前端就挡下，不发请求", async () => {
    const user = userEvent.setup();
    render(<SettingsPage />);
    const temp = await screen.findByDisplayValue("0.4");
    await user.clear(temp);
    await user.type(temp, "3");
    await user.click(screen.getByRole("button", { name: "保存" }));
    expect(api.saveAIConfig).not.toHaveBeenCalled();
    expect(screen.getByRole("alert")).toHaveTextContent("温度要在 0 到 2 之间");
  });

  it("保存传的是数字不是字符串", async () => {
    const user = userEvent.setup();
    render(<SettingsPage />);
    const temp = await screen.findByDisplayValue("0.4");
    await user.clear(temp);
    await user.type(temp, "1.5");
    await user.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(api.saveAIConfig).toHaveBeenCalledTimes(1));
    // input[type=number] 的 value 在 JS 里始终是字符串，这里断言的正是"页面负责转成 number"。
    expect(api.saveAIConfig.mock.calls[0][0]).toEqual({
      baseUrl: "https://stored.example/v1",
      model: "stored-model",
      temperature: 1.5,
      contextWindow: 12,
    });
  });

  it("后端拒绝时显示按错误码取来的文案，不是裸键", async () => {
    api.saveAIConfig.mockRejectedValueOnce(
      Object.assign(new Error("baseUrl and model are required"), {
        name: "RuntimeError",
        cause: { Code: "validation.failed", Msg: "baseUrl and model are required" },
      }),
    );
    const user = userEvent.setup();
    render(<SettingsPage />);
    await user.clear(await screen.findByDisplayValue("stored-model"));
    await user.click(screen.getByRole("button", { name: "保存" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("填写的内容不符合要求");
  });

  it("空 baseUrl 不在前端重复校验：交给后端的 validation.failed", async () => {
    // 这条锁的是"校验只做一层"：前端只管数字区间（那是 JS 的类型陷阱），
    // 非空这类业务校验留在 Go，免得两边规则各写一份迟早分叉。
    const user = userEvent.setup();
    render(<SettingsPage />);
    await user.clear(await screen.findByDisplayValue("https://stored.example/v1"));
    await user.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(api.saveAIConfig).toHaveBeenCalledTimes(1));
  });
});

describe("CredentialCard", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.hasCredential.mockResolvedValue(false);
    api.setCredential.mockResolvedValue(undefined);
  });

  it("未配置与已配置显示不同状态，且从不回显凭据本身", async () => {
    render(<CredentialCard />);
    expect(await screen.findByText("未配置")).toBeInTheDocument();

    api.hasCredential.mockResolvedValue(true);
    render(<CredentialCard />);
    await waitFor(() => expect(screen.getAllByText("已配置").length).toBeGreaterThan(0));
    // 界面上任何输入框都不该有值：HasCredential 只回 bool，前端也就无从回显。
    // querySelectorAll("input") 的返回类型由标签名推成 HTMLInputElement，不用再 cast。
    for (const input of Array.from(screen.querySelectorAll("input"))) {
      expect(input.value).toBe("");
    }
  });

  it("填写后写入内存；清空后保存传空串（撤销覆盖）", async () => {
    const user = userEvent.setup();
    api.hasCredential.mockResolvedValue(true);
    render(<CredentialCard />);
    const field = await screen.findByLabelText(/凭据/);
    await user.type(field, "sk-test-123");
    await user.click(screen.getByRole("button", { name: "写入内存" }));
    await waitFor(() => expect(api.setCredential).toHaveBeenCalledWith("sk-test-123"));

    vi.clearAllMocks();
    api.hasCredential.mockResolvedValue(false);
    render(<CredentialCard />);
    await user.click(await screen.findByRole("button", { name: "清空覆盖" }));
    await waitFor(() => expect(api.setCredential).toHaveBeenCalledWith(""));
  });
});
```

Run: `npm run test -- src/test/settings.test.tsx`
Expected: 失败（`@/features/settings/CredentialCard` 不存在、`SettingsPage` 还是占位页）。

- [ ] **Step 4: 补 api.ts**

`frontend/src/lib/api.ts` 追加（`ChatService` 是 Task 20 加的，Task 23 删 GreetService 之后 `internal/service/index.ts` 导出的正是这四个）：

```ts
import { ChatService } from "../../bindings/wails-ts-ai/internal/service";
import type { AIConfig as GeneratedAIConfig } from "../../bindings/wails-ts-ai/internal/service/models";

export type AIConfig = GeneratedAIConfig;

export async function getAIConfig(): Promise<AIConfig> {
  // SettingsService.AIConfig() 返回的是值类型（Promise<AIConfig>，无 | null），
  // 缺键由 Go 侧读路径回落默认值（settings_service.go 的 floatSetting/intSetting）。
  return SettingsService.AIConfig();
}

export async function saveAIConfig(config: AIConfig): Promise<void> {
  // 入参是 Go 的值类型 AIConfig，bindgen 生成的签名里没有 | null，传普通对象即可。
  await SettingsService.SetAIConfig(config);
}

// 凭据：只有"有没有"和"设成什么"两条通道，值本身永不从后端流回前端（§0.7）。
// 函数名与 Go 方法名一致，都刻意避开 key/api 字样——绑定层守卫 grep 的是生成物（含注释）。
export async function hasCredential(): Promise<boolean> {
  return ChatService.HasCredential();
}

export async function setCredential(credential: string): Promise<void> {
  await ChatService.SetCredential(credential);
}
```

- [ ] **Step 5: 写 settings 资源树**

新建 `frontend/src/i18n/locales/zh-CN/settings.json`：

```json
{
  "aiTitle": "AI 服务配置",
  "aiHint": "这里存的是 OpenAI 兼容端点的连接参数，会写进本地库；凭据不在其中。",
  "baseUrl": "接口地址",
  "model": "模型名",
  "temperature": "温度（0–2）",
  "contextWindow": "上下文条数（1–200 的整数）",
  "rangeInvalid": "温度要在 0 到 2 之间，上下文条数要是 1 到 200 的整数。",
  "save": "保存",
  "saving": "保存中…",
  "saved": "已保存",
  "credentialTitle": "凭据",
  "credentialConfigured": "已配置",
  "credentialMissing": "未配置",
  "credentialHint": "内存覆盖，优先级高于环境变量；进程退出就消失，绝不写进数据库。清空后保存即撤销覆盖——若设了环境变量，会回落到它。",
  "credentialLabel": "临时凭据",
  "credentialSave": "写入内存",
  "credentialClear": "清空覆盖",
  "credentialSaved": "凭据已写入内存",
  "credentialCleared": "已清空内存覆盖"
}
```

新建 `frontend/src/i18n/locales/en-US/settings.json`：

```json
{
  "aiTitle": "AI service settings",
  "aiHint": "Connection parameters for an OpenAI-compatible endpoint, stored in the local database. Credentials are not stored here.",
  "baseUrl": "Base URL",
  "model": "Model",
  "temperature": "Temperature (0–2)",
  "contextWindow": "Context messages (integer 1–200)",
  "rangeInvalid": "Temperature must be between 0 and 2; context must be an integer from 1 to 200.",
  "save": "Save",
  "saving": "Saving…",
  "saved": "Saved",
  "credentialTitle": "Credential",
  "credentialConfigured": "Configured",
  "credentialMissing": "Not configured",
  "credentialHint": "In-memory override, takes precedence over the environment variable; disappears when the process exits and is never written to the database. Clear it and save to revoke the override — an environment variable will take over if one is set.",
  "credentialLabel": "Temporary credential",
  "credentialSave": "Store in memory",
  "credentialClear": "Clear override",
  "credentialSaved": "Credential stored in memory",
  "credentialCleared": "In-memory override cleared"
}
```

两份文案一律写"凭据 / credential"，不写 "API Key"——`grep -rni "AIAPIKey|api_key|apikey" frontend/bindings/` 那条守卫只扫生成物，但界面与文档里换成"凭据"是把"这东西不入库"这件事说给下一个改模板的人听（§0.7）。

- [ ] **Step 5b: 把 settings 命名空间挂进 i18n，并给"忘记挂"加一条门**

`src/i18n/index.ts` 的 `resources` 是**逐个 import 的静态表**（Task 24 写的），新建的 `settings.json` 不会自己进去。漏挂的后果很典型：`t("settings:save")` 原样返回 `"settings:save"`，页面显示裸键——而 `locales.test.ts` 原有的四条用例照样全绿（它比的是两棵树的键集合，不看实例注册）。所以先补一条守这个的用例。

`frontend/src/test/locales.test.ts` 在 `describe("资源树", ...)` 里追加：

```ts
  // 资源树里有这个 namespace、但没进 i18n 实例的 resources，界面就显示裸键；
  // 上面四条只比键集合，抓不到它。Task 27（demo）、28（chat）各加一棵树，
  // 这条门因此是给未来的任务用的，不只是今天补 settings。
  it("资源树里的每个 namespace 都注册进了 i18n 实例", () => {
    const registered = new Set((i18n.options.ns ?? []) as string[]);
    for (const ns of byNs.keys()) {
      expect(registered.has(ns), `${ns} 有资源文件但没挂进 i18n（界面会显示裸键）`).toBe(true);
    }
  });
```

Run: `npm run test -- src/test/locales.test.ts`
Expected: 这一条红（`settings 有资源文件但没挂进 i18n`），其余照旧。

然后改 `frontend/src/i18n/index.ts` 三处：

```ts
import zhSettings from "./locales/zh-CN/settings.json";
import enSettings from "./locales/en-US/settings.json";
```

```ts
  resources: {
    "zh-CN": { nav: zhNav, common: zhCommon, errors: zhErrors, settings: zhSettings },
    "en-US": { nav: enNav, common: enCommon, errors: enErrors, settings: enSettings },
  },
```

```ts
  ns: ["common", "nav", "errors", "settings"],
```

Run: `npm run test -- src/test/locales.test.ts`
Expected: 6 条全过（这条门从此常驻，Task 27/28 加树时只需再补两个 import 与 `ns` 里的两项）。

- [ ] **Step 6: 写 CredentialCard**

新建 `frontend/src/features/settings/CredentialCard.tsx`：

```tsx
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { hasCredential, setCredential } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

export function CredentialCard() {
  const { t } = useTranslation();
  const [configured, setConfigured] = useState(false);
  const [draft, setDraft] = useState("");
  const [error, setError] = useState<string | null>(null);

  async function refresh() {
    try {
      setConfigured(await hasCredential());
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  async function submit(next: string) {
    setError(null);
    try {
      await setCredential(next);
      setDraft("");
      await refresh();
      toast.success(t(next === "" ? "settings:credentialCleared" : "settings:credentialSaved"));
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <CardTitle className="text-sm font-medium">{t("settings:credentialTitle")}</CardTitle>
          {/* 状态用徽章表达，值本身永不回显：后端只给 bool，界面上就没有"读回来看一眼"这条路。 */}
          <Badge variant={configured ? "secondary" : "outline"}>
            {configured ? t("settings:credentialConfigured") : t("settings:credentialMissing")}
          </Badge>
        </div>
        <CardDescription>{t("settings:credentialHint")}</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        <Field>
          <FieldLabel htmlFor="credential">{t("settings:credentialLabel")}</FieldLabel>
          <Input
            id="credential"
            type="password"
            name="credential"
            // 不给浏览器自动填充/保存的机会：这是本地模板演示的凭据，不该被密码管理器抄走。
            autoComplete="off"
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
          />
        </Field>
        {error ? (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        ) : null}
        <div className="flex gap-2">
          <Button size="sm" disabled={draft.trim() === ""} onClick={() => void submit(draft.trim())}>
            {t("settings:credentialSave")}
          </Button>
          <Button size="sm" variant="outline" onClick={() => void submit("")}>
            {t("settings:credentialClear")}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
```

`screen.findByLabelText(/凭据/)` 能命中是因为 `FieldLabel` 用 `htmlFor` 关联到 `Input` 的 `id`（`settings:credentialLabel` 的值是"临时凭据"）。"写入内存"/"清空覆盖"两个按钮名取自 `settings:credentialSave`/`credentialClear`，用例里写的是这两个中文串——改文案要同步改用例，和 Task 25 那条主题用例同样的耦合。

- [ ] **Step 7: 写 SettingsPage**

整体替换 `frontend/src/features/settings/SettingsPage.tsx`：

```tsx
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { CredentialCard } from "@/features/settings/CredentialCard";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { getAIConfig, saveAIConfig, type AIConfig } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { SettingDefaults } from "@/lib/settings-keys";

type Draft = { baseUrl: string; model: string; temperature: string; contextWindow: string };

// 数字区间在前端挡，非空与业务校验留给后端（settings_service.go 的 SetAIConfig）。
// 分工的理由：JS 这边有个真陷阱——input[type=number] 的 value 永远是字符串，
// Number("") 还等于 0，不挡就会把"空"存成 0；而"必填"这种规则两边各写一份迟早分叉。
function parseNumbers(temperature: string, contextWindow: string): Pick<AIConfig, "temperature" | "contextWindow"> | null {
  if (temperature.trim() === "" || contextWindow.trim() === "") return null;
  const temp = Number(temperature);
  const window = Number(contextWindow);
  if (!Number.isFinite(temp) || temp < 0 || temp > 2) return null;
  // 区间与 SetAIConfig 一致：temperature ∈ [0,2]、contextWindow ∈ (0,200]，且必须是整数条。
  if (!Number.isInteger(window) || window <= 0 || window > 200) return null;
  return { temperature: temp, contextWindow: window };
}

function toDraft(config: AIConfig): Draft {
  return {
    baseUrl: config.baseUrl,
    model: config.model,
    temperature: String(config.temperature),
    contextWindow: String(config.contextWindow),
  };
}

export function SettingsPage() {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<Draft | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function load() {
    setError(null);
    try {
      setDraft(toDraft(await getAIConfig()));
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  useEffect(() => {
    void load();
  }, []);

  function patch(next: Partial<Draft>) {
    setDraft((current) => (current ? { ...current, ...next } : current));
  }

  async function save() {
    if (!draft) return;
    setError(null);
    const numbers = parseNumbers(draft.temperature, draft.contextWindow);
    if (!numbers) {
      setError(t("settings:rangeInvalid"));
      return;
    }
    setSaving(true);
    try {
      // TrimSpace 前端做一次只是为了"提交的和显示的一致"；
      // Go 侧 SetAIConfig 还会再 trim 一遍（settings_service.go 里有实测注释），不是依赖它。
      await saveAIConfig({ baseUrl: draft.baseUrl.trim(), model: draft.model.trim(), ...numbers });
      setDraft(toDraft(await getAIConfig())); // 回读：库里存的是什么就显示什么
      toast.success(t("settings:saved"));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  if (!draft && !error) {
    return (
      <div className="flex flex-col gap-4">
        {Array.from({ length: 4 }, (_, index) => (
          <Skeleton key={index} className="h-16 w-full" />
        ))}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-sm font-medium">{t("settings:aiTitle")}</CardTitle>
          <CardDescription>{t("settings:aiHint")}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {draft ? (
            <>
              <Field>
                <FieldLabel htmlFor="base-url">{t("settings:baseUrl")}</FieldLabel>
                <Input
                  id="base-url"
                  value={draft.baseUrl}
                  placeholder={SettingDefaults.baseURL}
                  onChange={(event) => patch({ baseUrl: event.target.value })}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="model">{t("settings:model")}</FieldLabel>
                <Input
                  id="model"
                  value={draft.model}
                  placeholder="gpt-4o-mini"
                  onChange={(event) => patch({ model: event.target.value })}
                />
              </Field>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field>
                  <FieldLabel htmlFor="temperature">{t("settings:temperature")}</FieldLabel>
                  <Input
                    id="temperature"
                    type="number"
                    step="0.1"
                    min="0"
                    max="2"
                    value={draft.temperature}
                    onChange={(event) => patch({ temperature: event.target.value })}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="context-window">{t("settings:contextWindow")}</FieldLabel>
                  <Input
                    id="context-window"
                    type="number"
                    step="1"
                    min="1"
                    max="200"
                    value={draft.contextWindow}
                    onChange={(event) => patch({ contextWindow: event.target.value })}
                  />
                </Field>
              </div>
            </>
          ) : (
            <p className="text-sm text-muted-foreground">{t("common:loadFailed")}</p>
          )}
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
          <div>
            <Button size="sm" disabled={!draft || saving} onClick={() => void save()}>
              {saving ? t("settings:saving") : t("settings:save")}
            </Button>
          </div>
        </CardContent>
      </Card>

      <CredentialCard />
    </div>
  );
}
```

`SettingDefaults`（Step 2 建的那个常量）在这里只当 **placeholder** 用，界面不再复述"默认值是多少"：真实值一律从库里读（`getAIConfig`），温度与上下文的区间已经写在 `settings:temperature`、`settings:contextWindow` 两个 label 里（"0–2"、"1–200 的整数"）。若再挂一个 `FieldDescription` 显示"默认 0.7"，就得为它单独造一个中间常量，而那个常量除显示一个数字没有别的用途——`settings_service.go` 的 `floatSetting`/`intSetting` 才是默认值的真源，读路径缺键时由它回落。

测试里 `vi.mock("@/lib/api", () => api)` 只列了四个函数，`SettingsPage` 用的 `getAIConfig`/`saveAIConfig` 与 `CredentialCard` 用的 `hasCredential`/`setCredential` 都在内；`SettingDefaults` 走的是 `@/lib/settings-keys`（纯常量，不该被 mock），这条 import 因此是真实求值。

- [ ] **Step 8: 五道门**

```bash
go test ./internal/... 
npm run typecheck && npm run lint && npm run test && npm run build
```
Expected: Go 侧 `TestFrontendSettingKeysMatchWhitelist` 通过；前端 **`31 passed`** = 上一任务的 23 + `locales.test.ts` 新增那条 1 + `settings.test.tsx` 7。`settings.json` 这两个新文件会被 `locales.test.ts` 的 glob 自动纳管（键集合比对、非空检查，以及 Step 5b 刚加的注册检查），除 Step 5b 那条新用例外不必再动它。

变异检查（证明 Step 1 那条 Go 门是真的门）：把 `settings-keys.ts` 里 `AIModel: "ai.model"` 临时改成 `AIModel: "ai.mode"`，跑 `go test ./internal/store/ -run TestFrontendSettingKeysMatchWhitelist`，Expected 同时报"缺设置键 ai.model"和"有库里不存在的键 ai.mode"；改回，Expected 绿。

- [ ] **Step 9: 提交**

```bash
git add frontend/src internal/store/settings_keys_parity_test.go
git commit -m "feat(settings): AI 配置页与凭据内存覆盖 + 设置键跨语言 parity 测试"
```

---

### Task 27: 数据页——手写表格 + CRUD + 批量删除

**Files:**
- Create: `frontend/src/features/database/columns.ts`
- Create: `internal/store/sort_keys_parity_test.go`
- Modify: `frontend/src/lib/api.ts`（demo 五个方法：`listDemo`/`getDemo`/`createDemo`/`updateDemo`/`batchDeleteDemo`。**不加单行删除的 `deleteDemo` 包装**——行内删除走 `setConfirmIds([item.id])` 复用 `batchDeleteDemo`，两条路径共用同一段"部分失败"文案；service 层的 `Delete(id)` 因此没有前端调用方，留着不删）
- Create: `frontend/src/features/database/ItemDialog.tsx`
- Modify: `frontend/src/features/database/DatabasePage.tsx`（整体替换占位页）
- Create: `frontend/src/i18n/locales/zh-CN/demo.json`、`frontend/src/i18n/locales/en-US/demo.json`
- Modify: `frontend/src/i18n/index.ts`（挂 `demo` 命名空间）
- Test: `frontend/src/test/columns.test.ts`、`frontend/src/test/database.test.tsx`

表格**手写**，不装 `@tanstack/react-table`（勘误 E2：v9.3.1 主入口没有 `useReactTable/getCoreRowModel/flexRender` 那套 v8 API，而数据侧本来就是服务端分页/排序/搜索——装它买回来的是两套要学的概念，不是功能）。

- [ ] **Step 1: 写失败的 Go parity 测试**

新建 `internal/store/sort_keys_parity_test.go`：

```go
package store

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 前端 features/database/columns.ts 里 SORT_KEYS 的右值，必须逐个落在 sortable 白名单里。
// 为什么要这条门：ListQuery.sort 走的是 ORDER BY，收的是**库列名（snake_case）**，
// 而 JSON 字段名是驼峰（createdAt）。前端传错一个字母的后果是运行期一条
// validation.failed——点列头时才看得见，编译期与 vitest 都不会响。
// 这条比前端测试便宜，也因为 sortable 是包内私有变量，只有 package store 的自己读得到。
func TestFrontendSortKeysMatchSortableWhitelist(t *testing.T) {
	const path = "../../frontend/src/features/database/columns.ts"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败（前端文件改名或挪走了？）：%v", path, err)
	}
	text := string(raw)

	start := strings.Index(text, "export const SORT_KEYS")
	if start < 0 {
		t.Fatalf("%s 里找不到 export const SORT_KEYS —— 常量名或组织方式变了要同步改这个测试", path)
	}
	end := strings.Index(text[start:], "} as const")
	if end < 0 {
		t.Fatalf("%s 里 SORT_KEYS 之后找不到 `} as const`，截取范围失败", path)
	}
	block := text[start : start+end]

	// 只取冒号右边的值：左边的键（createdAt）是驼峰，本来就不该进 ORDER BY。
	pattern := regexp.MustCompile(`:\s*"([a-z_]+)"`)
	found := map[string]bool{}
	for _, m := range pattern.FindAllStringSubmatch(block, -1) {
		found[m[1]] = true
		if !sortable[m[1]] {
			t.Errorf("前端 SORT_KEYS 有库里不许排的列：%s", m[1])
		}
	}
	for key := range sortable {
		if !found[key] {
			t.Errorf("前端 SORT_KEYS 缺库里的可排序列：%s", key)
		}
	}

	// 数量相等才算对上：上面两个循环各自能漏（重复值、或白名单多一列又被前端漏掉）。
	keys := make([]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) != len(sortable) {
		t.Errorf("前端有 %d 个排序键 %v，库里白名单有 %d 个", len(keys), keys, len(sortable))
	}
}
```

Run（在项目根）: `go test ./internal/store/ -run TestFrontendSortKeysMatchSortableWhitelist -v`
Expected: 失败在 `读 ../../frontend/src/features/database/columns.ts 失败`。

- [ ] **Step 2: 写 columns.ts**

新建 `frontend/src/features/database/columns.ts`：

```ts
// 表头顺序与"列 → 排序键"映射。右值必须是 xorm 的列名（ListQuery.sort 拼进 ORDER BY，
// 白名单在 internal/store/repo_demo.go 的 sortable），不是 JSON 字段名：createdAt 对 created_at。
// 一致性由 internal/store/sort_keys_parity_test.go 双向钉住。
export const SORT_KEYS = {
  id: "id",
  name: "name",
  price: "price",
  quantity: "quantity",
  createdAt: "created_at",
} as const;

export type ColumnId = keyof typeof SORT_KEYS;

export const dataColumns: readonly { id: ColumnId; labelKey: string }[] = [
  { id: "id", labelKey: "demo:colId" },
  { id: "name", labelKey: "demo:colName" },
  { id: "price", labelKey: "demo:colPrice" },
  { id: "quantity", labelKey: "demo:colQuantity" },
  { id: "createdAt", labelKey: "demo:colCreatedAt" },
];

// updatedAt 不列表头也不给排序：它不在 sortable 白名单里（要加就是 repo_demo.go 的一行）。

export function nextSort(
  current: { sort: ColumnId; desc: boolean },
  clicked: ColumnId,
): { sort: ColumnId; desc: boolean } {
  // 同列再点翻方向，换列回升序。这条小规则单拎出来是因为写在点击回调里时，
  // 它只能靠"点两次 UI"才测得到——而翻转本身是最容易写错的一半。
  if (current.sort === clicked) return { sort: clicked, desc: !current.desc };
  return { sort: clicked, desc: false };
}
```

Run: `go test ./internal/store/ -run TestFrontendSortKeysMatchSortableWhitelist`
Expected: PASS。

- [ ] **Step 3: 补 api.ts 的 demo 那一组**

`frontend/src/lib/api.ts` 追加：

```ts
import { DemoService } from "../../bindings/wails-ts-ai/internal/service";
import type { ListResult } from "../../bindings/wails-ts-ai/internal/store";
import type { DemoItem as GeneratedDemoItem } from "../../bindings/wails-ts-ai/internal/store/model";

export type DemoItem = GeneratedDemoItem;

// 入参类型自己写一份（只有五个字段），而不是 re-export 生成物里的 ListQuery 类：
// 页面只该关心"我要第几页、按什么排"，不该被迫知道 bindgen 把 Go 结构体生成了个 class。
export type DemoListQuery = { page: number; size: number; sort: string; desc: boolean; search: string };

// bindgen 把 Go 的 []*model.DemoItem 逐元素映射成 (DemoItem | null)[]（§0.3）。
// Go 侧从不往切片里塞 nil，但 strict 模式下不收窄就 `.map` 不了，所以进表格前先过一次。
function onlyItems(items: (DemoItem | null)[]): DemoItem[] {
  return items.filter((item): item is DemoItem => item !== null);
}

export async function listDemo(q: DemoListQuery): Promise<{ items: DemoItem[]; total: number }> {
  const result: ListResult | null = await DemoService.List(q);
  // `| null` 同样是 bindgen 对指针返回值的机械映射：仓储拿不到行是 db.not_found，不会返 (nil, nil)。
  // 真收到 null 说明契约变了，让它带着这句话进错误提示，比静默显示空表格好查。
  if (!result) throw new Error("DemoService.List returned null");
  return { items: onlyItems(result.items), total: result.total };
}

export async function getDemo(id: number): Promise<DemoItem> {
  const item = await DemoService.Get(id);
  if (!item) throw new Error("DemoService.Get returned null");
  return item;
}

// 入参收成非空 DemoItem：§0.8 I 按源码链量过 JS 的 null 到 Go 就是 nil 指针，
// service 层的 `item == nil` 守卫会挡。但那是兜底——这一层直接不给传 null 的机会。
export async function createDemo(item: DemoItem): Promise<void> {
  await DemoService.Create(item);
}

export async function updateDemo(item: DemoItem): Promise<void> {
  await DemoService.Update(item);
}

// 返回实际删掉的行数：不存在的 id 不报错、只是不计入（repo_demo.go 实测传 2 个 id 返 1），
// 所以调用方要比对勾选数才知道"有几条早没了"。
export async function batchDeleteDemo(ids: number[]): Promise<number> {
  return DemoService.BatchDelete(ids);
}
```

- [ ] **Step 4: 写失败的纯函数测试**

新建 `frontend/src/test/columns.test.ts`：

```ts
import { describe, expect, it } from "vitest";

import { SORT_KEYS, dataColumns, nextSort } from "@/features/database/columns";

describe("列定义", () => {
  it("createdAt 的排序键是库列名 created_at，不是 JSON 字段名", () => {
    expect(SORT_KEYS.createdAt).toBe("created_at");
  });

  it("表头就是这五列，每列都有 demo: 的 labelKey，且排序键不重复", () => {
    expect(dataColumns.map((column) => column.id)).toEqual([
      "id",
      "name",
      "price",
      "quantity",
      "createdAt",
    ]);
    for (const column of dataColumns) {
      expect(column.labelKey.startsWith("demo:")).toBe(true);
    }
    // 重复的排序键会让 parity 测试的数量比对失效（map 去重后看不出少了谁）。
    expect(new Set(Object.values(SORT_KEYS)).size).toBe(5);
  });

  it("同列再点翻方向，换列回升序", () => {
    expect(nextSort({ sort: "price", desc: false }, "price")).toEqual({ sort: "price", desc: true });
    expect(nextSort({ sort: "price", desc: true }, "price")).toEqual({ sort: "price", desc: false });
    expect(nextSort({ sort: "price", desc: true }, "name")).toEqual({ sort: "name", desc: false });
  });
});
```

Run: `npm run test -- src/test/columns.test.ts`
Expected: 3 passed（Step 2 已经把文件建出来了，这一步是确认纯函数没错，红绿都在 Step 1 那条 Go 门上）。

- [ ] **Step 5: 写失败的页面测试**

新建 `frontend/src/test/database.test.tsx`：

```tsx
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { DatabasePage } from "@/features/database/DatabasePage";

// 一律 mock 我们自己的 @/lib/api，不 mock bindings/（Task 24 定的接法：生成物的形状由类型和
// Go 侧测试负责，页面测试只关心"页面拿这些数据做了什么"）。
const api = vi.hoisted(() => ({
  listDemo: vi.fn(),
  getDemo: vi.fn(),
  createDemo: vi.fn(),
  updateDemo: vi.fn(),
  batchDeleteDemo: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

const ROW = {
  id: 7,
  name: "item-07",
  price: 9.5,
  quantity: 3,
  createdAt: "2026-11-05T02:08:39+08:00",
  updatedAt: "2026-11-05T02:08:39+08:00",
};
const ROW2 = { ...ROW, id: 8, name: "item-08" };

function rowsReady() {
  return screen.findByText("item-07");
}

beforeEach(() => {
  vi.clearAllMocks();
  api.listDemo.mockResolvedValue({ items: [ROW, ROW2], total: 2 });
  api.getDemo.mockResolvedValue(ROW);
  api.createDemo.mockResolvedValue(undefined);
  api.updateDemo.mockResolvedValue(undefined);
  api.batchDeleteDemo.mockResolvedValue(2);
});

describe("DatabasePage", () => {
  it("渲染行，并忽略 items 里的 null 元素（bindgen 的 (T|null)[]，§0.3）", async () => {
    api.listDemo.mockResolvedValueOnce({ items: [ROW, null, ROW2], total: 3 });
    render(<DatabasePage />);
    await rowsReady();
    expect(screen.getByText("item-08")).toBeInTheDocument();
    // 那一行 null 没被渲染成"空白行"：整张表只有 2 条数据行 + 1 条表头。
    expect(screen.getAllByRole("row")).toHaveLength(3);
  });

  it("点列头两次：先升序再降序，传的是库列名", async () => {
    const user = userEvent.setup();
    render(<DatabasePage />);
    await rowsReady();
    api.listDemo.mockClear();

    await user.click(screen.getByRole("button", { name: "名称" }));
    await waitFor(() => expect(api.listDemo).toHaveBeenCalled());
    expect(api.listDemo.mock.calls[0][0]).toMatchObject({ sort: "name", desc: false });

    await user.click(screen.getByRole("button", { name: "名称" }));
    await waitFor(() => expect(api.listDemo).toHaveBeenCalledTimes(2));
    expect(api.listDemo.mock.calls[1][0]).toMatchObject({ sort: "name", desc: true });
  });

  it("创建时间列传 created_at（映射表真的在用，不是把属性名原样发出去）", async () => {
    const user = userEvent.setup();
    render(<DatabasePage />);
    await rowsReady();
    api.listDemo.mockClear();
    await user.click(screen.getByRole("button", { name: "创建时间" }));
    await waitFor(() => expect(api.listDemo).toHaveBeenCalled());
    expect(api.listDemo.mock.calls[0][0]).toMatchObject({ sort: "created_at" });
  });

  it("搜索只在提交时发请求，并回到第 1 页", async () => {
    const user = userEvent.setup();
    render(<DatabasePage />);
    await rowsReady();
    api.listDemo.mockResolvedValue({ items: [ROW], total: 60 });
    await user.click(screen.getByRole("button", { name: "下一页" }));
    await waitFor(() => expect(api.listDemo.mock.calls.at(-1)?.[0]).toMatchObject({ page: 2 }));
    api.listDemo.mockClear();

    await user.type(screen.getByLabelText("搜索"), "abc");
    // 打字不发请求：没有 debounce、也没有每键一次的请求。
    expect(api.listDemo).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "搜索" }));
    await waitFor(() => expect(api.listDemo).toHaveBeenCalledTimes(1));
    expect(api.listDemo.mock.calls[0][0]).toMatchObject({ page: 1, search: "abc" });
  });

  it("新建：Create 不回传 id，所以成功后回第 1 页重新读（§0.3）", async () => {
    const user = userEvent.setup();
    render(<DatabasePage />);
    await rowsReady();
    api.listDemo.mockResolvedValue({ items: [ROW], total: 60 });
    await user.click(screen.getByRole("button", { name: "下一页" }));
    await waitFor(() => expect(api.listDemo.mock.calls.at(-1)?.[0]).toMatchObject({ page: 2 }));

    await user.click(screen.getByRole("button", { name: "新建" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("名称"), "新条目");
    await user.type(within(dialog).getByLabelText("价格"), "12.5");
    await user.type(within(dialog).getByLabelText("数量"), "4");
    await user.click(within(dialog).getByRole("button", { name: "保存" }));

    await waitFor(() => expect(api.createDemo).toHaveBeenCalledTimes(1));
    expect(api.createDemo.mock.calls[0][0]).toMatchObject({
      id: 0,
      name: "新条目",
      price: 12.5,
      quantity: 4,
    });
    await waitFor(() => expect(api.listDemo.mock.calls.at(-1)?.[0]).toMatchObject({ page: 1 }));
  });

  it("编辑：先 Get 整行再开弹窗，提交把 createdAt 原样带回", async () => {
    const user = userEvent.setup();
    render(<DatabasePage />);
    await rowsReady();

    const row = screen.getByRole("row", { name: "item-07" });
    await user.click(within(row).getByRole("button", { name: "编辑" }));
    await waitFor(() => expect(api.getDemo).toHaveBeenCalledWith(7));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByLabelText("名称")).toHaveValue("item-07");
    await user.click(within(dialog).getByRole("button", { name: "保存" }));

    await waitFor(() => expect(api.updateDemo).toHaveBeenCalledTimes(1));
    // createdAt 必须在提交对象里且等于库里那个：Update 是 AllCols 全行覆盖，
    // xorm 只在列不在 ColumnMap 时才跳过 created（session_update.go:275），AllCols 让它不跳。
    expect(api.updateDemo.mock.calls[0][0]).toMatchObject({
      id: 7,
      name: "item-07",
      price: 9.5,
      quantity: 3,
      createdAt: "2026-11-05T02:08:39+08:00",
    });
  });

  it("勾选两条 → 确认对话框 → 删除；返回行数少于勾选数时说清楚", async () => {
    api.batchDeleteDemo.mockResolvedValueOnce(1);
    const user = userEvent.setup();
    render(<DatabasePage />);
    await rowsReady();

    await user.click(screen.getByRole("checkbox", { name: "选择 item-07" }));
    await user.click(screen.getByRole("checkbox", { name: "选择 item-08" }));
    await user.click(screen.getByRole("button", { name: "删除所选" }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/2/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "删除" }));
    await waitFor(() => expect(api.batchDeleteDemo).toHaveBeenCalledWith([7, 8]));
    expect(await screen.findByText("已删除 1 条，另有 1 条已不存在")).toBeInTheDocument();
  });

  it("价格留空：前端挡下，不发写请求（Number('') === 0 那个陷阱）", async () => {
    const user = userEvent.setup();
    render(<DatabasePage />);
    await rowsReady();

    await user.click(screen.getByRole("button", { name: "新建" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("名称"), "无价条目");
    await user.click(within(dialog).getByRole("button", { name: "保存" }));
    expect(within(dialog).getByRole("alert")).toHaveTextContent("价格要是一个数字");
    expect(api.createDemo).not.toHaveBeenCalled();
  });

  it("翻页清空勾选：一次最多勾 20 条，所以 SQLite 的 32766 绑定参数上限结构性够不着", async () => {
    const user = userEvent.setup();
    render(<DatabasePage />);
    await rowsReady();
    await user.click(screen.getByRole("checkbox", { name: "选择 item-07" }));
    expect(screen.getByRole("checkbox", { name: "选择 item-07" })).toBeChecked();

    api.listDemo.mockResolvedValue({ items: [ROW, ROW2], total: 60 });
    await user.click(screen.getByRole("button", { name: "下一页" }));
    await waitFor(() => expect(api.listDemo.mock.calls.at(-1)?.[0]).toMatchObject({ page: 2 }));
    expect(screen.getByRole("checkbox", { name: "选择 item-07" })).not.toBeChecked();
    expect(screen.getByRole("button", { name: "删除所选" })).toBeDisabled();
  });
});
```

Run: `npm run test -- src/test/database.test.tsx`
Expected: 失败（`DatabasePage` 还是 Task 23 的占位页，且 `demo:` 文案还没挂进 i18n——`src/test/locales.test.ts` 那条"每个 namespace 都注册进了 i18n"的门也会在这一步一起红）。

- [ ] **Step 6: 写 demo 资源树并挂进 i18n**

新建 `frontend/src/i18n/locales/zh-CN/demo.json`：

```json
{
  "colId": "编号",
  "colName": "名称",
  "colPrice": "价格",
  "colQuantity": "数量",
  "colCreatedAt": "创建时间",
  "colActions": "操作",
  "searchLabel": "搜索",
  "searchPlaceholder": "按名称搜索",
  "searchHint": "搜索只匹配名称列。LIKE 对 ASCII 大小写不敏感（搜 ITEM 命中 item-01），列头排序却是大小写敏感的——这是 SQLite 的定义，不是缺陷。",
  "selectAll": "全选本页",
  "selectRow": "选择 {{name}}",
  "create": "新建",
  "edit": "编辑",
  "delete": "删除",
  "deleteSelected": "删除所选",
  "confirmTitle": "确认删除",
  "confirmDescription": "将删除 {{n}} 条记录，此操作不可撤销。",
  "confirmOk": "删除",
  "cancel": "取消",
  "save": "保存",
  "saving": "保存中…",
  "createTitle": "新建条目",
  "editTitle": "编辑条目",
  "formHint": "名称留空由后端挡下（必填规则只写一处）；时间戳由数据库盖，前端不参与。",
  "numberInvalid": "价格要是一个数字，数量要是一个整数。",
  "created": "已创建",
  "updated": "已更新",
  "deleted": "已删除 {{n}} 条",
  "deletedSome": "已删除 {{n}} 条，另有 {{missing}} 条已不存在",
  "prevPage": "上一页",
  "nextPage": "下一页",
  "pageInfo": "第 {{page}} / {{pages}} 页，共 {{total}} 条",
  "emptyTitle": "没有匹配的记录",
  "emptyDescription": "换个搜索词，或者新建一条。"
}
```

新建 `frontend/src/i18n/locales/en-US/demo.json`：

```json
{
  "colId": "ID",
  "colName": "Name",
  "colPrice": "Price",
  "colQuantity": "Quantity",
  "colCreatedAt": "Created",
  "colActions": "Actions",
  "searchLabel": "Search",
  "searchPlaceholder": "Search by name",
  "searchHint": "Search matches the name column only. LIKE is case-insensitive for ASCII while column sorting is case-sensitive — that is SQLite's definition, not a defect.",
  "selectAll": "Select this page",
  "selectRow": "Select {{name}}",
  "create": "New",
  "edit": "Edit",
  "delete": "Delete",
  "deleteSelected": "Delete selected",
  "confirmTitle": "Confirm deletion",
  "confirmDescription": "About to delete {{n}} record(s). This cannot be undone.",
  "confirmOk": "Delete",
  "cancel": "Cancel",
  "save": "Save",
  "saving": "Saving…",
  "createTitle": "New item",
  "editTitle": "Edit item",
  "formHint": "An empty name is rejected by the backend (required-field rules live in one place); timestamps are set by the database.",
  "numberInvalid": "Price must be a number and quantity must be an integer.",
  "created": "Created",
  "updated": "Updated",
  "deleted": "Deleted {{n}} row(s)",
  "deletedSome": "Deleted {{n}} row(s); {{missing}} were already gone",
  "prevPage": "Previous",
  "nextPage": "Next",
  "pageInfo": "Page {{page}} / {{pages}}, {{total}} rows",
  "emptyTitle": "No matching records",
  "emptyDescription": "Try another search term, or create one."
}
```

**插值变量一律不用 `count` 这个名字**（用 `{{n}}`/`{{total}}`）：i18next 见到 `count` 会去找 `deleted_one`/`deleted_other` 这种带复数后缀的键，而我们的资源树是扁平的一张表，缺后缀就原样显示键名。这是 `keySeparator: false` 那套扁平约定的连带后果，不是 i18next 的坑。

`frontend/src/i18n/index.ts` 三处（Task 26 的 Step 5b 刚把这条门加上，所以现在正好被它抓一次）：

```ts
import zhDemo from "./locales/zh-CN/demo.json";
import enDemo from "./locales/en-US/demo.json";
```

```ts
    "zh-CN": { nav: zhNav, common: zhCommon, errors: zhErrors, settings: zhSettings, demo: zhDemo },
    "en-US": { nav: enNav, common: enCommon, errors: enErrors, settings: enSettings, demo: enDemo },
```

```ts
  ns: ["common", "nav", "errors", "settings", "demo"],
```

- [ ] **Step 7: 写 ItemDialog**

新建 `frontend/src/features/database/ItemDialog.tsx`：

```tsx
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import type { DemoItem } from "@/lib/api";

export type ItemValues = { name: string; price: number; quantity: number };

export function ItemDialog({
  open,
  item,
  busy,
  serverError,
  onClose,
  onSubmit,
}: {
  open: boolean;
  item: DemoItem | null;
  busy: boolean;
  serverError: string | null;
  onClose: () => void;
  onSubmit: (values: ItemValues) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [price, setPrice] = useState("");
  const [quantity, setQuantity] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);

  // 每次打开重新播种：编辑必须从库里那一行起步（item 由父组件 Get 来），
  // 新建则是三个空值。localError 也跟着清掉，否则上一次失败的提示会挂在下次打开的弹窗上。
  useEffect(() => {
    if (!open) return;
    setName(item?.name ?? "");
    setPrice(item ? String(item.price) : "");
    setQuantity(item ? String(item.quantity) : "");
    setLocalError(null);
  }, [open, item]);

  async function submit() {
    const parsedPrice = Number(price);
    const parsedQuantity = Number(quantity);
    // 这里只挡 JS 自己的陷阱：input[type=number] 的 value 永远是字符串，
    // 而 trim 之后 Number("") 还等于 0——不挡就会把"空"存成 0 并返回成功。
    // "名称必填"不在这里挡：后端 repo 已经挡了（Task 26 定的分工——非空归后端，数字区间归前端）。
    if (
      price.trim() === "" ||
      quantity.trim() === "" ||
      !Number.isFinite(parsedPrice) ||
      !Number.isInteger(parsedQuantity)
    ) {
      setLocalError(t("demo:numberInvalid"));
      return;
    }
    setLocalError(null);
    await onSubmit({ name: name.trim(), price: parsedPrice, quantity: parsedQuantity });
  }

  const error = localError ?? serverError;

  return (
    <Dialog
      open={open}
      onOpenChange={(next: boolean) => {
        if (!next) onClose();
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t(item ? "demo:editTitle" : "demo:createTitle")}</DialogTitle>
          <DialogDescription>{t("demo:formHint")}</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-4">
          <Field>
            <FieldLabel htmlFor="item-name">{t("demo:colName")}</FieldLabel>
            <Input id="item-name" value={name} onChange={(event) => setName(event.target.value)} />
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field>
              <FieldLabel htmlFor="item-price">{t("demo:colPrice")}</FieldLabel>
              <Input
                id="item-price"
                type="number"
                step="0.01"
                value={price}
                onChange={(event) => setPrice(event.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="item-quantity">{t("demo:colQuantity")}</FieldLabel>
              <Input
                id="item-quantity"
                type="number"
                step="1"
                value={quantity}
                onChange={(event) => setQuantity(event.target.value)}
              />
            </Field>
          </div>
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("demo:cancel")}
          </Button>
          <Button disabled={busy} onClick={() => void submit()}>
            {t(busy ? "demo:saving" : "demo:save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
```

- [ ] **Step 8: 写 DatabasePage**

整体替换 `frontend/src/features/database/DatabasePage.tsx`：

```tsx
import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { SORT_KEYS, dataColumns, nextSort, type ColumnId } from "@/features/database/columns";
import { ItemDialog, type ItemValues } from "@/features/database/ItemDialog";
import {
  batchDeleteDemo,
  createDemo,
  getDemo,
  listDemo,
  updateDemo,
  type DemoItem,
} from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { formatCount, formatDateTime, formatMoney } from "@/lib/format";

// 每页 20：与 repo_demo.go 的默认 size 相同（Size<=0 或 >200 都被它改成 20）。
const PAGE_SIZE = 20;

// bindgen 给 DemoItem 的 createdAt/updatedAt 就是这个串（models.ts 里构造函数写的默认值），
// Go 侧解成 time.Time 零值；新建时它随后被 xorm 的 created/updated 标签覆盖（session_insert.go:157）。
const ZERO_TIME = "0001-01-01T00:00:00.000Z";

type Query = { page: number; sort: ColumnId; desc: boolean; search: string };

export function DatabasePage() {
  const { t } = useTranslation();
  const [query, setQuery] = useState<Query>({ page: 1, sort: "id", desc: false, search: "" });
  const [searchDraft, setSearchDraft] = useState("");
  const [rows, setRows] = useState<{ items: DemoItem[]; total: number } | null>(null);
  const [failed, setFailed] = useState(false);
  const [selected, setSelected] = useState<number[]>([]);
  const [editing, setEditing] = useState<{ open: boolean; item: DemoItem | null }>({
    open: false,
    item: null,
  });
  const [confirmIds, setConfirmIds] = useState<number[] | null>(null);
  const [pending, setPending] = useState(false);
  const [dialogError, setDialogError] = useState<string | null>(null);

  const load = useCallback(async (q: Query) => {
    try {
      setRows(
        await listDemo({
          page: q.page,
          size: PAGE_SIZE,
          // 这一行就是这张表存在的理由：发出去的是库列名，不是属性名。
          sort: SORT_KEYS[q.sort],
          desc: q.desc,
          search: q.search,
        }),
      );
      setFailed(false);
    } catch (err) {
      setFailed(true);
      setRows(null);
      toast.error(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    // query 一变就重读：翻页、排序、搜索、以及每次写操作后的刷新都走这一条。
    // 顺带清空勾选——勾的是"这一页这几行"，翻页后它们不再是同一批。
    // 因为一页最多 PAGE_SIZE 条，SQLite 那条 32766 绑定参数上限结构性够不着，
    // 所以这里不写"勾选超 500 就提示"那种守卫（写了也不可能被触发）。
    setSelected([]);
    void load(query);
  }, [query, load]);

  const pages = rows ? Math.max(1, Math.ceil(rows.total / PAGE_SIZE)) : 1;

  function applySearch(event: React.FormEvent) {
    event.preventDefault();
    setQuery({ ...query, page: 1, search: searchDraft.trim() });
  }

  function sortBy(clicked: ColumnId) {
    // 换排序就是换一批数据，回到第 1 页；留在第 5 页只会看见一个空页。
    setQuery({ ...query, page: 1, ...nextSort(query, clicked) });
  }

  function toggleRow(id: number) {
    setSelected((current) =>
      current.includes(id) ? current.filter((value) => value !== id) : [...current, id],
    );
  }

  function toggleAll() {
    const ids = (rows?.items ?? []).map((item) => item.id);
    const allChecked = ids.length > 0 && ids.every((id) => selected.includes(id));
    setSelected(allChecked ? [] : ids);
  }

  async function openEdit(id: number) {
    setDialogError(null);
    try {
      // 编辑弹窗从库里那一行起步，而不是从页面上持有的旧对象：
      // DemoRepo.Update 是 AllCols 全行覆盖，只传改动过的字段会把其余列清零（repo_demo.go 注释里的实测）。
      setEditing({ open: true, item: await getDemo(id) });
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function submitItem(values: ItemValues) {
    setPending(true);
    setDialogError(null);
    try {
      if (editing.item) {
        // 整行提交：updatedAt 由 xorm 的 updated 标签覆盖（session_update.go:302），
        // createdAt 却会被原样写回（AllCols 让 session_update.go:275 那个跳过分支失效），
        // 所以必须把库里那行带回来、只覆盖三个可编辑字段。
        await updateDemo({ ...editing.item, ...values });
        toast.success(t("demo:updated"));
        setQuery({ ...query }); // 新对象 → 触发重读，留在本页
      } else {
        await createDemo({
          id: 0,
          createdAt: ZERO_TIME,
          updatedAt: ZERO_TIME,
          ...values,
        });
        toast.success(t("demo:created"));
        // 回第 1 页重新读：Create 不回传 id（§0.3），没有别的办法看到刚建的那条。
        setQuery({ ...query, page: 1 });
      }
      setEditing({ open: false, item: null });
    } catch (err) {
      setDialogError(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  async function confirmDelete() {
    if (!confirmIds) return;
    setPending(true);
    try {
      const deleted = await batchDeleteDemo(confirmIds);
      const missing = confirmIds.length - deleted;
      toast.success(
        missing > 0
          ? t("demo:deletedSome", { n: deleted, missing })
          : t("demo:deleted", { n: deleted }),
      );
      setConfirmIds(null);
      setQuery({ ...query });
    } catch (err) {
      setConfirmIds(null);
      toast.error(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  if (failed) {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="alert" className="text-sm text-destructive">
          {t("common:loadFailed")}
        </p>
        <Button variant="outline" size="sm" onClick={() => void load(query)}>
          {t("common:retry")}
        </Button>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end gap-3">
        <form className="flex items-end gap-2" onSubmit={applySearch}>
          <Field>
            <FieldLabel htmlFor="demo-search">{t("demo:searchLabel")}</FieldLabel>
            <Input
              id="demo-search"
              value={searchDraft}
              placeholder={t("demo:searchPlaceholder")}
              onChange={(event) => setSearchDraft(event.target.value)}
            />
          </Field>
          <Button type="submit" variant="outline" size="sm">
            {t("demo:searchLabel")}
          </Button>
        </form>
        <div className="ml-auto flex gap-2">
          <Button
            size="sm"
            variant="destructive"
            disabled={selected.length === 0}
            onClick={() => setConfirmIds(selected)}
          >
            {t("demo:deleteSelected")}
          </Button>
          <Button
            size="sm"
            onClick={() => setEditing({ open: true, item: null })}
          >
            {t("demo:create")}
          </Button>
        </div>
      </div>

      <p className="text-xs text-muted-foreground">{t("demo:searchHint")}</p>

      {rows === null ? (
        <div className="flex flex-col gap-2">
          {Array.from({ length: 5 }, (_, index) => (
            <Skeleton key={index} className="h-10 w-full" />
          ))}
        </div>
      ) : rows.items.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t("demo:emptyTitle")}</EmptyTitle>
            <EmptyDescription>{t("demo:emptyDescription")}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-8">
                <input
                  type="checkbox"
                  className="size-4"
                  aria-label={t("demo:selectAll")}
                  checked={rows.items.every((item) => selected.includes(item.id))}
                  onChange={toggleAll}
                />
              </TableHead>
              {dataColumns.map((column) => (
                <TableHead key={column.id} aria-sort={ariaSort(column.id, query)}>
                  <Button
                    variant="ghost"
                    size="xs"
                    onClick={() => sortBy(column.id)}
                  >
                    {t(column.labelKey)}
                  </Button>
                </TableHead>
              ))}
              <TableHead>{t("demo:colActions")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.items.map((item) => (
              <TableRow key={item.id} aria-label={item.name}>
                <TableCell>
                  <input
                    type="checkbox"
                    className="size-4"
                    aria-label={t("demo:selectRow", { name: item.name })}
                    checked={selected.includes(item.id)}
                    onChange={() => toggleRow(item.id)}
                  />
                </TableCell>
                <TableCell className="tabular-nums">{formatCount(item.id)}</TableCell>
                <TableCell>{item.name}</TableCell>
                <TableCell className="text-right tabular-nums">{formatMoney(item.price)}</TableCell>
                <TableCell className="text-right tabular-nums">{formatCount(item.quantity)}</TableCell>
                <TableCell className="whitespace-nowrap">{formatDateTime(item.createdAt)}</TableCell>
                <TableCell>
                  <div className="flex gap-1">
                    <Button variant="outline" size="xs" onClick={() => void openEdit(item.id)}>
                      {t("demo:edit")}
                    </Button>
                    <Button
                      variant="ghost"
                      size="xs"
                      onClick={() => setConfirmIds([item.id])}
                    >
                      {t("demo:delete")}
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <div className="flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={query.page <= 1}
          onClick={() => setQuery({ ...query, page: query.page - 1 })}
        >
          {t("demo:prevPage")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={query.page >= pages}
          onClick={() => setQuery({ ...query, page: query.page + 1 })}
        >
          {t("demo:nextPage")}
        </Button>
        <span className="text-sm text-muted-foreground tabular-nums">
          {t("demo:pageInfo", { page: query.page, pages, total: rows?.total ?? 0 })}
        </span>
      </div>

      <ItemDialog
        open={editing.open}
        item={editing.item}
        busy={pending}
        serverError={dialogError}
        onClose={() => {
          setEditing({ open: false, item: null });
          setDialogError(null);
        }}
        onSubmit={submitItem}
      />

      {/* 删除确认共用一个对话框：单条删除和批量删除要的是同一次"你确定吗"。 */}
      <Dialog
        open={confirmIds !== null}
        onOpenChange={(next: boolean) => {
          if (!next) setConfirmIds(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("demo:confirmTitle")}</DialogTitle>
            <DialogDescription>
              {t("demo:confirmDescription", { n: confirmIds?.length ?? 0 })}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmIds(null)}>
              {t("demo:cancel")}
            </Button>
            <Button variant="destructive" disabled={pending} onClick={() => void confirmDelete()}>
              {t("demo:confirmOk")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function ariaSort(column: ColumnId, query: Query): "ascending" | "descending" | "none" {
  if (query.sort !== column) return "none";
  return query.desc ? "descending" : "ascending";
}
```

`selected.length === 0` 时"删除所选"是 disabled 的（Step 5 最后那条用例断的就是这个），所以不写"没勾选就弹提示"那种分支。

- [ ] **Step 9: 五道门 + Go 门**

```bash
go test ./internal/...
npm run typecheck && npm run lint && npm run test && npm run build
```
Expected: Go 侧 `TestFrontendSortKeysMatchSortableWhitelist` 通过；前端 **`43 passed`** = 上一任务的 31 + `columns.test.ts` 3 + `database.test.tsx` 9。`locales.test.ts` 那条注册门从红转绿（`demo` 已进 `ns`）。

- [ ] **Step 10: 变异检查（证明 Step 1 那条门是真的门）**

```bash
sed -i 's/createdAt: "created_at"/createdAt: "createdAt"/' src/features/database/columns.ts
go test ./internal/store/ -run TestFrontendSortKeysMatchSortableWhitelist; echo "go-exit=$?"
sed -i 's/createdAt: "createdAt"/createdAt: "created_at"/' src/features/database/columns.ts
go test ./internal/store/ -run TestFrontendSortKeysMatchSortableWhitelist
```
Expected: 第一次退出非零，报 `前端 SORT_KEYS 缺库里的可排序列：created_at` 与 `前端有 4 个排序键 [...]，库里白名单有 5 个`（`"createdAt"` 带大写，`[a-z_]+` 根本不匹配它，所以是"少一个"而不是"多一个"）；改回后绿。

为什么这条值得一次变异：把映射表写成 `{...SORT_KEYS}` 之外的任何东西（比如直接在页面里 `sort: column.id`）都能过 typecheck、过全部前端测试，只有真点一下列头才知道它挂了——而 Go 侧这条门在 `go test` 阶段就挡住了。

- [ ] **Step 11: 提交**

```bash
git add frontend/src internal/store/sort_keys_parity_test.go
git commit -m "feat(data): 数据页手写表格（服务端分页/排序/搜索 + CRUD + 批量删除）"
```

---

### Task 28: 聊天页——流式 + 工具芯片 + 取消 + 会话管理

**Files:**
- Test: `frontend/src/test/reducer.test.ts`（Step 1 先写）
- Create: `frontend/src/features/chat/reducer.ts`
- Create: `frontend/src/lib/events.ts`
- Modify: `frontend/src/lib/api.ts`（聊天七个方法 + `onlyRows` 泛型化）
- Create: `frontend/src/i18n/locales/zh-CN/chat.json`、`frontend/src/i18n/locales/en-US/chat.json`
- Modify: `frontend/src/i18n/index.ts`（挂 `chat` 命名空间，三处）
- Test: `frontend/src/test/chat.test.tsx`（Step 8 先写）
- Create: `frontend/src/features/chat/SessionList.tsx`、`frontend/src/features/chat/MessageList.tsx`
- Modify: `frontend/src/features/chat/ChatPage.tsx`（整体替换 Task 23 的占位页）

spec 的聊天验收（流式、工具调用、取消、会话管理）全在这一页。分工先说清：**事件只由这一页订阅**，`events.ts` 是 `Events.On` 的唯一出口（§1.2 与 `api.ts` 同一条规则），测试 mock 它就等于拿到了整页的事件入口。

已定死的前提（都在正文任务里实现并测过，这里只是接上）：

- `Send` 起一轮**立刻返回**，token/工具/错误/结束全走注册事件（Task 20 的 `chat_service.go` 注释 + Task 19 的 `Start`）。校验失败（空文本 / 没配置 / 无凭据 / 已在跑）是**当场抛**的同步错误，走 `errorMessage(err)`；运行期失败走 `ai:error` 事件，两条通道的形状不同（下条）。
- 事件 payload 的键是 `internal/ai/events.go` 的 **JSON tag**：`{callId,name,status,detail}`、`{code,msg}` 全小写驼峰——和 §0.8 H 那条"抛错走 `cause.Code`（大写，Go 字段名）"**是两套形状**，别混。
- `failed` 芯片由 **Runner 补发**（Task 19 的 `fail()`：先 `ai:tool`(failed) 再 `ai:error`），前端只管渲染，不做"从错误反推状态"那种事。
- `ai:error` 意味着这轮结束——drive 的两条失败路径都只发 error 不发 done（Task 19 源码）；成功路径是 token… → `ai:done`。
- 取消的落库口径：半截文本不落库（`RunParams.Finish` 只在完整回复后调用），所以 error 时**清空流草稿**不是丢数据。
- 生成常量实测：`ai:token` → `AiToken`、`ai:tool` → `AiTool`、`ai:error` → `AiError`、`ai:done` → `AiDone`（§0.8 E）；`ai:done` 注册的是 `application.Void`，回调里没有数据可读。

- [ ] **Step 1: 写失败的 reducer 测试**

新建 `frontend/src/test/reducer.test.ts`：

```ts
import { describe, expect, it } from "vitest";

import { initialStream, streamReducer } from "@/features/chat/reducer";
import type { StreamState, ToolChip } from "@/features/chat/reducer";

const RUNNING: StreamState = { running: true, text: "", tools: [] };

function chip(overrides: Partial<ToolChip> = {}): ToolChip {
  return { callId: "c1", name: "query_items", status: "calling", detail: "", ...overrides };
}

describe("streamReducer", () => {
  it("start 清掉上一轮的一切残留", () => {
    const dirty: StreamState = { running: false, text: "旧草稿", tools: [chip()] };
    expect(streamReducer(dirty, { type: "start" })).toEqual({
      running: true,
      text: "",
      tools: [],
    });
  });

  it("token 只在 running 时追加；一轮结束后迟到的 token 被丢弃", () => {
    let s = streamReducer(RUNNING, { type: "token", delta: "库存" });
    s = streamReducer(s, { type: "token", delta: " 42 件" });
    expect(s.text).toBe("库存 42 件");
    s = streamReducer(s, { type: "done" });
    s = streamReducer(s, { type: "token", delta: "迟到的" });
    expect(s.text).toBe("库存 42 件");
  });

  it("空 delta 原样返回同一个对象（不制造空气泡，也不惊动 React）", () => {
    expect(streamReducer(RUNNING, { type: "token", delta: "" })).toBe(RUNNING);
  });

  it("同 callId 的 calling→called 原地覆盖，只留一个芯片", () => {
    let s = streamReducer(RUNNING, { type: "tool", chip: chip() });
    s = streamReducer(s, { type: "tool", chip: chip({ status: "called" }) });
    expect(s.tools).toHaveLength(1);
    expect(s.tools[0].status).toBe("called");
  });

  it("不同 callId 按到达顺序追加", () => {
    let s = streamReducer(RUNNING, { type: "tool", chip: chip({ callId: "a" }) });
    s = streamReducer(s, { type: "tool", chip: chip({ callId: "b" }) });
    expect(s.tools.map((c) => c.callId)).toEqual(["a", "b"]);
  });

  it("error 结束一轮：清空半截草稿、保留工具过程", () => {
    let s = streamReducer(RUNNING, { type: "token", delta: "半截" });
    s = streamReducer(s, { type: "tool", chip: chip() });
    s = streamReducer(s, { type: "error" });
    expect(s).toEqual({ running: false, text: "", tools: [chip()] });
  });

  it("done 结束一轮但保留文本——等历史刷新来替换", () => {
    let s = streamReducer(RUNNING, { type: "token", delta: "完整回答" });
    s = streamReducer(s, { type: "done" });
    expect(s.running).toBe(false);
    expect(s.text).toBe("完整回答");
  });

  it("reset 回到初始状态", () => {
    const dirty: StreamState = { running: false, text: "x", tools: [chip()] };
    expect(streamReducer(dirty, { type: "reset" })).toBe(initialStream);
  });
});
```

Run: `npm run test -- src/test/reducer.test.ts`
Expected: 失败在 `Cannot find module '@/features/chat/reducer'`。

- [ ] **Step 2: 写 reducer**

新建 `frontend/src/features/chat/reducer.ts`：

```ts
// 一轮流式的纯状态机。不 import 任何绑定/运行时：事件在 ChatPage 转换成型后 dispatch 进来。
// 形状全部可脱机测（src/test/reducer.test.ts），这是 §1.2 把它单列成文件的原因。

export type ToolStatus = "calling" | "called" | "failed";

export type ToolChip = {
  callId: string;
  name: string;
  status: ToolStatus;
  detail: string;
};

export type StreamState = {
  running: boolean;
  text: string;
  tools: ToolChip[];
};

export type StreamAction =
  | { type: "start" }
  | { type: "token"; delta: string }
  | { type: "tool"; chip: ToolChip }
  | { type: "error" }
  | { type: "done" }
  | { type: "reset" };

export const initialStream: StreamState = { running: false, text: "", tools: [] };

export function streamReducer(state: StreamState, action: StreamAction): StreamState {
  switch (action.type) {
    case "start":
      return { running: true, text: "", tools: [] };
    case "token":
      if (!state.running || action.delta === "") return state;
      return { ...state, text: state.text + action.delta };
    case "tool": {
      if (!state.running) return state;
      // 同 callId 覆盖：calling 与 called 是两条事件（§0.8 D 形状表的事件 1/2），芯片只有一个。
      // failed 只会由 Runner 补发（Task 19 的 fail()），前端不自己造。
      const idx = state.tools.findIndex((chip) => chip.callId === action.chip.callId);
      if (idx === -1) return { ...state, tools: [...state.tools, action.chip] };
      const tools = state.tools.slice();
      tools[idx] = action.chip;
      return { ...state, tools };
    }
    case "error":
      // 一轮中止：半截文本不落库（Finish 只在完整回复时调用），这里也不留草稿；
      // 工具过程保留，看得出停在哪一步。错误本体走页面自己的 state——
      // 事件 payload 是小写 {code,msg}，跟抛错的 {Code,Msg} 不是一套形状（§0.8 H）。
      return { running: false, text: "", tools: state.tools };
    case "done":
      // text/tools 先留着，等 ChatPage 刷完历史再 reset 换下去，避免中间闪出空屏。
      return { ...state, running: false };
    case "reset":
      return initialStream;
  }
}
```

Run: `npm run test -- src/test/reducer.test.ts`
Expected: 8 passed。

- [ ] **Step 3: 建 events.ts（事件的唯一出口）**

新建 `frontend/src/lib/events.ts`：

```ts
// 事件层的唯一出口，规则与 api.ts 一致：feature 代码不直连 bindings/ 和 @wailsio/runtime。
// 本文件没有单测，而且这是定案不是偷懒：它是 §1.2 约定的 mock 缝，jsdom 里没有 wails 运行时，
// `Events.On` 在那里是死代码；真实链路归 Task 29 的端到端验收跑一次。
import { Events } from "@wailsio/runtime";

import { AiDone, AiError, AiToken, AiTool } from "../../bindings/events";
import type { ErrorEvent, ToolEvent } from "../../bindings/wails-ts-ai/internal/ai/models";

export type AiHandlers = {
  onToken: (delta: string) => void;
  onTool: (event: ToolEvent) => void;
  onError: (event: ErrorEvent) => void;
  onDone: () => void;
};

// 返回一个"退掉全部订阅"的函数：Events.On 每个返回自己的 off（runtime src/events.ts:150），
// 这里合成一个，卸载时调一次就完。订阅是同步写入监听表的——先订阅再 sendChat，
// 就不存在"第一枚 token 丢了"的窗口。
export function subscribeAi(handlers: AiHandlers): () => void {
  const offs = [
    // 类型来自生成的事件增强（eventdata.d.ts）：ai:token 的 data 是 string、
    // ai:tool 的是 ToolEvent——不用手写 any，也不用写字面量事件名。
    Events.On(AiToken, (event) => handlers.onToken(event.data)),
    Events.On(AiTool, (event) => handlers.onTool(event.data)),
    Events.On(AiError, (event) => handlers.onError(event.data)),
    // ai:done 注册的是 application.Void：没有 payload，也就不读 event.data。
    Events.On(AiDone, () => handlers.onDone()),
  ];
  return () => {
    for (const off of offs) off();
  };
}
```

- [ ] **Step 4: 补 api.ts 的聊天那一组**

`frontend/src/lib/api.ts` 追加。先把 Task 27 的 `onlyItems` 泛型化（聊天是第二、第三个使用者，现在才值得抽）：把

```ts
function onlyItems(items: (DemoItem | null)[]): DemoItem[] {
  return items.filter((item): item is DemoItem => item !== null);
}
```

替换成

```ts
// bindgen 把 Go 的 []*T 逐元素映射成 (T | null)[]（§0.3）。Go 侧从不往切片里塞 nil，
// 但 strict 模式下不收窄就 `.map` 不了——每个取列表的函数都先过这一道。
function onlyRows<T>(rows: (T | null)[]): T[] {
  return rows.filter((row): row is T => row !== null);
}
```

并把 `listDemo` 里的 `onlyItems(result.items)` 改成 `onlyRows(result.items)`（其余不动）。然后追加：

```ts
import type { ChatMessage, ChatSession } from "../../bindings/wails-ts-ai/internal/store/model";

export type { ChatMessage, ChatSession };

export async function listSessions(): Promise<ChatSession[]> {
  return onlyRows(await ChatService.ListSessions());
}

// 标题由前端按当前语言给（Task 20 的 chat_service.go 注释定了这条口径：
// Go 不硬编码任何语言的默认标题），调用方传 t("chat:newSession")。
export async function createSession(title: string): Promise<ChatSession> {
  const session = await ChatService.CreateSession(title);
  if (!session) throw new Error("ChatService.CreateSession returned null");
  return session;
}

export async function deleteSession(id: number): Promise<void> {
  await ChatService.DeleteSession(id);
}

export async function listMessages(sessionId: number): Promise<ChatMessage[]> {
  return onlyRows(await ChatService.Messages(sessionId));
}

// Send 起一轮立刻返回；token/工具/错误/结束都走事件（Task 28 的 events.ts）。
// 校验类失败（空文本、没配置、无凭据、已在跑）是当场抛的——那条走 errorMessage，
// 运行期失败走 ai:error 事件，两个通道形状不同（§0.8 H vs 事件的 JSON tag）。
export async function sendChat(sessionId: number, text: string): Promise<void> {
  await ChatService.Send(sessionId, text);
}

export async function stopChat(): Promise<boolean> {
  return ChatService.Stop();
}

export async function chatBusy(): Promise<boolean> {
  return ChatService.Busy();
}
```

`ChatService` 的 import 在 Task 26 就有了，不重复加。

**`RenameSession` 不包装**：服务层有这个方法、这页没有改名入口——和 `DemoService.Delete` 同一条纪律（§1.2：导出没人用的函数要当场可见）。谁加改名 UI，谁先加这层包装。

- [ ] **Step 5: 写 chat 资源树（两份语言）**

新建 `frontend/src/i18n/locales/zh-CN/chat.json`：

```json
{
  "sessionsTitle": "会话",
  "newSession": "新会话",
  "deleteSession": "删除会话 {{title}}",
  "deleteConfirmTitle": "删除会话？",
  "deleteConfirmHint": "会话里的消息会一起删掉，AI 的上下文也随之清空。",
  "cancel": "取消",
  "confirmDelete": "删除",
  "deleted": "已删除会话",
  "noSession": "还没有会话，点上方新会话开始。",
  "historyEmptyTitle": "还没有消息",
  "historyEmptyHint": "从下方输入框开始这轮对话。",
  "inputPlaceholder": "问点什么…（Enter 发送，Shift+Enter 换行）",
  "send": "发送",
  "stop": "停止",
  "runningHint": "回答进行中，先等它结束",
  "toolCalling": "正在调用 {{name}}",
  "toolCalled": "已调用 {{name}}",
  "toolFailed": "调用失败 {{name}}"
}
```

新建 `frontend/src/i18n/locales/en-US/chat.json`：

```json
{
  "sessionsTitle": "Sessions",
  "newSession": "New session",
  "deleteSession": "Delete session {{title}}",
  "deleteConfirmTitle": "Delete this session?",
  "deleteConfirmHint": "All messages in it are deleted, along with the AI context.",
  "cancel": "Cancel",
  "confirmDelete": "Delete",
  "deleted": "Session deleted",
  "noSession": "No sessions yet — start one above.",
  "historyEmptyTitle": "No messages yet",
  "historyEmptyHint": "Type below to start the conversation.",
  "inputPlaceholder": "Ask something… (Enter sends, Shift+Enter adds a newline)",
  "send": "Send",
  "stop": "Stop",
  "runningHint": "Answer in progress — wait for it to finish",
  "toolCalling": "Calling {{name}}",
  "toolCalled": "Called {{name}}",
  "toolFailed": "Call failed: {{name}}"
}
```

插值变量还是那条纪律（Task 27 定的）：**不用 `count` 做变量名**。这里用的是 `{{title}}`/`{{name}}`，都安全。

- [ ] **Step 6: 把 `chat` 挂进 i18n 实例**

`frontend/src/i18n/index.ts` 三处（Task 26 Step 5b 的注册门会盯着这三处——漏一处，那条用例立刻红）：

```ts
import zhChat from "./locales/zh-CN/chat.json";
import enChat from "./locales/en-US/chat.json";
```

```ts
    "zh-CN": { nav: zhNav, common: zhCommon, errors: zhErrors, settings: zhSettings, demo: zhDemo, chat: zhChat },
    "en-US": { nav: enNav, common: enCommon, errors: enErrors, settings: enSettings, demo: enDemo, chat: enChat },
```

```ts
  ns: ["common", "nav", "errors", "settings", "demo", "chat"],
```

- [ ] **Step 7: 写失败的页面测试**

新建 `frontend/src/test/chat.test.tsx`：

```tsx
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { ChatPage } from "@/features/chat/ChatPage";
import type { AiHandlers } from "@/lib/events";

// mock 的两个缝就是 §1.2 定的那两个出口：api.ts 与 events.ts。
const api = vi.hoisted(() => ({
  listSessions: vi.fn(),
  createSession: vi.fn(),
  deleteSession: vi.fn(),
  listMessages: vi.fn(),
  sendChat: vi.fn(),
  stopChat: vi.fn(),
  chatBusy: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

// events.ts 的真身在 jsdom 里是死代码（没有 wails 运行时），mock 掉换到整页的事件入口。
const events = vi.hoisted(() => ({ subscribeAi: vi.fn() }));
vi.mock("@/lib/events", () => events);

const S1 = {
  id: 1,
  title: "会话一",
  model: "gpt-test",
  createdAt: "2026-11-05T02:08:39+08:00",
  updatedAt: "2026-11-05T02:08:39+08:00",
};
const S2 = { ...S1, id: 2, title: "会话二" };
const S3 = { ...S1, id: 3, title: "会话三" };
const M1 = {
  id: 11,
  sessionId: 1,
  role: "user",
  content: "查库存",
  toolName: "",
  createdAt: "2026-11-05T02:08:39+08:00",
};
const M2 = { ...M1, id: 12, role: "assistant", content: "库存 42 件" };

let captured: AiHandlers;
let off: () => void;

beforeEach(() => {
  vi.clearAllMocks();
  off = vi.fn();
  events.subscribeAi.mockImplementation((handlers: AiHandlers) => {
    captured = handlers;
    return off;
  });
  api.listSessions.mockResolvedValue([S1, S2]);
  api.listMessages.mockResolvedValue([M1, M2]);
  api.chatBusy.mockResolvedValue(false);
  api.sendChat.mockResolvedValue(undefined);
  api.stopChat.mockResolvedValue(true);
  api.createSession.mockResolvedValue(S3);
  api.deleteSession.mockResolvedValue(undefined);
});

async function ready() {
  render(<ChatPage />);
  // 侧栏出现第二条会话 = bootstrap（列会话 + 读第一个的消息 + 查 busy）都落地了。
  await screen.findByText("会话二");
}

function box() {
  return screen.getByPlaceholderText(/问点什么/);
}

async function startTurn(user: ReturnType<typeof userEvent.setup>) {
  await user.type(box(), "帮我查库存");
  await user.click(screen.getByRole("button", { name: "发送" }));
  await waitFor(() => expect(api.sendChat).toHaveBeenCalled());
}

describe("ChatPage", () => {
  it("进入页面：侧栏列出会话、主屏是第一个会话的消息；离开时退订事件", async () => {
    const view = render(<ChatPage />);
    await screen.findByText("会话二");
    expect(screen.getByText("会话一")).toHaveAttribute("aria-current", "true");
    expect(screen.getByText("查库存")).toBeInTheDocument();
    expect(api.listMessages).toHaveBeenCalledWith(1);
    expect(events.subscribeAi).toHaveBeenCalledTimes(1);
    view.unmount();
    expect(off).toHaveBeenCalledTimes(1);
  });

  it("点发送：sendChat 收到 (当前会话 id, 文本)，输入框清空并立刻重读历史", async () => {
    const user = userEvent.setup();
    await ready();
    await user.type(box(), "帮我查库存");
    await user.click(screen.getByRole("button", { name: "发送" }));
    await waitFor(() => expect(api.sendChat).toHaveBeenCalledWith(1, "帮我查库存"));
    expect(box()).toHaveValue("");
    // 用户消息在 Send 里先落库再起 Runner：回复还没回来，历史也必须重读一次才能看见它。
    await waitFor(() => expect(api.listMessages).toHaveBeenCalledTimes(2));
  });

  it("Enter 直接发送，Shift+Enter 不发送", async () => {
    const user = userEvent.setup();
    await ready();
    await user.type(box(), "第一行{Shift>}{/Enter}第二行");
    expect(api.sendChat).not.toHaveBeenCalled();
    expect(box()).toHaveValue("第一行\n第二行");
    await user.type(box(), "{Enter}");
    await waitFor(() => expect(api.sendChat).toHaveBeenCalledWith(1, "第一行\n第二行"));
  });

  it("流式文本攒进气泡，done 之后被落库的完整回答替换", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await act(async () => {
      captured.onToken("流式");
      captured.onToken("回答中");
    });
    expect(screen.getByText("流式回答中")).toBeInTheDocument();
    api.listMessages.mockResolvedValueOnce([M1, { ...M2, content: "落库的完整回答" }]);
    await act(async () => {
      captured.onDone();
    });
    expect(await screen.findByText("落库的完整回答")).toBeInTheDocument();
    expect(screen.queryByText("流式回答中")).toBeNull();
  });

  it("同 callId 从 calling 到 called：只有一个芯片，文案跟着变", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await act(async () => {
      captured.onTool({ callId: "c1", name: "query_items", status: "calling", detail: "" });
    });
    expect(await screen.findByText("正在调用 query_items")).toBeInTheDocument();
    await act(async () => {
      captured.onTool({ callId: "c1", name: "query_items", status: "called", detail: "" });
    });
    expect(screen.getByText("已调用 query_items")).toBeInTheDocument();
    expect(screen.queryAllByText(/query_items/)).toHaveLength(1);
  });

  it("工具失败：芯片转 failed、横幅取登记码的文案、一轮结束", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await act(async () => {
      captured.onTool({ callId: "c1", name: "query_items", status: "calling", detail: "" });
      // 真链路里这条 failed 芯片是 Runner 补发的（Task 19 的 fail），事件测试按到达顺序模拟。
      captured.onTool({ callId: "c1", name: "query_items", status: "failed", detail: "" });
      captured.onError({ code: "ai.tool_failed", msg: "sqlite: no such table" });
    });
    expect(await screen.findByRole("alert")).toHaveTextContent("工具调用失败");
    expect(screen.getByText("调用失败 query_items")).toBeInTheDocument();
    // 轮次结束：停止按钮消失，发送按钮回来（errors.json 有这条码，才轮得到中文文案）。
    expect(screen.queryByRole("button", { name: "停止" })).toBeNull();
    expect(screen.getByRole("button", { name: "发送" })).toBeInTheDocument();
  });

  it("取消：运行中出现停止按钮，点了调 Stop，取消事件按码出文案", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await user.click(screen.getByRole("button", { name: "停止" }));
    await waitFor(() => expect(api.stopChat).toHaveBeenCalled());
    await act(async () => {
      captured.onError({ code: "ai.run_cancelled", msg: "generation cancelled" });
    });
    expect(await screen.findByRole("alert")).toHaveTextContent("已取消本次生成");
  });

  it("新建会话切过去；删除要先弹对话框，确认后删掉并重读", async () => {
    const user = userEvent.setup();
    await ready();
    await user.click(screen.getByRole("button", { name: "新会话" }));
    await waitFor(() => expect(api.createSession).toHaveBeenCalledWith("新会话"));
    expect(await screen.findByText("会话三")).toBeInTheDocument();
    expect(api.listMessages).toHaveBeenLastCalledWith(3);

    await user.click(screen.getByRole("button", { name: "删除会话 会话一" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("删除会话？")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "删除" }));
    await waitFor(() => expect(api.deleteSession).toHaveBeenCalledWith(1));
    expect(screen.queryByText("会话一")).toBeNull();
  });
});
```

Run: `npm run test -- src/test/chat.test.tsx`
Expected: 8 条全红——`ChatPage` 还是 Task 23 的占位页，没有订阅、没有会话列表，第一条断言（`findByText("会话二")`）就超时。红在这一步是预期的：下面三个 Step 补组件。

- [ ] **Step 8: 写 SessionList**

新建 `frontend/src/features/chat/SessionList.tsx`：

```tsx
import { Plus, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import type { ChatSession } from "@/lib/api";
import { cn } from "@/lib/utils";

export function SessionList({
  sessions,
  activeId,
  locked,
  onSelect,
  onCreate,
  onRequestDelete,
}: {
  sessions: ChatSession[];
  activeId: number | null;
  // locked = 这页正有一轮在跑：切换或删除会话会把事件引到错的会话上，先锁住（ChatPage 的 select 里还有一道守卫）。
  locked: boolean;
  onSelect: (id: number) => void;
  onCreate: () => void;
  onRequestDelete: (id: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <aside className="flex min-h-0 flex-col gap-2 border-r pr-2">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-medium text-muted-foreground">{t("chat:sessionsTitle")}</h2>
        <Button size="xs" variant="ghost" onClick={onCreate}>
          <Plus />
          {t("chat:newSession")}
        </Button>
      </div>
      {sessions.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("chat:noSession")}</p>
      ) : (
        <ul className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto">
          {sessions.map((session) => (
            <li
              key={session.id}
              className={cn(
                "flex items-center gap-1 rounded-md px-2 py-1",
                session.id === activeId && "bg-accent",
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
      )}
    </aside>
  );
}
```

- [ ] **Step 9: 写 MessageList**

新建 `frontend/src/features/chat/MessageList.tsx`：

```tsx
import { useTranslation } from "react-i18next";

import { Badge } from "@/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import type { ChatMessage } from "@/lib/api";
import type { StreamState, ToolStatus } from "@/features/chat/reducer";

// E9 的三态文案。key 用 Record<ToolStatus, …> 钉住：加第四个状态而忘了加文案，tsc 当场报。
const STATUS_KEY: Record<ToolStatus, string> = {
  calling: "chat:toolCalling",
  called: "chat:toolCalled",
  failed: "chat:toolFailed",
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
    <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto py-2">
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
                  ? "ml-auto max-w-[80%] whitespace-pre-wrap rounded-lg bg-primary px-3 py-2 text-sm text-primary-foreground"
                  : "mr-auto max-w-[80%] whitespace-pre-wrap rounded-lg bg-muted px-3 py-2 text-sm"
              }
            >
              {message.content}
            </div>
          ))}
          {showBubble ? (
            <div className="mr-auto flex max-w-[80%] flex-col gap-1">
              {stream.tools.map((chip) => (
                <Badge key={chip.callId} variant={chip.status === "failed" ? "destructive" : "secondary"}>
                  {t(STATUS_KEY[chip.status], { name: chip.name })}
                </Badge>
              ))}
              {stream.text !== "" ? (
                <p className="whitespace-pre-wrap rounded-lg bg-muted px-3 py-2 text-sm">{stream.text}</p>
              ) : null}
            </div>
          ) : null}
        </>
      )}
    </div>
  );
}
```

只渲染 user/assistant 两类行：service 层只落这两类（Task 20 的 `Send`/`Finish`），出现别的 role 就等于"有人扩了落库方案没定显示口径"，跳过比乱渲染好。正文不显示时间戳——模板里气泡流不需要，加了反而挤爆窄栏。

- [ ] **Step 10: 写 ChatPage（替换占位页）**

整体替换 `frontend/src/features/chat/ChatPage.tsx`：

```tsx
import { Send, Square } from "lucide-react";
import { useCallback, useEffect, useReducer, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { MessageList } from "@/features/chat/MessageList";
import { SessionList } from "@/features/chat/SessionList";
import { initialStream, streamReducer } from "@/features/chat/reducer";
import type { ToolChip, ToolStatus } from "@/features/chat/reducer";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import {
  chatBusy,
  createSession,
  deleteSession,
  listMessages,
  listSessions,
  sendChat,
  stopChat,
} from "@/lib/api";
import type { ChatMessage, ChatSession } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { subscribeAi } from "@/lib/events";

export function ChatPage() {
  const { t, i18n } = useTranslation();
  const [sessions, setSessions] = useState<ChatSession[]>([]);
  const [activeId, setActiveId] = useState<number | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [stream, dispatch] = useReducer(streamReducer, initialStream);
  const [turnError, setTurnError] = useState<{ code: string; msg: string } | null>(null);
  const [draft, setDraft] = useState("");
  const [confirmId, setConfirmId] = useState<number | null>(null);

  const activeIdRef = useRef<number | null>(null);
  activeIdRef.current = activeId;

  const refreshMessages = useCallback(async (id: number | null) => {
    if (id === null) {
      setMessages([]);
      return;
    }
    try {
      setMessages(await listMessages(id));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    const unsubscribe = subscribeAi({
      onToken: (delta) => dispatch({ type: "token", delta }),
      onTool: (event) =>
        dispatch({
          type: "tool",
          // status 的值域就是那三个常量：Go 侧由 Task 18 的断言测试钉住，
          // 发送点只有 Task 19 的 Runner。JS 不再枚举一遍，收窄交给类型。
          chip: {
            callId: event.callId,
            name: event.name,
            status: event.status as ToolStatus,
            detail: event.detail,
          } satisfies ToolChip,
        }),
      onError: (event) => {
        dispatch({ type: "error" });
        // event 本身就是 {code,msg}（JSON tag 生成的小写字段），直接进 state。
        setTurnError(event);
        // 用户消息在 Send 里已落库：失败也要重读，否则界面上这一条没了。
        void refreshMessages(activeIdRef.current);
      },
      onDone: () => {
        // 先重读历史，再把这轮的气泡换下去——顺序反了会闪一下空屏。
        void refreshMessages(activeIdRef.current).then(() => dispatch({ type: "reset" }));
      },
    });

    void (async () => {
      try {
        const list = await listSessions();
        setSessions(list);
        const first = list.length > 0 ? list[0].id : null;
        setActiveId(first);
        await refreshMessages(first);
        if (await chatBusy()) {
          // 进页面时已有一轮在跑（订阅跟着页面，早前的 token 错过就错过了）：
          // 这里只点亮停止按钮并锁住操作，done/error 落地时重读历史把正文补全。
          dispatch({ type: "start" });
        }
      } catch (err) {
        toast.error(errorMessage(err));
      }
    })();

    return unsubscribe;
  }, [refreshMessages]);

  async function send() {
    const text = draft.trim();
    if (text === "" || activeId === null || stream.running) return;
    setTurnError(null);
    dispatch({ type: "start" });
    try {
      await sendChat(activeId, text);
      setDraft("");
      await refreshMessages(activeId);
    } catch (err) {
      // Send 的同步失败（空文本/没配置/无凭据/已在跑）：当场抛，走通用错误通道。
      dispatch({ type: "error" });
      toast.error(errorMessage(err));
    }
  }

  function stop() {
    // 在跑的轮次被取消会发 ai:error(ai.run_cancelled)，收尾由 onError 一条路负责；
    // 没在跑时 Stop 返回 false 也不报错，点了无害。
    void stopChat().catch((err: unknown) => toast.error(errorMessage(err)));
  }

  async function addSession() {
    try {
      const session = await createSession(t("chat:newSession"));
      setSessions((prev) => [...prev, session]);
      setActiveId(session.id);
      dispatch({ type: "reset" });
      setTurnError(null);
      await refreshMessages(session.id);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  function select(id: number) {
    // 跑着的时候切会话 = 把事件引到别的会话上。禁用是 SessionList 做的，
    // 这条守卫防的是键盘或程序化调用绕过它。
    if (stream.running) return;
    setActiveId(id);
    dispatch({ type: "reset" });
    setTurnError(null);
    void refreshMessages(id);
  }

  async function confirmDeleteSession() {
    const id = confirmId;
    if (id === null) return;
    try {
      await deleteSession(id);
      const rest = sessions.filter((session) => session.id !== id);
      setSessions(rest);
      const next = activeId === id ? (rest.length > 0 ? rest[0].id : null) : activeId;
      setActiveId(next);
      setConfirmId(null);
      await refreshMessages(next);
      toast.success(t("chat:deleted"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  // 事件里的错误按码取文案（和 §0.3 对抛错的约定一致），未登记的码显示后端 Msg，不显示裸键。
  const errorText = turnError
    ? i18n.exists(`errors:${turnError.code}`)
      ? t(`errors:${turnError.code}`)
      : turnError.msg
    : null;

  return (
    <div className="grid h-full min-h-0 grid-cols-[16rem_1fr] gap-4">
      <SessionList
        sessions={sessions}
        activeId={activeId}
        locked={stream.running}
        onSelect={select}
        onCreate={() => void addSession()}
        onRequestDelete={(id) => setConfirmId(id)}
      />
      <div className="flex min-h-0 flex-col gap-3">
        {errorText !== null ? (
          <Alert variant="destructive">
            <AlertDescription>{errorText}</AlertDescription>
          </Alert>
        ) : null}
        <MessageList messages={messages} stream={stream} />
        <div className="flex items-end gap-2">
          <Textarea
            value={draft}
            rows={2}
            className="flex-1"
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
          {stream.running ? (
            <Button variant="outline" onClick={stop}>
              <Square />
              {t("chat:stop")}
            </Button>
          ) : (
            <Button disabled={activeId === null || draft.trim() === ""} onClick={() => void send()}>
              <Send />
              {t("chat:send")}
            </Button>
          )}
        </div>
      </div>

      <Dialog
        open={confirmId !== null}
        onOpenChange={(next: boolean) => {
          if (!next) setConfirmId(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("chat:deleteConfirmTitle")}</DialogTitle>
            <DialogDescription>{t("chat:deleteConfirmHint")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmId(null)}>
              {t("chat:cancel")}
            </Button>
            <Button variant="destructive" onClick={() => void confirmDeleteSession()}>
              {t("chat:confirmDelete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
```

Run: `npm run test -- src/test/chat.test.tsx`
Expected: 8 passed。

- [ ] **Step 11: 五道门 + Go 门**

```bash
go test ./internal/...
npm run typecheck && npm run lint && npm run test && npm run build
```

Expected: 前端 **`59 passed`** = 上一任务的 43 + `reducer.test.ts` 8 + `chat.test.tsx` 8。`locales.test.ts` 的注册门从红转绿（`chat` 已进 `ns`）；跨语言 parity 用例自动覆盖新的 `chat.json`（zh/en 键集必须一致）。

- [ ] **Step 12: 变异检查（证明芯片的"同 id 覆盖"是真的门）**

```bash
sed -i 's/state.tools.findIndex((chip) => chip.callId === action.chip.callId)/state.tools.findIndex(() => false)/' src/features/chat/reducer.ts
npm run test -- src/test/reducer.test.ts
# 预期：同 callId 那条失败——芯片从 1 个变 2 个（toHaveLength(1) 收到 2）
sed -i 's/state.tools.findIndex(() => false)/state.tools.findIndex((chip) => chip.callId === action.chip.callId)/' src/features/chat/reducer.ts
npm run test -- src/test/reducer.test.ts
# 预期：8 passed
```

这条为什么值一次变异："每次工具事件都追一条芯片"写出来 typecheck 过、页面照样能跑，只有 calling→called 两次之后才会看见两个芯片并排——而断言 `queryAllByText(/query_items/)).toHaveLength(1)` 的只有测试，人肉点一遍很容易漏。

- [ ] **Step 13: 提交**

```bash
git add frontend/src
git commit -m "feat(chat): 聊天页流式对话（工具芯片三态 + 取消 + 会话管理）"
```

---


### Task 29: 端到端验收（本地 mock 端点）+ README + 改名清单

**Files:**
- Create: `scripts/mock-openai-server.mjs`
- Modify: `README.md`（整体重写——计划一那版描述的是"Go 底座完成、前端还是模板演示"的状态）
- Modify: `docs/superpowers/specs/2026-11-03-wails3-react-shadcn-template-design.md`（把 §0.9 的 E1–E17 落回正文，Step 8）
- 不新增测试文件。本任务跑的是**已经写好的** 59 个前端用例 + Go 全量，加一份手工验收清单——spec §8 明确"不做桌面 E2E，改为 README 手工验收清单"，这里就是那份清单落地成可勾的地方。

**这个任务为什么值得单独占一屏**：前面 15 个任务的门都是"编译器 + 单测"，它们能证明形状对，证明不了**真链路**——bindgen 生成的事件常量在前端真的收得到吗，`ai:tool` 的 `calling`/`called` 在界面上真的分两帧吗，取消之后历史里到底有没有半截。这三件事只有把窗口开起来才知道。而"把窗口开起来"以前要真实密钥才能做，模板的复用人没有密钥就没法验收——§0.8 D 末条实测本地 mock 端点能整条跑通，所以把那个探针改成本仓库的 `scripts/mock-openai-server.mjs`，验收从此不依赖任何凭据（勘误 E10）。

- [ ] **Step 1: 写 mock OpenAI 端点**

新建 `scripts/mock-openai-server.mjs`：

```js
// 本地 OpenAI 兼容端点：让"流式 / 工具调用 / 取消"三条链路在没有真实凭据的机器上也能验收（勘误 E10）。
// 用法：node scripts/mock-openai-server.mjs [port]                     默认 8791
//      MOCK_CHUNK_DELAY_MS=400 node scripts/mock-openai-server.mjs     每帧之间睡 400ms，给"点停止"留手速
import http from "node:http";

const port = Number(process.argv[2] || 8791);
const chunkDelayMs = Number(process.env.MOCK_CHUNK_DELAY_MS || 0);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// 调哪个工具由"最后一句用户话"决定，规则写死——验收清单才能写成"输入 X 就看到 Y"。
// name 取整句（query_items 是子串匹配），所以示例里让用户只打商品名，不打整句话。
function pickTool(text) {
  if (/时间|几点/.test(text)) return { name: "current_time", args: "{}" };
  if (/库存|商品|价格|查询/.test(text)) {
    return { name: "query_items", args: JSON.stringify({ name: text.trim(), limit: 5 }) };
  }
  return null;
}

function lastUserText(messages) {
  for (let i = messages.length - 1; i >= 0; i--) {
    if (messages[i].role === "user") return String(messages[i].content ?? "");
  }
  return "";
}

// 第二轮（history 里出现 role=tool）把工具结果原样回显：界面上看得见"真的查到了库里的行"，
// 而不是背好的一句话。mock 不加工它，截断只为别刷屏。
function toolEcho(messages) {
  for (let i = messages.length - 1; i >= 0; i--) {
    if (messages[i].role === "tool") {
      const raw = String(messages[i].content ?? "");
      return `工具返回：${raw.slice(0, 240)}。以上是 mock 端点把上一轮工具结果逐帧发回的原文。`;
    }
  }
  return "（mock 没找到工具结果）";
}

const plainAnswer =
  "这是一段来自本地 mock 的回答。端点没有真的推理，只把固定的话切成小块逐帧发回——" +
  "它的用处是让流式渲染、工具芯片和取消在没有任何凭据的机器上都能验收。";

function sse(res, payload) {
  res.write(`data: ${JSON.stringify(payload)}\n\n`);
}

const server = http.createServer(async (req, res) => {
  if (!req.url.endsWith("/chat/completions")) {
    res.writeHead(404, { "content-type": "application/json" }).end("{}");
    return;
  }
  let body = "";
  req.on("data", (c) => (body += c));
  await new Promise((resolve) => req.on("end", resolve));

  const req0 = JSON.parse(body || "{}");
  const msgs = req0.messages || [];
  const sawTool = msgs.some((m) => m.role === "tool");
  const tool = sawTool ? null : pickTool(lastUserText(msgs));
  const model = req0.model || "mock";
  // 这行日志就是"跑了两轮"的证据：验收时肉眼看到 round=1 → round=2。
  console.log(`[mock] stream=${!!req0.stream} round=${sawTool ? 2 : 1} tool=${tool ? tool.name : "-"} msgs=${msgs.length}`);

  // 非流式分支：应用走不到它（Runner 用 EnableStreaming）。留着只为 Step 2 的 curl 一眼看清工具调用的形状。
  if (!req0.stream) {
    const message = tool
      ? {
          role: "assistant",
          content: "",
          tool_calls: [{ id: "call-1", type: "function", function: { name: tool.name, arguments: tool.args } }],
        }
      : { role: "assistant", content: sawTool ? toolEcho(msgs) : plainAnswer };
    res
      .writeHead(200, { "content-type": "application/json" })
      .end(
        JSON.stringify({
          id: "cmpl-mock",
          object: "chat.completion",
          model,
          choices: [{ index: 0, message, finish_reason: tool ? "tool_calls" : "stop" }],
        })
      );
    return;
  }

  res.writeHead(200, {
    "content-type": "text/event-stream",
    "cache-control": "no-cache",
    connection: "keep-alive",
  });
  const head = { id: "chatcmpl-mock", object: "chat.completion.chunk", model, created: 1 };
  if (tool) {
    // 真实模型把 tool_calls 拆成多帧发：先 name，再 arguments（§0.8 D 实测）。
    sse(res, {
      ...head,
      choices: [
        {
          index: 0,
          delta: { tool_calls: [{ index: 0, id: "call-1", type: "function", function: { name: tool.name, arguments: "" } }] },
          finish_reason: null,
        },
      ],
    });
    sse(res, {
      ...head,
      choices: [
        { index: 0, delta: { tool_calls: [{ index: 0, function: { arguments: tool.args } }] }, finish_reason: null },
      ],
    });
    sse(res, { ...head, choices: [{ index: 0, delta: {}, finish_reason: "tool_calls" }] });
  } else {
    const text = sawTool ? toolEcho(msgs) : plainAnswer;
    for (const piece of text.match(/.{1,6}/gu) || []) {
      sse(res, { ...head, choices: [{ index: 0, delta: { content: piece }, finish_reason: null }] });
      if (chunkDelayMs) await sleep(chunkDelayMs);
    }
    sse(res, { ...head, choices: [{ index: 0, delta: {}, finish_reason: "stop" }] });
  }
  res.write("data: [DONE]\n\n");
  res.end();
});

server.listen(port, "127.0.0.1", () => console.log(`mock openai on http://127.0.0.1:${port}/v1`));
```

三处刻意的设计，值得说明白，因为下一个人会想"改成随机的更像真模型"：

1. **工具名和参数必须用我们自己注册的那两个**（`query_items` 的入参是 `name`/`limit`，不是探针里的 `search`——探针当年测的是它自己的假工具，`§0.8 D` 那行 `search=""` 别照抄）。参数对不上，工具会拿到空 name、查不到东西，你以为是链路坏了，其实是 mock 在骗你。
2. **`pickTool` 用关键词决定**，而不是"总是先调工具"。这样"无工具的纯流式回答"（取消演示要它）和"带工具的回答"（芯片演示要它）能各用一句话触发，验收清单不用改代码就能覆盖两条路径。
3. **第二轮回显工具结果原文**。它证明的是"Go 侧真的执行了工具、真的读了 SQLite、结果真的回到了模型"——回显固定句证明不了这三件事，只证明 mock 在说话。

- [ ] **Step 2: 不开应用，先用 curl 验 mock 自己的契约**

终端 A：

```bash
node scripts/mock-openai-server.mjs
```
Expected: 一行 `mock openai on http://127.0.0.1:8791/v1`。

终端 B 跑三条，每条都对得上"它应该是什么形状"：

```bash
# 1) 该出工具调用
curl -s http://127.0.0.1:8791/v1/chat/completions -H 'content-type: application/json' \
  -d '{"model":"mock","messages":[{"role":"user","content":"苹果"}]}'
# 2) 第二轮该回显工具结果
curl -s http://127.0.0.1:8791/v1/chat/completions -H 'content-type: application/json' \
  -d '{"model":"mock","messages":[{"role":"user","content":"苹果"},{"role":"tool","tool_call_id":"call-1","content":"{\"matched\":1,\"items\":[{\"name\":\"苹果\"}]}"}]}'
# 3) 流式：帧序列与结尾哨兵
curl -sN http://127.0.0.1:8791/v1/chat/completions -H 'content-type: application/json' \
  -d '{"model":"mock","stream":true,"messages":[{"role":"user","content":"现在几点"}]}'
```

Expected:

1. `finish_reason":"tool_calls"`，且 `tool_calls[0].function` 是 `{"name":"query_items","arguments":"{\"name\":\"苹果\",\"limit\":5}"}`——注意 `arguments` 是**字符串**，不是对象（OpenAI 协议如此，工具内部再 `json.Unmarshal`）。
2. `message.content` 里出现 `工具返回：{"matched":1,"items":[{"name":"苹果"}]}`，`finish_reason":"stop"`。
3. 一串 `data: {...}` 行：前两行 `delta.tool_calls`（第一行带 `name":"current_time"`，第二行带 `arguments":"{}"`），第三行 `finish_reason":"tool_calls"`，最后一行 `data: [DONE]`。

第 3 条为什么值得单列：`[DONE]` 和 `finish_reason` 是 eino 那边判定"流结束"的两个依据，缺一个前端就会一直停在 `running`，界面上"停止"按钮不消失、输入框永久禁用。链路出问题时先看 mock 的 stdout 有没有 `round=2`，再对比这里——能一次分清"mock 没发对"和"应用没接住"。

- [ ] **Step 3: 开窗口，把三条链路走一遍（这是计划 21–28 攒下来的唯一一次真跑）**

终端 A 保持 Step 1 的 mock（先不带延迟）。终端 B：

```bash
task dev        # 等价于 wails3 task dev
```

窗口起来后按顺序做，每步都对上"预期看到什么"：

| # | 操作 | 预期 |
| --- | --- | --- |
| 1 | 设置页：接口地址 `http://127.0.0.1:8791/v1`、模型名 `mock`、温度 `1`、上下文 `20` → 保存 | toast「已保存」。刷新页面回来看还是这几个值（说明真进了 SQLite） |
| 2 | 同页"凭据"卡片：临时凭据填 `mock-key` → 点「写入内存」 | 状态从「未配置」变「已配置」。**输入框不会回显 `mock-key`**，页面上任何地方都不出现它（§0.7 只进不出） |
| 3 | 数据页：新增一行，名称 `苹果`，价格 `3.5`，数量 `42` | 表格第一页出现该行（若当前页有数据，先搜索 `苹果`） |
| 4 | 聊天页：新会话，发送 `苹果` | 先出现芯片「正在调用 query_items」→ 变「已调用 query_items」→ 气泡逐字出词，内容含 `工具返回：{"matched":1,...苹果...}`。mock 的 stdout 依次打 `round=1 tool=query_items` 和 `round=2 tool=-` |
| 5 | 同一会话接着发 `现在几点` | 芯片是 `current_time`，回答里带上一轮的工具结果（因为上下文带着它）——**这一条同时验 `RecentMessages` 真的把历史喂给了模型** |
| 6 | 发一句不含关键词的话，例如 `随便说说` | 纯流式，没有芯片 |
| 7 | 关掉 mock（Ctrl-C），再发一句 `随便说说` | 红色 Alert「模型调用失败」，界面回到可输入状态，不卡死。（Go 侧原始文本 `dial tcp ...` 目前**不**显示——见 README 已知限制） |
| 8 | 重启 mock（不带环境变量），发 `随便说说`；再重启成 `MOCK_CHUNK_DELAY_MS=400 node scripts/mock-openai-server.mjs`，发 `随便说说`，出词途中点「停止」 | 第 7 步恢复（证明是端点问题不是应用坏了）；慢速那条出词明显一顿一顿，点停止后 Alert「已取消本次生成」，且**刷新后这段半截回答不在历史里**（勘误 E13 的口径，现场看一次才记得住） |

第 4 步是整个计划二唯一一次"从前端一个 click 到 Go 里一次 SQL 再回到前端一个字符"的闭环。它红了，先按 Step 2 的三条 curl 定位是哪一半的问题。

- [ ] **Step 4: 手工验收清单（对应 spec §11 六条，按 §0.9 修订后的口径）**

逐条勾；任何一条做不到就是还没完成，不要往下写 README。

- [ ] A1 窗口起来，侧栏四项都能切换，切到数据页后按 F5（或 Ctrl-R）仍停在 `#/database`，不是回首页（HashRouter 的兑现，spec §11-1）。
- [ ] A2 主题三态：浅色 → 深色 → 跟随系统，每次**立即**变色；选深色后**关掉窗口重开**仍是深色（`localStorage['ui-theme']`，spec §11-2）。
- [ ] A3 语言：头部切 English → 导航、四个页面、错误文案全变英文，没有裸键（`settings:save` 这种串出现在界面上就是漏挂 namespace，Task 26 的门抓它）；重启后仍是英文（写进了库，不是只存内存）。
- [ ] A4 制造一个错误看它是否本地化：设置页点「清空覆盖」（它立刻提交，toast「已清空内存覆盖」），确认 shell 里没有 `WAILS_AI_API_KEY`（`echo "${WAILS_AI_API_KEY:-}"` 为空，否则只会回落到环境变量，拿不到缺凭据那条），切到聊天页发送 → **toast** 是「没有可用的凭据，请在设置页填写或先设环境变量」，不是英文 `Msg`。为什么是 toast 而不是 Alert：缺凭据是 `Send` 的**前置同步校验**，根本没进入运行，走的是 promise rejection 那条通道（spec §7 的分层）。（spec §11-5 前半）
- [ ] A5 数据页完整一轮：新增 → 行内编辑改名 → 排序点「价格」列头（服务端排序，mock 无关）→ 搜索片段 → 勾两行跨页翻一次（勾选应被清空）→ 批量删除 → 确认框点确认 → 计数变化。**关掉窗口重开，剩下的数据还在**（spec §11-4，这条验的是纯 Go SQLite 驱动真通）。
- [ ] A6 Step 3 的 1–6 全部成立（spec §11-3 修订版：逐字流式 + 芯片三态 + 取消；"已出词入库"按 E13 改成"半截**不**入库"）。
- [ ] A7 概览页四个数字对得上：会话数 = 聊天页左侧条数，消息数 = 各会话消息气泡数之和（不含工具行，E14），商品计数与总价 = 数据页所有行 `quantity` / `price×quantity` 之和；切英文后数字按 `en-US` 分组（`1,234` vs `1234`）。
- [ ] A8 无凭据、无 mock 也能安全启动：`unset WAILS_AI_API_KEY`，把设置里的接口地址改成 `http://127.0.0.1:1/v1` 保存，发送 → 报「模型调用失败」而不是崩溃或空白。
- [ ] A9 Step 5 的两条启动失败注入都能拿到日志文件与非零退出（spec §11-5 后半，修订为 E5 的口径）。
- [ ] A10 Step 6 的干净克隆能从零跑到窗口起来，全程只照 README，不问我。
- [ ] A11 Step 9 的门全绿：`go test`、`npm run typecheck`、`npm run lint`、`npm run test`（59 passed）、`npm run build`、安全 grep 无输出（spec §11-6）。
- [ ] A12 改名演练：复制一份到临时目录，按 README 的改名清单逐项做完，`git grep -n "wails-ts-ai"` 只剩 `docs/` 里的历史文字与数据目录常量以外的残留——**这条是模板真正的验收物**（spec §10）。

- [ ] **Step 5: 启动失败注入（§0.8 F 的两条，逐条重跑，别只信计划一写的）**

前提：应用没在跑（`app.db` 被占用时注入一不会失败）。全部在临时目录里做，不碰真的 `%AppData%`：

```bash
export XDG_DATA_HOME="$(mktemp -d)"
go build . -o ./probe-app.exe

# 注入一：把 WAL side 文件占成目录 → store 打不开
mkdir -p "$XDG_DATA_HOME/wails-ts-ai/app.db-wal"
./probe-app.exe; echo "exit=$?"
cat "$XDG_DATA_HOME/wails-ts-ai/startup-error.log"; rm -rf "$XDG_DATA_HOME/wails-ts-ai"
```

Expected: stderr 一行 `database init failed (db.init_failed): unable to open database file (526)`、`exit=1`，`startup-error.log` 同一句话（这是 Task 13 新增的那条通道）。

```bash
# 注入二：数据目录本身是普通文件 → config 建目录失败
mkdir -p "$XDG_DATA_HOME/wails-ts-ai" && touch "$XDG_DATA_HOME/wails-ts-ai/x" && rm -rf "$XDG_DATA_HOME/wails-ts-ai" && touch "$XDG_DATA_HOME/wails-ts-ai"
./probe-app.exe; echo "exit=$?"
cat "$XDG_DATA_HOME/wails-ts-ai/startup-error.log" 2>/dev/null || echo "（拿不到文件：目录都没建出来，原因只可能在 stderr）"
```

Expected: `config: mkdir ...: The system cannot find the path specified.` + `exit=1`。**这条注定没有 startup-error.log**——`AppID` 目录都建不出来，没地方写文件；验收时如果因为"没有日志文件"判它失败就反了。

```bash
# 反例：把 app.db 本身建成目录——实测照常启动，别拿它当演示
export XDG_DATA_HOME="$(mktemp -d)"; mkdir -p "$XDG_DATA_HOME/wails-ts-ai/app.db"
./probe-app.exe & pid=$!; sleep 3
if kill -0 "$pid" 2>/dev/null; then echo "alive：预期就是这样（不报 db.init_failed，注入失败演示不能用这个）"; kill "$pid"; else echo "exited：与实测不符，回来查"; fi
```

Expected: `alive`。这条不是"验收项"，是给下一个想省事的人划的坑：§0.8 F 实测它**不失败**（为什么也不重要，别在这儿编解释），所以拿它演示"建库失败"只会得到一个照常开起来的窗口和一段说不通的时间。想做失败演示就用上面两条注入。

```bash
rm -f probe-app.exe
```

- [ ] **Step 6: 干净克隆验收（README 的读者视角）**

```bash
CLONE="$TEMP/wails-clone" && rm -rf "$CLONE"
git clone "E:/ai_workspace/wails-ts-ai" "$CLONE" >/dev/null
cd "$CLONE/frontend" && npm install && cd ..
wails3 generate bindings -ts -d frontend/bindings
cd frontend && npm run typecheck && npm run lint && npm run test && npm run build && cd ..
go test ./internal/... . && go build .
```

Expected: 绑定那次打 `4 Services, 23 Methods, 11 Models, 4 Events`（Task 23 删掉 GreetService 之后的数，Task 24–28 没再动服务层）；`npm run test` 打 `59 passed`；`go build .` 退出 0（**不是 `go build ./...`**，那个必红，README 里解释）。

两个前提要说清，否则这一步会在别的机器上白跑：`npm install` 和第一次 `wails3 task dev`（内部跑 `go mod tidy`）都要联网；本机 `~/.npmrc` 若有 `legacy-peer-deps=true`，它会在本机吞掉 peer 冲突——**在这台机器上得出的"没有 peer 冲突"不算数**（§0.8 C 末条）。

- [ ] **Step 7: 整体重写 `README.md`**

计划一的 README 描述的是"Go 底座 + 模板演示页"的中间状态，现在前端落地了，整篇替换。内容以下面这份为准（外层用四个反引号包，只是为了让里面那些 ```bash``` 块原样活着；写文件时把首尾那两行四反引号去掉，从 `# wails-ts-ai` 开始、到最后一行"改设计前请先读那两张表"结束）：

````markdown
# wails-ts-ai

Wails3 + React + TypeScript + shadcn/ui 的**桌面应用模板**：四个页面、主题三态、中英双语、SQLite(xorm + 纯 Go 驱动) 与 AI 模块（Eino ADK：流式 + 工具调用 + 取消）。设计文档 `docs/superpowers/specs/`，实施记录 `docs/superpowers/plans/`。

它的验收物不是"能跑"，是**你克隆下来改个名字就能当自己项目用**，以及**照着现有的某一屏能加出自己的第一屏**。所以下面第一节的改名清单才是正文。

## 一、改名清单（把模板变成你的项目）

`wails-ts-ai` 这个名字散在 9 处。逐处改完，跑一遍自检命令，就干净了。

| # | 位置 | 现在 | 说明 |
| --- | --- | --- | --- |
| 1 | `go.mod:1` | `module wails-ts-ai` | 一切的源头 |
| 2 | 13 个 `.go` 文件里的 `wails-ts-ai/internal/...` | — | 别手改，用第 7 步的 `sed` 一次过 |
| 3 | `internal/config/config.go:13` | `AppID = "wails-ts-ai"` | **决定数据目录名**（`xdg.DataHome/<AppID>/app.db`）。改了以后旧库不会被自动搬走 |
| 4 | `main.go:52` `Name` / `:53` `Description` / `:80` `Title` | — | `Title` 是**窗口标题栏唯一来源**（见"已知限制"） |
| 5 | `Taskfile.yml:4` | `APP_NAME: "wails-ts-ai"` | 决定 `bin/` 里产物名 |
| 6 | `build/config.yml` 的 `info:` 段 | `productName`/`productIdentifier`/`companyName`… | 改完必须跑 `wails3 task common:update:build-assets`（它会覆盖 `build/` 下的图标与清单，官方注释就这么写的） |
| 7 | `frontend/index.html:8` 的 `<title>`、`frontend/package.json:2` 的 `name` | — | `index.html` 那个标题在桌面窗口里看不见，但 fresh clone 的人会用浏览器调试 |
| 8 | 重新生成绑定 | — | `wails3 generate bindings -ts -d frontend/bindings`：**绑定目录名跟着 module path 走**，改名后旧目录 `frontend/bindings/wails-ts-ai/` 不会自动消失，先删再生成 |
| 9 | 前端两处 import | `frontend/src/lib/api.ts`、`frontend/src/lib/events.ts` | 唯一两个允许直连 `bindings/` 的文件（见"加一屏"），所以只有两处要改 |

自检（跑完应只剩 `docs/` 里的历史文字）：

```bash
git grep -n "wails-ts-ai" -- ':!docs'
```

批量改名（先 `git checkout -b` 再动，出问题好回；`my-app` 换成你的名字）：

```bash
git grep -l "wails-ts-ai" -- ':!docs' | xargs sed -i 's|wails-ts-ai|my-app|g'
```

一条就够，因为它覆盖的正是全仓库出现的形态：`go.mod` 的 module、13 个文件的 import 路径、`AppID`、`main.go` 三处、`Taskfile.yml` 的 `APP_NAME`、`.gitignore` 里那行产物名。`docs/` 排除在外——两份 plan 和 spec 是历史证据，里面写着旧名字是对的。**唯一 sed 抓不到的是 `frontend/package.json:2`**，那里的 `name` 至今还是官方模板留下的 `react-ts-latest`（不含 `wails-ts-ai` 字样），手改成你的项目名。剩下的只有第 6/8/9 步（跑 update:build-assets、删旧绑定目录重生成、改两处 import），那些是命令不是文本。

## 二、跑起来

前置：**Go 1.26+**（`modernc.org/sqlite@v1.61.1` 与 `wails/v3@v3.1.0` 的 go.mod 都要 1.26，本机靠 `GOTOOLCHAIN=auto` 自动取；离线且代理不可达的机器在这一步就失败，降低 directive 没用）、Node ≥ 20（跑 `npm run test` 建议 ≥ 24.15，见"已知限制"）、wails3 CLI v3.1.0。Task 可选：不装 GNU Task 就用 `wails3 task <name>`。

```bash
cd frontend && npm install && cd ..
wails3 generate bindings -ts -d frontend/bindings   # 必须先生成：src/lib/api.ts 直接 import 它
task dev                                            # 等价 wails3 task dev；第一次会跑 go mod tidy，要联网
```

配置载体是 `build/config.yml`（v3.1.0 没有 `wails.json`）。产物在 `bin/`，**不在 `build/`**。

单独构建前端：`cd frontend && npm run build`（= `typecheck` + `vite build`）。

npm 脚本：`dev` / `typecheck` / `lint` / `test` / `build` / `preview`。`lint` 与 `typecheck` 是分开的两道门——`build` 里那条 `tsc` 曾经既做类型检查又报未用变量，而生成物 `src/components/ui/scroll-area.tsx:3` 天生带未用 import，两者混在一个门里会让 fresh clone 第一天就红。

## 三、架构：一次 click 怎么走完

```
前端 feature  ──只经 src/lib/api.ts──▶  TS 绑定（生成物）  ──IPC──▶  Go service  ──▶  repo  ──▶  xorm/SQLite
     ▲                                                                        │
     └──只经 src/lib/events.ts──◀  ai:token / ai:tool / ai:error / ai:done  ◀─┘ Eino ADK Runner 的事件转译
```

- `frontend/bindings/` 是生成物且被 gitignore。
- `src/lib/api.ts` 与 `src/lib/events.ts` 是**仅有的两个允许 import 绑定层**的文件，也是测试里**仅有的两个 mock 点**。feature 代码直连 `bindings/` 的话，四个页面各自都会长出"怎么调 Wails"的知识，而它只该有一处。
- Go 侧的 `internal/ai` 不 import `internal/service`（方向只有 service → ai），`main.go` 是唯一的组合根。
- 错误：Go 只产**码**（`apperr` 的 8 个码），前端 `t('errors:<code>')` 取译文，未命中码回退显示英文 `Msg`——所以新增错误永远不会被静默吞掉。

## 四、加你自己的第一屏

照抄"数据演示"这一屏的路径，它是最完整的一屏（有表、有分页、有增删改）：

| 步 | 动哪 | 数据演示对应 |
| --- | --- | --- |
| 1 | `internal/store/model/` 一个结构体 + `store.go` 的 `Sync2` | `model/demo.go` |
| 2 | `internal/store/` 一个 repo（不往外泄 `*xorm.Engine`） | `repo_demo.go` |
| 3 | `internal/service/` 一个服务 + `main.go` 注册它 | `demo_service.go` |
| 4 | `wails3 generate bindings -ts -d frontend/bindings`，然后在 `src/lib/api.ts` 加几个包装函数 | `listDemo/createDemo/...` |
| 5 | `src/features/<你的一屏>/`：页面 + `columns.ts`（可脱机测的纯逻辑）+ `*Dialog.tsx` + 一棵 `locales/{zh-CN,en-US}/<你>.json` + 在 `src/i18n/index.ts` 的 `ns` 里登记 | `features/database/*` + `demo.json` |
| 6 | `src/routes/index.tsx` 加一条 + `locales/*/nav.json` 加两个语言的标签 | `/database` |

三处会替你兜底，忘记哪一步当场就红：`src/test/locales.test.ts`（资源树里出现未登记的 namespace → 红；两棵语言树键集合不等 → 红）、`internal/store/*_parity_test.go`（前端排序键/设置键与 Go 白名单对不上 → 红）、`npm run typecheck`（绑定没重生成 → 红）。**忘第 6 步不会红**，只会新页面点不进去——这是唯一要靠自己看一眼导航的缺口。

## 五、AI 模块

- 模型：任何 OpenAI 兼容端点。连接参数（baseURL / 模型名 / 温度 / 上下文条数）存在本地库的设置里，设置页可改。
- 凭据三来源，优先级从上到下：设置页当场输入（**只在进程内存**，重启即失效）、环境变量 `WAILS_AI_API_KEY`、都没有则发送被前置挡成 `ai.key_missing`，界面引导去设置页。**凭据绝不写进数据库**：写路径被设置键白名单挡死（未知键报 `settings.invalid_key`），另有 `TestSettingsDumpCarriesNoCredentials` 与绑定层 grep 双守卫。要持久化请接操作系统钥匙串（Windows 凭据管理器 / macOS Keychain / Secret Service），不要明文文件。
- 界面与文档一律称"凭据"，不称 "API Key"——绑定守卫 `grep -rniE "AIAPIKey|api_key|apikey|api.?key" frontend/bindings/` 只扫生成物，措辞是把"这东西不入库"说给下一个改模板的人听。
- 两个示例工具：`current_time`（零参数，证明 tool calling 通了）与 `query_items`（真查 SQLite，证明工具能带回业务数据）。
- **不要密钥也能验收**：

  ```bash
  node scripts/mock-openai-server.mjs                    # 或 MOCK_CHUNK_DELAY_MS=400 ... 演示取消
  ```

  设置页填 接口地址 `http://127.0.0.1:8791/v1`、模型名 `mock`，凭据卡片输入任意非空串（如 `mock-key`）并「写入内存」。然后在聊天页：`苹果` → 走 `query_items` 并回显查询结果；`现在几点` → 走 `current_time`；`随便说说` → 纯流式回答。慢速模式下点「停止」可看到取消。
- 取消的口径：**半截文本不落库**（被中断的那次回答在历史里查不到）。这不是缺陷——半截回答会被当作历史重放给模型。想改成落库，位置在 `internal/ai/runner.go` 的 `Finish` 回调调用点。
- 工具调用**不写进历史表**（`chat_messages.tool_name` 列在，但服务层只写 user/assistant 两行）。工具芯片只活在运行期事件里，刷新后看不到。
- 依赖注记：`eino-ext/components/model/openai` 实际用的是 fork `meguminnnnnnnnn/go-openai`，不是官方 go-openai——`go.mod` 里看到它不是有人装错了东西。

## 六、数据位置与启动失败

数据目录 = `xdg.DataHome/<AppID>`（Windows 默认 `%AppData%\<AppID>`，`XDG_DATA_HOME` 能覆盖，实测在 Windows 上也生效）；概览页显示当前 `dbDir`。

启动失败（建目录或开库）走唯一出口：stderr + `<DataDir>/startup-error.log` + 退出码 1。为什么不是弹窗或日志页：`Run()` 之前弹不出原生对话框，而 wails 自己的 Logger 在非 debug 构建里直接丢弃、生产构建还是 GUI 子系统（没有控制台）——两条常规通道都是黑洞，所以只能落文件。

```bash
export XDG_DATA_HOME="$(mktemp -d)"; mkdir -p "$XDG_DATA_HOME/wails-ts-ai/app.db-wal"
./bin/wails-ts-ai.exe        # 预期退出码 1
cat "$XDG_DATA_HOME/wails-ts-ai/startup-error.log"
```

（注意：把 `app.db` 本身建成目录**不会**失败，`-wal` 占位才会。）

## 七、排查表

| 现象 | 原因 / 解法 |
| --- | --- |
| `tsc` 报找不到 `../bindings/...` | 没先跑 `wails3 generate bindings -ts -d frontend/bindings`（它是 gitignore 的生成物） |
| `go build ./...` 红 | **正常，不是坏了**：模板自带的 `build/ios` 没有 `func main`。编桌面二进制一律 `go build .` |
| 窗口起来但是白屏，日志一路 `Unable to handle request url=/ ... no 'index.html'` | 忘了 `npm run build`（或 `frontend/dist` 是空的）。**应用不会为此启动失败**——它照跑，只是没内容 |
| 改名后类型全红 | 忘了第 8/9 步：删旧 `frontend/bindings/<旧名>/`，重新生成，再改 `api.ts`/`events.ts` 的 import |
| 新页面加好了但导航里没有 | 只加了 `features/` 目录，没在 `src/routes/index.tsx` 登记（见"加一屏"的缺口） |
| 界面显示裸键 `settings:save` | 资源树建了但没在 `src/i18n/index.ts` 的 `ns` 里登记（`npm run test` 会红，别忽略它） |
| 排序点了没反应或报 `validation.failed` | 前端排序键必须是**库列名（snake_case）**，如 `created_at`；`updatedAt` 不在白名单里 |
| `npm run test` 报 `EBADENGINE` 或 `Cannot find package '@testing-library/dom'` | Node 太旧（jsdom 30 要 `^22.22.2 \|^24.15.0 \|^>=26`）或漏装 `@testing-library/dom`（它是 jest-dom 的 peer，npm 不一定自动装） |
| 每次启动多一条 `Unable to handle request url=/wails.png` | `frontend/public/` 的模板残留被删了但 `index.html` 的 favicon 行没删 |
| `go test -race` 在 Windows 编译失败（`cgo.exe: exit status 2`） | 没装 gcc/mingw。这是**编译不过**，不是竞态被抓住；不带 `-race` 照常跑 |
| `go install`/`go get` 卡在 sumdb | 本机 `GOSUMDB` 不可达时命令前加 `GOSUMDB=sum.golang.org`（走 goproxy.cn 中继）。**不要**用 `GOSUMDB=off` 或 `GOPRIVATE=*` 关校验 |
| 聊天页发送后一直转，"停止"按了没反应 | mock/端点没发 `finish_reason` 或 `[DONE]`；看 `scripts/mock-openai-server.mjs` 的 stdout 停在 round 几 |

## 八、已知限制（不假装覆盖）

- **窗口标题不跟路由变**。Wails 的原生窗口标题只在建窗时取 `application.Options`/`WebviewWindowOptions.Title`；前端改 `document.title` 在桌面窗口里不可见——v3.1.0 没有任何地方订阅 WebView2 的 `DocumentTitleChanged`（实测 `grep AddDocumentTitleChanged` 只命中 COM 绑定本身，无调用方）。要动态标题就在 Go 侧调 `window.SetTitle(...)`。
- **运行期错误的原始文本不显示**。`ai:*` 错误有码有译文时，界面只显示译文；Go 侧的 `Msg`（比如 `dial tcp 127.0.0.1:8791: ...`）没有第二个落点。排查时把 `frontend/src/features/chat/ChatPage.tsx` 里那句 `<AlertDescription>{errorText}</AlertDescription>` 临时接上 `{turnError?.msg}` 就能看到（`turnError` 一直带着它，只是没渲染）。
- 半截回答不落库、工具调用不入库（理由见"AI 模块"）。
- shadcn 少数内置文案硬编码英文（sidebar 折叠 tooltip、combobox 搜索框等）；本项目实际用到的组件逐个传了 i18n props，不承诺 100% 覆盖。
- URL 带 `#`（HashRouter 的代价）：v3.1.0 的资源服务没有 SPA 回退，BrowserRouter 在产物里刷新深层路径会 404。
- 同时只允许一轮 AI 生成；第二次的发送被挡成 `validation.failed`，界面上是 toast 而不是排队。
- **一帧里同时调多个工具时，失败的芯片可能停在「正在调用」**。eino 默认并行执行同一条 assistant 消息里的多个 tool_calls（`compose/tool_node.go:212`，`ExecuteSequentially` 缺省 false），而 `internal/ai/runner.go` 的 `collector` 只用一个字段记「最后一条 calling」——整轮因此中断时只有那一枚芯片被补成 `failed`，其余留在 `calling`，前端得靠 `ai:error` 收尾。要全补就把 `pending` 换成按 `call_id` 索引的 map；模板不做，因为演示用的两个工具各调一次，同帧并发是纸上的情况。
- 主题不入库（纯 UI 偏好，存 `localStorage`）；语言入库（它要影响 Go 侧的提示词）。

## 九、测试与门禁

```bash
go test ./internal/... .
go vet ./internal/... .
gofmt -l internal/                      # 空输出才算过；.gitattributes 已锁 .go 用 LF，否则 Windows 上会假阳性
cd frontend && npm run typecheck && npm run lint && npm run test && npm run build
grep -rniE "AIAPIKey|api_key|apikey|api.?key" frontend/bindings/   # 必须无输出：凭据不下发前端
```

Go 侧一律开真实 SQLite（库文件在 `t.TempDir()`），不用内存库——DSN 的 pragma 本身就是被测对象。前端 vitest 5 + jsdom + testing-library，12 个测试文件、59 个用例；mock 缝只有 `@/lib/api` 和 `@/lib/events` 两处。跨语言/跨语言的 parity 测试（`locales.test.ts`、`*_parity_test.go`）钉住"码表、排序键、设置键"三张表，改任何一侧都会红。

## 十、设计文档与实施记录

- 设计：`docs/superpowers/specs/2026-11-03-wails3-react-shadcn-template-design.md`
- 计划一（Go 底座，12 个任务，已完成）：`docs/superpowers/plans/2026-11-04-wails3-template-part1-go-foundation.md`
- 计划二（前端与 AI，17 个任务）：`docs/superpowers/plans/2026-11-04-wails3-template-part2-frontend-and-ai.md`

两份 plan 里的"勘误/实测"表格是证据，不是随手写的注释：每条都带文件行号或探针路径，被后续任务取代时会加注说明。改设计前请先读那两张表。
````

README 的写法上我守了三条，值得沿用：排查表每条都写成"现象 → 原因"（而不是"请确保你做了 X"）；已知限制每条都带**为什么**和**要改该改哪**；改名清单里每条都绝对到行号，因为那是这个仓库真正要交付的东西。

- [ ] **Step 8: 把勘误落回 spec**

§0.9 与 §0.8 是计划文档里的证据，spec 本身还得改——否则下一个人从 spec 进来，会照着 Radix 的 `asChild` 和 `@tanstack/react-table` 写代码。逐行替换（左边的行号来自 `docs/superpowers/specs/2026-11-03-...md`）：

| 行 | spec 原文（片段） | 改成 |
| --- | --- | --- |
| 85 | `... dialog form field input ... avatar`。数据表用 `@tanstack/react-table`；i18n 用 `i18next + react-i18next + i18next-browser-languagedetector` | `init` 用 `-b base -p nova`（Base UI 底座，实测 E1）；add 清单去掉 `form`/`avatar`（`field` 够用）；**不装 react-table**（E2，表格手写）；**不装 languagedetector**（语言以库里的设置为准，Task 23 的理由） |
| 93 | namespace 拆 `common nav dashboard chat database settings validation`；`document.title` 跟随路由+i18n | namespace 实际六个：`common nav errors settings demo chat`（页面文案在 `common`，没有 `validation` 一棵——校验消息是 `errors` 的码）；`document.title` 那句删掉，换 E11 的实测结论（标题在 Go 侧，前端改了不可见） |
| 113 | `ChatMessage` 的 `tool_name` 列 | 保留列，加注：服务层当前只写 user/assistant 两行，工具不留痕（E14） |
| 118 | `repo_chat` ... `ListMessages(最近 N)` | `RecentMessages(sessionID, limit)` + `AllMessages(sessionID)` + `CountSessions()`（E3） |
| 144–149 | 六行事件表，payload 带 `runId`，还有 `ai:cancelled` | 四事件无 runId：`ai:token` string、`ai:tool` `ToolEvent{callId,name,status,detail}`、`ai:error` `ErrorEvent{code,msg}`、`ai:done` void；取消是 `ai:error` 里 `code=ai.run_cancelled`，不是独立事件（E12） |
| 153 | `map[runID]CancelFunc` + mutex；`Stop(runID)`；`OnShutdown` 遍历取消 | 同时只允许一轮（第二次 `Send` 被挡成 `validation.failed`），所以只有一个 `cancel()` 闭包；`Stop()` 无参，空闲时返回 false 不报错（E15） |
| 155 | 工具调用以 `tool_name` 留痕。被中断的 run 已收文本照样落库 | 删掉"留痕"半句（E14）；"照样落库"改成**半截文本不落库**并写明理由与改动位置（E13） |
| 163 | 码表固定 7 个码 | 8 个，补 `validation.failed`（E4） |
| 181–187 | 改名清单 5 条 | 以 README 的 9 处为准（E17），并给 `git grep` 自检命令 |
| 193 | 点停止能中断且已出词入库 | 点停止能中断；**已出词不落库**（E13） |
| 195 | 拔掉 DB 路径权限时启动直接对话框失败退出 | 启动失败：stderr + `<DataDir>/startup-error.log` + 退出码 1（E5，含两条可复现注入与一条反例） |

改完 `grep` 一遍确认没留旧说法：

```bash
grep -n "asChild\|react-table\|document.title\|ai:cancelled\|runId\|照样落库\|tool_name 留痕" docs/superpowers/specs/2026-11-03-wails3-react-shadcn-template-design.md
```
Expected: 只有 E 编号引用或加注后的行（不该再出现"照旧承诺"的句子）。**每条修订都在 spec 里留一句"（原设计 X，实测 Y，见 plan §0.9 E-n）"**——spec 是决策史，抹掉那一行下一个人就会重新踩一遍。

- [ ] **Step 9: 全量门禁 + 提交**

```bash
go test ./internal/... . && go vet ./internal/... . && gofmt -l internal/ && go build .
grep -rniE "AIAPIKey|api_key|apikey|api.?key" frontend/bindings/ && echo "!! 泄漏" || echo "绑定层干净"
(cd frontend && npm run typecheck && npm run lint && npm run test && npm run build)
node scripts/mock-openai-server.mjs & mock=$!; sleep 1
curl -s http://127.0.0.1:8791/v1/chat/completions -H 'content-type: application/json' \
  -d '{"model":"mock","messages":[{"role":"user","content":"苹果"}]}' | grep -o '"name":"query_items"'
kill "$mock"
```

前端那四个用**子 shell** 包起来：这个仓库的 `cd frontend` 一旦留在当前 shell，后面的 `scripts/...` 与 `frontend/bindings` 就都指错地方（同一条坑在计划一也踩过一次）。

Expected: Go 全绿、`gofmt` 空输出；`绑定层干净`；前端 4 道门绿 + `59 passed`；最后一条打出 `"name":"query_items"`（Step 2 的三条 curl 之一，作为"脚本没被改坏"的最小回归）。

```bash
git add scripts/mock-openai-server.mjs README.md docs/superpowers/specs/ docs/superpowers/plans/
git commit -m "docs: README（改名清单/加一屏/排查表/已知限制）+ mock 端点端到端验收 + spec 落回实测勘误"
```

`docs/superpowers/plans/` 那份是计划二全文（含 §0.9 新增的 E11–E17）。**先确认它和 spec 的修订一起提交**：计划文档与 spec 分两次提交的话，中间那个 commit 的 spec 会指向不存在的实现口径。

---

## 5. 完成定义

计划二算完成，当且仅当：

1. Step 4 的 12 条手工验收全勾（特别是 A10 干净克隆与 A12 改名演练——它们是模板的验收物，不是附加题）。
2. Step 9 的门全绿，且 `grep` 那条对 `frontend/bindings/` 无输出。
3. spec 里没有还残留 `asChild` / `react-table` / `ai:cancelled` 承诺的段落（Step 8 的 grep 零命中）。
4. README 的"加你自己的第一屏"一节，指的是**已存在**的路径：`internal/store/model/demo.go`、`repo_demo.go`、`demo_service.go`、`frontend/src/features/database/`、`src/routes/index.tsx`。写这段时逐个 `ls` 过一遍——文档里指错一个文件名，下一个用它的人就花半小时找。

全部任务（13–29）跑完之后，本模板进入"可复用"状态：设计文档、两份 plan 的实施记录、README 的改名清单三样齐。
