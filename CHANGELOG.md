# Changelog

模板自身的变更记录。基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 SemVer。下游项目请维护自己的 CHANGELOG，不要把业务变更记在这里。

## [Unreleased]

首个开源版本发布前的收尾工作，均已落地：

### Added

- 工作区作为顶层单位（参考 PilotDeck）：会话、数据条目、白盒记忆、技能/工具开关与专属磁盘目录按工作区隔离；schema v2 把存量数据归入默认工作区。
- 全局工作区切换器与「工作区」页：切换/新建/改名/删除、记忆编辑、工具开关、技能说明管理、目录路径复制。
- `workspace_files` 只读工具（含路径穿越与符号链接防护）；工作区记忆与启用的技能注入系统提示词，工具数据范围限定当前工作区。
- GitHub Actions CI（Windows + Ubuntu）与本地/CI 同源的 `task check` 门禁脚本。
- `task setup` 幂等初始化；npm `pre*` 钩子在 bindings 缺失时自动生成。
- `VERSION` 单一版本源与同步脚本；`.nvmrc`、`.env.example`、LICENSE、贡献指南与 GitHub 模板。
- 数据库 `schema_version` 与有序迁移；关窗时等待 AI 轮次收尾；AI 请求超时可配。
- 全局错误边界；侧栏 cookie、偏好存储说明；双语命令面板关键词；`prefers-reduced-motion` 降级。
- 运行期 `ai:error` 追加到数据目录的 `runtime.log`（JSONL），原始 `Msg` 同时在错误横幅里可见。
- 内存 `CredentialStore` 抽象：凭据仍只存在于进程内存，接口不导出、不进绑定、不落库。
- 四类 AI 事件统一带 `sessionId`；`ai:token`/`ai:done` 从裸字符串/void 改为结构体，前端按当前会话过滤事件。
- `ModelFactory` 外层默认套有界 retry/backoff（429/5xx/网络临时错误，最多 3 次；取消、超时、其它 4xx 不重试；不重放流式）。provider 仍是组合根一处选择的单一实现。
- `release:check` / `release:build` / `release:note`：预检复用同一门禁，打 tag 与 push 留给维护者。

### Changed

- 工作区是**应用内的顶层单位，不是原生窗口**：上一版的 `WindowService`/一区一窗已移除，恢复单窗口内 `SetCurrent` 切换（概览/数据/聊天同步重载）。
- 新建工作区改为「名称 + Wails 原生文件夹选择器」：`PickDirectory` 调系统目录弹窗，用户选的绝对路径存进 `workspace.dir`（schema v3 迁移兼容存量区），作为 `workspace_files` 的只读根；工作区页可更改目录。
- 删除工作区**只删数据库记录，不删用户选的目录**；目录的绝对路径/存在性/类型由绑定层 `validateDir` 校验。
- 切换工作区时概览、数据与聊天先清掉上一区的数据再加载。

### Fixed

- 版本同步正则曾把全部依赖版本误改为项目版本，已收敛为只改项目自身两处并加回归测试。
- `BatchDelete` 超过 SQLite 32766 参数上限即失败，现按批删除并返回实际行数。
- 同帧并行工具中失败的一枚芯片停在「正在调用」，现按 callID 全部补成 failed。
- 流式回复缺 `aria-live`、不自动跟随滚动；数据详情行键盘不可达；Dialog/Sheet 关闭按钮裸英文。
- `sync-version.mjs --check` 在 lockfile 单独漂移时会因 `drift` 声明前赋值抛 TDZ 错误，现改为清晰的漂移提示。

## [0.0.1] - 2026-11-07

模板成型版本。以下能力在本版本内完成并留档于 `docs/superpowers/`：

### Added

- Wails3 + React + TypeScript + shadcn/ui 四页骨架（总览 / 数据演示 / 聊天 / 设置），中英双语与主题三态。
- SQLite（xorm + 纯 Go 驱动）数据层、统一错误码与跨语言 parity 测试。
- Eino ADK AI 模块：流式输出、工具调用、取消、OpenAI 兼容端点与本地 mock server。
- UI 重设计：命令面板、Frameless 标题栏、聊天/数据库抽屉化。
- 启动防闪色（隐藏启动 + 首帧主题落地 + 双路径窗口放行）。

### Fixed

- Frameless 窗口按钮无点击处理导致无法关闭程序。
- 浅色主题启动先闪深色底。

### Notes

- 版本号唯一来源是根目录 `VERSION`，镜像到 `build/config.yml` 的 `info.version`、`frontend/package.json` 与 `frontend/package-lock.json` 的项目自身字段。由 `task version:sync` 同步，门禁校验无漂移，不要手改其中一处。（仓库里没有 Go `Version` 变量，也没有 ldflags 注入。）
