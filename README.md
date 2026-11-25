# wails-ts-ai

[![CI](https://github.com/OwnSecurityGuard/wails-ts-ai-template/actions/workflows/ci.yml/badge.svg)](https://github.com/OwnSecurityGuard/wails-ts-ai-template/actions/workflows/ci.yml) [![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE) [![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8)](https://go.dev/) [![Node 22+](https://img.shields.io/badge/Node-%E2%89%A522.22-339933)](.nvmrc)

Wails3 + React + TypeScript + shadcn/ui 的**桌面应用模板**：五个页面（总览 / 数据 / 聊天 / 工作区 / 设置）、主题三态、中英双语、SQLite(xorm + 纯 Go 驱动) 与 AI 模块（Eino ADK：流式 + 工具调用 + 取消）。应用**以工作区为单位**组织会话、数据、记忆与技能——见第三节末尾。设计文档 `docs/superpowers/specs/`，实施记录 `docs/superpowers/plans/`。MIT 许可，可自由用于闭源或商业项目；贡献流程见 `CONTRIBUTING.md`。

它的验收物不是"能跑"，是**你克隆下来改个名字就能当自己项目用**，以及**照着现有的某一屏能加出自己的第一屏**。所以下面第一节的改名清单才是正文。

## 一、改名清单（把模板变成你的项目）

`wails-ts-ai` 这个名字散在 10 处（含 CI 徽章 URL 里的 GitHub owner，当前指向模板作者的 `OwnSecurityGuard`，你 fork 后换成自己的）。逐处改完，跑一遍自检命令，就干净了。

| # | 位置 | 现在 | 说明 |
| --- | --- | --- | --- |
| 1 | `go.mod:1` | `module wails-ts-ai` | 一切的源头 |
| 2 | 24 个 `.go` 文件里的 `wails-ts-ai/internal/...` | — | 别手改，用第 7 步的 `sed` 一次过 |
| 3 | `internal/config/config.go:13` | `AppID = "wails-ts-ai"` | **决定数据目录名**（`xdg.DataHome/<AppID>/app.db`）。改了以后旧库不会被自动搬走 |
| 4 | `main.go` `Name` / `Description` / `Title` | — | Frameless 后原生标题栏不可见；`Title` 仍是任务栏/原生兜底标题。应用内顶栏的应用名来自 i18n `common:appTitle`（`frontend/src/i18n/locales/*/common.json`），改名要连它一起改；`Hidden` / `BackgroundColour` 也在 `main.go`，见第八节 |
| 5 | `Taskfile.yml:4` | `APP_NAME: "wails-ts-ai"` | 决定 `bin/` 里产物名 |
| 6 | `build/config.yml` 的 `info:` 段 | `productName`/`productIdentifier`/`companyName`… | 改完必须跑 `wails3 task common:update:build-assets`（它会覆盖 `build/` 下的图标与清单，官方注释就这么写的） |
| 7 | `frontend/index.html:7` 的 `<title>`、`frontend/package.json:2` 的 `name` | — | `index.html` 那个标题在桌面窗口里看不见，但 fresh clone 的人会用浏览器调试 |
| 8 | 重新生成绑定 | — | `wails3 generate bindings -ts -d frontend/bindings`：**绑定目录名跟着 module path 走**，改名后旧目录 `frontend/bindings/wails-ts-ai/` 不会自动消失，先删再生成 |
| 9 | 前端两处 import | `frontend/src/lib/api.ts`、`frontend/src/lib/events.ts` | 唯一两个允许直连 `bindings/` 的文件（见"加一屏"）。它们写的路径里就带着 module 名，所以第 7 步的 `sed` 会一起改掉，**不用手改** |
| 10 | `README.md:3` 的两个徽章 URL | `OwnSecurityGuard` / `wails-ts-ai-template` | 模板作者已填好自家地址，徽章可正常显示 CI 状态；你 fork 后把 owner/repo 换成你自己的，否则徽章会 404 |

自检（跑完应只剩 `docs/` 里的历史文字）：

```bash
git grep -n "wails-ts-ai" -- ':!docs'
```

批量改名（先 `git checkout -b` 再动，出问题好回；`my-app` 换成你的名字）：

```bash
git grep -l "wails-ts-ai" -- ':!docs' | xargs sed -i 's|wails-ts-ai|my-app|g'
```

一条就够，因为它覆盖的正是全仓库出现的形态：`go.mod` 的 module、24 个文件的 import 路径、`AppID`、`main.go` 三处、`Taskfile.yml` 的 `APP_NAME`、`.gitignore` 里那行产物名、`frontend/package.json` 的 `name`（早已不是官方模板的 `react-ts-latest`，改成过 `wails-ts-ai-frontend`，所以 sed 抓得到），以及第 9 步那两处绑定 import。`docs/` 排除在外——plan 和 spec 是历史证据，里面写着旧名字是对的。剩下的只有第 6/8 步（跑 `update:build-assets`、删旧绑定目录重生成），那些是命令不是文本。

这条清单在干净克隆里完整演练过一次（`git clone` → sed → `rm -rf frontend/bindings` → 重生成 → `npm run typecheck/lint/test/build` 与 `go test ./internal/... .`、`go build .` 全绿，改名后绑定计数仍是 `4 Services, 23 Methods, 11 Models, 4 Events`），不是纸面推导。

## 二、跑起来

前置：**Go 1.26+**（`modernc.org/sqlite@v1.61.1` 与 `wails/v3@v3.1.0` 的 go.mod 都要 1.26，本机靠 `GOTOOLCHAIN=auto` 自动取；离线且代理不可达的机器在这一步就失败，降低 directive 没用）、Node ≥ 20、wails3 CLI v3.1.0。Task 可选：不装 GNU Task 就用 `wails3 task <name>`。

Node 那一档要说精确一点：`frontend/package.json:6-8` 的 `engines.node` 写的是 `^22.22.2 || ^24.15.0 || >=26`（抄 `jsdom@30` 那条线），本机实测 **v24.9.0 不在这条线内**。因为 `engine-strict` 是 `false`（npm 默认），`npm install` 只打 5 个包的 `EBADENGINE` 警告（`jsdom@30.1.3`、它的三个依赖 `@asamuzakjp/css-color`/`@asamuzakjp/dom-selector`/`w3c-xmlserializer`，以及这个项目自己），装得成、`npm run test` 也全绿。所以"≥ 24.15"是"官方不承诺"的分界线，不是"跑不起来"的分界线。仓库用 `.nvmrc` 钉在 `22.22.2`（CI 跟随它），要换版本就改 `.nvmrc` 并确认它落在 `engines.node` 区间内。

```bash
cd frontend && npm install && cd ..
wails3 generate bindings -ts -d frontend/bindings   # 必须先生成：src/lib/api.ts 直接 import 它
task dev                                            # 等价 wails3 task dev；第一次会跑 go mod tidy，要联网
```

配置载体是 `build/config.yml`（v3.1.0 没有 `wails.json`）。产物在 `bin/`，**不在 `build/`**。

单独构建前端：`cd frontend && npm run build`（= `typecheck` + `vite build`）。

npm 脚本：`dev` / `typecheck` / `lint` / `test` / `build` / `preview`。`lint` 与 `typecheck` 是分开的两道门——`build` 里那条 `tsc` 曾经既做类型检查又报未用变量，而生成物 `src/components/ui/scroll-area.tsx:3` 天生带未用 import，两者混在一个门里会让 fresh clone 第一天就红。

UI 重设计新增两个依赖：`cmdk`（命令面板底座，shadcn `command` 生成物引入）与 `@fontsource-variable/fraunces`（浅色人格的衬线标题字体，本地打包不走 CDN）。主题差异全部在 `frontend/src/styles/globals.css` 的 `:root`/`.dark` token 与 `.dark` 特效层，组件不含主题分支；改配色只动那一个文件。

**绑定有两种生成口径，别只跑一条命令就下结论**：上面那条不带 `-i` 的产出 class 模式，切片字段被 `$Create.Array` 兜过（Go 的 nil 切片到前端是 `[]`）；而 `task dev`/`task build`/`task common:build:server` 内部走的是 `wails3 generate bindings ... -ts -i`（`build/Taskfile.yml:191`），interface 模式**原样透传**，同一个字段变成真的可空 `(T | null)[] | null`。`src/lib/api.ts` 的 `onlyRows` 因此同时容忍外层 `null`——只讨好其中一种模式的话，另一种会在第一天红 typecheck。

## 三、架构：一次 click 怎么走完

```
前端 feature  ──只经 src/lib/api.ts──▶  TS 绑定（生成物）  ──IPC──▶  Go service  ──▶  repo  ──▶  xorm/SQLite
     ▲                                                                        │
     └──只经 src/lib/events.ts──◀  ai:token / ai:tool / ai:error / ai:done / ai:trace（均带 sessionId）◀─┘ Eino ADK Runner 的事件转译
```

- `frontend/bindings/` 是生成物且被 gitignore。
- `src/lib/api.ts` 与 `src/lib/events.ts` 是**仅有的两个允许 import 绑定层**的文件，也是测试里**仅有的两个 mock 点**。feature 代码直连 `bindings/` 的话，四个页面各自都会长出"怎么调 Wails"的知识，而它只该有一处。
- Go 侧的 `internal/ai` 不 import `internal/service`（方向只有 service → ai），`main.go` 是唯一的组合根。
- 错误：Go 只产**码**（`apperr` 的 8 个码），前端 `t('errors:<code>')` 取译文，未命中码回退显示英文 `Msg`——所以新增错误永远不会被静默吞掉。有译文时原始 `Msg` 仍以小字同屏显示，并追加到数据目录的 `runtime.log`（JSONL，含 code/msg/sessionId）；GUI 构建里 stderr 是黑洞，日志是唯一的运行期诊断落点。
- 五类 AI 事件都带 `sessionId`（来自 `ChatService.Send` 的会话 ID），前端按当前会话过滤。`Runner` 仍是单轮单例——这个字段是多窗口/后台会话的协议前置，不是并发能力；`ai:token` 和 `ai:done` 在 P3 前分别是裸字符串和 void，所以改 `main.go` 的 `RegisterEvent[T]` 必须与 `runner.go` 的发送点成对改。`ai:trace` 排在 `ai:done`/`ai:error` **之后**发：前端的收尾（重读历史、reset 流式气泡）先跑完，诊断抽屉再更新；而且它发出前这一轮已经落库，所以抽屉收到后重读就有这条记录。

### 工作区：应用的顶层单位

参考 [PilotDeck](https://github.com/OpenBMB/PilotDeck) 的 WorkSpace 概念：每个项目拥有自己的文件、记忆与技能，互不污染。本模板把它落到已有的三张业务表上：

| 归属工作区 | 落点 | 隔离方式 |
| --- | --- | --- |
| 会话与运行记录 | `chat_session.workspace_id` | `ChatService.ListSessions(workspaceId)` / `CreateSession`，trace 经会话继承 |
| 数据条目 | `demo_item.workspace_id` | `DemoService` 每个方法都带 workspaceId，跨区 id 报 `db.not_found` |
| 白盒记忆 | `workspace_memory` | 整段用户可编辑文本，`Send` 时作为附加系统指令注入当前会话所属工作区的上下文 |
| 技能与工具集 | `workspace_skill` | `kind="tool"` 控制工具是否挂载；`kind="instruction"` 的 Markdown 内容附加到系统提示词 |
| 文件 | `<DataDir>/workspaces/<id>/` | `workspace_files` 列/读、`workspace_write` 写；两者共用路径守卫，目录穿越与符号链接出界一律拒绝 |

- 存量库通过 schema v2 迁移把会话与数据条目**全部归入 id=1 的默认工作区**，并补四条默认工具开关；默认工作区不可删除。新建工作区同样自动获得四条工具开关（其中 `workspace_write` 默认关闭）。schema v3 给工作区加上 `dir` 字段并把存量区指向它们原本自动生成的专属目录。
- **工作区是应用内的顶层单位，不是原生窗口**。侧栏顶部的工作区下拉切「当前工作区」（`SetCurrent` + UI store），概览/数据/聊天三页跟着 `workspaceId` 重载；新建走 Dialog 填名称 + 调 Wails 原生文件夹选择器（`WorkspaceService.PickDirectory`）挑一个已存在的目录作为文件根。工作区页管当前区的记忆/技能/目录/改名/删除，不再嵌套工作区列表。
- `workspace.dir` 是用户选的绝对路径，作为文件工具的受控根（默认只读，写要用户主动开开关）；迁移/早期工作区为空时回落到 `<DataDir>/workspaces/<id>`。**删除工作区只删数据库记录，绝不删这个目录**——它可能是用户的真实项目。目录的绝对路径/存在性/类型由 `validateDir` 在绑定层校验。
- `ChatService.Send` 的会话 ID 是工作区的唯一来源：工作区记忆、技能、工具数据范围和目录都从 `chat_session.workspace_id` 反查，前端另传的 id 不会被信。
- `workspace_skill` 是技能事实源；目录里的文件是用户自己的资料，应用不生成也不回写技能镜像文件，避免两份事实源。

## 四、加你自己的第一屏

照抄"数据演示"这一屏的路径，它是最完整的一屏（有表、有分页、有增删改）：

| 步 | 动哪 | 数据演示对应 |
| --- | --- | --- |
| 1 | `internal/store/model/` 一个结构体 + `store.go` 的 `Sync2` | `model/demo.go` |
| 2 | `internal/store/` 一个 repo（不往外泄 `*xorm.Engine`） | `repo_demo.go` |
| 3 | `internal/service/` 一个服务 + `main.go` 注册它 | `demo_service.go` |
| 4 | `wails3 generate bindings -ts -d frontend/bindings`，然后在 `src/lib/api.ts` 加几个包装函数 | `listDemo/createDemo/...` |
| 5 | `src/features/<你的一屏>/`：页面 + `columns.ts`（可脱机测的纯逻辑）+ `*Dialog.tsx` + 在 `src/i18n/locales/{zh-CN,en-US}/` 各放一个 `<你>.json` 并在 `src/i18n/index.ts:34` 的 `ns` 里登记 | `features/database/*` + `demo.json` |
| 6 | `src/routes/index.tsx` 加一条 + `locales/*/nav.json` 加两个语言的标签 | `/database` |

三处会替你兜底，忘记哪一步当场就红：`src/test/locales.test.ts`（资源树里出现未登记的 namespace → 红；两棵语言树键集合不等 → 红）、`internal/store/sort_keys_parity_test.go` 与 `internal/store/settings_keys_parity_test.go`（前端排序键/设置键与 Go 白名单对不上 → 红，另有 `internal/service/locales_parity_test.go` 把错误码表也钉住）、`npm run typecheck`（绑定没重生成 → 红；`pretypecheck` 的 `ensure-bindings.mjs` **按 `bindings/events/index.ts` 判断绑定健康**：缺失或只有旧版 `.js` 就清理并重新生成，健康则秒退——但不校验签名新旧，改过 Go 事件/服务签名后仍必须手动重跑一次生成命令）。**忘第 6 步不会红**，只会新页面点不进去——这是唯一要靠自己看一眼导航的缺口。

## 五、AI 模块

- 模型：任何 OpenAI 兼容端点。连接参数（baseURL / 模型名 / 温度 / 上下文条数）存在本地库的设置里，设置页可改。
- 凭据三来源，优先级从上到下：设置页当场输入（**只在进程内存**，重启即失效）、环境变量 `WAILS_AI_API_KEY`、都没有则发送被前置挡成 `ai.key_missing`，界面引导去设置页。**凭据绝不写进数据库**：写路径被设置键白名单挡死（未知键报 `settings.invalid_key`），另有 `TestSettingsDumpCarriesNoCredentials` 与绑定层 grep 双守卫。要持久化请接操作系统钥匙串（Windows 凭据管理器 / macOS Keychain / Secret Service），不要明文文件。
- 界面与文档一律称"凭据"，不称 "API Key"——绑定守卫 `grep -rniE "AIAPIKey|api_key|apikey|api.?key" frontend/bindings/` 只扫生成物，措辞是把"这东西不入库"说给下一个改模板的人听。
- 四个示例工具：`current_time`（零参数，证明 tool calling 通了）、`query_items`（真查 SQLite，证明工具能带回业务数据）、`workspace_files`（列/读工作区选的目录，证明文件隔离）、`workspace_write`（写工作区文件，证明副作用工具的确认闭环）。四个都能在工作区页里单独开关，最后一个默认关闭。
- **不要密钥也能验收**：

  ```bash
  node scripts/mock-openai-server.mjs                    # 默认 127.0.0.1:8791
  MOCK_CHUNK_DELAY_MS=400 node scripts/mock-openai-server.mjs   # 每帧睡 400ms，给"点停止"留手速
  ```

  设置页填 接口地址 `http://127.0.0.1:8791/v1`、模型名 `mock`，凭据卡片输入任意非空串（如 `mock-key`）并「写入内存」。然后在聊天页：`苹果` → 走 `query_items` 并回显查询结果；`现在几点` → 走 `current_time`；`随便说说`（或任何带"别查/不用查"的话）→ 纯流式回答。慢速模式下点「停止」可看到取消。mock 的 `stdout` 会打 `round=1 → round=2`，那就是"工具走了第二轮"的证据。
- mock 的分派规则是**默认查商品**，只有命中"随便说说/闲聊/别查/不要查/不用查"才不发工具调用。这么定的理由：真实用户问商品时说的是商品名（`苹果`），不是"商品"两个字——按关键词表决定要不要调工具，验收样例自己就触发不了工具那一支。要加别的规则改 `pickTool`（`scripts/mock-openai-server.mjs:18`）。
- 想脱离界面直连 mock：把请求体写成 UTF-8 文件再 `curl --data-binary @file`。Git Bash 会把命令行里内联的中文按 GBK 字节发出，mock 收到的是 mojibake，看起来像"mock 不认工具"，其实是 shell 编码。
- 取消的口径：**半截文本不落库**（被中断的那次回答在历史里查不到）。这不是缺陷——半截回答会被当作历史重放给模型。想改成落库，位置在 `internal/ai/runner.go` 的 `Finish` 回调调用点。
- 工具调用**不写进历史表**（`chat_messages.tool_name` 列在，但服务层只写 user/assistant 两行）。工具芯片只活在运行期事件里，刷新后看不到。
- **运行记录（本地 trace，落库）**：每轮结束把这一轮跑过的模型/工具调用写进 SQLite（`ai_trace` 一轮一行、`ai_trace_step` 一步一行），同时发一条 `ai:trace` 通知前端重读。聊天页输入框左下出现「运行记录」入口，抽屉里按时间倒序排列最近若干轮，每轮带模型名、总耗时、token 汇总、工具入参、输出摘要与失败原因——关掉应用再开还在。
  - 采集在 `internal/ai/trace.go`，用 Eino 的 `callbacks.Handler`（**只订 `OnStart`/`OnEnd`/`OnError`/`OnEndWithStreamOutput`**），在 `main.go` 的 `init()` 里全局注册一次——`callbacks.AppendGlobalHandlers` 非线程安全，绝不能放进 `Runner.Start`；会话归属靠 `runCtx` 里挂的 `Trace`，不靠全局 map。
  - 落库挂在 `ai.RunParams.OnTrace` 上，**先写库再发事件**：前端收到 `ai:trace` 时行一定在库里，所以抽屉只有一条读路径（`ChatService.Traces`），不会出现"内存快照和历史列表打架"。写失败只记 stderr、不改变这一轮的结果——诊断数据是附加物，它挂了不该让一条成功的回答变成红色错误条。
  - 每个会话只保留最近 `store.TraceKeepPerSession`（50）轮，裁剪在写入的同一个事务里；删会话时两张表与消息一起删（同一个事务，显式两步删）。
  - 为什么不用 `eino-ext/callbacks` 的现成实现（langfuse / langsmith / cozeloop / apmplus）：它们全走上报到外部服务，桌面应用里等于把用户对话发给第三方，还得让用户自己注册账号。`eino-ext/devops` 是开发期工具（额外监听 52538、只认编译后的 Graph），进不了产品。
  - 两个实测限制：**流式回调必须异步排空**（`onEndWithStreamOutput` 由主路 goroutine 同步调用，在里面读流会把"逐字返回"变成"攒完再吐"），排空副本**必须 Close**，否则 goroutine 泄漏；**token 用量有两条来源**——`CallbackOutput.TokenUsage`（acl 层填）与 `Message.ResponseMeta.Usage`（同一份数据的另一处落点），采集侧两条都试、哪条有值用哪条。真端点不带 usage 时就是 0，界面只在 >0 时显示那一行；本地 mock 已在 `[DONE]` 前补了 usage 帧，所以 `task dev` 里能看到 token。
- 工具的缝是 `ai.ToolProvider`：`Name()` + `Tools(ctx)`，由 `main.go` 组合根注册进 `ai.ToolRegistry`。每轮 `ChatService.Send` 把 workspaceID/数据源放进 `ctx`，Registry 拉取工具、按 `workspace_skill` 的开关过滤、统一套上超时（`DefaultToolTimeout`，60s）与取消。加外部工具源（MCP client 等）时实现这个接口并在组合根多注册一行即可，不必改 service/ai。当前只有 built-in 一个实现，所以没有插件生命周期、沙箱或权限系统——那是有真实需求之后再谈的事。
- 副作用工具用 `ai.ConfirmWrap` 标记：执行前 Registry 走 `ConfirmGate` 发 `ai:confirm`（带 id、工具名、截断后的入参），前端弹「允许/拒绝」，经 `ChatService.ConfirmTool(id, approved)` 回传。重复回传/已超时 id 返回 false 但不报错；请求所属会话对不上时前端当场拒绝，不让工具挂到超时。只有 `workspace_write` 用了这道门，只读工具不弹窗。
- 依赖注记：`eino-ext/components/model/openai` 实际用的是 fork `meguminnnnnnnnn/go-openai`，不是官方 go-openai——`go.mod` 里看到它不是有人装错了东西。
- provider 的缝是 `ai.ModelFactory`：生产实现是 `NewOpenAIModel`，`main.go` 组合根一处选择；目前只有一种实现，所以没有 provider 注册表。接新后端时实现同签名工厂并在组合根替换，不必动 service/ai。工厂外层默认套 `ai.WithRetry`：429/5xx/网络临时错误最多 3 次尝试、200/400ms 退避（封顶 1s），退避期间响应取消；取消、超时、4xx（非 429）与 `apperr` 配置错误都不重试。只重试调用发起阶段——拿到 `StreamReader` 之后重放会重复 token 和重复落库；`WithTools` 派生的新实例会再包一层，保证工具轮也有重试。

## 六、数据位置与启动失败

数据目录 = `xdg.DataHome/<AppID>`（Windows 默认 `%AppData%\<AppID>`，`XDG_DATA_HOME` 能覆盖，实测在 Windows 上也生效）；概览页显示当前 `dbDir`。

启动失败（建目录或开库）走唯一出口：stderr + `<DataDir>/startup-error.log` + 退出码 1。为什么不是弹窗或日志页：`Run()` 之前弹不出原生对话框，而 wails 自己的 Logger 在非 debug 构建里直接丢弃、生产构建还是 GUI 子系统（没有控制台）——两条常规通道都是黑洞，所以只能落文件。

三种可复现的注入，各开一个临时 `XDG_DATA_HOME`（互不复用：上一种的日志会让下一种的 `rmdir` 失败）：

```bash
go build -o bin/wails-ts-ai.exe .      # 或 task build；这一步只是为了不碰你自己的 %AppData%
BIN=./bin/wails-ts-ai.exe

# ① WAL side 文件占成目录
X=$(mktemp -d); export XDG_DATA_HOME="$X" XDG_CONFIG_HOME="$X"
mkdir -p "$X/wails-ts-ai/app.db-wal"
$BIN                                               # → db.init_failed: unable to open database file (526)，exit 1
cat "$X/wails-ts-ai/startup-error.log"

# ② 数据目录本身是普通文件（连目录都建不出来，所以只有 stderr，没有日志文件）
X=$(mktemp -d); export XDG_DATA_HOME="$X" XDG_CONFIG_HOME="$X"
touch "$X/wails-ts-ai"
$BIN                                               # → config: mkdir ...: The system cannot find the path specified.，exit 1

# ③ 库文件的位置是目录
X=$(mktemp -d); export XDG_DATA_HOME="$X" XDG_CONFIG_HOME="$X"
mkdir -p "$X/wails-ts-ai/app.db"
$BIN                                               # → db.init_failed: unable to open database file (14)，exit 1
```

每一条都应当**立刻退出码 1**；要是弹出窗口，说明注入没生效（临时目录没导出去），别把那次成功的启动当成"模板坏了"。第 ③ 种在早期探针里"照常启动"，所以本仓库的 plan §0.8 F 留了一句"反例，别用"——那条已经不成立（Task 29 重跑两次都是 exit 1，见 plan §0.9 E36）。三种现在都能当演示。

## 七、排查表

| 现象 | 原因 / 解法 |
| --- | --- |
| `tsc` 报找不到 `../bindings/...` | 没先跑 `wails3 generate bindings -ts -d frontend/bindings`（它是 gitignore 的生成物） |
| `tsc` 报一堆 TS7016"找不到声明文件"、指向 `bindings/.../*.js` | PATH 里的 `wails3` 是旧版（v3.0 alpha 只产 `.js`，没有类型声明）。`ensure-bindings.mjs` 会清理坏绑定并给出版本诊断；装 v3.1.0 并放到 PATH 前面再跑 |
| `go build ./...` 红 | **正常，不是坏了**：模板自带的 `build/ios` 没有 `func main`（实测报 `runtime.main_main·f: function main is undeclared in the main package`）。编桌面二进制一律 `go build .` |
| 本机 `npm run build` 绿、`task dev`/`task common:build:server` 里 typecheck 红在绑定类型 | 两种绑定生成口径不同：README 那条是 class 模式，`task` 内部带 `-i`（interface 模式，切片字段真的可空）。见"跑起来"最后一段——修的方向是让 `src/lib/api.ts` 同时接得住，而不是只跑一条命令 |
| 窗口起来但是白屏，日志一路 `Unable to handle request url=/ ... no 'index.html'` | 忘了 `npm run build`（或 `frontend/dist` 是空的）。**应用不会为此启动失败**——它照跑，只是没内容 |
| 改名后类型全红 | 忘了第 8 步：删旧 `frontend/bindings/<旧名>/` 再重新生成（第 9 步的 import 由 sed 改掉，不用手改） |
| 新页面加好了但导航里没有 | 只加了 `features/` 目录，没在 `src/routes/index.tsx` 登记（见"加一屏"的缺口） |
| 界面显示裸键 `settings:save` | 资源树建了但没在 `src/i18n/index.ts` 的 `ns` 里登记（`npm run test` 会红，别忽略它） |
| 排序点了没反应或报 `validation.failed` | 前端排序键必须是**库列名（snake_case）**，如 `created_at`；`updatedAt` 不在白名单里 |
| `npm run test` 报 `EBADENGINE` 或 `Cannot find package '@testing-library/dom'` | Node 太旧（jsdom 30 要 `^22.22.2 \|^24.15.0 \|^>=26`）或漏装 `@testing-library/dom`（它是 jest-dom 的 peer，npm 不一定自动装） |
| 每次启动多一条 `Unable to handle request url=/wails.png` | `frontend/public/` 的模板残留被删了但 `index.html` 的 favicon 行没删 |
| `go test -race` 在 Windows 编译失败（`cgo.exe: exit status 2`） | 没装 gcc/mingw。这是**编译不过**，不是竞态被抓住；不带 `-race` 照常跑 |
| `go install`/`go get` 卡在 sumdb | 本机 `GOSUMDB` 不可达时命令前加 `GOSUMDB=sum.golang.org`（走 goproxy.cn 中继）。**不要**用 `GOSUMDB=off` 或 `GOPRIVATE=*` 关校验 |
| 聊天页发送后一直转，"停止"按了没反应 | mock/端点没发 `finish_reason` 或 `[DONE]`；看 `scripts/mock-openai-server.mjs` 的 stdout 停在 round 几 |
| 想在浏览器里看端到端（没有原生窗口） | `wails3 task common:build:server DEV=true` 出 `bin/wails-ts-ai-server.exe`，默认 8080（`WAILS_SERVER_PORT` 可改），`ai:*` 事件走 WebSocket 广播，前端页面照跑 |

## 八、已知限制（不假装覆盖）

- **窗口以 `Hidden: true` 启动，前端负责放行**。`main.go` 隐藏建窗是为了消除"窗口创建 → WebView 首帧"之间露出的 `BackgroundColour`（2026-11-07 真机实测：浅色主题启动会先闪一下深色；简单把深色底换成浅色底只是把问题甩给深色用户）。链路是：`frontend/index.html` 的同步脚本在 CSS 之前把 `localStorage["ui-theme"]` 落到 `<html>` 并写上主题实底 → `src/lib/window-theme.ts` 按实际主题调 `Window.SetBackgroundColour`（运行时切主题也跟着更新）→ `src/main.tsx` 模块顶层 `scheduleWindowShow()` 用"双 rAF + 50ms 超时"双路径调 `Window.Show()`（隐藏 WebView 的 rAF 可能被节流，不能只靠它）→ `main.go` 另有 2s 兜底 `win.Show()`。**改这几处任何一环前先想清楚**：前端放行被删而兜底没跟上，表现是"程序在跑但没窗口"。浏览器调试（`npm run dev` 直接开页面）里没有原生窗口，这些调用静默跳过；色值在 `index.html` 与 `window-theme.ts` 是两份事实源，由 `startup-theme.test.tsx` 的 parity 断言钉住。
- **自定义标题栏的原生非客户区默认没启用，按钮与拖拽各有兜底**。`Frameless: true` 后系统标题栏没了；`TitleBar.tsx` 的 `--wails-non-client-region` 由 appregion.js 上报给 Go 做原生命中测试，但 v3.1.0 注入的 `window._wails.flags.nonClientRegionTracking` 绑在 `Windows.WebView2CompositionHosting` 上（默认 false，本项目未开）——2026-11-17 真机实测：三个窗口按钮就是普通 `<button>`，点关闭毫无反应，程序关不掉。现状是两条互斥路径：`src/lib/window-controls.ts` 给最小化/最大化/关闭接上 `Window.Minimise/ToggleMaximise/Close`（`Close()` 走完整 `WindowClosing → impl.close() → WM_CLOSE → 注销最后窗口 → PostQuitMessage(0) → OnShutdown 关 SQLite` 链路）；caption 区域另挂 `--wails-draggable: drag` 走 drag.js 的 `wails:drag`，这套无条件启用。开启 `Windows.WebView2CompositionHosting: true` 后原生命中测试会先拦下鼠标，JS 路径收不到 click，不会重复触发；**Win11 Snap Layouts 与原生双击最大化只有那条原生路径能给**，但开这个开关会把 WebView2 切到 DirectComposition hosting，IME、`backdrop-filter`、隐藏启动都得真机复验，别盲开。浏览器调试里 JS 窗口调用静默跳过。原生窗口标题仍不跟路由变（v3.1.0 不订阅 `DocumentTitleChanged`，要动态标题得在 Go 侧调 `window.SetTitle(...)`）；应用内面包屑跟路由。
- **诊断只有 `runtime.log` 一处，且不含同步错误**。`ai:error` 的 `{code,msg,sessionId}` 会追加到数据目录的 `runtime.log`（JSONL，0o600，尽力而为；目录不可写时静默丢弃），界面上原始 `Msg` 也以小字同屏显示。`Send` 的同步失败（空文本、没配置、无凭据、已在跑）只走 toast，不进日志；需要端到端请求/响应级的可观测性得自己接 tracing——模板不假装覆盖。
- 半截回答不落库、工具调用不入库（理由见"AI 模块"）。
- shadcn 组件自带文案硬编码英文：**实测只有一处**，`src/components/ui/` 里 `aria-label`/`title`/`placeholder` 的裸字符串只剩 `sidebar.tsx:287` 与 `:290` 的 `"Toggle Sidebar"`（同一句文案，前者给屏幕阅读器、后者给悬停 tooltip）。早期设计文档举的第二个例子（combobox 搜索框）在本仓库无处可查——`shadcn add` 那 19 个名字里没有 combobox（`components/ui/` 数一下就是 20 个文件）。其余本项目实际用到的组件逐个传了 i18n props，不承诺 100% 覆盖；`src/lib/utils.ts` 只有一行 `export { cn } from "cn"`，那个 `cn` 是 base-nova 选的运行期依赖（一个 `twMerge(clsx(...))` 的替代品），不是本地拼的 clsx，看到它别以为是残留。
- URL 带 `#`（HashRouter 的代价）：v3.1.0 的资源服务没有 SPA 回退，BrowserRouter 在产物里刷新深层路径会 404。
- 同时只允许一轮 AI 生成；第二次的发送被挡成 `validation.failed`，界面上是 toast 而不是排队。
- **改 Go model 字段必须加 migration**（`internal/store/migrations.go`）。`Sync` 会自动加列，但存量行不会自己变；`SeedDefaults` 只补缺失键，改默认值对老用户无效。版本表 `schema_version` 记录当前结构版本；库比代码新时拒绝启动而不是硬跑。
- **偏好存三处，别混用**：主题存 `localStorage["ui-theme"]`（纯 UI，首帧同步脚本要读它）；语言存 SQLite（它影响 Go 侧提示词）；侧栏折衷状态只在本会话有效——`sidebar.tsx` 里那行 cookie 写入是 shadcn 生成物自带的，本项目**不读回**，别以为它持久化了。

### 开源仓库说明

MIT 许可，可自由 fork / 商用 / 闭源。贡献流程见 `CONTRIBUTING.md`，提交前跑 `task check`。GitHub Actions（`.github/workflows/ci.yml`）在 Windows 与 Ubuntu 两个 runner 上跑同一份门禁，含 bindings 重新生成与版本一致性。发布版本由 `VERSION` 单一来源驱动（`CHANGELOG.md` 记录模板自身变更）。改名清单第 10 项的徽章 owner/repo 已由模板作者填成自家地址（`OwnSecurityGuard/wails-ts-ai-template`），你 fork 后替换成自己的仓库。

## 九、测试与门禁

```bash
task check        # 或 wails3 task check；CI 跑的也是这条
```

它展开为：`VERSION` 一致性 → `go test ./internal/... .` → `go vet` → `gofmt -l` → 前端 `typecheck/lint/test/build` → 凭据 grep（生成物里必须无输出）。`.gitattributes` 已锁 `.go` 与 `.sh` 用 LF，避免 Windows 上 gofmt 假阳性与 Linux 上 shebang 失效。要单独跑某一侧见本节下方说明。

Go 侧一律开真实 SQLite（库文件在 `t.TempDir()`），不用内存库——DSN 的 pragma 本身就是被测对象。前端 vitest 5 + jsdom + testing-library，24 个测试文件、128 个用例；mock 缝只有 `@/lib/api` 和 `@/lib/events` 两处（启动防闪、窗口控制、事件契约那几组另 mock 了 `@wailsio/runtime`）。跨语言（中英两棵树）与跨层（前端 ↔ Go）的 parity 测试（`locales.test.ts`、`*_parity_test.go`）钉住"码表、排序键、设置键、DTO JSON 键"四张表，改任何一侧都会红。

**一条命令跑完全部门禁**：`task check`（或 `wails3 task check`）——它调 `scripts/check.sh`，CI 里跑的是同一份脚本。fresh clone 先 `task setup`（装依赖 + 生成 bindings），或让 npm 的 `pre*` 钩子在缺失时自动生成。版本号单一来源是根目录 `VERSION`：`node scripts/sync-version.mjs` 同步到 `build/config.yml`、`frontend/package.json`、`frontend/package-lock.json`；`task check` 会校验无漂移。

**发版**：`task release:check` 校验版本无漂移 + 全部门禁 + 工作树干净 + `v<VERSION>` tag 未占；`task release:build` 依次 clean → check → build → package；`task release:note` 打印剩下的人工步骤。这三个任务都不打 tag、不 push、不上传产物——模板不知道你的远端和发布渠道，外部动作留给维护者。工作树有未提交改动时 `release:check` 会明确失败，不会带着脏树发版。

## 十、设计文档与实施记录

- 设计：`docs/superpowers/specs/2026-11-03-wails3-react-shadcn-template-design.md`
- 计划一（Go 底座，12 个任务，已完成）：`docs/superpowers/plans/2026-11-04-wails3-template-part1-go-foundation.md`
- 计划二（前端与 AI，17 个任务）：`docs/superpowers/plans/2026-11-04-wails3-template-part2-frontend-and-ai.md`
- UI 重设计：`docs/superpowers/specs/2026-11-07-ui-redesign-design.md` / 计划三（10 个任务，自动门全绿，真机手测清单待实机执行）：`docs/superpowers/plans/2026-11-07-ui-redesign.md`

plan 里的"勘误/实测"表格是证据，不是随手写的注释：每条都带文件行号或探针路径，被后续任务取代时会加注说明。改设计前请先读那张表。
