# Wails3 模板项目 · 计划一：Go 底座 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 `E:\ai_workspace\wails-ts-ai` 落地 wails3 v3.1.0 React 脚手架，并交付纯 Go 的 SQLite/XORM 数据层与服务层，使 `go test ./...` 全绿、`go build .` 通过、TS 绑定可生成。**注意不要用 `go build ./...`**：模板自带的 `build/ios` 是 `package main` 但 `func main` 只存在于 `//go:build ios` 的 `main_ios.go`，非 iOS 主机上它是个没有 main 的 main 包，`go build ./...` 必然报 `runtime.main_main·f: function main is undeclared in the main package`（实测；`go vet ./...` 与 `go test ./...` 不受影响）。这是上游模板的既有毛病，不是本计划的缺陷，别为它去改 `build/`。

**Architecture:** 组合根 `main.go` 只做装配；`internal/config` 一次性读外部输入；`internal/store` 持有 xorm 单例并按聚合暴露仓储；`internal/service` 是前端唯一可调面，签名一律 `(T, error)` 且错误只携带 `internal/apperr` 码。AI 层与前端在计划二接入。

**Tech Stack:** wails3 v3.1.0 / Go 1.26.10（经 `GOTOOLCHAIN=auto`）/ xorm.io/xorm v1.4.3 / modernc.org/sqlite v1.61.1 / github.com/adrg/xdg v0.5.3。

**依据 spec:** [docs/superpowers/specs/2026-11-03-wails3-react-shadcn-template-design.md](../specs/2026-11-03-wails3-react-shadcn-template-design.md)

---

## 施工前必须知道的环境事实（均已实测）

1. **`GOSUMDB` 必须临时覆盖。** 本机全局 `GOSUMDB=sum.golang.google.cn` 网络不可达，任何 `go get`/`go mod tidy` 会卡在 `verifying module`。所有 go 命令前缀 `GOSUMDB=sum.golang.org`（走 goproxy.cn 中继，校验保留）。计划中每条 go 命令都带这个前缀，不要省略。
2. **`wails3 init` 创建子目录。** 产物落在 `<-d 目录>/<项目名>/`，不会就地铺开。所以 Task 1 需要"生成后上移一层"。
3. **没有 `wails.yaml`。** 构建配置载体是 `build/config.yml` + 生成的 `Taskfile.yml`；`task dev` 展开为 `wails3 dev -config ./build/config.yml -port {{.VITE_PORT}}`，其中 `Taskfile.yml:7` 定义 `VITE_PORT: '{{.WAILS_VITE_PORT | default 9245}}'`（默认仍是 9245，可被 env 覆盖）。
4. **生成物** = `main.go`、`greetservice.go`、`go.mod`(`go 1.26.0`)、`go.sum`、`.gitignore`、`README.md`、`Taskfile.yml`、`build/`、`frontend/`。`.gitignore` 已含 `.wails`/`bin`/`frontend/dist`/`frontend/node_modules`，**不含** `frontend/bindings`（Task 2 追加）。
5. **`//go:embed all:frontend/dist` 要求目录存在且有可匹配文件**，否则整个包编译失败。模板生成的 `.gitignore` 用 `frontend/dist` **排除整目录**，所以 Task 1 提交的树里没有 `frontend/dist`，fresh clone `go build ./...` 直接挂（Task 1 评审实测）。修正在 Task 2 Step 1：改成 `frontend/dist/*` + `!frontend/dist/.gitkeep` 并把 `.gitkeep` 纳入版本控制——git 不允许重新包含被排除目录下的文件，所以必须先把目录规则改成 glob。改完后 `go build`/`go test` 零前置条件；`npm run build` 仍是产出真实前端的步骤，写进 README（Task 12 Step 3）。
6. **Task 1 是带 `-skipgomodtidy` 生成的，所以 `go.sum` 里没有任何 wails 自身条目**，`go build ./...` 报 `missing go.sum entry`。这条在 Task 2 Step 2 的首次 `tidy` 里被修好。**另：`go mod tidy` 会删掉无人 import 的 require，所以 Task 2 必须"先 tidy 后 go get"，反了就把三个新依赖静默抹掉。**
7. **计划一保留 `GreetService` 与官方前端。** 提前删掉会让未被改过的 `App.tsx` 编译失败，破坏"每篇计划交付可运行软件"。计划二一次性替换。
8. `wails3 generate bindings` 的 TS 相关开关是 `-ts`（生成 TypeScript）、`-i`（interfaces 而非 class）、`-time-type string|Date`。

## 本计划交付的文件清单

| 路径 | 责任 |
|---|---|
| `.gitignore`（改） | `frontend/dist` → `frontend/dist/*` + `!frontend/dist/.gitkeep`；追加 `frontend/bindings/`、`*.db`、`*.db-wal`、`*.db-shm` |
| `internal/apperr/apperr.go` | 错误码字典 + `*Error{Code,Msg}` + `Code(err)` |
| `internal/apperr/apperr_test.go` | 码表唯一性与 `Code()` 解包 |
| `internal/config/config.go` | 一次性读 `DataDir`/`DBPath`/`AIAPIKey`，其余包不再碰 xdg/os.Getenv |
| `internal/config/config_test.go` | 目录与 env 回落 |
| `internal/store/dsn.go` | DSN 组装（Task 5 实测后定形） |
| `internal/store/dsn_test.go` | DSN 形态与 `% ? #` 转义的常驻断言（Task 5 用它定形，实测后原探针代码换成断言保留） |
| `internal/store/store.go` | `New(path) (*Store, error)`、`Close()`、三个仓储字段 |
| `internal/store/store_test.go` | WAL/foreign_keys 真生效、Sync 建表 |
| `internal/store/model/*.go` | `Setting`/`ChatSession`/`ChatMessage`/`DemoItem` + Setting 键常量 |
| `internal/store/repo_settings.go` (+`_test.go`) | Get/Set/All/SeedDefaults |
| `internal/store/repo_chat.go` (+`_test.go`) | 会话 CRUD、消息追加、窗口截断、级联删 |
| `internal/store/repo_demo.go` (+`_test.go`) | 分页/排序白名单/搜索/批量删/Summary |
| `internal/store/testutil_test.go` | `newTestStore(t)` 共享助手 |
| `internal/service/settings_service.go` | 语言 + AI 配置读写（不含密钥） |
| `internal/service/demo_service.go` | DemoItem CRUD |
| `internal/service/stats_service.go` | Overview 聚合 |
| `internal/service/service_test.go` | 校验分支返回 apperr 码 |
| `main.go`（改） | 组合根：config → store → services → app → OnShutdown |

---

## Task 1: 落地脚手架并上移到项目根

**Files:**
- Create: `main.go`、`go.mod`、`go.sum`、`greetservice.go`、`README.md`、`Taskfile.yml`、`.gitignore`、`build/**`、`frontend/**`（均由 `wails3 init` 生成后移动）

- [ ] **Step 1: 确认起点是干净的目标状态**

Run（在 `E:\ai_workspace\wails-ts-ai`）:
```bash
ls -a && git log --oneline -1
```
Expected: 只有 `.git`、`docs`，以及一条 `docs: Wails3+React+shadcn 模板项目设计定稿` 提交。若出现 `frontend/`、`go.mod`，说明已有脚手架，**停止并报告**，不要重复 init 覆盖。

- [ ] **Step 2: 在本地临时子目录生成项目**

Run:
```bash
wails3 init -t react -n wails-ts-ai -mod wails-ts-ai -d . -skipgomodtidy
```
Expected: 末行 `✓ Project 'wails-ts-ai' created successfully.`，并打印 `Directory ...\wails-ts-ai\wails-ts-ai`。`-skipgomodtidy` 是因为 tidy 会走不可达的 sumdb；依赖在 Task 2 一次性装。

- [ ] **Step 3: 把产物上移一层**

Run:
```bash
mv wails-ts-ai/.gitignore . && mv wails-ts-ai/* . && rmdir wails-ts-ai && ls
```
Expected: 根目录出现 `build`、`frontend`、`go.mod`、`greetservice.go`、`main.go`、`README.md`、`Taskfile.yml`、`.gitignore`、`docs`。`wails-ts-ai/` 子目录消失。

- [ ] **Step 4: 校验关键事实（不通过就不要继续）**

Run:
```bash
grep -n "go 1.26.0" go.mod && grep -rn "frontend/dist" main.go | head -3 && grep -n "config.yml" Taskfile.yml
```
Expected: 三行都命中——`go 1.26.0`、`//go:embed all:frontend/dist`、`wails3 dev -config ./build/config.yml`。若第三行未命中，说明该版本 dev 配置入口不同，记录真实内容并同步修订 spec §9。

- [ ] **Step 5: 建出 embed 所需空目录并首次提交脚手架**

Run:
```bash
mkdir -p frontend/dist && touch frontend/dist/.gitkeep
git add . && git status --short | head -20
git commit -m "chore: 用 wails3 v3.1.0 react 模板初始化项目

init 产物创建在 <目录>/<项目名> 子目录，已上移到根。frontend/dist 仅为
满足 //go:embed 的占位目录（被 .gitignore 忽略），真实构建产物由
npm run build 生成。"
```
Expected: `git status --short` 里**不应**出现 `frontend/dist`（已被 `.gitignore` 忽略）。提交成功。

---

## Task 2: .gitignore 增补与依赖引入

**Files:**
- Modify: `.gitignore`
- Modify: `go.mod`

- [ ] **Step 1: 修正 `.gitignore` 并追加忽略项**

两件事，第二件是 Task 1 评审补的：

1. **把第 4 行的 `frontend/dist` 改成 `frontend/dist/*`，紧跟一行 `!frontend/dist/.gitkeep`。** 原写法把目录整体排除，而 git **不允许重新包含被排除目录下的文件**（实测：`frontend/dist` + `!frontend/dist/.gitkeep` 下 `.gitkeep` 仍不被 staged；改成 `frontend/dist/*` + 负向规则才 staged）。改完 `git add frontend/dist/.gitkeep`，它必须真的进入版本控制。
   原因：`main.go` 的 `//go:embed all:frontend/dist` 在无匹配文件时**编译失败**，所以 fresh clone 必须天然带一个占位文件。对"给别人 clone 下来改"的模板项目，把这事推给 README 一句话是错的形状；`.gitkeep` 由 `all:` 前缀匹配（它含 dotfile），于是根包 `go build .` 与 `go test ./...` 零前置条件可跑，`npm run build` 依旧只往同目录写产物、不受影响。
2. **末尾追加：**
```
frontend/bindings/
*.db
*.db-wal
*.db-shm
```
理由：bindings 是生成物（spec §3 边界规则 3）；`*.db*` 防止有人把本地库改到仓库内时误提交。

- [ ] **Step 1b: 校验 `.gitkeep` 真被跟踪**

Run:
```bash
git add -A && git status --short | grep "frontend/dist"
```
Expected: 出现 `A  frontend/dist/.gitkeep`。若为空，说明负向规则没生效，**不要继续**，用 `git check-ignore -v frontend/dist/.gitkeep` 看是哪条规则拦的。

- [ ] **Step 2: 先 tidy 修好底座，再引入依赖（顺序不能反）**

`wails3 init` 是带 `-skipgomodtidy` 跑的，所以 Task 1 提交时 `go.sum` 里**一条 wails 自身的哈希都没有**（实测 `grep -c "wailsapp/wails/v3" go.sum` = 0），`go build ./...` 会报 `main.go:9:2: missing go.sum entry for module providing package github.com/wailsapp/wails/v3/pkg/application`。

**为什么必须先 tidy 后 go get：** `go mod tidy` 会**删掉没有任何包 import 的 require**。实测（scratch module，只 `go get github.com/adrg/xdg` 而无源码引用它）：`go get` 后 go.mod 有 `github.com/adrg/xdg v0.5.3 // indirect`，紧接一次 `go mod tidy` 后该行**整条消失**、go.mod 只剩 `module` + `go`。本任务的三个依赖在 Task 3~10 之前都还没有任何 importer，所以"先 go get 再 tidy"会静默把它们全抹掉；而 Step 4 的校验 grep 读的是 **module cache 里的 xorm 源码**、不是 go.mod，于是校验照样"通过"——坏底座就这么带进 Task 3。顺序反过来就没这个问题（Task 3 起有 importer 之后，后续 tidy 会把它们从 indirect 升成直接依赖，属正常）。

Run:
```bash
GOSUMDB=sum.golang.org go mod tidy && go build . && echo BUILD_OK
```
Expected: `BUILD_OK`，无 `missing go.sum entry`。不过就**停止并报告**，别带着坏底座继续。

再 Run:
```bash
GOSUMDB=sum.golang.org go get xorm.io/xorm@v1.4.3 modernc.org/sqlite@v1.61.1 github.com/adrg/xdg@v0.5.3
```
Expected: `go: added ...` 若干行，无 `verifying module` 报错。

- [ ] **Step 3: 校验驱动名兼容性（spec §5 的关键前提）**

Run:
```bash
grep -rn "RegisterDialect\|\"sqlite\"" $(go env GOMODCACHE)/xorm.io/xorm@v1.4.3/dialects/dialect.go | sed -n '1,4p'
```
Expected: 输出含 `"sqlite": {"sqlite3", ...}` 一行，确认 xorm 认 `"sqlite"` 这个名字。若不含，纯 Go 路线的 `xorm.NewEngine("sqlite", dsn)` 不成立，**停止并回到设计层重新选驱动**，不要私自改用 mattn CGO。

- [ ] **Step 4: 确认三个依赖真的还在 go.mod 里（本任务唯一的静默失败点）**

Run:
```bash
grep -E "xorm.io/xorm|modernc.org/sqlite|adrg/xdg" go.mod && go build . && echo BUILD_OK
```
Expected: 三行都在（可以是 `// indirect` 形态，这是此刻没有 importer 的正确表现），并再次 `BUILD_OK`。**本步骤之后直到 Task 3 写出真实 import 之前，任何人都不许再跑 `go mod tidy`。**

- [ ] **Step 5: 提交**

```bash
git add .gitignore go.mod go.sum frontend/dist/.gitkeep
git commit -m "build: 引入 xorm/modernc sqlite/xdg 并忽略生成物

modernc.org/sqlite 在 init() 里 sql.Register(\"sqlite\")，xorm v1.4.3 方言表
同时登记 sqlite/sqlite3/libsql，所以纯 Go 路线无需驱动名 hack。

顺带修 //go:embed 的 clone 可用性：frontend/dist 排除整目录会让 fresh clone
编译失败（git 不允许重新包含被排除目录下的文件），改为 dist/* + 负向保留
.gitkeep；go.sum 缺失项由本次 tidy 补齐。"
```

---

## Task 3: internal/apperr 错误码

**Files:**
- Create: `internal/apperr/apperr.go`
- Test: `internal/apperr/apperr_test.go`

- [ ] **Step 1: 写失败测试**

`internal/apperr/apperr_test.go`:
```go
package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestCodeUnwrapsWrappedError(t *testing.T) {
	err := fmt.Errorf("opening db: %w", New(DBInitFailed, "permission denied"))
	if got := Code(err); got != DBInitFailed {
		t.Fatalf("Code() = %q, want %q", got, DBInitFailed)
	}
}

func TestCodeOnPlainErrorIsEmpty(t *testing.T) {
	if got := Code(errors.New("boom")); got != "" {
		t.Fatalf("Code() on plain error = %q, want empty", got)
	}
}

func TestCodesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range AllCodes() {
		if seen[c] {
			t.Fatalf("duplicate code %q", c)
		}
		seen[c] = true
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `GOSUMDB=sum.golang.org go test ./internal/apperr/`
Expected: 编译失败，`undefined: New` / `undefined: DBInitFailed` / `undefined: AllCodes`。

- [ ] **Step 3: 实现**

`internal/apperr/apperr.go`:
```go
// Package apperr 定义跨语言边界稳定传递的错误码。Go 侧只产码，
// 文案由前端按 t('errors:<code>') 取，未命中时回退 Msg，
// 这样新增错误不会被静默吞掉，双语也不会各写各的。
package apperr

import "errors"

// 码表固定，前端 locales 的 errors.* 必须逐项对齐（计划二有校验用例）。
const (
	DBInitFailed     = "db.init_failed"
	DBNotFound       = "db.not_found"
	SettingsInvalid  = "settings.invalid_key"
	ValidationFailed = "validation.failed"
	AIKeyMissing     = "ai.key_missing"
	AIModelCall      = "ai.model_call_failed"
	AICancelled      = "ai.run_cancelled"
	AIToolFailed     = "ai.tool_failed"
)

func AllCodes() []string {
	return []string{
		DBInitFailed, DBNotFound, SettingsInvalid, ValidationFailed,
		AIKeyMissing, AIModelCall, AICancelled, AIToolFailed,
	}
}

type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func New(code, msg string) *Error { return &Error{Code: code, Msg: msg} }

// Code 解包到第一个 *Error 取码；普通 error 返回空串。
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
```

- [ ] **Step 5: 跑测试确认通过**

Run: `GOSUMDB=sum.golang.org go test ./internal/apperr/ -v`
Expected: 三个测试全 PASS，`ok  	wails-ts-ai/internal/apperr`。

- [ ] **Step 6: 提交**

```bash
git add internal/apperr
git commit -m "feat(apperr): 固定错误码字典与解包取码"
```

---

## Task 4: internal/config

**Files:**
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: 写失败测试**

`internal/config/config_test.go`:
```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDerivesPathsFromAppID(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	// 显式给出 env key，验证它被原样读出（空值路径在下一例覆盖）。
	t.Setenv("WAILS_AI_API_KEY", "sk-test")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := filepath.Join(dir, AppID, "app.db")
	if filepath.Clean(cfg.DBPath) != filepath.Clean(want) {
		t.Errorf("DBPath = %q, want %q", cfg.DBPath, want)
	}
	if cfg.AIAPIKey != "sk-test" {
		t.Errorf("AIAPIKey = %q, want %q", cfg.AIAPIKey, "sk-test")
	}
}

func TestLoadWithoutKeyIsNotAnError(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	os.Unsetenv("WAILS_AI_API_KEY")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("缺 key 不该致命: %v", err)
	}
	if cfg.AIAPIKey != "" {
		t.Errorf("AIAPIKey = %q, want empty", cfg.AIAPIKey)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `GOSUMDB=sum.golang.org go test ./internal/config/`
Expected: `undefined: Load` / `undefined: AppID`。

- [ ] **Step 3: 实现**

`internal/config/config.go`:
```go
// Package config 是唯一读取外部输入（env / 平台目录）的地方。
// 其他包一律接参数，不自个儿去 os.Getenv 或 xdg。
package config

import (
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
)

// AppID 决定数据目录名。模板复用时这一处要和 go.mod module 一起改（见 README）。
const AppID = "wails-ts-ai"

type Config struct {
	DataDir string
	DBPath  string
	// AIAPIKey 只来自环境变量，永不写进 SQLite。
	AIAPIKey string
}

func Load() (Config, error) {
	dir := filepath.Join(xdg.DataHome, AppID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Config{}, err
	}
	return Config{
		DataDir:  dir,
		DBPath:   filepath.Join(dir, "app.db"),
		AIAPIKey: os.Getenv("WAILS_AI_API_KEY"),
	}, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `GOSUMDB=sum.golang.org go test ./internal/config/ -v`
Expected: 两例 PASS。

**如果 `TestLoadDerivesPathsFromAppID` 失败，原因已经查清，不是"Windows 不读 XDG_DATA_HOME"：** `github.com/adrg/xdg@v0.5.3/xdg.go:89` 是 `func init() { Reload() }`，`DataHome` 是**包加载时的一次性快照**；测试里的 `t.Setenv` 跑在 init 之后，所以改环境变量不会反映到 `xdg.DataHome`——**这在 Linux/macOS 上同样成立，不是平台毛病**。而 Windows 侧确实认这个变量（`paths_windows.go:19` `baseDirs.dataHome = pathutil.EnvPath(envDataHome, kf.localAppData)`，env 优先于默认的 `%LOCALAPPDATA%`）。

正确修法（保留断言的强度，别削弱）：测试在 `t.Setenv("XDG_DATA_HOME", dir)` 之后显式调 `xdg.Reload()`，并 `t.Cleanup(func(){ xdg.Reload() })` 复原全局；测试文件因此 import xdg。**不要**改成只断言 `filepath.Base(cfg.DataDir) == AppID`——那等于把"env 覆盖生效"这条真实契约扔掉。也不要为可测性给 `Load()` 加参数（spec §4 要求它是唯一读外部输入的入口，签名 `Load() (Config, error)`）。

顺带一条必须一起处理的副作用：`Load()` 里有 `os.MkdirAll`，若测试没走 Reload，它会在**真实的 `%LOCALAPPDATA%\wails-ts-ai`** 里建目录——测试污染用户目录。用 Reload 之后测试只碰 `t.TempDir()`。

- [ ] **Step 5: 提交**

```bash
git add internal/config
git commit -m "feat(config): 集中解析数据目录与密钥环境变量"
```

---

## Task 5: DSN pragma 形式实测（spec 里唯一标注"待实测"的点）

**Files:**
- Create: `internal/store/dsn.go`
- Test: `internal/store/dsn_test.go`（先写成临时探针，Step 4 换成常驻断言后保留；文件名已不带 probe）

- [ ] **Step 1: 写探针测试**

`internal/store/dsn_test.go`:
```go
package store

import (
	"path/filepath"
	"testing"

	"xorm.io/xorm"

	_ "modernc.org/sqlite"
)

// 两种 DSN 写法：裸路径 vs 三斜线 URI。Windows 绝对路径自带盘符冒号，
// 与 URI 的 scheme 分隔符同形，所以必须实测哪一种是 modernc 真接受的。
func TestProbeDSNForms(t *testing.T) {
	const pragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"

	// 前缀表不含路径：路径必须在每个子测试里现取 t.TempDir()。写成一个测试级
	// dbPath 会让两个子测试共用一个库文件，第二个形式拿到
	// "table probe already exists" 的**假失败**——Task 5 第一次跑就是这么误判的，
	// 各自独立库之后两种形式都 PASS。
	prefixes := map[string]string{"bare": "file:", "uri": "file:///"}

	for name, prefix := range prefixes {
		t.Run(name, func(t *testing.T) {
			slash := filepath.ToSlash(filepath.Join(t.TempDir(), "probe.db"))
			dsnStr := prefix + slash + pragmas

			engine, err := xorm.NewEngine("sqlite", dsnStr)
			if err != nil {
				t.Fatalf("NewEngine: %v", err)
			}
			defer engine.Close()

			if _, err := engine.Exec("CREATE TABLE probe (id INTEGER PRIMARY KEY, name TEXT)"); err != nil {
				t.Fatalf("exec: %v", err)
			}
			assertPragma(t, engine, "journal_mode", "wal")
			assertPragma(t, engine, "foreign_keys", "1")
		})
	}
}

func assertPragma(t *testing.T, engine *xorm.Engine, key, want string) {
	t.Helper()
	// Query 而非 QueryInterface（后者返回 []map[string]any，string(v) 编译不过）
	rows, err := engine.Query("PRAGMA " + key)
	if err != nil {
		t.Fatalf("pragma %s: %v", key, err)
	}
	for _, v := range rows[0] {
		if got := string(v); got != want {
			t.Fatalf("PRAGMA %s = %q, want %q", key, got, want)
		}
	}
}
```

- [ ] **Step 2: 跑探针并记录结论**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/ -run TestProbeDSNForms -v`

三种结果，对应三种做法：
- **两种都 PASS** → 选 `bare`（更短）；`uri` 也留作注释里的备选。

**实测结论（已执行，走的是第一条分支）：** 两种形式在 `modernc.org/sqlite v1.61.1` + `xorm v1.4.3` 下都能连库，`PRAGMA journal_mode` 返回 `"wal"`、`PRAGMA foreign_keys` 返回 `"1"`，盘符冒号不构成歧义。已选定 **bare**（`file:<路径>?_pragma=`），Task 6 与计划二都依赖这一形式。前提是先修掉上面两处探针自身的 bug。
- **只一种 PASS** → 用它。
- **两种都 FAIL** → **停止，向用户报告**。不要为了让测试绿而改用 CGO 驱动（用户已明确选纯 Go），也不要删掉 pragma 断言假装通过。

- [ ] **Step 3: 实现 `dsn.go`**

用 Step 2 胜出的形式，把模板固定下来（下面按 `bare` 胜出书写；若是 `uri`，只改 `file:` 那一行）：
```go
package store

import (
	"fmt"
	"path/filepath"
)

// dsn 组装 sqlite 连接串。WAL 让读不阻塞写，busy_timeout 避免并发下直接报错，
// foreign_keys 必须显式开启（sqlite 默认关）。
// 实测结论（Task 5）：modernc.org/sqlite v1.61.1 在 Windows 绝对路径上接受
// file:<盘符>/<路径>?_pragma= 形式；journal_mode 断言为 "wal"。
func dsn(path string) string {
	const pragmas = "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	return fmt.Sprintf("file:%s?%s", filepath.ToSlash(path), pragmas)
}
```

- [ ] **Step 4: 用真实函数替换探针**

`internal/store/dsn_test.go` 整个文件内容替换为：
```go
package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDSNShape(t *testing.T) {
	got := dsn(filepath.Join(t.TempDir(), "app.db"))
	if !strings.HasPrefix(got, "file:") {
		t.Errorf("dsn = %q, want file: prefix", got)
	}
	for _, want := range []string{"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)"} {
		if !strings.Contains(got, want) {
			t.Errorf("dsn = %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "\\") {
		t.Errorf("dsn = %q, 反斜杠未转正斜线", got)
	}
}
```

- [ ] **Step 5: 跑测试确认通过并提交**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/ -v`
Expected: `TestDSNShape` PASS（Task 6 会补上真实库断言）。
```bash
git add internal/store
git commit -m "feat(store): 固化 sqlite DSN 组装（实测过 pragma 形式）

Windows 盘符冒号与 URI scheme 同形，裸路径与三斜线两种写法实测后选定其一。"
```

---

## Task 6: store.New + 四个 model + 真实库断言

**Files:**
- Create: `internal/store/store.go`
- Create: `internal/store/model/setting.go`、`chat.go`、`demo.go`
- Create: `internal/store/testutil_test.go`
- Test: `internal/store/store_test.go`

- [ ] **Step 1: 写 model**

`internal/store/model/setting.go`:
```go
package model

import "time"

// Setting 键名常量。Go 与前端引用同一份字符串（计划二前端有 parity 测试）。
const (
	KeyLanguage    = "ui.language"
	KeyAIBaseURL   = "ai.base_url"
	KeyAIModel     = "ai.model"
	KeyAITemp      = "ai.temperature"
	KeyAIContextN  = "ai.context_window"
	DefaultLang    = "zh-CN"
	DefaultBaseURL = "https://api.openai.com/v1"
	DefaultModel   = "gpt-4o-mini"
	DefaultTemp    = "0.7"
	DefaultContext = "20"
)

type Setting struct {
	Key       string    `xorm:"pk 'key'" json:"key"`
	Value     string    `xorm:"'value'" json:"value"`
	UpdatedAt time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}
```

`internal/store/model/chat.go`:
```go
package model

import "time"

type ChatSession struct {
	ID        int64     `xorm:"pk autoincr 'id'" json:"id"`
	Title     string    `xorm:"'title'" json:"title"`
	Model     string    `xorm:"'model'" json:"model"`
	CreatedAt time.Time `xorm:"created 'created_at'" json:"createdAt"`
	UpdatedAt time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}

type ChatMessage struct {
	ID        int64     `xorm:"pk autoincr 'id'" json:"id"`
	SessionID int64     `xorm:"index 'session_id'" json:"sessionId"`
	Role      string    `xorm:"'role'" json:"role"`
	Content   string    `xorm:"TEXT 'content'" json:"content"`
	ToolName  string    `xorm:"'tool_name'" json:"toolName"`
	CreatedAt time.Time `xorm:"created 'created_at'" json:"createdAt"`
}
```

`internal/store/model/demo.go`:
```go
package model

import "time"

type DemoItem struct {
	ID        int64     `xorm:"pk autoincr 'id'" json:"id"`
	Name      string    `xorm:"'name'" json:"name"`
	Price     float64   `xorm:"'price'" json:"price"`
	Quantity  int       `xorm:"'quantity'" json:"quantity"`
	CreatedAt time.Time `xorm:"created 'created_at'" json:"createdAt"`
	UpdatedAt time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}
```

- [ ] **Step 2: 写共享测试助手**

`internal/store/testutil_test.go`:
```go
package store

import (
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return s
}
```

- [ ] **Step 3: 写失败测试**

`internal/store/store_test.go`:
```go
package store

import (
	"path/filepath"
	"testing"
)

func TestNewCreatesAllTables(t *testing.T) {
	s := newTestStore(t)

	for _, table := range []string{"setting", "chat_session", "chat_message", "demo_item"} {
		ok, err := s.engine.IsTableExist(table)
		if err != nil {
			t.Fatalf("IsTableExist(%s): %v", table, err)
		}
		if !ok {
			t.Errorf("表 %s 未建出", table)
		}
	}
}

func TestNewActuallyAppliesPragmas(t *testing.T) {
	s := newTestStore(t)

	// 用 Query 不用 QueryInterface：engine.go:1199 的 QueryInterface 返回
	// []map[string]any，对 any 直接 string(v) 编译不过（Task 5 实测踩过）。
	// Query 返回 []map[string][]byte，string(v) 才是原始字节文本。
	rows, err := s.engine.Query("PRAGMA journal_mode")
	if err != nil {
		t.Fatalf("pragma: %v", err)
	}
	for _, v := range rows[0] {
		if got := string(v); got != "wal" {
			t.Fatalf("journal_mode = %q, want wal（DSN pragma 没生效）", got)
		}
	}
}

func TestNewRejectsBadPath(t *testing.T) {
	// 指向一个不存在的父目录：建库必须失败并返回 apperr 码，而不是半死状态。
	// 不用盘符路径：POSIX 下反斜杠只是普通文件名字符，Linux 实测 SQLite 会在
	// cwd 建出名为 Z:\definitely\not\here\app.db 的库并返回成功，既断言不到
	// 失败又污染包源码目录。不存在的父目录在所有平台都必然打不开。
	_, err := New(filepath.Join(t.TempDir(), "no-such-dir", "app.db"))
	if err == nil {
		t.Fatal("期望建库失败")
	}
	if CodeOf(err) != "db.init_failed" {
		t.Errorf("CodeOf(err) = %q, want db.init_failed", CodeOf(err))
	}
}
```

- [ ] **Step 4: 跑测试确认失败**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/`
Expected: `undefined: New` / `undefined: Store` / `undefined: CodeOf`。

- [ ] **Step 5: 实现 `store.go`**

```go
// Package store 持有唯一的 xorm 引擎，并按聚合暴露仓储。
// 引擎不外泄：调用方只能拿到 Store 上的三个仓储字段。
package store

import (
	"xorm.io/xorm"

	"wails-ts-ai/internal/apperr"
	"wails-ts-ai/internal/store/model"

	_ "modernc.org/sqlite"
)

type Store struct {
	engine   *xorm.Engine
	Settings *SettingsRepo
	Chat     *ChatRepo
	Demo     *DemoRepo
}

// CodeOf 把 apperr 码取出来，供测试与服务层复用。
func CodeOf(err error) string { return apperr.Code(err) }

func New(dbPath string) (*Store, error) {
	engine, err := xorm.NewEngine("sqlite", dsn(dbPath))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if err := engine.Sync(
		new(model.Setting),
		new(model.ChatSession),
		new(model.ChatMessage),
		new(model.DemoItem),
	); err != nil {
		engine.Close()
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	s := &Store{
		engine:   engine,
		Settings: &SettingsRepo{engine: engine},
		Chat:     &ChatRepo{engine: engine},
		Demo:     &DemoRepo{engine: engine},
	}
	if err := s.Settings.SeedDefaults(); err != nil {
		engine.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.engine.Close() }
```
本步会因 `SettingsRepo`/`ChatRepo`/`DemoRepo` 未定义而仍不通过——Task 7~9 逐个补上。**Task 6 的提交推迟到 Task 9 之后**（见 Task 9 Step 5），因为 model 与 repo 互相依赖，切不出单独可编译的中间态。

- [ ] **Step 6: 记下这一步的真实状态再继续**

Run: `GOSUMDB=sum.golang.org go build ./internal/store/ 2>&1 | head -5`
Expected: 报 `undefined: SettingsRepo` 之类。这是预期的，不是回归；Task 7 补第一个仓储。

---

## Task 7: SettingsRepo

**Files:**
- Create: `internal/store/repo_settings.go`
- Test: `internal/store/repo_settings_test.go`

- [ ] **Step 1: 写失败测试**

`internal/store/repo_settings_test.go`:
```go
package store

import (
	"regexp"
	"sort"
	"testing"

	"wails-ts-ai/internal/store/model"
)

func TestSeedDefaultsIsIdempotent(t *testing.T) {
	s := newTestStore(t)

	first, err := s.Settings.All()
	if err != nil {
		t.Fatalf("All(): %v", err)
	}
	if len(first) != 5 {
		t.Errorf("默认键 = %d 个, want 5", len(first))
	}
	// 再建一次（同一库）不应覆盖用户改过的值。
	if err := s.Settings.Set(model.KeyLanguage, "en-US"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := s.Settings.SeedDefaults(); err != nil {
		t.Fatalf("二次 SeedDefaults: %v", err)
	}
	got, err := s.Settings.Get(model.KeyLanguage)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "en-US" {
		t.Errorf("二次 seed 后 language = %q, want en-US（seed 把用户设置冲回了默认值）", got)
	}
	untouched, err := s.Settings.Get(model.KeyAIModel)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if untouched != model.DefaultModel {
		t.Errorf("没被改过的键 = %q, want %q", untouched, model.DefaultModel)
	}
}

func TestSetOverwritesAndGetMissingIsEmpty(t *testing.T) {
	s := newTestStore(t)

	if err := s.Settings.Set(model.KeyLanguage, "en-US"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := s.Settings.Get(model.KeyLanguage)
	if err != nil || got != "en-US" {
		t.Fatalf("Get = %q,%v; want en-US", got, err)
	}

	missing, err := s.Settings.Get("no.such.key")
	if err != nil {
		t.Fatalf("读不存在的键不该报错: %v", err)
	}
	if missing != "" {
		t.Errorf("missing = %q, want empty", missing)
	}
}

func TestSetRejectsUnknownKey(t *testing.T) {
	s := newTestStore(t)

	err := s.Settings.Set("evil.key", "x")
	if err == nil || CodeOf(err) != "settings.invalid_key" {
		t.Fatalf("Set(未知键) err = %v, want settings.invalid_key", err)
	}
}

func TestSetEmptyValueActuallyClears(t *testing.T) {
	s := newTestStore(t)

	if err := s.Settings.Set(model.KeyAIModel, ""); err != nil {
		t.Fatalf("Set(空值): %v", err)
	}
	got, err := s.Settings.Get(model.KeyAIModel)
	if err != nil || got != "" {
		t.Errorf("清空后 Get = %q,%v; want 空字符串", got, err)
	}
}

func TestAllIsSortedByKey(t *testing.T) {
	s := newTestStore(t)

	rows, err := s.Settings.All()
	if err != nil {
		t.Fatalf("All(): %v", err)
	}
	var keys []string
	for _, row := range rows {
		keys = append(keys, row.Key)
	}
	if !sort.StringsAreSorted(keys) {
		t.Errorf("All() 行序 = %v，未按 key 排序（map 插入顺序会让前端设置页每次启动随机排序）", keys)
	}
}

// defaults 就是"密钥永不入库"那条线：Set 只认它，所以它一旦出现密钥类键名，
// 模板用户就会被教成把 secret 明文写进 SQLite。
func TestDefaultsWhitelistCarriesNoSecretKeys(t *testing.T) {
	secretish := regexp.MustCompile(`(?i)api.?key|secret|token|password|credential`)
	for key := range defaults {
		if secretish.MatchString(key) {
			t.Errorf("defaults 含疑似密钥键名 %q：AI 密钥只能来自 WAILS_AI_API_KEY 环境变量", key)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/ -run TestSeed`
Expected: `SettingsRepo` 未定义（Task 6 Step 5 遗留）→ 编译失败。

> **Task 7~9 的验证路线（实施时定下的，别再临场发明）**：`store.go` 同时引用三个仓储类型，所以 Task 7 完成时 `ChatRepo`/`DemoRepo` 仍未定义、Task 8 完成时 `DemoRepo` 仍未定义——**在仓库里 `go test ./internal/store/` 要到 Task 9 Step 3 才可能跑通**。因此 Task 7、8 的 Step 4 这样验：把 `internal/` + `go.mod` + `go.sum` 拷到仓库外的临时目录，在拷贝里加一个 `stub_repos_test.go`（`_test.go` 后缀保证它进不了正式构建），只定义尚未拥有的那两个空壳 `type ChatRepo struct{ engine *xorm.Engine }` / `type DemoRepo struct{ engine *xorm.Engine }`，然后在拷贝里跑真实仓储代码。空壳只缺方法、不缺行为，所以这个结果可信；Task 9 之后再用仓库内的完整套件复跑一次作准。实测记录：Task 7 用这条路 Windows 8/8 PASS、WSL CentOS9（`GOOS=linux CGO_ENABLED=0` 交叉编译后运行）8/8 PASS。

- [ ] **Step 3: 实现**

`internal/store/repo_settings.go`:
```go
package store

import (
	"xorm.io/xorm"

	"wails-ts-ai/internal/apperr"
	"wails-ts-ai/internal/store/model"
)

type SettingsRepo struct{ engine *xorm.Engine }

var defaults = map[string]string{
	model.KeyLanguage:   model.DefaultLang,
	model.KeyAIBaseURL:  model.DefaultBaseURL,
	model.KeyAIModel:    model.DefaultModel,
	model.KeyAITemp:     model.DefaultTemp,
	model.KeyAIContextN: model.DefaultContext,
}

// SeedDefaults 只插入缺失键，已有值一律保留——否则用户改过的设置会被每次启动冲掉。
func (r *SettingsRepo) SeedDefaults() error {
	for k, v := range defaults {
		exist, err := r.engine.Where("`key` = ?", k).Exist(new(model.Setting))
		if err != nil {
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
		if exist {
			continue
		}
		if _, err := r.engine.Insert(&model.Setting{Key: k, Value: v}); err != nil {
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
	}
	return nil
}

func (r *SettingsRepo) Get(key string) (string, error) {
	var row model.Setting
	ok, err := r.engine.Where("`key` = ?", key).Get(&row)
	if err != nil {
		return "", apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !ok {
		return "", nil
	}
	return row.Value, nil
}

func (r *SettingsRepo) Set(key, value string) error {
	if _, known := defaults[key]; !known {
		return apperr.New(apperr.SettingsInvalid, "unknown setting key: "+key)
	}
	// 必须点名 Cols("value")：xorm 的 Update 跳过零值字符串字段，
	// 否则 Set(key, "") 只改 updated_at、值原样留着却返回 nil（实测）。
	updated, err := r.engine.Where("`key` = ?", key).Cols("value").Update(&model.Setting{Value: value})
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if updated == 0 {
		if _, err := r.engine.Insert(&model.Setting{Key: key, Value: value}); err != nil {
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
	}
	return nil
}

func (r *SettingsRepo) All() ([]*model.Setting, error) {
	var rows []*model.Setting
	// 必须 Asc("key")：SeedDefaults 按 map 顺序插入，不点名则每次启动行序都不一样
	// （实测 30 个新库出 5 种顺序），前端设置页会拿到随机列表。
	if err := r.engine.Asc("key").Find(&rows); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return rows, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/ -run TestSeed -v && GOSUMDB=sum.golang.org go test ./internal/store/ -run TestSet -v`
Expected: 三例 PASS。仓库内跑不通（`ChatRepo`/`DemoRepo` 还没定义），按 Step 2 后的验证路线在仓库外拷贝里跑。

> **代码质量评审勘误（已实施，实测依据）**——三条都是先在拷贝里复现、修完再复跑、并做变异验算的：
> 1. `Set(key, "")` 原本静默失效。xorm 的 `Update` 跳过零值字符串列，实测 SQL 只剩 `SET updated_at = ?`，RowsAffected=1 于是连 Insert 兜底都不触发，方法返回 nil 而旧值原样留着（`before="gpt-4o-mini" after="gpt-4o-mini"`）。修法是点名 `Cols("value")`；实测修后 `after=""`，且 `updated` 标签照常刷新（`22:46:47 → 22:46:49`）。不要用 map 形式：`Update(map[string]any{"value":""})` 生成 `UPDATE  SET ...` 直接语法错。新增 `TestSetEmptyValueActuallyClears` 锁住，去掉 `Cols` 即红。
> 2. `All()` 无 `ORDER BY`，而行序由 `SeedDefaults` 的 map 迭代顺序决定。实测 30 个新库出 5 种顺序、30/30 非升序，前端设置页每次启动拿到不同列表。修法 `Asc("key")`（与 Task 8/9 显式排序一致）。新增 `TestAllIsSortedByKey`，去掉 `Asc` 后 `-count=20` 必红。
> 3. `defaults` 白名单同时是"密钥永不入库"那条线，原先无人看守：在拷贝里加一行 `defaults["ai.api_key"] = ""` 就能把明文密钥写进库，而 Task 11 Step 2b 只 grep `frontend/bindings/`，看不到 store 侧。新增 `TestDefaultsWhitelistCarriesNoSecretKeys`（`(?i)api.?key|secret|token|password|credential`），注入密钥类键名即红。
>
> 采纳但不在本 Task 改的：① 写失败统一报 `db.init_failed`，码表冻结不动，改的是计划二的中文文案（写成"数据库操作失败"这种能覆盖写的措辞），记进 Task 12 交接；顺带发现 spec 的码表漏了 `validation.failed`（`apperr.go:13` 和 Task 10 都会产），计划二补 locales 时要带上。② `Insert` 兜底在并发下会撞 UNIQUE（实测 200 轮 173 轮报错），但没有入口会删设置行，不可达，不加事务。

> 评审勘误（已实施）：`TestSeedDefaultsIsIdempotent` 原本只重跑一次 seed 然后断言值等于默认值——这断不出它注释里承诺的"不覆盖用户改过的值"（把 `SeedDefaults` 改成 upsert-everything 照样 PASS）。现在先 `Set` 成 `en-US` 再二次 seed，断言它仍是 `en-US`，并顺带断言没被改过的键保持默认。变异验算：upsert 版 `SeedDefaults` → `二次 seed 后 language = "zh-CN", want en-US`；去掉 `if exist { continue }` → `UNIQUE constraint failed: setting.key`。两条都能红，基线 Windows/WSL 各 8/8 PASS。

---

## Task 8: ChatRepo

**Files:**
- Create: `internal/store/repo_chat.go`
- Test: `internal/store/repo_chat_test.go`

- [ ] **Step 1: 写失败测试**

`internal/store/repo_chat_test.go`:
```go
ppackage store

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"wails-ts-ai/internal/store/model"
)

func TestAppendAndRecentReturnsChronologicalOrder(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("测试", "gpt-4o-mini")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := s.Chat.AppendMessage(id, "user", fmt.Sprintf("m%d", i), ""); err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}

	// 窗口取最近 3 条，但返回顺序必须是时间正序——AI 上下文倒着喂是典型 bug。
	got, err := s.Chat.RecentMessages(id, 3)
	if err != nil {
		t.Fatalf("RecentMessages: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	want := []string{"m2", "m3", "m4"}
	for i, m := range got {
		if m.Content != want[i] {
			t.Errorf("got[%d] = %s, want %s", i, m.Content, want[i])
		}
	}
}

func TestDeleteSessionRemovesMessages(t *testing.T) {
	s := newTestStore(t)
	id, _ := s.Chat.CreateSession("临时", "m")
	if _, err := s.Chat.AppendMessage(id, "assistant", "hi", "current_time"); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	before, _ := s.Chat.CountMessages()
	if err := s.Chat.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	after, _ := s.Chat.CountMessages()
	if after != before-1 {
		t.Errorf("消息数 %d→%d, 级联删没生效", before, after)
	}
	if _, err := s.Chat.RecentMessages(id, 10); err == nil {
		t.Error("已删会话读历史应当报错")
	}
}

// DeleteSession 只该删自己会话的消息。单会话的用例测不出这件事：
// WHERE 写成 !=、或换成别的列，只有存在第二个会话时才暴露。
func TestDeleteSessionLeavesOtherSessionsIntact(t *testing.T) {
	s := newTestStore(t)
	a, err := s.Chat.CreateSession("A", "m")
	if err != nil {
		t.Fatalf("CreateSession(A): %v", err)
	}
	b, err := s.Chat.CreateSession("B", "m")
	if err != nil {
		t.Fatalf("CreateSession(B): %v", err)
	}
	for _, id := range []int64{a, b} {
		if _, err := s.Chat.AppendMessage(id, "user", "keep", ""); err != nil {
			t.Fatalf("AppendMessage(%d): %v", id, err)
		}
	}

	if err := s.Chat.DeleteSession(a); err != nil {
		t.Fatalf("DeleteSession(A): %v", err)
	}

	left, err := s.Chat.RecentMessages(b, 10)
	if err != nil {
		t.Fatalf("RecentMessages(B): %v", err)
	}
	if len(left) != 1 {
		t.Errorf("删 A 之后 B 的消息数 = %d, want 1", len(left))
	}
	if total, _ := s.Chat.CountMessages(); total != 1 {
		t.Errorf("总消息数 = %d, want 1", total)
	}
}

func TestDeleteMissingSessionReturnsCode(t *testing.T) {
	s := newTestStore(t)
	err := s.Chat.DeleteSession(9999)
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("DeleteSession(不存在) err = %v, want db.not_found", err)
	}
}

// 会话删掉后追加必须报错，而且不能留下无主消息。
func TestAppendToDeletedSessionReturnsCodeAndLeavesNoOrphan(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("临时", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.Chat.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	before, _ := s.Chat.CountMessages()

	_, err = s.Chat.AppendMessage(id, "user", "hi", "")
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("AppendMessage(已删会话) err = %v, want db.not_found", err)
	}
	if after, _ := s.Chat.CountMessages(); after != before {
		t.Errorf("消息数 %d→%d, 报错的同时不该留下无主消息", before, after)
	}
}

// 并发追加与删除的无主消息回归。Exist→Insert→touch 各自成事务的旧写法，
// 实测 60 轮里 41 轮留下孤儿消息；改成"两条写语句同事务 + 核对 touch 影响行"后 0/60。
// 用多轮而不是单次：交错窗口只有一条语句那么宽，能否命中靠调度。
func TestConcurrentAppendAndDeleteLeavesNoOrphans(t *testing.T) {
	const rounds = 10
	const appenders = 3

	for round := 0; round < rounds; round++ {
		s := newTestStore(t)
		id, err := s.Chat.CreateSession("r", "m")
		if err != nil {
			t.Fatalf("round %d CreateSession: %v", round, err)
		}

		var wg sync.WaitGroup
		deadline := time.Now().Add(20 * time.Millisecond)
		for w := 0; w < appenders; w++ {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				for i := 0; time.Now().Before(deadline); i++ {
					// 会话被删之后的 db.not_found 是预期结果，这里要盯的是库里的残留行。
					if _, err := s.Chat.AppendMessage(id, "user", fmt.Sprintf("w%d-%d", worker, i), ""); err != nil && CodeOf(err) != "db.not_found" {
						t.Errorf("round %d AppendMessage: %v", round, err)
					}
				}
			}(w)
		}
		time.Sleep(10 * time.Millisecond)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Chat.DeleteSession(id); err != nil && CodeOf(err) != "db.not_found" {
				t.Errorf("round %d DeleteSession: %v", round, err)
			}
		}()
		wg.Wait()

		rows, err := s.engine.Query("select count(*) as n from chat_message where session_id not in (select id from chat_session)")
		if err != nil {
			t.Fatalf("round %d 孤儿查询: %v", round, err)
		}
		var orphans int
		if _, err := fmt.Sscanf(string(rows[0]["n"]), "%d", &orphans); err != nil {
			t.Fatalf("round %d 孤儿计数解析: %v", round, err)
		}
		if orphans != 0 {
			t.Fatalf("round %d 留下 %d 条无主消息", round, orphans)
		}
	}
}

// touch 是 ListSessions"按最近活动排序"的唯一依据。它静默失效（去掉 Cols、
// 或影响 0 行）不会报错，只能直接比时间。DATETIME 只到秒，所以必须跨一秒才看得出前移。
func TestAppendAdvancesSessionUpdatedAt(t *testing.T) {
	s := newTestStore(t)
	a, err := s.Chat.CreateSession("A", "m")
	if err != nil {
		t.Fatalf("CreateSession(A): %v", err)
	}
	b, err := s.Chat.CreateSession("B", "m")
	if err != nil {
		t.Fatalf("CreateSession(B): %v", err)
	}

	var before model.ChatSession
	if _, err := s.engine.ID(a).Get(&before); err != nil {
		t.Fatalf("Get(A): %v", err)
	}
	if _, err := s.Chat.AppendMessage(a, "user", "x", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := s.Chat.AppendMessage(a, "user", "y", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}

	var afterA, afterB model.ChatSession
	if _, err := s.engine.ID(a).Get(&afterA); err != nil {
		t.Fatalf("Get(A): %v", err)
	}
	if _, err := s.engine.ID(b).Get(&afterB); err != nil {
		t.Fatalf("Get(B): %v", err)
	}
	if !afterA.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("A.updated_at 未前移: %v → %v", before.UpdatedAt, afterA.UpdatedAt)
	}
	if afterA.Title != "A" || afterA.Model != "m" {
		t.Errorf("touch 动了别的列: title=%q model=%q", afterA.Title, afterA.Model)
	}

	// 只该动被追加的那个会话：条件从 Insert 语句间漏到 UPDATE 上时，这里会先炸。
	var bNow model.ChatSession
	if _, err := s.engine.ID(b).Get(&bNow); err != nil {
		t.Fatalf("Get(B): %v", err)
	}
	if !bNow.UpdatedAt.Equal(afterB.UpdatedAt) {
		t.Errorf("B.updated_at 被 A 的追加动了: %v → %v", afterB.UpdatedAt, bNow.UpdatedAt)
	}
}

func TestRecentMessagesFallsBackToDefaultWindow(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := s.Chat.AppendMessage(id, "user", fmt.Sprintf("m%d", i), ""); err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}
	// limit<=0 回落到 model.DefaultContext（"20"），不是 0 条也不是 1 条。
	for _, limit := range []int{0, -1} {
		got, err := s.Chat.RecentMessages(id, limit)
		if err != nil {
			t.Fatalf("RecentMessages(limit=%d): %v", limit, err)
		}
		if len(got) != 5 {
			t.Errorf("RecentMessages(limit=%d) = %d 条, want 5", limit, len(got))
		}
	}
}

func TestRenameSessionNotFoundReturnsCode(t *testing.T) {
	s := newTestStore(t)
	err := s.Chat.RenameSession(9999, "x")
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("RenameSession err = %v, want db.not_found", err)
	}
}

func TestRenameEmptyTitleClears(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("原标题", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.Chat.RenameSession(id, ""); err != nil {
		t.Fatalf("RenameSession(空标题): %v", err)
	}
	rows, err := s.Chat.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("会话数 = %d, want 1", len(rows))
	}
	if rows[0].Title != "" {
		t.Errorf("清空标题后 Title = %q, want 空字符串", rows[0].Title)
	}
}

func TestListSessionsNewestFirstOnSameSecond(t *testing.T) {
	s := newTestStore(t)
	var ids []int64
	for i := 0; i < 3; i++ {
		id, err := s.Chat.CreateSession(fmt.Sprintf("s%d", i), "m")
		if err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		ids = append(ids, id)
	}
	rows, err := s.Chat.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	// 三个会话在同一秒内建完（updated_at 只到秒），键值全相等，
	// 必须靠 id 兜底成"最新在前"；只写 Desc("updated_at") 时实测退化成 id 升序。
	got := make([]int64, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.ID)
	}
	if want := fmt.Sprint([]int64{ids[2], ids[1], ids[0]}); fmt.Sprint(got) != want {
		t.Errorf("ListSessions 顺序 = %v, want %s", got, want)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/ -run TestAppend`
Expected: 编译失败（`ChatRepo` 未定义）。仓库内整包跑不通（`DemoRepo` 还没定义），按 Task 7 Step 2 后的验证路线在仓库外拷贝里跑。

- [ ] **Step 3: 实现**

`internal/store/repo_chat.go`:
```go
ppackage store

import (
	"strconv"

	"xorm.io/xorm"

	"wails-ts-ai/internal/apperr"
	"wails-ts-ai/internal/store/model"
)

type ChatRepo struct{ engine *xorm.Engine }

func (r *ChatRepo) CreateSession(title, modelName string) (int64, error) {
	row := &model.ChatSession{Title: title, Model: modelName}
	if _, err := r.engine.Insert(row); err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return row.ID, nil
}

func (r *ChatRepo) ListSessions() ([]*model.ChatSession, error) {
	var rows []*model.ChatSession
	// 必须补 Desc("id") 作并列兜底：updated_at 只到秒，同一秒里建的会话按键名比不出大小，
	// SQLite 对相等的 ORDER BY 键不保证次序（实测 12 个新库出过 2 种顺序，含 [4 1 2 3]），
	// 而且纯 updated_at 排序在同秒下实际退化成 id 升序——最新的会话会排在最后。
	err := r.engine.Desc("updated_at").Desc("id").Find(&rows)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return rows, nil
}

func (r *ChatRepo) RenameSession(id int64, title string) error {
	// 必须点名 Cols("title")：xorm 的 Update 跳过零值字符串列，
	// 不点名的话 RenameSession(id, "") 只刷 updated_at、标题原样留着却返回 nil。
	updated, err := r.engine.ID(id).Cols("title").Update(&model.ChatSession{Title: title})
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if updated == 0 {
		return apperr.New(apperr.DBNotFound, "session not found")
	}
	return nil
}

// DeleteSession 显式两步删而不依赖 FK 级联：foreign_keys 开关依赖连接串，
// 模板不该把数据完整性押在一个 DSN 参数上。
func (r *ChatRepo) DeleteSession(id int64) error {
	session := r.engine.NewSession()
	defer session.Close()
	// 必须显式 Begin：NewSession 出来是 isAutoCommit=true（session.go:119），
	// 不 Begin 时两条 DELETE 各自成事务，中间崩就留下无主消息；
	// 而 Commit() 在 isAutoCommit 时直接返回 nil（session_tx.go:44 的守卫），
	// 光写 Commit 看着像事务、其实什么都没做。
	if err := session.Begin(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if _, err := session.Where("session_id = ?", id).Delete(new(model.ChatMessage)); err != nil {
		session.Rollback()
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	affected, err := session.ID(id).Delete(new(model.ChatSession))
	if err != nil {
		session.Rollback()
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	// 会话行影响 0 行就是不存在，报错而不是静默成功——和 RenameSession 保持一致。
	if affected == 0 {
		session.Rollback()
		return apperr.New(apperr.DBNotFound, "session not found")
	}
	// Commit 的错误必须包装：xorm 原样透传驱动错误（session_tx.go:49），
	// 裸 error 过 Wails 的序列化边界只剩 {}，前端拿不到 code。
	// 这里不补 Rollback：Commit 在真正调 tx.Commit 之前就把 isCommitedOrRollbacked 置真
	// （session_tx.go:46），之后再 Rollback 只会被 32 行的守卫吞掉返回 nil，是假清理。
	if err := session.Commit(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	return nil
}

// AppendMessage 把消息和会话的 updated_at 一起写入（ListSessions 靠它按最近活动排序）。
//
// 这个结构是实测出来的，改之前请读完：
//   - 存在性检查放在事务外。挪进去后并发删除会爆发 "database is locked (517)"
//     （实测 60 轮 3865 次）：deferred 事务因读操作拿到 SHARED 锁，再想升写时撞上
//     别的写者已提交，WAL 直接返回 BUSY_SNAPSHOT，而 busy_timeout 对这种锁升级死锁不重试。
//     事务里只放写语句，第一条 INSERT 就去取 RESERVED，排队交给 busy_timeout。
//   - 检查与插入之间有空窗，会话可能刚好被删掉，插进去的消息会成孤儿
//     （实测 60 轮 41 轮出现）。所以插入后仍要核对 touch 的影响行数：按主键更新只可能改
//     0 或 1 行，0 就说明会话已消失，回滚，别把孤儿留在库里。
func (r *ChatRepo) AppendMessage(sessionID int64, role, content, toolName string) (*model.ChatMessage, error) {
	exist, err := r.engine.ID(sessionID).Exist(new(model.ChatSession))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}

	session := r.engine.NewSession()
	defer session.Close()
	if err := session.Begin(); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	msg := &model.ChatMessage{SessionID: sessionID, Role: role, Content: content, ToolName: toolName}
	if _, err := session.Insert(msg); err != nil {
		session.Rollback()
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	// 必须点名 Cols("updated_at")：今天传的是空 bean，不带 Cols 时 xorm 只会跳过
	// 全零字段、生成的 SQL 恰好也只有 updated_at 一列（实测两种写法 SQL 相同）；
	// 但那是"bean 刚好全零"的巧合——哪天往这里填了字段又漏掉 Cols，它就会跟着被写库
	// （实测 &ChatSession{Model:"hijack"} 不带 Cols 生成 SET `model` = ?, `updated_at` = ?）。
	affected, err := session.ID(sessionID).Cols("updated_at").Update(new(model.ChatSession))
	if err != nil {
		session.Rollback()
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if affected == 0 {
		session.Rollback()
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	// Commit 失败不补 Rollback，原因见 DeleteSession 里的说明。
	if err := session.Commit(); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return msg, nil
}

// RecentMessages 取最近 limit 条并按时间正序返回（AI 上下文顺序敏感）。
func (r *ChatRepo) RecentMessages(sessionID int64, limit int) ([]*model.ChatMessage, error) {
	exist, err := r.engine.ID(sessionID).Exist(new(model.ChatSession))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	if limit <= 0 {
		// 调用方（Task 10 服务层）传的是设置里的 ai.context_window，这里只兜住 <=0。
		// 不重写字面量 20：那个数已经是 model.DefaultContext，两处各写一份迟早分叉。
		n, err := strconv.Atoi(model.DefaultContext)
		if err != nil {
			return nil, apperr.New(apperr.DBInitFailed, "bad default context window: "+err.Error())
		}
		limit = n
	}
	var desc []*model.ChatMessage
	err = r.engine.Where("session_id = ?", sessionID).Desc("id").Limit(limit).Find(&desc)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	out := make([]*model.ChatMessage, len(desc))
	for i, m := range desc {
		out[len(desc)-1-i] = m
	}
	return out, nil
}

func (r *ChatRepo) CountMessages() (int64, error) {
	n, err := r.engine.Count(new(model.ChatMessage))
	if err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return n, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/ -count=1`
Expected: 整包 22 例 PASS（Task 6~8 合计，本任务占 11 例）。含两个计时用例，多花约 1.7s；`TestConcurrentAppendAndDeleteLeavesNoOrphans` 是 10 轮，`-count=10` 实测 Windows 与 WSL CentOS9 都稳定。

**本任务实测记录（评审意见逐条复现的结果，后续任务的并发写用例照这个套路）**

| 提出的说法 | 复现结果 | 处置 |
| --- | --- | --- |
| `AppendMessage` 的 Exist→Insert→touch 三条独立语句会留无主消息 | 成立。4 个 appender × 60 轮，41 轮出现孤儿消息 | 两条写语句同事务，并核对 touch 影响行；`TestConcurrentAppendAndDeleteLeavesNoOrphans` 钉住 |
| 顺手把读存在性检查也挪进事务就行 | 有害。同探针下 `database is locked (517)` 爆发 3865 次 / 60 轮。deferred 事务因读拿 SHARED 锁，再升写撞上别的写者已提交时 WAL 直接给 BUSY_SNAPSHOT，而 busy_timeout 对这种锁升级死锁不重试 | 读留在事务外，事务里只放写语句；变异测试（去掉 affected 补偿）→ 55/60 轮出孤儿，两处都是必要防线 |
| `return session.Commit()` 会把裸驱动错误漏给调用方 | 成立（静态核实 `session_tx.go:48` 原样透传 `tx.Commit()` 的错误）。裸 error 过 Wails 的序列化边界只剩 `{}`，前端拿不到 code | 包装成 `apperr.DBInitFailed` |
| `DeleteSession` 漏掉 `Where("session_id = ?", id)` 时现有 5 例全 PASS | 不成立。xorm 直接拒绝无条件 DELETE（`Delete action needs at least one condition`），现有用例当场报错 | 仍补了第二会话的隔离用例：条件取反 `!=` 时可同时被 3 例抓到 |
| `limit <= 0` 写死 20 与 `model.DefaultContext` 重复 | 成立 | 改用 `strconv.Atoi(model.DefaultContext)`，并补 `TestRecentMessagesFallsBackToDefaultWindow`（写死 1 会被它抓到） |
| 上一行的处置（Task 8 定稿） | **已被 Task 10 取代**：`Atoi` 分支把"仓库自己把默认常量写错"当成运行期错误处理（返回 `apperr.DBInitFailed`），而 service 层对同一个常量当年选的是包加载 panic——一个常量两套失败下场。Task 10 删掉这处 parse 改取 `model.DefaultContextValue` | 本行只作历史记录，不回填上面的代码块与测试注释（它们逐字对应 `t8fix` 之后的磁盘，改了就和"代码块=当时实测对象"的约定脱钩）。现行写法见 Task 10 勘误表第 2 行与 Step 3 末尾贴的 `RecentMessages` 片段 |
| touch 为什么仍要点名 `Cols("updated_at")` | 原注释说"漏了就会把标题抹成空串"，说反了：空 bean 不带 Cols 时 xorm 跳过全零字段，实测两种写法生成的 SQL 完全相同（都是 `SET updated_at = ?`）。真正防的是"哪天往 bean 里填了字段又漏 Cols"——实测 `&ChatSession{Model:"hijack"}` 不带 Cols 生成 `SET model = ?, updated_at = ?` | 注释按实测改写 |
| Commit 失败后补 `Rollback()` | 是假清理：Commit 在真正调用 `tx.Commit()` 之前就把 `isCommitedOrRollbacked` 置真（`session_tx.go:46`），之后的 Rollback 被同文件 32 行的守卫吞掉、直接返回 nil | 两处删除，保留一条说明；事务内的错误分支（Begin 后、Commit 前）的 Rollback 仍然有效，不动 |
| 源码引用行号 | 守卫在 `session_tx.go:44`（原写 43）、驱动错误透传在 `:49`（原写 48）；`session.go:119` 准确 | 已重新对齐 |

第二轮变异复测（`t8fix` 仓库外拷贝，Windows + WSL CentOS9 各 22/22 PASS）：去掉补偿的 `affected` 判断 → 55/60 轮出孤儿且并发用例报错；`DeleteSession` 条件取反 → 3 例报错；touch 换成常量 → `TestAppendAdvancesSessionUpdatedAt` 报错；默认窗口写死 1 → `TestRecentMessagesFallsBackToDefaultWindow` 报错；去掉 `Cols("title")` → `TestRenameEmptyTitleClears` 报错；去掉 `Desc("id")` → `TestListSessionsNewestFirstOnSameSecond` 报出 `[1 2 3]`。

## Task 9: DemoRepo（分页/排序白名单/搜索/批量删/Summary）

**Files:**
- Create: `internal/store/repo_demo.go`
- Test: `internal/store/repo_demo_test.go`

- [ ] **Step 1: 写失败测试**

`internal/store/repo_demo_test.go`:
```go
package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"xorm.io/xorm/log"

	"wails-ts-ai/internal/store/model"
)

func seedDemo(t *testing.T, s *Store, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		item := &model.DemoItem{Name: fmt.Sprintf("item-%02d", i), Price: float64(i) * 10, Quantity: i}
		if err := s.Demo.Create(item); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
}

func TestListPaginatesAndSearches(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 7)

	page, err := s.Demo.List(ListQuery{Page: 2, Size: 3})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if page.Total != 7 || len(page.Items) != 3 {
		t.Fatalf("total=%d len=%d, want 7/3", page.Total, len(page.Items))
	}

	searched, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "item-03"})
	if err != nil {
		t.Fatalf("List search: %v", err)
	}
	if searched.Total != 1 {
		t.Errorf("search total = %d, want 1", searched.Total)
	}
}

func TestListSortWhitelistRejectsInjection(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)

	// 光断言"报错"不够：吞掉非法字段回退默认排序、或返回一个丢了错误码的裸 error
	// （过 Wails 边界只剩 {}），前端都拿得到提示但拿不到"是校验没过"这个信息。
	for _, bad := range []string{"price; DROP TABLE demo_item", "1", "(CASE WHEN 1=1 THEN id ELSE name END)"} {
		if _, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: bad}); CodeOf(err) != "validation.failed" {
			t.Errorf("Sort=%q err = %v code=%q, want validation.failed", bad, err, CodeOf(err))
		}
	}
	// err 先单独判：写成 `err != nil || res.Total != 3` 的话，t.Fatalf 的实参会在 res 为
	// nil 时先解引用，测试是"失败"了但只给你一段 panic 栈（实测）。
	res, err := s.Demo.List(ListQuery{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("注入尝试之后良性查询都失败了: %v", err)
	}
	if res.Total != 3 {
		t.Fatalf("注入尝试之后表里剩 %d 行, want 3（表被 DROP 了就是这个数）", res.Total)
	}

	asc, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: "price"})
	if err != nil {
		t.Fatalf("List by price: %v", err)
	}
	if asc.Items[0].Price != 0 {
		t.Errorf("asc[0].Price = %v, want 0", asc.Items[0].Price)
	}
}

func TestBatchDeleteReturnsAffected(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 5)

	all, _ := s.Demo.List(ListQuery{Page: 1, Size: 10})
	ids := []int64{all.Items[0].ID, all.Items[1].ID}
	n, err := s.Demo.BatchDelete(ids)
	if err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	if n != 2 {
		t.Errorf("affected = %d, want 2", n)
	}
}

func TestSummaryAggregates(t *testing.T) {
	s := newTestStore(t)
	// 库存口径：TotalValue = Σ 单价×数量 = 0*0+10*1+20*2+30*3 = 140。
	// 140、60（Σ 单价）、6（Σ 数量）三个数互不相等，SQL 写成 SUM(price) 也会在这里炸。
	seedDemo(t, s, 4) // price 0,10,20,30 ; quantity 0,1,2,3

	got, err := s.Demo.Summary()
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if got.Count != 4 || got.TotalValue != 140 || got.TotalQuantity != 6 {
		t.Errorf("Summary = %+v, want count 4 / value 140 / qty 6", got)
	}
}

// 空表的 SUM 是 NULL；实测 xorm 把它扫进 int64/float64 当 0，COALESCE 是为了不依赖
// 驱动的取值行为（见 Summary 上的注释）。这条测试锁的是"空表返回全 0 而不是报错"。
func TestSummaryEmptyTableReturnsZeros(t *testing.T) {
	s := newTestStore(t)
	got, err := s.Demo.Summary()
	if err != nil {
		t.Fatalf("Summary(空表): %v", err)
	}
	if got != (Summary{}) {
		t.Errorf("Summary(空表) = %+v, want 全 0", got)
	}
}

// Get 与 Update 是一对：Update 全行覆盖，所以取单行必须走这里。
// 缺失时按 not_found 报错，和 Delete/Update 保持一致，而不是返回一个零值 bean。
func TestGetReturnsItemAndMissingReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 2)
	all, err := s.Demo.List(ListQuery{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	got, err := s.Demo.Get(all.Items[0].ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != all.Items[0].ID || got.Name != all.Items[0].Name || got.Price != all.Items[0].Price {
		t.Errorf("Get = %+v, want %+v", got, all.Items[0])
	}

	missing, err := s.Demo.Get(4242)
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("Get(不存在) err = %v, want db.not_found", err)
	}
	if missing != nil {
		t.Errorf("Get(不存在) 返回了 %+v, want nil", missing)
	}
}

func TestUpdateMissingIDReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	err := s.Demo.Update(&model.DemoItem{ID: 4242, Name: "x"})
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("Update err = %v, want db.not_found", err)
	}
}

// Total 和 Items 必须来自同一套过滤条件。xorm 一条语句跑完就 resetStatement()，
// 条件被清空但不报错——把 Count 和分页塞进同一个 session，这里就是 Total=2 / Items=10 行。
// 打印 []*model.DemoItem 只会输出一串指针地址，测试失败时要看得见命中的名字。
func demoNames(items []*model.DemoItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Name)
	}
	return out
}

func TestSearchTotalAndPageItemsUseSameFilter(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 12) // 只有 item-10、item-11 含 "item-1"

	res, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "item-1"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Total != 2 {
		t.Fatalf("total = %d, want 2", res.Total)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items = %d 条, want 2（多出来的就是漏掉过滤的全表行）", len(res.Items))
	}
	for _, it := range res.Items {
		if it.Name != "item-10" && it.Name != "item-11" {
			t.Errorf("搜索串里混进不匹配的行: %q", it.Name)
		}
	}

	// 页码超出结果集：Total 保持不变、Items 为空，不能回绕到第一页。
	overflow, err := s.Demo.List(ListQuery{Page: 5, Size: 10, Search: "item-1"})
	if err != nil {
		t.Fatalf("List(越界页): %v", err)
	}
	if overflow.Total != 2 || len(overflow.Items) != 0 {
		t.Errorf("越界页 total=%d len=%d, want 2/0", overflow.Total, len(overflow.Items))
	}
}

// LIKE 的 % 和 _ 是通配符：不转义时搜 "a%b" 实测命中 4 行（a%b、a_b、abc、`a\b`），
// 搜 "a_b" 命中 3 行（a%b、a_b、`a\b`）。反斜杠在不写 ESCAPE 时只是普通字符（搜 `a\b`
// 实测 1 行），但一旦声明 ESCAPE '\' 它就升级成转义符，所以转义器必须把它先翻倍。
func TestSearchEscapesLikeWildcards(t *testing.T) {
	s := newTestStore(t)
	for _, n := range []string{"a%b", "a_b", "abc", `a\b`, "50%off"} {
		if err := s.Demo.Create(&model.DemoItem{Name: n}); err != nil {
			t.Fatalf("Create(%q): %v", n, err)
		}
	}
	for _, want := range []struct {
		q    string
		n    int64
		name string
	}{
		{"a%b", 1, "a%b"},
		{"a_b", 1, "a_b"},
		{`a\b`, 1, `a\b`}, // 反斜杠本身也得转义，否则它会把后面那个字符吃掉
		{"50%", 1, "50%off"},
		{"100%", 0, ""},
	} {
		res, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: want.q})
		if err != nil {
			t.Fatalf("Search(%q): %v", want.q, err)
		}
		if res.Total != want.n {
			t.Errorf("Search(%q) total = %d, want %d（通配符没转义就会多命中）", want.q, res.Total, want.n)
			continue
		}
		if want.name != "" && (len(res.Items) != 1 || res.Items[0].Name != want.name) {
			t.Errorf("Search(%q) 命中 %v, want 只有 %q", want.q, demoNames(res.Items), want.name)
		}
	}
}

// 并列键必须有 id 兜底：seedDemo 的 created_at 全在同一秒，
// 实测不带兜底时 Desc("created_at") 退化成 id 升序，"最新在前"会反成"最旧在前"。
// quantity 特意每 3 行取同一个值：原来的 seedDemo 里 quantity 全互异，升序翻页根本没有并列。
// 但要说清楚——并列时"没兜底"在小表上实测仍按 rowid 给序（变异掉升序兜底，这条测试照过），
// SQLite 不保证的次序不等于它会乱给。所以真正的守卫在
// TestListOrderByCarriesIDFallback：那个只认 ORDER BY 里写没写 id。
func TestSortTieBreaksOnIDAndPagesWithoutGaps(t *testing.T) {
	s := newTestStore(t)
	for i := 0; i < 30; i++ {
		if err := s.Demo.Create(&model.DemoItem{
			Name:     fmt.Sprintf("item-%02d", i),
			Price:    float64(i) * 10,
			Quantity: i / 3, // 10 个不同的值，每个重复 3 次
		}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	desc, err := s.Demo.List(ListQuery{Page: 1, Size: 5, Sort: "created_at", Desc: true})
	if err != nil {
		t.Fatalf("List desc: %v", err)
	}
	if desc.Items[0].ID != 30 {
		t.Errorf("Desc(created_at) 首行 ID = %d, want 30（缺 id 兜底时实测给 1）", desc.Items[0].ID)
	}

	seen := map[int64]int{}
	var prev *model.DemoItem
	for p := 1; p <= 3; p++ {
		res, err := s.Demo.List(ListQuery{Page: p, Size: 10, Sort: "quantity"})
		if err != nil {
			t.Fatalf("List page %d: %v", p, err)
		}
		for _, it := range res.Items {
			seen[it.ID]++
			// 升序 + id 兜底 ⇒ (quantity, id) 必须严格递增。少了 id 兜底时并列组内的次序
			// 由 SQLite 随手给，翻页就会重行或漏行。
			if prev != nil && (it.Quantity < prev.Quantity ||
				(it.Quantity == prev.Quantity && it.ID <= prev.ID)) {
				t.Fatalf("翻页后顺序倒退: %+v 排在上一个 quantity=%d id=%d 之后",
					it.Name, prev.Quantity, prev.ID)
			}
			prev = it
		}
	}
	for id := int64(1); id <= 30; id++ {
		if seen[id] != 1 {
			t.Fatalf("id %d 跨页出现 %d 次, want 1 次（翻页重行/漏行）", id, seen[id])
		}
	}
}

func TestListAppliesDefaults(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 250)

	// Size 超上限、Page/Size 非正数都要落到默认值，不能把非法值拼进 LIMIT。
	for _, q := range []ListQuery{{Page: 1, Size: 500}, {Page: 0, Size: 0}, {Page: -3, Size: -7}} {
		res, err := s.Demo.List(q)
		if err != nil {
			t.Fatalf("List(%+v): %v", q, err)
		}
		if res.Total != 250 || len(res.Items) != 20 || res.Items[0].ID != 1 {
			t.Errorf("List(%+v) total=%d len=%d first=%v, want 250/20/1", q, res.Total, len(res.Items), res.Items[0].ID)
		}
	}
	// 纯空白 search 等同不搜；Size=200 是允许的上限，不该被折成 20。
	blank, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "   "})
	if err != nil {
		t.Fatalf("List(空白搜索): %v", err)
	}
	if blank.Total != 250 {
		t.Errorf("空白 search total = %d, want 250", blank.Total)
	}
	maxSize, err := s.Demo.List(ListQuery{Page: 2, Size: 200})
	if err != nil {
		t.Fatalf("List(Size=200): %v", err)
	}
	if len(maxSize.Items) != 50 || maxSize.Items[0].ID != 201 {
		t.Errorf("Size=200 第 2 页 len=%d first=%v, want 50/201", len(maxSize.Items), maxSize.Items[0].ID)
	}
}

// 白名单里每个键都必须是真实列名，写错一个前端就只会收到 validation.failed。
func TestEverySortableKeyIsARealColumn(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)
	for key := range sortable {
		if _, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: key, Desc: true}); err != nil {
			t.Errorf("Sort=%q 排不出来: %v", key, err)
		}
		if _, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: key}); err != nil {
			t.Errorf("Sort=%q(升序) 排不出来: %v", key, err)
		}
	}
}

// orderByClause 从 xorm 打到日志里的整条 SELECT 中切出 ORDER BY 的内容（到 LIMIT 为止）。
func orderByClause(t *testing.T, sql string) string {
	t.Helper()
	i := strings.Index(sql, "ORDER BY")
	if i < 0 {
		t.Fatalf("这条 SQL 没有 ORDER BY：%s", sql)
	}
	rest := sql[i+len("ORDER BY"):]
	if j := strings.Index(rest, " LIMIT"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}

// id 兜底必须真的出现在 SQL 里。上面的行为测试抓不到它（并列时 SQLite 实测仍按 rowid
// 给序，把升序兜底整段删掉也过），只有直接看生成的 SQL 才钉得住这条契约——
// 代价是绑在 modernc/SQLite 的反引号引用风格上，换驱动时这里会响亮地失败而不是静默退化。
func TestListOrderByCarriesIDFallback(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)

	var buf bytes.Buffer
	s.engine.SetLogger(log.NewSimpleLogger(&buf))
	s.engine.ShowSQL(true)
	defer s.engine.ShowSQL(false)

	// 抓带 ORDER BY 的那条 SELECT：List 会先打 Count（无 ORDER BY），再看分页语句。
	lastOrderBySQL := func(q ListQuery) string {
		t.Helper()
		buf.Reset()
		if _, err := s.Demo.List(q); err != nil {
			t.Fatalf("List(%+v): %v", q, err)
		}
		for _, line := range strings.Split(buf.String(), "\n") {
			if i := strings.Index(line, "SELECT"); i >= 0 && strings.Contains(line, "ORDER BY") {
				return line[i:]
			}
		}
		t.Fatalf("没抓到带 ORDER BY 的 SQL，日志：\n%s", buf.String())
		return ""
	}

	for _, key := range []string{"name", "price", "quantity", "created_at"} {
		for _, desc := range []bool{false, true} {
			dir := "ASC"
			if desc {
				dir = "DESC"
			}
			got := orderByClause(t, lastOrderBySQL(ListQuery{Page: 1, Size: 2, Sort: key, Desc: desc}))
			want := fmt.Sprintf("`%s` %s, `id` %s", key, dir, dir)
			if got != want {
				t.Errorf("Sort=%s Desc=%v 的 ORDER BY = %q, want %q", key, desc, got, want)
			}
		}
	}

	// Sort 本身就是 id：不能再拼一次，重复键虽不报错但说明逻辑写错了。
	if got := orderByClause(t, lastOrderBySQL(ListQuery{Page: 1, Size: 2, Sort: "id"})); got != "`id` ASC" {
		t.Errorf("Sort=id 的 ORDER BY = %q, want 只有 `id` ASC", got)
	}
}

// Update 用 AllCols 是全行覆盖，不是"只改非零字段"：
// 只传 {ID, Name} 时 price/quantity 会被写成 0（实测），调用方必须提交完整对象。
func TestUpdateOverwritesWholeRow(t *testing.T) {
	s := newTestStore(t)
	item := &model.DemoItem{Name: "orig", Price: 99.5, Quantity: 7}
	if err := s.Demo.Create(item); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := s.Demo.Update(&model.DemoItem{ID: item.ID, Name: "只提交名字"}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	var after model.DemoItem
	if _, err := s.engine.ID(item.ID).Get(&after); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if after.Name != "只提交名字" || after.Price != 0 || after.Quantity != 0 {
		t.Errorf("整行覆盖没生效: %+v", after)
	}

	// 把价格真的改成 0 也必须落库：去掉 AllCols 后这条会失败（xorm 跳过零值列）。
	if err := s.Demo.Update(&model.DemoItem{ID: item.ID, Name: "zero", Price: 0, Quantity: 0}); err != nil {
		t.Fatalf("Update 归零: %v", err)
	}
	var zero model.DemoItem
	if _, err := s.engine.ID(item.ID).Get(&zero); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if zero.Price != 0 || zero.Quantity != 0 {
		t.Errorf("零值没写进去: price=%v qty=%v", zero.Price, zero.Quantity)
	}

	// created 是插入时才写、updated 每次 Update 都前移（DATETIME 只到秒，所以睡一秒）。
	before := zero.UpdatedAt
	time.Sleep(1100 * time.Millisecond)
	if err := s.Demo.Update(&model.DemoItem{ID: item.ID, Name: "later", Price: 1, Quantity: 1}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	var final model.DemoItem
	if _, err := s.engine.ID(item.ID).Get(&final); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !final.UpdatedAt.After(before) {
		t.Errorf("updated_at 没前移: %v → %v", before, final.UpdatedAt)
	}
	if !final.CreatedAt.Equal(zero.CreatedAt) {
		t.Errorf("created_at 被 Update 改了: %v → %v", zero.CreatedAt, final.CreatedAt)
	}
}

func TestCreateAndUpdateRejectBlankName(t *testing.T) {
	s := newTestStore(t)
	for _, bad := range []string{"", "   "} {
		if err := s.Demo.Create(&model.DemoItem{Name: bad}); CodeOf(err) != "validation.failed" {
			t.Errorf("Create(%q) err = %v, want validation.failed", bad, err)
		}
	}
	seedDemo(t, s, 1)
	if err := s.Demo.Update(&model.DemoItem{ID: 1, Name: "  "}); CodeOf(err) != "validation.failed" {
		t.Errorf("Update(空名) err = %v, want validation.failed", err)
	}
}

func TestDeleteMissingReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	if err := s.Demo.Delete(9999); err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("Delete(不存在) err = %v, want db.not_found", err)
	}
	seedDemo(t, s, 2)
	if err := s.Demo.Delete(1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if res, _ := s.Demo.List(ListQuery{Page: 1, Size: 10}); res.Total != 1 {
		t.Errorf("删除后 total = %d, want 1", res.Total)
	}
}

// BatchDelete 只数真实删掉的行，不存在的 id 不报错也不计入；
// 空切片直接返回，不能拼出 `IN ()` 这种非法 SQL。
func TestBatchDeleteCountsOnlyRealRows(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)
	n, err := s.Demo.BatchDelete([]int64{1, 9998})
	if err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	if n != 1 {
		t.Errorf("affected = %d, want 1（不存在的 id 不该被数进去）", n)
	}
	if n, err := s.Demo.BatchDelete(nil); n != 0 || err != nil {
		t.Errorf("BatchDelete(nil) = %d/%v, want 0/<nil>", n, err)
	}
}

// 一条语句最多 32766 个绑定参数（实测 32766 通过、32767 报 too many SQL variables）。
// 越界必须仍带 apperr 码——裸 error 过 Wails 边界只剩 {}。
func TestBatchDeleteBeyondParamLimitKeepsErrorCode(t *testing.T) {
	s := newTestStore(t)
	ids := make([]int64, 32767)
	for i := range ids {
		ids[i] = int64(5_000_000 + i)
	}
	_, err := s.Demo.BatchDelete(ids)
	if err == nil {
		t.Fatal("超出 SQLite 绑定参数上限应当报错")
	}
	if CodeOf(err) != "db.init_failed" {
		t.Fatalf("err = %v code=%q, want db.init_failed（码丢了前端就只能看到 {}）", err, CodeOf(err))
	}
}

// 空结果的 JSON 形态必须是 [] 而不是 null：前端表格直接 .map(items) 就炸。
func TestEmptyListSerializesAsJSONArray(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)

	res, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "查不到的串"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Items == nil {
		t.Fatal("无命中时 Items 是 nil，序列化会变成 null")
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"items":[]`) {
		t.Errorf("JSON = %s, want 含 \"items\":[]", raw)
	}

	// Update 归零后同样不能有 null：全表筛选到零行也要给出 []。
	all, _ := s.Demo.List(ListQuery{Page: 1, Size: 10})
	if _, err := s.Demo.BatchDelete(demoIDs(all.Items)); err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	empty, err := s.Demo.List(ListQuery{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("List(清空后): %v", err)
	}
	if empty.Items == nil || len(empty.Items) != 0 || empty.Total != 0 {
		t.Errorf("清空后 = %v total=%d, want 非 nil 空切片 / 0", empty.Items, empty.Total)
	}
}

func demoIDs(items []*model.DemoItem) []int64 {
	out := make([]int64, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

// Page 传极大值时 (page-1)*size 会溢出：int 会绕，改成 int64 也照样绕（实测 MaxInt×20
// 在 int64 里回绕成 -40），而 SQLite 把负 offset 当"不限制"——越界页本该空，却返回整张表。
// 修法是先比"第几页 / 共几页"再乘 offset，这条测试钉的就是那个顺序。
func TestListExtremePageDoesNotOverflowOffset(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 12)

	for _, page := range []int{math.MaxInt, math.MaxInt - 1, 1 << 40} {
		res, err := s.Demo.List(ListQuery{Page: page, Size: 20})
		if err != nil {
			t.Fatalf("List(Page=%d): %v", page, err)
		}
		if res.Total != 12 || len(res.Items) != 0 {
			t.Errorf("List(Page=%d) total=%d len=%d, want 12/0（偏移量溢出成负数就会返回全表）",
				page, res.Total, len(res.Items))
		}
	}

	// 边界另一侧：最后一页仍然要拿到内容，别把 clamp 写成"任何大 offset 都返回空"。
	last, err := s.Demo.List(ListQuery{Page: 2, Size: 7})
	if err != nil {
		t.Fatalf("List(最后一页): %v", err)
	}
	if len(last.Items) != 5 {
		t.Errorf("第 2 页 len = %d, want 5", len(last.Items))
	}
}

// SQLite 的两套大小写规则不对称，前端必须知道：搜索框不区分（LIKE），列头排序区分（BINARY）。
func TestSearchIsCaseInsensitiveButSortIsBinary(t *testing.T) {
	s := newTestStore(t)
	for _, n := range []string{"apple", "Banana"} {
		if err := s.Demo.Create(&model.DemoItem{Name: n}); err != nil {
			t.Fatalf("Create(%q): %v", n, err)
		}
	}

	found, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "APPLE"})
	if err != nil {
		t.Fatalf("List(大写搜索): %v", err)
	}
	if found.Total != 1 || found.Items[0].Name != "apple" {
		t.Errorf("大写搜索命中 %v, want 只有 apple（LIKE 默认不分大小写）", demoNames(found.Items))
	}

	sorted, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: "name"})
	if err != nil {
		t.Fatalf("List(name 升序): %v", err)
	}
	// BINARY 按码位排：'B'(66) 在 'a'(97) 前，所以人看着"靠后"的 Banana 其实排第一。
	if sorted.Items[0].Name != "Banana" {
		t.Errorf("name 升序首行 = %q, want Banana（ORDER BY 用 BINARY，区分大小写）", sorted.Items[0].Name)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/ -run TestList`
Expected: 编译失败（`store.go:18: undefined: DemoRepo`、`repo_demo_test.go: undefined: ListQuery`）。

- [ ] **Step 3: 实现**

`internal/store/repo_demo.go`:
```go
package store

import (
	"strings"

	"xorm.io/xorm"

	"wails-ts-ai/internal/apperr"
	"wails-ts-ai/internal/store/model"
)

type DemoRepo struct{ engine *xorm.Engine }

type ListQuery struct {
	Page   int    `json:"page"`
	Size   int    `json:"size"`
	Sort   string `json:"sort"`
	Desc   bool   `json:"desc"`
	Search string `json:"search"`
}

type ListResult struct {
	Items []*model.DemoItem `json:"items"`
	Total int64             `json:"total"`
}

type Summary struct {
	Count         int64   `json:"count"`
	TotalQuantity int64   `json:"totalQuantity"`
	TotalValue    float64 `json:"totalValue"`
}

// 排序字段白名单：ORDER BY 不能用占位参数，只能靠白名单挡注入。
// 键必须逐个对上 model.DemoItem 的 xorm 列名（下面 TestEverySortableKeyIsARealColumn 盯着），
// 前端列头传的就是这些库列名；updated_at 没放进来，demo 表用不到，要加就是一行。
var sortable = map[string]bool{"id": true, "name": true, "price": true, "quantity": true, "created_at": true}

// likeCond 搜索条件。必须带 ESCAPE 子句：LIKE 里 % 和 _ 本身是通配符，
// 不转义的话搜 "a%b" 会连 "a_b"、"abc"、`a\b` 一起命中（实测 naive=4 行、转义=1 行），
// 而用户敲百分号时想要的是字面字符。ESCAPE '\' 在 modernc 驱动上实测可用。
//
// 还有一处前端必须知道的不对称：SQLite 的 LIKE 对 ASCII 大小写不敏感（搜 "ITEM" 命中
// "item-01"），但 ORDER BY 走 BINARY 排序、大小写敏感且全 Unicode——同一段文字在
// 搜索框和列头排序里的行为不一样，这不是 bug，是 SQLite 的定义。
const likeCond = `name LIKE ? ESCAPE '\'`

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likePattern(search string) string {
	return "%" + likeEscaper.Replace(search) + "%"
}

func (r *DemoRepo) List(q ListQuery) (*ListResult, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.Size <= 0 || q.Size > 200 {
		q.Size = 20
	}
	if q.Sort == "" {
		q.Sort = "id"
	}
	if !sortable[q.Sort] {
		return nil, apperr.New(apperr.ValidationFailed, "invalid sort field: "+q.Sort)
	}

	like := ""
	if s := strings.TrimSpace(q.Search); s != "" {
		like = likePattern(s)
	}

	// Count 和分页查询必须各用一个 session：xorm 每条语句跑完都 defer resetStatement()
	// （Find 走 session_find.go:91，Count 走 queryRow → queryRows 的 session_raw.go:24，
	// 两者最终落到 session.go:207 清空 statement），一条语句结束就把 WHERE/ORDER BY/LIMIT 清空。
	// 复用同一个 session 不会报错（实测第二条语句照跑），但条件静默消失——
	// 带搜索时 Total 是过滤后的、Items 却是全表的，前端按 Total 算出的页数对不上内容。
	count := r.engine.NewSession()
	defer count.Close()
	page := r.engine.NewSession()
	defer page.Close()

	if like != "" {
		count = count.Where(likeCond, like)
	}
	total, err := count.Count(new(model.DemoItem))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}

	if like != "" {
		page = page.Where(likeCond, like)
	}
	if q.Desc {
		page = page.Desc(q.Sort)
	} else {
		page = page.Asc(q.Sort)
	}
	// 必须补 id 兜底：price/quantity/created_at 都可能并列，而并列键的次序 SQLite 不保证
	// （Task 8 实测 12 个新库的同秒 updated_at 出过 2 种顺序），跨页 LIMIT/OFFSET 就可能重行或漏行。
	// 本次实测到的确定性后果更直白：seed 30 条同秒数据后只写 Desc("created_at")，返回 [1 2 3 4 5]——
	// 全并列时 DESC 退化成 id 升序，"最新在前"直接反了（去掉兜底这条就挂在
	// TestSortTieBreaksOnIDAndPagesWithoutGaps 上）。Sort 本身就是 id 时不用重复加。
	if q.Sort != "id" {
		if q.Desc {
			page = page.Desc("id")
		} else {
			page = page.Asc("id")
		}
	}

	// 越界页必须提前返回空，且不能在乘法里判：(q.Page-1)*q.Size 哪怕用 int64，
	// Page=math.MaxInt 时乘 20 仍然绕回负数（实测 -40），而 SQLite 把负的 LIMIT offset
	// 当"不限制"（实测返回整张表）——越界页反而吐出全表。
	// 所以先比"第几页"和"总共几页"（都是不溢出的量），只有确认可分页才乘出 offset。
	pages := (total + int64(q.Size) - 1) / int64(q.Size)
	if int64(q.Page-1) >= pages {
		return &ListResult{Items: []*model.DemoItem{}, Total: total}, nil
	}
	// 走到这里 offset < total，必然落在 int 里。
	offset := int64(q.Page-1) * int64(q.Size)

	// 空结果必须是 [] 而不是 null：前端表格直接 .map(items) 就炸（Find 零命中时把切片原样
	// 留 nil，实测）。上面的守卫已经覆盖了"越界页/空表"这两条单线程路径，这里的预填管的是
	// 另一条：Count 与 Find 之间被别人删光了行（两个 session、没有事务），守卫放行后 Find
	// 仍可能零命中。这条路径要并发才能撞上了，所以没有测试钉它——别指望改这里会被测试抓住。
	items := []*model.DemoItem{}
	if err := page.Limit(q.Size, int(offset)).Find(&items); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return &ListResult{Items: items, Total: total}, nil
}

// Get 按主键取单行。Update 是全行覆盖，所以编辑弹窗要先用这里拿到库里的当前值，
// 而不是把前端持有的旧对象整个提交回去。
func (r *DemoRepo) Get(id int64) (*model.DemoItem, error) {
	item := new(model.DemoItem)
	ok, err := r.engine.ID(id).Get(item)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !ok {
		return nil, apperr.New(apperr.DBNotFound, "item not found")
	}
	return item, nil
}

func (r *DemoRepo) Create(item *model.DemoItem) error {
	if strings.TrimSpace(item.Name) == "" {
		return apperr.New(apperr.ValidationFailed, "name is required")
	}
	if _, err := r.engine.Insert(item); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	return nil
}

// Update 是全行覆盖：前端编辑弹窗提交整个对象，所以这里用 AllCols，
// 否则把价格改成 0 的提交会被 xorm 当零值跳过、库里留着旧价却返回成功（同 RenameSession 的坑）。
// 代价是调用方必须传完整对象：实测只传 {ID, Name} 会把 price/quantity 一起清零。
func (r *DemoRepo) Update(item *model.DemoItem) error {
	if strings.TrimSpace(item.Name) == "" {
		return apperr.New(apperr.ValidationFailed, "name is required")
	}
	updated, err := r.engine.AllCols().ID(item.ID).Update(item)
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if updated == 0 {
		return apperr.New(apperr.DBNotFound, "item not found")
	}
	return nil
}

func (r *DemoRepo) Delete(id int64) error {
	deleted, err := r.engine.ID(id).Delete(new(model.DemoItem))
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if deleted == 0 {
		return apperr.New(apperr.DBNotFound, "item not found")
	}
	return nil
}

// BatchDelete 返回实际影响行数：不存在的 id 不报错，只是不计入（实测传 2 个 id、
// 其中一个不存在返回 1），所以调用方要比对 len(ids) 才能知道"有几个没删掉"。
// 上限：SQLite 一条语句最多 32766 个绑定参数（实测 32766 通过、32767 报
// "too many SQL variables"），选中超过这个数量要在服务层分批调，别在这里悄悄吞掉。
func (r *DemoRepo) BatchDelete(ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	n, err := r.engine.In("id", ids).Delete(new(model.DemoItem))
	if err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return n, nil
}

// Summary 是库存口径：TotalValue = Σ 单价×数量（4 条 0/10/20/30 元 ×0/1/2/3 件 = 140），
// 不是单价之和（那是 60，一个没有业务含义的数）。
func (r *DemoRepo) Summary() (Summary, error) {
	var out struct {
		C int64   `xorm:"count"`
		Q int64   `xorm:"total_quantity"`
		V float64 `xorm:"total_value"`
	}
	// 聚合恒返回一行，所以 Get 的 ok 不用判：空表实测 ok=true、三个字段全 0。
	// COALESCE 不是这条查询能跑的前提（实测 xorm 把 NULL 扫进 int64/float64 当 0，
	// 换成裸 database/sql Scan 才报错），留着是为了口径不依赖驱动的取值行为：
	// SUM 在零行/全 NULL 列上返回 NULL，MySQL 和 Postgres 的驱动未必宽容。
	_, err := r.engine.Table(new(model.DemoItem)).
		Select("COUNT(*) AS count, COALESCE(SUM(quantity),0) AS total_quantity, COALESCE(SUM(price*quantity),0) AS total_value").
		Get(&out)
	if err != nil {
		return Summary{}, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return Summary{Count: out.C, TotalQuantity: out.Q, TotalValue: out.V}, nil
}
```

- [ ] **Step 4: 跑整个 store 包测试确认通过**

Run: `GOSUMDB=sum.golang.org go test ./internal/store/ -v`
Expected: 43 例 PASS（Task 5~9 合计，本任务 21 例）。`-count=3` 实测无抖动；`gofmt -l internal/store/` 无输出；`go vet ./internal/store/` 干净。Linux 侧用 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOSUMDB=sum.golang.org go test -c -o store.test ./internal/store/` 交叉编译后在 WSL CentOS9 跑，同样 43/43；`internal/apperr` 也交叉编译跑过，6/6（跑完删掉 `.test` 产物，别留在仓库里）。
注意：`go build ./...` 会在 `build/ios` 报 `runtime.main_main·f: function main is undeclared in the main package`。那是 wails3 官方模板自带的 iOS 脚手架（`//go:build ios` 与 `!ios` 两个文件凑成一个没有 main 的 package main），init 提交 `3137de8` 就在，与本任务无关；验证一律用 `./internal/...` 和 `.`，别用 `./...`。遗留项记进 Task 12。

- [ ] **Step 5: 提交 Task 6~9（一起提交，中间态不可编译）**

```bash
git add internal/store
GOSUMDB=sum.golang.org go vet ./internal/store/
git commit -m "feat(store): xorm 单例 + 四表模型与三个仓储

级联删走显式事务而非 FK，排序字段用白名单（ORDER BY 无法用占位参数），
RecentMessages 返回时间正序以便直接喂给模型上下文。"
```

实测落了三个提交：`e0e58ed`（本步骤，只含 internal/store 的 12 个文件）、`b0e55e4`（自查后校准两处注释措辞）、`bf51293`（补 `DemoRepo.Get`，见下表最后一行）、`12e90fc`（代码质量评审九条落地：见上表后七行与第三轮变异复测）。不要用 `--amend`：提交之后的补正一律新提交。

**本任务实测记录（计划原文写错的地方，逐条复现）**

| 计划原文 | 实测 | 处置 |
| --- | --- | --- |
| `TestSummaryAggregates` 注「price 0,10,20,30 → total 60」 | SQL 算的是 `SUM(price*quantity)` = 140；60 是单价之和，而"单价之和"没有业务含义（字段叫 TotalValue，下游是 `Overview.ItemValue`） | 保留 SQL，测试期望改 140，`Summary` 注释写明是库存口径。140/60/6 三个数互不相同，两种错法都抓得到 |
| 注释「session 被上一次 Count 消耗，分页查询必须用新 session」 | 因果说反了。复用同一 session 不会报错：xorm 的 `find()` 结尾 `defer session.resetStatement()`（`session_find.go:91` → `session.go:207`）会清空 WHERE/ORDER BY/LIMIT。实测同 session 上先 `Where(like).Count()` 得 1、再 `Find()` 得 10 行全表——不报错但条件静默消失，Total 是过滤后的、Items 是全表的，前端按 Total 算的页数与内容对不上 | 保持两个 session 各一条查询，注释重写；补 `TestSearchTotalAndPageItemsUseSameFilter`（计划原有 5 例在这个 bug 下全 PASS） |
| `Search` 直接拼 `"%"+s+"%"` 进 LIKE | `%` 和 `_` 本身就是通配符：实测搜 `a%b` 命中 4 行（`a%b`、`a_b`、`abc`、`a\b`），搜 `a_b` 命中 3 行，搜单个 `%` 命中全表 5 行 | 加 `ESCAPE` 子句与反斜杠三规则转义（一次 Replace 同时处理三条，所以反斜杠规则排最前不会被二次转义）；两次变异分别证明"整体不转义"和"只漏反斜杠规则"都能被抓 |
| 排序只按 `q.Sort` 一列 | 并列键的次序 SQLite 不保证：同秒 seed 30 条后只写 `Desc("created_at")`，返回 ID `[1 2 3 4 5]`——全并列时 DESC 退化成 id 升序，"最新在前"直接反了 | 非 id 排序时补同方向的 `id` 兜底（`Sort == "id"` 不重复加）。守卫分两层：`TestSortTieBreaksOnIDAndPagesWithoutGaps` 管行为（同秒 `created_at` 全并列时首行给 1 而不是 30，删兜底即失败；quantity 改成每 3 行重复一次，让升序翻页真的存在并列），`TestListOrderByCarriesIDFallback` 管 SQL 形态——因为实测把**升序**兜底单独删掉时行为测试照过（小表无索引扫描时 SQLite 仍按 rowid 给序），只有直接断言生成的 `ORDER BY` 才抓得住 |
| `BatchDelete` 没提参数上限 | SQLite 一条语句最多 32766 个绑定参数：32766 通过、32767 报 `too many SQL variables`，且返回的错误码仍是 `db.init_failed`（没退化成裸 error） | 不在仓储层分批（分批会让部分失败不再原子，这属于服务层策略），写成注释 + `TestBatchDeleteBeyondParamLimitKeepsErrorCode` 钉住错误码 |
| `Update` 用 `AllCols()` | 它是全行覆盖：只提交 `{ID, Name}` 会把 price/quantity 清成 0；`updated_at` 前移、`created_at` 不动。这是"把价格改成 0 要真能落库"的必要行为，与 `RenameSession` 同一个教训 | 保留，注释写成调用方契约；变异去掉 `AllCols` 后 `TestUpdateOverwritesWholeRow` 报出旧值 |
| spec 第 118 行要求 `repo_demo` 有 `Get`，计划的代码块里没有 | 计划自身漏项，后续任务暂未消费它 | 补 `Get(id) (*model.DemoItem, error)`：缺失返回 `db.not_found`，不返回零值 bean（变异去掉 `ok` 判断，`TestGetReturnsItemAndMissingReturnsNotFound` 立刻报 `err = <nil>`） |
| `Limit(q.Size, (q.Page-1)*q.Size)` | 偏移量会溢出，而且换 int64 也躲不掉：实测 `Page=math.MaxInt` 时 `int64(Page-1)*20` 回绕成 -40，而 SQLite 把负的 LIMIT offset 当"不限制"（实测 `LIMIT 20 OFFSET -40` 返回整张表）——越界页本该空，却吐出全表 | 先比"第几页 / 共几页"（两个都不溢出的量），越界直接返回空页；只有确认可分页才乘出 offset，此时 `offset < total` 必然落在 int 里。`TestListExtremePageDoesNotOverflowOffset` 三种大页码 + 最后一页仍要有内容；变异去掉守卫即 `len=12` |
| `var items []*model.DemoItem` 交给 `Find` 填 | 实测零命中时 xorm 把切片原样留 nil（预填 `[]T{}` 再 Find 则保持非 nil），过 Wails 的 `json.Marshal` 就是 `"items": null`，前端 `items.map` 直接炸 | 预填空切片 + `TestEmptyListSerializesAsJSONArray` 断言序列化文本含 `"items":[]`；变异"去守卫且不预填"时报出 nil |
| 注释「COALESCE 否则 int64/float64 扫 NULL 会报错」 | 说重了。实测 xorm 把 `SUM` 的 NULL 扫进 int64 当 0、`ok=true`；换成裸 `database/sql` 的 `Scan` 才报错 | 保留 COALESCE，但理由改成"口径不依赖驱动的取值行为"（MySQL/Postgres 的 SUM(NULL) 语义与驱动宽容度都不同）；`TestSummaryEmptyTableReturnsZeros` 钉的是"空表返回全 0 且不报错" |
| 搜索与排序同一套大小写规则（隐含） | 实测两套规则不对称：`LIKE '%APPLE%'` 命中 `apple`（SQLite LIKE 默认对 ASCII 不区分大小写），`ORDER BY name` 给 `[Banana apple]`（BINARY 按码位，区分大小写） | 写进 `likeCond` 注释让前端知道搜索框和列头排序不是一回事；`TestSearchIsCaseInsensitiveButSortIsBinary` 两头都断言 |
| 白名单测试只断言"报错" | 断言太弱：非法字段静默回退成 `id` 也是一种"看起来更安全"的实现，实测（变异后）返回 `err = <nil>`、`code=""`，原写法照样过 | 三种注入串逐个断言 `CodeOf(err) == "validation.failed"`，并补一条"表还在"的断言，防止把"报错"实现成误删 |
| `Summary` 用 `Table("demo_item")` 硬编码表名 | 与 model 的映射脱钩，改表名时不会报错、只会悄悄指向别的表 | 改成 `Table(new(model.DemoItem))`，表名从 bean 推导 |
| `apperr` 的「不要用 `%w` 包裹」只有注释撑着 | 实测 `json.Marshal(fmt.Errorf("x: %w", New(...)))` 得到 `{}`，而 `Code(err)` 仍然解得出码——Go 侧测试全绿，前端只收到空对象 | 补 `TestWireFormKeepsCodeOnlyForUnwrappedError`（`internal/apperr`）钉序列化形态：`*Error` 本体含 `"Code":"db.not_found"`，`%w` 包裹后是 `{}` |
| 复审：测试注释仍写「naive 实测命中 a%b / a_b / abc 三行」 | 第三轮只改了实现注释，同一个事实在两个文件里对不上；探针实测搜 `a%b` 命中 4 行（`a%b`、`a_b`、`abc`、`a\b`），搜 `a_b` 命中 3 行 | 两处同步。顺手把"反斜杠会吃掉后面那个字符"的说法改准：不写 ESCAPE 时 `\` 只是普通字符（搜 `a\b` 实测 1 行），声明 ESCAPE 之后它才升级成转义符，所以转义器必须先把它翻倍 |
| 复审：`if res, err := List(...); err != nil \|\| res.Total != 3 { t.Fatalf("...", res.Total, err) }` | `err` 非 nil 时 `res` 是 nil，而 `t.Fatalf` 的实参在调用前就求值 → 实测 panic: invalid memory address。测试仍然算失败，但只给一段没用的炸栈，不给"为什么失败" | 拆成两步：先 `if err != nil { t.Fatalf(err) }`，再断 `res.Total` |
| 复审：预填空切片的理由写成"Find 零命中" | 变异实验把 `items := []*model.DemoItem{}` 改回 `var items []*model.DemoItem` 后**全量测试仍 ok**——守卫让单线程下的零命中路径不可达。预填真正管的是 Count 与 Find 之间被别人删光行的 TOCTOU（两个 session、无事务）。同一轮还确认 `>=` 改成 `>` 是等价变异：越界 offset 经 SQLite 也返回 0 行，预填保证 `[]` | 保留预填（前端契约不该押在守卫的写法上），注释改成 TOCTOU 说法并明说"这条路径没有测试钉它"；等价边界不加测试 |

**第三轮变异复测（这一轮改的都是注释与测试，代码只动了 offset/预填/Table 三处）**

M1b 只删升序 `id` 兜底 → `TestListOrderByCarriesIDFallback` 报 `"`price` ASC", want "`price` ASC, `id` ASC"`；`TestSortTieBreaksOnIDAndPagesWithoutGaps` 照过（这条正是它存在的理由）。
M1 整段删兜底 → 行为测试也失败（`Desc(created_at)` 首行 ID=1）。
M3a 去掉越界页守卫（保留 int64 乘法）→ `TestListExtremePageDoesNotOverflowOffset` 报 `len=12`。
M2 守卫与预填一起删 → `TestEmptyListSerializesAsJSONArray` 报"无命中时 Items 是 nil"。
M4 非法排序字段静默回退 `id` → 三个注入串全部 `code=""`。
Windows + WSL CentOS9 各跑 `-count=1`、Windows 再跑 `-count=2`：43/43 与 6/6 全过，`gofmt -l internal/` 无输出，`go vet ./internal/store/ ./internal/apperr/` 干净。

**第四轮（Task 9 复审落地的三条，均为 Minor）**：两条是注释与代码不同步——测试里的"三行"没跟着实现注释改成 4 行，预填空切片的理由描述了一条单线程下测试永远走不到的路径；第三条是测试写法本身：失败时会先炸 panic 栈而不是给出原因。复审批注为 "APPROVED-WITH-NITS，七条声称全部实测成立，未发现为跑绿而弱化的断言"。验证基线：Windows 上 go test ./internal/store/ -count=2 与 go vet ./internal/store/ ./internal/apperr/ 干净，Linux 侧 43/43（复审者在仓库外拷贝里跑实验后自行删除，仓库零改动）。

## Task 10: 服务层与 main.go 接线

**Files:**
- Create: `internal/service/settings_service.go`、`internal/service/demo_service.go`、`internal/service/stats_service.go`、`internal/store/model/setting_test.go`
- Modify: `main.go`、`internal/store/model/setting.go`（默认值补数字形态）、`internal/store/repo_chat.go`（`RecentMessages` 的 limit 兜底改取数字常量）
- Test: `internal/service/service_test.go`

> 本节在实施定稿后重写。代码块逐字取自磁盘（HEAD `554171f`），Step 顺序就是实际落地顺序——Step 1 排在测试之前是后补决定的结果，理由见勘误表第 2 行。下面两张表记的是计划原文写错的地方、两轮评审改掉的点，以及每轮的实测证据。

- [ ] **Step 1: 默认值先有数字形态，并为"两份形态一致"写断言**

`internal/store/model/setting.go`（全文）:

```go
package model

import "time"

// Setting 键名常量。Go 与前端引用同一份字符串（计划二前端有 parity 测试）。
const (
	KeyLanguage    = "ui.language"
	KeyAIBaseURL   = "ai.base_url"
	KeyAIModel     = "ai.model"
	KeyAITemp      = "ai.temperature"
	KeyAIContextN  = "ai.context_window"
	DefaultLang    = "zh-CN"
	DefaultBaseURL = "https://api.openai.com/v1"
	DefaultModel   = "gpt-4o-mini"
	DefaultTemp    = "0.7"
	DefaultContext = "20"
)

// 默认值的数字形态。为什么要两份：
//   - 字符串形态（上面那两个）是落库值——setting.value 在 SQLite 里是 TEXT，
//     而 SeedDefaults 与计划二前端的 parity 测试都引用这份字符串。
//   - 数字形态给 Go 读回落用。若每个消费方各自 ParseFloat/Atoi，就得各自决定
//     "解析失败怎么办"，本项目已经因此长出两种策略（service 在包加载时 panic、
//     RecentMessages 返回 apperr.DBInitFailed），同一个默认值常量两套失败行为。
//
// 两份形态的一致性由 setting_test.go 守住，取代运行期 panic。
const (
	DefaultTempValue    = 0.7
	DefaultContextValue = 20
)

type Setting struct {
	Key       string    `xorm:"pk 'key'" json:"key"`
	Value     string    `xorm:"'value'" json:"value"`
	UpdatedAt time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}
```

`internal/store/model/setting_test.go`（全文）:

```go
package model

import (
	"strconv"
	"testing"
)

// 默认值的字符串形态（落库、前端 parity 的依据）与数字形态（Go 读回落）必须一致。
// 只改一处不会有报错：前端显示 0.7、AI 实际用的是另一个数，分叉发生在运行期没人看的地方。
//
// 这条守卫取代旧的"消费方自己解析字符串、解析失败就 panic"的做法——那次 panic 在
// 包加载时执行，把一次手误放大成整个 service 包全灭（开机即崩），而正常运行路径
// 根本触发不了它；store 层的 repo_chat 却对同一个常量返回 apperr.DBInitFailed。
// 现在 Go 侧不解析这两个默认值：两套运行期失败策略，收成这条跑 go test 就抓得到的断言。
func TestDefaultValueFormsAgree(t *testing.T) {
	if got := strconv.FormatFloat(DefaultTempValue, 'f', -1, 64); got != DefaultTemp {
		t.Errorf("改了默认值必须同时改两处：DefaultTempValue 的字符串形态是 %q，DefaultTemp 是 %q",
			got, DefaultTemp)
	}
	if got := strconv.Itoa(DefaultContextValue); got != DefaultContext {
		t.Errorf("改了默认值必须同时改两处：DefaultContextValue 的字符串形态是 %q，DefaultContext 是 %q",
			got, DefaultContext)
	}
}
```

Run: `GOSUMDB=sum.golang.org go test ./internal/store/model/ -count=1`
Expected: `--- PASS: TestDefaultValueFormsAgree`。这条得走在 service 之前：否则回落实现要么在每个消费方各自 `ParseFloat`/`Atoi`（本项目因此长出过两套失败下场，见勘误第 2 行），要么把 `0.7`/`20` 抄成字面量。

- [ ] **Step 2: 写失败测试**

`internal/service/service_test.go`（全文）:

```go
package service

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"wails-ts-ai/internal/store"
	"wails-ts-ai/internal/store/model"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.New(filepath.Join(t.TempDir(), "svc.db"))
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("store.Close: %v", err)
		}
	})
	return s
}

// 服务层的错误只有两种下场：nil 或携带 apperr 码的 *apperr.Error 本体。
// 被 fmt.Errorf("%w") 包裹后动态类型是未导出的 wrapError，json.Marshal 得到 {}，
// 前端只能看到一个空对象（apperr_test.go 的 TestWireFormKeepsCodeOnlyForUnwrappedError 钉的就是这条）。
func assertWireCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("err = nil, want code %q", want)
	}
	if got := store.CodeOf(err); got != want {
		t.Fatalf("CodeOf(err) = %q, want %q", got, want)
	}
	body, mErr := json.Marshal(err)
	if mErr != nil {
		t.Fatalf("json.Marshal(err): %v", mErr)
	}
	if !strings.Contains(string(body), `"Code":"`+want+`"`) {
		t.Errorf("过 Wails 边界后错误体 = %s, want 含 \"Code\":%q", body, want)
	}
}

func TestSetLanguageValidatesCode(t *testing.T) {
	svc := NewSettingsService(newStore(t))

	if err := svc.SetLanguage("en-US"); err != nil {
		t.Fatalf("en-US 应通过: %v", err)
	}
	got, err := svc.Language()
	if err != nil {
		t.Fatalf("Language: %v", err)
	}
	if got != "en-US" {
		t.Errorf("Language = %q, want en-US", got)
	}
	// 前端 locales 目录只提供 zh-CN 与 en-US 两个语言包，其他值一律挡掉：
	// 传进去会让应用选中一个根本不存在的语言包。
	assertWireCode(t, svc.SetLanguage("fr-FR"), "settings.invalid_key")
}

// 校验用 TrimSpace、落库存原值会分叉：实测（改动前）SetAIConfig(BaseURL:"  https://x  ",
// Model:" m ") 能过校验，而 AIConfig() 读回 "  https://x  " / " m "。
// 前后带空格的 URL 是计划二发 HTTP 请求时的隐性失败点，所以校验什么就存什么。
func TestSetAIConfigStoresTrimmedValues(t *testing.T) {
	svc := NewSettingsService(newStore(t))
	in := AIConfig{BaseURL: "  https://x.test/v1  ", Model: "\tm\n", Temperature: 0.5, ContextN: 8}
	if err := svc.SetAIConfig(in); err != nil {
		t.Fatalf("SetAIConfig: %v", err)
	}
	got, err := svc.AIConfig()
	if err != nil {
		t.Fatalf("AIConfig: %v", err)
	}
	want := AIConfig{BaseURL: "https://x.test/v1", Model: "m", Temperature: 0.5, ContextN: 8}
	if got != want {
		t.Errorf("读回 = %q / %q, want 去空白后的 %q / %q", got.BaseURL, got.Model, want.BaseURL, want.Model)
	}
}

func TestAIConfigRoundTrip(t *testing.T) {
	svc := NewSettingsService(newStore(t))

	in := AIConfig{BaseURL: "https://x.test/v1", Model: "m", Temperature: 0.3, ContextN: 8}
	if err := svc.SetAIConfig(in); err != nil {
		t.Fatalf("SetAIConfig: %v", err)
	}
	cfg, err := svc.AIConfig()
	if err != nil {
		t.Fatalf("AIConfig: %v", err)
	}
	want := AIConfig{BaseURL: "https://x.test/v1", Model: "m", Temperature: 0.3, ContextN: 8}
	if cfg != want {
		t.Errorf("cfg = %+v, want %+v", cfg, want)
	}
}

// SetAIConfig 四个校验分支各自至少钉一条，且区间分支要测到边界两侧的"接受"侧：
// 变异测试实测过——把 ContextN 或必填字段的整个 if 块删掉，原来的 8 条服务测试全绿，
// 只有 2.5 这一个温度值有人管。边界值成对测（0/200/201、-0.1/0/2/2.5），
// 这样 `> 200` 写成 `>= 200`、`< 0` 写成 `<= 0` 这类翻转才会被抓到。
// 通过的用例不只断言 err == nil：还要读回 AIConfig() 比整个结构体，
// 确认"校验通过"真的把这套值落库了。
func TestSetAIConfigValidatesBranches(t *testing.T) {
	tests := []struct {
		name string
		in   AIConfig
	}{
		{"必填字段缺失：baseUrl 为空", AIConfig{BaseURL: "", Model: "m", Temperature: 0.5, ContextN: 8}},
		{"必填字段缺失：model 只有空白", AIConfig{BaseURL: "https://x.test", Model: "   ", Temperature: 0.5, ContextN: 8}},
		{"温度低于下界", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: -0.1, ContextN: 8}},
		{"温度高于上界", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 2.5, ContextN: 8}},
		{"上下文窗口为 0", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: 0}},
		{"上下文窗口为负", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: -1}},
		{"上下文窗口越上界", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: 201}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewSettingsService(newStore(t))
			// 注释里那句"拒绝必须一次都不落库"要真钉住：四次 Set 不原子，
			// 挡下之后库里一个字都没动，前端才不用猜这次究竟写进去几格。
			// 拿拒绝前的读数当期望值，是为了不把默认常量的字面量抄进测试。
			before, err := svc.AIConfig()
			if err != nil {
				t.Fatalf("AIConfig（拒绝前）: %v", err)
			}
			assertWireCode(t, svc.SetAIConfig(tc.in), "validation.failed")
			after, err := svc.AIConfig()
			if err != nil {
				t.Fatalf("AIConfig（拒绝后）: %v", err)
			}
			if after != before {
				t.Errorf("被拒绝的提交 %+v 仍改动了库里的配置：%+v -> %+v", tc.in, before, after)
			}
		})
	}
}

func TestSetAIConfigAcceptsBoundaryValues(t *testing.T) {
	tests := []struct {
		name string
		in   AIConfig
	}{
		{"温度下界 0", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0, ContextN: 8}},
		{"温度上界 2", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 2, ContextN: 8}},
		{"上下文窗口上界 200", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: 200}},
		{"上下文窗口下界 1", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewSettingsService(newStore(t))
			if err := svc.SetAIConfig(tc.in); err != nil {
				t.Fatalf("SetAIConfig(%+v): %v", tc.in, err)
			}
			got, err := svc.AIConfig()
			if err != nil {
				t.Fatalf("AIConfig: %v", err)
			}
			if got != tc.in {
				t.Errorf("读回 = %+v, want %+v", got, tc.in)
			}
		})
	}
}

// 库里 ai.temperature / ai.context_window 是自由文本：计划二的设置页允许用户清空，
// Set(key, "") 真能落库（Task 7 修好了 xorm 跳零值的坑），手工改库更能写出任意字符。
// 解析失败必须回落到 model 里的默认常量，不能让 ContextN 变成 0——
// 0 会让 RecentMessages 的 limit 走到兜底分支，界面上表现为"上下文窗口设置无效"却查不出原因。
func TestAIConfigFallsBackOnClearedOrCorruptValues(t *testing.T) {
	s := newStore(t)
	svc := NewSettingsService(s)

	for _, bad := range []string{"", "abc"} {
		if err := s.Settings.Set(model.KeyAITemp, bad); err != nil {
			t.Fatalf("Set(%q) temperature: %v", bad, err)
		}
		if err := s.Settings.Set(model.KeyAIContextN, bad); err != nil {
			t.Fatalf("Set(%q) contextWindow: %v", bad, err)
		}
		cfg, err := svc.AIConfig()
		if err != nil {
			t.Fatalf("AIConfig(%q): %v", bad, err)
		}
		if cfg.Temperature != 0.7 || cfg.ContextN != 20 {
			t.Errorf("坏值 %q 回落 = %+v, want temperature 0.7 / contextWindow 20", bad, cfg)
		}
	}
}

// strconv.ParseFloat 认 "NaN" / "+Inf" 这类字面量，但"解析成功"不等于"能用"：
// encoding/json 序列化不了非有限浮点数（实测报 json: unsupported value: NaN），
// 库里留一个这种值，AIConfig 这个绑定方法每次调用都失败——比回落成 0 坏得多。
func TestAIConfigFallsBackOnNonFiniteStoredValues(t *testing.T) {
	s := newStore(t)
	svc := NewSettingsService(s)

	for _, bad := range []string{"NaN", "nan", "+Inf", "-Inf"} {
		if err := s.Settings.Set(model.KeyAITemp, bad); err != nil {
			t.Fatalf("Set temperature %q: %v", bad, err)
		}
		cfg, err := svc.AIConfig()
		if err != nil {
			t.Fatalf("AIConfig 读到 %q: %v", bad, err)
		}
		if cfg.Temperature != 0.7 {
			t.Errorf("存 %q 后 Temperature = %v, want 回落 0.7", bad, cfg.Temperature)
		}
		if _, mErr := json.Marshal(cfg); mErr != nil {
			t.Errorf("AIConfig(%q) 的结果过不了序列化边界: %v", bad, mErr)
		}
	}
}

// 服务层是前端唯一能调的一层，设置全量导出是它最容易泄密口的一个方法：
// API Key 只允许待在环境变量/进程内存里（spec §6），一次 All() 就漏光了。
func TestSettingsDumpCarriesNoCredentials(t *testing.T) {
	s := newStore(t)
	svc := NewSettingsService(s)

	if err := svc.SetLanguage("en-US"); err != nil {
		t.Fatalf("SetLanguage: %v", err)
	}
	if err := svc.SetAIConfig(AIConfig{BaseURL: "https://x.test/v1", Model: "m", Temperature: 0.5, ContextN: 12}); err != nil {
		t.Fatalf("SetAIConfig: %v", err)
	}

	rows, err := svc.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("All() 返回空列表：SeedDefaults 没生效？")
	}
	secretish := regexp.MustCompile(`(?i)api.?key|secret|token|password|credential`)
	for _, row := range rows {
		if secretish.MatchString(row.Key) {
			t.Errorf("设置导出含疑似凭据键 %q（值 %q），API Key 不允许经 All() 到前端", row.Key, row.Value)
		}
	}
}

func TestStatsOverviewCounts(t *testing.T) {
	s := newStore(t)
	sessID, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	// 第二个参数是消息 role，不是语言码。
	if _, err := s.Chat.AppendMessage(sessID, "user", "hi", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := s.Demo.Create(&model.DemoItem{Name: "a", Price: 2, Quantity: 3}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	dataDir := t.TempDir()
	svc := NewStatsService(s, dataDir)
	ov, err := svc.Overview()
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if ov.Sessions != 1 || ov.Messages != 1 || ov.ItemCount != 1 {
		t.Errorf("overview = %+v, want 1/1/1", ov)
	}
	if ov.ItemValue != 6 {
		t.Errorf("ItemValue = %v, want 6（单价×数量，spec 的库存口径）", ov.ItemValue)
	}
	if ov.DBDir != dataDir {
		t.Errorf("DBDir = %q, want %q", ov.DBDir, dataDir)
	}
}

// DemoService 是纯转发，但转发也要钉住两件事：
// 一是包在 service 层的错误仍然带码（repo 已经返回 *apperr.Error 本体，这里不能加一层 %w），
// 二是 Get 可达——spec §5 承诺 repo_demo 有 Get，前端编辑弹窗要用它取库里的当前值。
func TestDemoServicePassesThroughWithCodes(t *testing.T) {
	svc := NewDemoService(newStore(t))

	if err := svc.Create(&model.DemoItem{Name: "widget", Price: 1.5, Quantity: 2}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	res, err := svc.List(store.ListQuery{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Total != 1 || len(res.Items) != 1 {
		t.Fatalf("List = %+v, want 1 行", res)
	}
	id := res.Items[0].ID

	got, err := svc.Get(id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "widget" || got.Price != 1.5 {
		t.Errorf("Get = %+v", got)
	}
	_, err = svc.Get(4242)
	assertWireCode(t, err, "db.not_found")

	got.Quantity = 5
	if err := svc.Update(got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	sum, err := svc.Summary()
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if sum.Count != 1 || sum.TotalQuantity != 5 || sum.TotalValue != 7.5 {
		t.Errorf("Summary = %+v, want count 1 / qty 5 / value 7.5", sum)
	}

	// 排序字段走不了占位参数，repo 靠白名单挡注入——码不能在这一层丢。
	if _, err := svc.List(store.ListQuery{Page: 1, Size: 10, Sort: "name; drop table"}); err == nil {
		t.Fatal("非法排序字段应被拒绝")
	} else {
		assertWireCode(t, err, "validation.failed")
	}

	n, err := svc.BatchDelete([]int64{id, 4242})
	if err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	if n != 1 {
		t.Errorf("BatchDelete = %d, want 1（不存在的 id 不计数也不报错）", n)
	}
	assertWireCode(t, svc.Delete(id), "db.not_found")
}
```

Run: `GOSUMDB=sum.golang.org go test ./internal/service/`
Expected: `undefined: NewSettingsService` 等。

- [ ] **Step 3: 实现三个 service**

`internal/service/settings_service.go`（全文）:

```go
// Package service 是前端唯一能调用的一层。约定：
// 方法一律 (T, error)；错误只携带 apperr 码；不返回 map（bindgen 会类型退化）。
//
// 错误必须是 *apperr.Error 本体，不能 fmt.Errorf("...: %w", ...) 再包一层：
// Wails 把 error 经 json.Marshal 传给 JS，包裹后的动态类型是未导出的 wrapError，
// 序列化结果是 {}，码在边界上丢失（internal/apperr/apperr_test.go 钉住了这条）。
package service

import (
	"math"
	"strconv"
	"strings"

	"wails-ts-ai/internal/apperr"
	"wails-ts-ai/internal/store"
	"wails-ts-ai/internal/store/model"
)

type SettingsService struct{ store *store.Store }

func NewSettingsService(s *store.Store) *SettingsService { return &SettingsService{store: s} }

// AIConfig 既是 AIConfig() 的返回值，也是 SetAIConfig() 的入参，只用这一个类型。
// 读写两侧字段集合本来就相同（四个键、同一份 JSON tag），拆成 Input/Output 两份
// 只会让 bindgen 生成两个一模一样的 TS 类，下一个人还得再合一次；
// 真要分开的时机是"读侧要加派生字段、写侧不接受"那天，现在没有这个约束。
type AIConfig struct {
	BaseURL     string  `json:"baseUrl"`
	Model       string  `json:"model"`
	Temperature float64 `json:"temperature"`
	ContextN    int     `json:"contextWindow"`
}

// 支持的语言与前端 locales 目录一一对应。新增语言必须同步这里。
var supportedLangs = map[string]bool{"zh-CN": true, "en-US": true}

func (svc *SettingsService) Language() (string, error) {
	return svc.store.Settings.Get(model.KeyLanguage)
}

func (svc *SettingsService) SetLanguage(code string) error {
	if !supportedLangs[code] {
		return apperr.New(apperr.SettingsInvalid, "unsupported language: "+code)
	}
	return svc.store.Settings.Set(model.KeyLanguage, code)
}

// AIConfig 读回四个 AI 设置。temperature / contextWindow 的回落直接用 model 的数字形态
// （DefaultTempValue / DefaultContextValue），不在这里解析字符串形态：解析失败就得为
// "常量写错"决定一种下场，而同一个默认值常量不该有两套（旧做法在这里 panic、
// 在 repo_chat 返回 apperr）。两份形态的一致性由 internal/store/model/setting_test.go 守住。
func (svc *SettingsService) AIConfig() (AIConfig, error) {
	// BaseURL / Model 没有默认回落：留空就是留空，计划二的设置页要把它显示成"未配置"，
	// 悄悄塞一个 https://api.openai.com/v1 进去反而让用户以为改过了。
	base, err := svc.store.Settings.Get(model.KeyAIBaseURL)
	if err != nil {
		return AIConfig{}, err
	}
	modelName, err := svc.store.Settings.Get(model.KeyAIModel)
	if err != nil {
		return AIConfig{}, err
	}
	temp, err := svc.floatSetting(model.KeyAITemp, model.DefaultTempValue)
	if err != nil {
		return AIConfig{}, err
	}
	n, err := svc.intSetting(model.KeyAIContextN, model.DefaultContextValue)
	if err != nil {
		return AIConfig{}, err
	}
	return AIConfig{BaseURL: base, Model: modelName, Temperature: temp, ContextN: n}, nil
}

// floatSetting / intSetting：读不到、是空串、解析不了或解析出的数没法进 JSON 都回落到默认常量。
// 空串是真实场景而不是假设——计划二的设置页允许清空输入框，而 SettingsRepo.Set(key, "")
// 真能把空串落库（Task 7 用 Cols("value") 修掉了 xorm 跳零值的坑）。
// 丢弃解析错误换成 0 是不可接受的：RecentMessages 拿到 limit=0 会走自己的兜底分支，
// 界面上表现为"上下文窗口设置改了没反应"，而服务层没有任何线索。
// NaN/±Inf 也走同一条回落，理由更硬：encoding/json  marshal 不了它们（实测
// "json: unsupported value: NaN"），库里留一个 "NaN" 就让整个 AIConfig 绑定调用报错，
// 比回落成 0 坏得多；而 strconv.ParseFloat 是照收的，"解析成功"不等于"能用"。
func (svc *SettingsService) floatSetting(key string, def float64) (float64, error) {
	raw, err := svc.store.Settings.Get(key)
	if err != nil {
		return 0, err
	}
	v, perr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if perr != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return def, nil
	}
	return v, nil
}

func (svc *SettingsService) intSetting(key string, def int) (int, error) {
	raw, err := svc.store.Settings.Get(key)
	if err != nil {
		return 0, err
	}
	v, perr := strconv.Atoi(strings.TrimSpace(raw))
	if perr != nil {
		return def, nil
	}
	return v, nil
}

// SetAIConfig 一次写四个键，而这四次 Set 不是原子的：中途某次失败会留下"半套配置"
// （排在前面的键已落库，后面的还是旧值）。这轮不加事务——SettingsRepo 目前没有多键写
// 接口，加它属于计划二设置页保存路径的活，不该由这里单方面往仓储层塞。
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
	if err := svc.store.Settings.Set(model.KeyAIBaseURL, in.BaseURL); err != nil {
		return err
	}
	if err := svc.store.Settings.Set(model.KeyAIModel, in.Model); err != nil {
		return err
	}
	if err := svc.store.Settings.Set(model.KeyAITemp, strconv.FormatFloat(in.Temperature, 'f', -1, 64)); err != nil {
		return err
	}
	return svc.store.Settings.Set(model.KeyAIContextN, strconv.Itoa(in.ContextN))
}

// All 供设置页一次性载入。刻意不包含 API Key：它只在内存/环境变量里（spec §6）。
func (svc *SettingsService) All() ([]*model.Setting, error) {
	return svc.store.Settings.All()
}
```

`internal/service/demo_service.go`（全文）:

```go
package service

import (
	"wails-ts-ai/internal/store"
	"wails-ts-ai/internal/store/model"
)

// DemoService 是 store.DemoRepo 的转发层：仓库返回的已经是 *apperr.Error 本体，
// 这里绝不再包一层 fmt.Errorf("%w")，否则码在 Wails 边界上会变成 {}（见包注释）。
type DemoService struct{ repo *store.DemoRepo }

func NewDemoService(s *store.Store) *DemoService { return &DemoService{repo: s.Demo} }

func (svc *DemoService) List(q store.ListQuery) (*store.ListResult, error) {
	return svc.repo.List(q)
}

// Get 给前端编辑弹窗取库里的当前值：DemoRepo.Update 是全行覆盖，
// 拿旧对象提交回去会把 price/quantity 清零（repo_demo.go 的注释有实测）。
func (svc *DemoService) Get(id int64) (*model.DemoItem, error) { return svc.repo.Get(id) }

func (svc *DemoService) Create(item *model.DemoItem) error { return svc.repo.Create(item) }
func (svc *DemoService) Update(item *model.DemoItem) error { return svc.repo.Update(item) }
func (svc *DemoService) Delete(id int64) error             { return svc.repo.Delete(id) }

// BatchDelete 是纯转发，但边界要在这层可见：SQLite 一条语句最多 32766 个绑定参数，
// 超出报 "too many SQL variables"（上限的实测与出处见 repo_demo.go 的 BatchDelete 注释）。
// 这轮不在这里分批——分批的部分失败语义（删到第几批算成功、返回行数怎么算）还没定义；
// 谁先需要它，谁就把口径定在这儿，别在转发层悄悄吞掉。
func (svc *DemoService) BatchDelete(ids []int64) (int64, error) { return svc.repo.BatchDelete(ids) }
func (svc *DemoService) Summary() (store.Summary, error)        { return svc.repo.Summary() }
```

`internal/service/stats_service.go`（全文）:

```go
package service

import "wails-ts-ai/internal/store"

type StatsService struct {
	store   *store.Store
	dataDir string
}

func NewStatsService(s *store.Store, dataDir string) *StatsService {
	return &StatsService{store: s, dataDir: dataDir}
}

type Overview struct {
	Sessions  int64   `json:"sessions"`
	Messages  int64   `json:"messages"`
	ItemCount int64   `json:"itemCount"`
	ItemValue float64 `json:"itemValue"`
	DBDir     string  `json:"dbDir"`
}

// Overview 直接持多个 repo，不借道其他 service（spec §3 边界规则 2）。
func (svc *StatsService) Overview() (Overview, error) {
	sessions, err := svc.store.Chat.ListSessions()
	if err != nil {
		return Overview{}, err
	}
	messages, err := svc.store.Chat.CountMessages()
	if err != nil {
		return Overview{}, err
	}
	summary, err := svc.store.Demo.Summary()
	if err != nil {
		return Overview{}, err
	}
	return Overview{
		Sessions:  int64(len(sessions)),
		Messages:  messages,
		ItemCount: summary.Count,
		ItemValue: summary.TotalValue,
		DBDir:     svc.dataDir,
	}, nil
}
```

`internal/store/repo_chat.go` 的 `RecentMessages` 兜底分支（原计划是 `n, _ := strconv.Atoi(...)` 加一条 `apperr.DBInitFailed`，删掉的理由见勘误第 2 行）:

```go
// RecentMessages 取最近 limit 条并按时间正序返回（AI 上下文顺序敏感）。
func (r *ChatRepo) RecentMessages(sessionID int64, limit int) ([]*model.ChatMessage, error) {
	exist, err := r.engine.ID(sessionID).Exist(new(model.ChatSession))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	if limit <= 0 {
		// 调用方是计划二的 AI 服务，传的是设置里的 ai.context_window（本轮没有消费者，
		// grep RecentMessages 只有这里和测试），所以这层只兜住 <=0。
		// 兜底取 model.DefaultContextValue——那个数字形态就为这件事存在：
		// 不重写字面量 20（两处各写一份迟早分叉），也不在这里 Atoi 字符串形态
		// （那等于当场为"仓库自己把常量写错"决定一种失败下场，而 service 层当年
		// 对同一个常量选的是另一种）。这种手误现在由 model/setting_test.go 的
		// 形态一致性断言来抓，不再靠运行期分支。
		limit = model.DefaultContextValue
```

- [ ] **Step 4: 跑测试确认通过**

Run: `GOSUMDB=sum.golang.org go test ./internal/service/ -v`
Expected: 10 个顶层用例、11 条子测试全 PASS。

- [ ] **Step 5: 改写 main.go 为组合根**

`main.go`（全文）:

```go
package main

import (
	"embed"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"wails-ts-ai/internal/apperr"
	"wails-ts-ai/internal/config"
	"wails-ts-ai/internal/service"
	"wails-ts-ai/internal/store"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
// See https://pkg.go.dev/embed for more information.

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Register a custom event whose associated data type is string.
	// This is not required, but the binding generator will pick up registered events
	// and provide a strongly typed JS/TS API for them.
	application.RegisterEvent[string]("time")
}

// main 是组合根：外部输入只在 config.Load() 处进一次，往下全部是参数。
// 顺序固定为 config → store → services → application，任何一步失败都在窗口出现前退出。
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	db, err := store.New(cfg.DBPath)
	if err != nil {
		// fail fast：数据库是其余功能的前提，不留半死状态。
		log.Fatalf("database init failed (%s): %v", apperr.Code(err), err)
	}

	settings := service.NewSettingsService(db)
	demo := service.NewDemoService(db)
	stats := service.NewStatsService(db, cfg.DataDir)
	// cfg.AIAPIKey 到这里为止还没有消费者（AI 在计划二）。它届时只能作 ChatService 的构造参数，
	// 不能挂成绑定对象的导出字段——Wails 会把导出字段序列化给前端（spec §6）。

	app := application.New(application.Options{
		Name:        "wails-ts-ai",
		Description: "Wails3 + React + shadcn 模板",
		Services: []application.Service{
			// GreetService 是官方 react 模板自带的最小演示（frontend/src/App.tsx 仍在用），
			// 计划二替换前端时一并删掉。
			application.NewService(&GreetService{}),
			application.NewService(settings),
			application.NewService(demo),
			application.NewService(stats),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// WAL 库必须显式关：不关的话异常退出会留下 -wal/-shm 文件，checkpoint 也没跑完。
		OnShutdown: func() {
			if err := db.Close(); err != nil {
				log.Printf("close db: %v", err)
			}
		},
	})

	// 'BackgroundColour' 不是装饰：前端挂载前的这几帧由它决定，
	// 去掉深色底会让一个以主题化 UI 为卖点的模板在启动时闪一下白。
	// 'URL' 是 "/" —— 资源都由 Asset handler 从根提供，写别的等于自己切断回退。
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "wails-ts-ai",
		Width:  1200,
		Height: 800,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})

	// Create a goroutine that emits an event containing the current time every second.
	// The frontend can listen to this event and update the UI accordingly.
	go func() {
		for {
			now := time.Now().Format(time.RFC1123)
			app.Event.Emit("time", now)
			time.Sleep(time.Second)
		}
	}()

	// Run the application. This blocks until the application has been exited.
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
```

- [ ] **Step 6: 校验 `OnShutdown` 这个字段在 v3.1.0 真存在**

Run:
```bash
grep -rn "OnShutdown" $(go env GOMODCACHE)/github.com/wailsapp/wails/v3@v3.1.0/pkg/application/application_options.go | head -3
```
Expected: 命中 `OnShutdown func()`（本机 v3.1.0 实测在 `application_options.go:81`）。若**未命中**，说明该版本生命周期钩子叫别的名字（`grep -rn "Shutdown" .../pkg/application/*.go | head` 找出真实名字后改用它），**不要**改成不加关闭钩子——WAL 库不关会在异常退出时留下 `-wal` 文件。

- [ ] **Step 7: 全量编译与测试**

Run:
```bash
GOSUMDB=sum.golang.org go build .
GOSUMDB=sum.golang.org go test ./internal/... -count=1
GOSUMDB=sum.golang.org go vet ./internal/... .
```
Expected: 三条都成功；测试计数 apperr 6 / config 3 / service 10 / store 43 / store/model 1 = **63** 条顶层用例（另有 12 条子测试）。`go build` 需要 `frontend/dist` 存在（Task 1 Step 5 已建）。
不要用 `go build ./...`：模板的 `build/ios` 里没有 `func main`，那条命令在本仓库**必红**（详见 Task 12）。`go test ./internal/...` 与 `go vet ./internal/... .` 实测干净；计划原文写的 `go test ./...`/`go vet ./...` 也实测通过（`build/ios` 被 `//go:build ios` 排除在包列表外），但定稿按上面的范围写，避免与 `go build ./...` 混成一条坑。

- [ ] **Step 8: 提交**

落地顺序与提交（每个提交都是一条可独立回退的意图）:

| SHA | 内容 |
| --- | --- |
| `2405e48` | 三个 service + main 组合根（首版） |
| `957e050` | 自评审修订：边界断言收紧到 `"Code"` 字段本体、helper 命名对齐 |
| `9aa1405` | 读路径挡掉 NaN/±Inf（解析成功不等于能过序列化边界） |
| `a609494` | 默认值改数字形态，删包加载 panic 与写侧 NaN 子句；`SetAIConfig` 非原子、`BatchDelete` 上限、`main.go` import 分组三处记账 |
| `1d99475` | 自评审：`setting_test.go` 的断言跑在 `go test` 里，不是编译期 |
| `a8e8025` | `AIConfigInput` 并入 `AIConfig`，读写共用一个类型 |
| `b410307` | 补 `SetAIConfig` 三个空转校验分支的边界与接受侧覆盖；语言码注释去掉未证实的后果 |
| `6d17711` | `SetAIConfig` 存的就是校验过的那份值（先 trim 再校验） |
| `554171f` | "拒绝即不落库"从注释升级为断言；`repo_chat.go` 调用方注释改准 |

**本任务实测记录（计划原文写错或被评审改掉的点，逐条复现）**

| 计划原文 | 实测 | 处置 |
| --- | --- | --- |
| `temp, _ := strconv.ParseFloat(tempStr, 64)` / `n, _ := strconv.Atoi(contextStr)`，注释说"若计划二暴露清空设置再回落" | 那条"以后"的路径现在就能走到：Task 7 用 `Cols("value")` 修好 xorm 跳零值后，`Set(key, "")` 真能把空串落库。照原文写法 `ContextN` 变 0，而 `RecentMessages` 对 `limit<=0` 有自己的兜底 → 界面表现为"上下文窗口改了没反应"，服务层没有任何线索 | 读路径抽成 `floatSetting`/`intSetting`：读不到、空串、解析不了都回落到默认常量，并把这段理由写进注释 |
| 回落怎么实现，计划没说；首版在包加载时 `mustParseFloat`/`mustParseInt`，解析失败 panic | 把 `model.DefaultTemp` 改成 `"abc"`：整个 service 包 9 条测试全灭（panic 在包初始化阶段执行，等于开机即崩），而正常运行路径根本触发不了它。同一个项目里 `repo_chat.RecentMessages` 对同一次解析失败选的是返回 `apperr.DBInitFailed`——**同一个默认值常量两套失败下场** | 删掉两处 parse，不新增第三处：`model` 补数字形态 `DefaultTempValue`/`DefaultContextValue`（字符串形态留着，它是落库值和计划二前端 parity 的依据），两份形态的一致性由 `setting_test.go` 断言。库外副本双向变异复现：只改字符串形态 → 仅 model 那条 FAIL、service 与 store 全绿；只改数字形态 → model 与写死的期望值一起报 |
| 计划原文对 NaN/±Inf 零处理；实施中写侧一度加 `math.IsNaN(in.Temperature)` 并配一条测试 | `strconv.ParseFloat("NaN")` 解析成功，但 `json.Marshal` 报 `json: unsupported value: NaN`——库里留一条这种值，`AIConfig` 这个绑定方法**每次调用**都失败，比回落成 0 坏得多。写侧相反：node 实测 `JSON.stringify(NaN)` 与 `JSON.stringify(Infinity)` 都是 `null`，非有限数经前端进不来，±Inf 真到了也被 `>2` 挡掉 | 读侧 `floatSetting` 保留 `IsNaN/IsInf` 回落 + `TestAIConfigFallsBackOnNonFiniteStoredValues`（顺带断结果能过序列化）；写侧那条子句删——它只由自己的测试自证 |
| `if strings.TrimSpace(in.BaseURL) == "" \|\| strings.TrimSpace(in.Model) == ""` 校验，`Set(model.KeyAIBaseURL, in.BaseURL)` 落库 | 校验的是 trim 后的值，存的是原值。探针实测：`SetAIConfig(BaseURL:"  https://x  ", Model:" m ")` 过校验，`AIConfig()` 回读 `BaseURL="  https://x  " Model=" m "`。带空格的 URL 要到计划二的 HTTP 请求才炸，炸点离写入点隔一个功能 | 入口先 `TrimSpace` 回写 `in.BaseURL`/`in.Model`，校验与落库同一个值，并用 `TestSetAIConfigStoresTrimmedValues` 钉住 |
| 三个校验分支（必填、温度区间、窗口区间）计划只配一条 `2.5` 的用例 | 库外副本变异：删掉 `in.ContextN <= 0 \|\| in.ContextN > 200` 整块，8 条服务测试全绿；删掉必填整块，同样全绿。区间边界与必填约束当时只是口头契约 | 表驱动补 7 例拒绝（含全空白 model、`-0.1`、`2.5`、窗口 `0`/负/`201`）与 4 例接受（温度 `0`/`2`、窗口 `1`/`200`，接受侧读回整个结构体比较）。变异复测：删块 FAIL、`>200`→`>=200` FAIL、`<0`→`<=0` FAIL |
| 测试注释写着"拒绝必须一次都不落库"，但断言只看错误码 | 变异 M5：把窗口校验整块挪到三次 `Set` 之后 → `assertWireCode` 全绿，而库里 `BaseURL`/`Model` 已被写进去、`Temperature` 还是旧值（正是 `SetAIConfig` 注释里承认的非原子形态） | 拒绝前后各读一次 `AIConfig()` 比较；期望值取拒绝前的读数，而不是把 `0.7`/`20` 抄进测试（那等于多一个漂移点） |
| `AIConfig` 与 `AIConfigInput` 两个结构体 | 四个字段、四份 JSON tag 逐行相同，代码和注释都没交代为什么要两份；bindgen 会生成两个一模一样的 TS 类 | 合并成一个 `AIConfig`，`AIConfig()` 返回它、`SetAIConfig` 收它，不留别名也不留兼容 shim。**bindgen 能否接受同类型既作返回值又作入参由 Task 11 实测**；若被拒就拆回两个类型并写真实 WHY |
| service 列表里没有 `Get`（`DemoService` 只有 List/Create/Update/Delete/BatchDelete/Summary） | spec 第 118 行承诺 `repo_demo` 有 `Get`；`DemoRepo.Update` 是全行覆盖，编辑弹窗拿不到库里的当前值就会把 price/quantity 提交成 0 | `DemoService.Get` 纯转发补上，`TestDemoServicePassesThroughWithCodes` 同时钉住"不存在返回 `db.not_found`" |
| 服务层错误只要"是 apperr 码"即可 | `fmt.Errorf("...: %w", ...)` 包裹后 Go 侧 `Code()` 仍解得出码，`json.Marshal` 却是 `{}`——测试全绿而前端丢掉错误码 | `assertWireCode` 两头都断：`store.CodeOf(err)` 与 marshal 文本含 `"Code":"<码>"`（序列化形态的原始证据在 `internal/apperr/apperr_test.go`） |
| 注释「其他语言码一律挡掉，否则界面会切到一个不存在的语言包上白屏」 | 前端还不存在（计划二），"白屏"是没验证过的推断；主流 i18n 库缺包通常回落而不是白屏 | 改成可核实的事实：前端 `locales` 只有 `zh-CN`/`en-US` 两个目录，不支持的码会选到一个不存在的语言包 |
| `repo_chat.go` 注释「调用方（Task 10 服务层）传的是设置里的 ai.context_window」 | Task 10 没有 chat service：`grep RecentMessages` 只有声明本身与测试，无生产调用方 | 改成"调用方是计划二的 AI 服务"，并注明本轮无消费者 |

**两轮评审与推迟项**

- 评审一（规格符合性）：ISSUES，只一处——同一个默认常量两套失败下场（包加载 panic vs `apperr.DBInitFailed`）。修法由 orchestrator 定为"删两处 parse"，落地 `a609494` + `1d99475`。
- 评审二（代码质量）：CHANGES REQUESTED，1 Important + 4 Minor。**每条先在库外副本复现再采纳**：M1/M2（删校验块全绿）、trim 探针、两个结构体逐字段相同、注释推断未证实，全部实测成立。落地 `a8e8025`（合类型）、`b410307`（补覆盖 + 改注释）、`6d17711`（校验即落库）、`554171f`（拒绝不落库断言 + `repo_chat.go` 调用方注释）。
- 推迟到计划二（本轮只记不修）：① `DemoService`/`DemoRepo` 收 `*model.DemoItem`，JS 传 `null` 若能反序列化成 nil 指针则在 `repo_demo.go` 的 `item.Name` 处 panic、panic 过边界必然丢码——能否触发取决于 Wails 的反序列化，本机未验证；② `StatsService.Overview()` 用 `Chat.ListSessions()` + `len()` 数会话，缺 `CountSessions`，等于在服务层重演仓储逻辑；③ `SetAIConfig` 四次写的事务化；④ `BatchDelete` 超 SQLite 32766 绑定参数上限后的分批语义；⑤ `AIConfig` 单类型既作入参又作返回值，等 Task 11 的 bindgen 结果说话。
- 验证基线：Windows `go test ./internal/... -count=1` 五包 63 条全绿（Task 11 补 nil 守卫后为 64 条：service 10 → 11）、`gofmt -l internal/ main.go` 空、`go vet ./internal/... .` 与 `go build .` 干净。Linux 侧 `CGO_ENABLED=0 GOOS=linux go test -c` 交叉编译 apperr/config/service/store/store-model 五个测试包，在 WSL（CentOS9-stream，`Linux 5.15.167.4-microsoft-standard-WSL2`）逐个跑，全部 `PASS`。变异、探针与交叉产物一律在仓库外进行并当场删除，`find . -name '*.test'` 为空、`git diff 1d99475..HEAD -- go.mod go.sum` 为 0 行。

## Task 11: 绑定生成冒烟

**Files:**
- 生成: `frontend/bindings/**`（`.gitignore:7` 忽略，不提交）

- [ ] **Step 1: 生成 TS 绑定**

Run:
```bash
GOSUMDB=sum.golang.org wails3 generate bindings -ts -d frontend/bindings
```
实测输出（v3.1.0）:
```
 INFO  Processed: 309 Packages, 4 Services, 14 Methods, 0 Enums, 7 Models, 1 Event in 3.9950679s.
 INFO  Output directory: E:\ai_workspace\wails-ts-ai\frontend\bindings
```
4 个 service = `GreetService` + Settings/Demo/Stats；14 个方法 = Settings 5（`Language`/`SetLanguage`/`AIConfig`/`SetAIConfig`/`All`）+ Demo 7（`List`/`Get`/`Create`/`Update`/`Delete`/`BatchDelete`/`Summary`）+ Stats 1 + Greet 1。数字对不上就是有 service 或方法没进绑定。
产出目录是 `frontend/bindings/wails-ts-ai/`——module path **原样带连字符**，计划原文猜的 `wails_ts_ai` 是错的；前端 import 路径以这里为准。
若报 `go build` 类错误，先回 Task 10 Step 7 把编译修干净。

- [ ] **Step 2: 确认三个 service 都进了绑定**

Run: `ls frontend/bindings/wails-ts-ai/internal/service/`
实测: `demoservice.ts`、`settingsservice.ts`、`statsservice.ts`、`models.ts`、`index.ts`。`index.ts` 聚合三个 service 命名空间，并 `export { AIConfig, Overview }`（这两个是 service 包自己的返回模型；`ListQuery`/`ListResult`/`Summary` 在 `../internal/store/`，`DemoItem`/`Setting` 在 `../internal/store/model/`）。
若某个 service 没出现，说明它的方法签名不被 bindgen 接受（最常见是返回了 map 或多返回值形态）——按 spec §7 约定改成 struct 返回，不要绕过。

- [ ] **Step 2b: 确认密钥没有跟着绑定跑到前端（Task 4 质量评审定的守卫）**

Run:
```bash
grep -rni "AIAPIKey\|api_key\|apikey" frontend/bindings/ | head
```
实测: **无输出**（`config.Config` 不是注册的服务，本来也不该出现）。这一条把"密钥只在 Go 侧、永不入库、也不下发前端"（spec §6）变成可机检的断言。若命中，说明有服务把 `Config` 或密钥字段当成返回值暴露了，**按 spec §7 改掉返回结构**，不要加 ignore。

- [ ] **Step 2c: 读一遍生成的签名（计划二的类型契约在这里定型）**

实测 `frontend/bindings/wails-ts-ai/internal/service/demoservice.ts` 里的签名形态：
```ts
export function Create(item: model$0.DemoItem | null): $CancellablePromise<void>
export function Get(id: number): $CancellablePromise<model$0.DemoItem | null>
export function List(q: store$0.ListQuery): $CancellablePromise<store$0.ListResult | null>
export function BatchDelete(ids: number[]): $CancellablePromise<number>
```
Go 的 `*T` 无论是入参还是返回值，都生成成 `T | null`。两条后果：
1. **入参侧**：`null` 在生成的类型上是合法输入，不是"前端大概不会这么传"。库里传下来的实现在 `repo_demo.go` 是 `item.Name` 解引用，库外副本实测当场 `panic: invalid memory address or nil pointer dereference`，而 panic 过 Wails 边界只剩一条没有码的错误。已在 `fc51d97` 把 `Create`/`Update` 的 nil 挡成 `validation.failed`，并由 `TestDemoServiceRejectsNilItem` 钉住（JS 传 `null` 是否真反序列化成 Go nil 仍未验证，但这条守卫让验证失败的下场从崩一次调用变成一条可显示的错误）。
2. **返回值侧**：`ListResult | null`、`DemoItem | null` 是计划二每个表格/弹窗都要处理的形状。仓储层不会返回 `(nil, nil)`（缺行一律 `db.not_found`），所以这里的 `| null` 是 bindgen 对指针的机械映射，不代表业务上取不到值。

- [ ] **Step 3: 确认忽略生效**

Run: `git status --short | grep bindings || echo "bindings 未被跟踪（正确）"`
Expected: 打印"bindings 未被跟踪（正确）"（实测由 `.gitignore:7` 的 `frontend/bindings/` 兜住）。

- [ ] **Step 4: 提交计划一的收尾检查**

Run: `git log --oneline | head -14`
Expected: Task 1~10 每条提交都在，工作区干净（`git status --short` 无输出）。**本任务不产生提交**——绑定是生成物。

**本任务实测记录**

| 计划原文 | 实测 | 处置 |
| --- | --- | --- |
| 产出目录"应为 `frontend/bindings/wails_ts_ai/`" | 实际是 `frontend/bindings/wails-ts-ai/`：bindgen 按 module path 建目录，连字符不做转换。`frontend/src/App.tsx:3` 现有的 `../bindings/wails-ts-ai` 是对的 | 计划二所有 import 以 `wails-ts-ai` 为准；目录名写进 Step 1 |
| 「Task 10 勘误表第 7 行」留下的悬空问题：`AIConfig` 合成一个类型后能否既作返回值又作入参 | bindgen 接受：`models.ts` 生成一个 `AIConfig` 类，`AIConfig()` 返回它、`SetAIConfig($in: AIConfig)` 收它，无报错无退化 | 合并维持，不拆回两个类型 |
| 没提生成的调用形状 | 方法是 `$Call.ByID(1770134698, $in)`——按**数字 ID** 调用而不是方法名字符串 | 改任何 service 的签名/方法集必须重新生成绑定，否则前端调到错误的 ID；`frontend/bindings` 是 gitignore 的生成物，`npm run build` 前必须先跑本命令 |
| 没提运行时依赖 | bindings 每个文件都 `import ... from "@wailsio/runtime"`，而 `frontend/package.json:13` 已有 `"@wailsio/runtime": "3.1.0"` | 无需动作，记录为计划二 `tsc` 能过的前提 |
| 没提事件的生成结果 | `application.RegisterEvent[string]("time")` 生成 `frontend/bindings/events/index.ts` 里的 `export const Time = "time"`，并挂了 wails 内部的 `eventcreate.ts`/`eventdata.d.ts` | 计划二若要周期事件，照此形态注册即可拿到强类型常量 |
| `go mod tidy` 会不会被这条命令带出来（`task generate:bindings` 会，见 Task 12） | 不会：`wails3 generate bindings` 跑完后 `go.mod`/`go.sum` 的 md5 与跑前逐字节相同（`c65b135b…` / `9599f484…`） | 直接用本命令做冒烟，不要用 `task generate:bindings` |

## Task 12: 移交计划二

不写代码，只确认交接物：

- [ ] **Step 1: 记录计划一实测结论**

在 `docs/superpowers/plans/2026-11-04-wails3-template-part2-frontend-and-ai.md` 顶部写下（计划二文件此时创建）：
- Task 5 胜出的 DSN 形式（bare 还是 uri）
- Task 10 Step 6 查到的真实关闭钩子名字
- bindgen 产出目录的确切名字（`frontend/bindings/<...>`）
这三条是计划二所有前端步骤 import 路径的依据，不能靠猜。

另需转给计划二的两个已知毛边（实测）：`.gitignore:3` 的 `bin` 未锚定，会连带忽略任意层级的 `bin/`（如 `scripts/bin/deploy.sh`），计划二若引入此类脚本要改成 `/bin`；`*.db` 同样会吞掉 `internal/store/testdata/*.db` 这类合法 fixture，所以测试一律用 `t.TempDir()`，不要往 testdata 放 `.db`。另外 vite 默认 `emptyOutDir` 会让 `npm run build` 删掉 `frontend/dist/.gitkeep`，计划二需在 `package.json` 的 build 后置步骤里恢复它（或改用不受 emptyOutDir 影响的位置）。

- [ ] **Step 2: 确认计划二的输入未变**

`go test ./...` 全绿、`go build .` 通过、bindings 可生成——计划二在这三者成立的前提下开工。（`go build ./...` 因 `build/ios` 必红，见开头技术栈注记，不作为验收项。）

- [ ] **Step 3: 重写 `README.md`（补 Task 1 评审发现的无主项）**

官方模板的 README 对本项目是**错的**，逐条核实过：`README.md:23` 说产物在 `build` 目录（实际是 `bin/`，见 `Taskfile.yml:4` `BIN_DIR: "bin"`）、`:29-37` 指向不存在的 `v3/examples` 与"alpha phase"、`:49` 说有 `app.go`（实际是 `greetservice.go`）、`:50` 说有 `wails.json`（v3.1.0 的配置载体是 `build/config.yml`）。模板项目的 README 骗人比没有更糟。

改法：保留可用的安装/运行段落，删掉上述四条错误陈述，并写清
- 前置：`go 1.26+`（`GOTOOLCHAIN=auto` 会自动拉）、Node、`wails3` v3.1.0；
- 跑起来：`npm install`（在 `frontend/`）→ `task dev`（等价于 `wails3 dev -config ./build/config.yml`）；
- 测试：`go test ./...`；
- AI 密钥：**只用 `WAILS_AI_API_KEY` 环境变量或设置页的内存覆盖，绝不落库**，并明确建议用操作系统密钥串而不是明文文件；
- 若本机 sumdb 不可达：`GOSUMDB=sum.golang.org` 前缀，**不要**用 `GOSUMDB=off`/`GOPRIVATE=*` 绕过校验。

还要写进 README 的三条（Task 2 质量评审实测，别漏）：
- **Go 1.26 是硬下限**：`modernc.org/sqlite@v1.61.1/go.mod:3` 与 wails v3.1.0 都声明 `go 1.26.0`（本机 go 1.22.9 靠 `GOTOOLCHAIN=auto` 自动拉，实测 GOROOT 落在 `GOMODCACHE/golang.org/toolchain@...go1.26.0...`）。离线或代理不可达的 fresh clone 会在拉 toolchain 这一步就失败，且**降低 go.mod 里的 directive 没用**——依赖本身要 1.26。
- **`go build ./...` 必红不是坏了**：模板的 `build/ios` 里没有任何 `func main`（`main_ios.go:22` 只是调用 `main()`，且被 `//go:build ios` 排除）。要编桌面二进制用 `go build .`。
- **`task dev` / `wails3 build` / `task generate:bindings` 会跑 `go mod tidy`**（`build/Taskfile.yml:180` → `:4`）。等 `internal/` 真的 import 了 xorm/sqlite/xdg 之后再跑；在此之前跑会把无人引用的三个依赖从 go.mod 里静默删掉。
  > **Task 12 执行时推翻**：当时 grep v3.1.0 的 Go 源码找 `exec.Command("go", "mod", "tidy")`，只命中一处定义（`internal/templates/templates.go:732`）、唯一调用者同文件 `:592`（即 `wails3 init`），于是判定 `task dev`/`wails3 build` 不 tidy，README 按这条写。
  > **收尾整体评审再推翻回来（这条才是实测版）**：那次 grep **只查了 Go 源码，漏了 Taskfile 里 shell-out 的路径**。`wails3 task build -dry` 打印的第一行就是 `task: [windows:common:go:mod:tidy] go mod tidy`——链路 `build/config.yml:54` 的 blocking `wails3 build DEV=true` → `internal/commands/task_wrapper.go:157` `operations.task("build")` → 根 `Taskfile.yml:25` `{{.GOOS}}:build` → `build/windows/Taskfile.yml:37` `deps: common:go:mod:tidy` → `build/Taskfile.yml:4`；darwin/linux/ios/android 的 Taskfile 同样带这条 dep。所以原文"会跑 tidy"成立，只有"`wails3 generate bindings` 单独跑不 tidy"（Task 11 md5 实测）仍然成立。README 已改回，并补了 fresh clone 第一次 `task dev` 需联网/GOSUMDB 的提醒。
- **模板复用改名清单**（`config.go` 的 `// AppID ...（见 README）` 这句注释目前是指向不存在内容的悬空引用，Task 4 质量评审指出）：改 `go.mod` 的 `module`、`internal/config` 的 `AppID`、以及 `frontend/bindings` 的 import 路径三处必须同步，否则 embed 与 bindgen 会各指一头。
- 前端产物：`npm run build` 前需先 `wails3 generate bindings -ts -d frontend/bindings`，否则 `frontend/src/App.tsx:3` 的 `../bindings/wails-ts-ai` import 会让 `tsc` 直接失败（bindings 是生成物，已 gitignore）。


### Task 12 执行记录（已执行）

Step 1 的三条硬性事实 + 计划二开工输入：写进新建的 `docs/superpowers/plans/2026-11-04-wails3-template-part2-frontend-and-ai.md`（目前只有移交清单，任务正文留给 writing-plans）。三条实测结论：

1. **DSN 形式**：`bare`（`file:<路径>?_pragma=...`，`internal/store/dsn.go:24`），uri 三斜线形式同可用；`%`/`?`/`#` 三个字符必须先转义（Task 5 实测含 `%41` 的路径会静默打开 `wAx.db`）。
2. **关闭钩子的真名**：`OnShutdown func()`（`application_options.go:81`），`main.go` 已用它关库。
3. **绑定目录**：`frontend/bindings/wails-ts-ai/`（连字符原样，不是 `wails_ts_ai`）；service 绑定在 `internal/service/{settings,demo,stats}service.ts`。

Step 2 的输入确认：`go test ./internal/...` 64 例全绿（Windows + WSL CentOS9 各一遍，Linux 侧 `CGO_ENABLED=0` 交叉编译 5 个测试包）、`go build .` 通过、bindings 可生成且 `go.mod`/`go.sum` 未变。

Step 3 的 README 已重写，四条模板谎言逐条处理：产物目录改成 `bin/`（`Taskfile.yml:5`）、删掉 `v3/examples` 与 "alpha phase"、`app.go` 改 `greetservice.go`、`wails.json` 改 `build/config.yml`。另外三条计划原文没写、实测后补进 README：`go test` 的范围按 `./internal/...` 写（原文 `go test ./...` 会把 `build/ios` 算进去，虽然实测也过，但和"别用 go build ./..."放一起容易被误读）、tidy 触发范围按上面的推翻版写（**该推翻版随后被收尾整体评审用 `wails3 task build -dry` 再推翻，见上一条引文的第二段**）、`config.go:12` 那句"见 README"的悬空引用现在真的有内容可对（复用改名清单）。

移交清单里另外记了 5 条计划一推迟项（`SetAIConfig` 事务化、`BatchDelete` 分批、`CountSessions`、JS `null` → Go nil 未验证、AI 模块本身）、2 条 spec 与代码的分叉（`ListMessages` vs `RecentMessages`；码表缺 `validation.failed`），以及 `| null` 的绑定契约与 `$Call.ByID` 的数字 ID 调用形态。

---

## Self-Review 结论（已执行）

- **Spec 覆盖**：§5 数据层（Task 4~9）、§7 错误处理与服务约定（Task 3、Task 10）、§3 边界（Task 10 Step 5 的 `StatsService` 直持 repo、`DemoService` 只持一个 repo、main 注入 config）、§6 的 AI 层与 §2/§4 的前端明确划给计划二。无遗漏项。
- **占位符**：无 TBD/TODO。Task 6 Step 5 明确说明"本步编译不过"是包内互相依赖造成的**施工顺序**问题，并在 Task 9 Step 5 统一提交，不是待补的洞。
- **类型一致性**：`store.New(path) (*Store, error)`、`CodeOf/Code`、`ListQuery/ListResult/Summary`、`Overview{Sessions,Messages,ItemCount,ItemValue,DBDir}` 在 Task 6/9/10 与测试中签名一致；`apperr` 常量名在 Task 3 定义、Task 5~10 消费一致（`SettingsInvalid` → `settings.invalid_key`，`ValidationFailed` → `validation.failed`）。

---

## 收尾整体评审（已执行，1 Blocker + 4 Important + 7 Minor）

评审报告每条都先在磁盘上复现再处理（`verify-agent-review-claims`）。**成立的**：

| 项 | 复现证据 | 处理 |
| --- | --- | --- |
| **B1：Task 12 推翻"`task dev`/`wails3 build` 会 tidy"是错的** | `wails3 task build -dry` 第一行 `task: [windows:common:go:mod:tidy] go mod tidy`；dep 在 `build/{windows,darwin,linux,ios,android}/Taskfile.yml` 全都挂着。Task 12 那次只 grep 了 Go 源码的 `exec.Command("go","mod","tidy")`，漏了 shell-out | README:59 与移交清单 §6 改回实测版；计划一原文见 Task 12 那条引文的第二段 |
| **tidy 一跑就证明计划一期间没人跑过**：xorm/sqlite/xdg 还挂 `// indirect` | 真跑一次 tidy：`go.mod` 三行升为直接 require、`go.sum` +48 行（md5 `c65b135b…`→`60185423…`） | 已提交 tidy 后的 go.mod/go.sum；README 写明 fresh clone 第一次 `task dev` 会联网 |
| **I1：`[]*T` → `(T \| null)[]`** | `bindings/…/internal/store/models.ts:50`、`settingsservice.ts:31`；`frontend/tsconfig.json:19` `strict: true` | 移交清单 §3 新增一行，并把"表格可以直接 .map"改成"数组可以、元素不可以" |
| **I2：排序白名单是 snake_case 库列名** | `repo_demo.go:36` vs `model/demo.go:10` 的 `json:"createdAt"` | §3 新增"列 → 排序键要映射"一行 |
| **I3：`Create` 不回传新 id** | `demoservice.ts:37` 是 `Promise<void>`；Go 侧 `Insert(item)` 写回了 id 但方法只返回 error | §3 新增一行，给出两条接法 |
| **I4：spec 承诺原生错误对话框，代码是 `log.Fatalf`，且生产构建连日志都看不见** | `main.go:36`/`:42` vs spec:104/:195；`build/windows/Taskfile.yml:60` 非 DEV 分支带 `-H windowsgui`（`-dry DEV=true` 实测不带） | §4 从"两处"改为分叉清单第 4 条，附 v3.1.0 dialog 在 `Run()` 前弹不出来这条实测（`dialogs_before_run_test.go:9-13`）与三个可选方案 |
| **Minor：`store_test` 只断了 journal_mode，计划一交付表 :38 承诺 WAL+foreign_keys** | 补断言后 `PRAGMA foreign_keys` 实测回 `"1"`（绿）；删掉 dsn.go 里那条 pragma 立刻 `= "0"` FAIL | `TestNewActuallyAppliesPragmas` 改成两 pragma 循环 |
| **Minor：跨边界 DTO 的 JSON 键名无人钉** | bindings 是 gitignore 的生成物，计划二手写 TS 层时改名不会有任何编译/测试失败 | 新增 `store/json_keys_test.go` + `service/json_keys_test.go`；变异实测：`total`→`totals`、`baseUrl`→`baseURL` 双双 FAIL |
| **Minor：README 说 `All()` "由白名单封闭"** | 白名单其实在 `SettingsRepo.Set`（`repo_settings.go:49`），`All()` 是全表 dump | README:44 改成"写路径只可能出现这五个键，`All()` 的安全性来自它" |
| **Minor：`store.CodeOf` 注释称"供测试与服务层复用"** | grep 全仓：生产路径用 `apperr.Code`（`main.go:42`），`CodeOf` 只在测试里出现 | 注释改成"给测试用的取码简写" |
| **Minor：`Language()` 没有回落** | `repo_settings.go:41` 缺行返回 `("", nil)`，读路径不校验 | 移交清单 §5 记一行：i18n 初始化必须自己兜底 |
| **Minor：四张表没有 FK 约束** | `model/chat.go:16` 的 `session_id` 只是 `index`；级联靠 `repo_chat.go:47` 的手写事务 | §5 记一行，并注明"若要加数据库级 FK，先实测 `Sync` 会不会给已存在的表补约束" |

**未采纳/无需处理**：`go.mod` 的 `// indirect` 标记本身（就是 B1 那一跑，已随之修正）；`-H windowsgui` 是 wails 模板的既定行为，不改构建脚本，只把可见性事实交给计划二定夺。

**合并到 master 之后自查发现的一条（评审没提，我自己撞上的）**：`git checkout master` 后 `gofmt -l internal/ main.go` 突然列出 32 个 `.go`——仓库里的 blob 全是 LF（`git cat-file -p HEAD:main.go | grep -c $'\r'` = 0），是这台机器 `core.autocrlf=true` 在 smudge 时把 `.go` 写成了 CRLF。也就是说**README 里写下的那道验收门，对任何 Windows 上的全新克隆必然假报警**。加 `.gitattributes` 的 `*.go text eol=lf`，把工作区 sed 回 LF 再 `git add --renormalize .`：renormalize 后 `git diff --cached --stat` 为空，证明它不动任何已提交内容，只修 checkout 的换行策略。README 环境注记与移交清单 §6 各记一条"别删这条 attribute"。

**基线变化**：`go test ./internal/... -count=1` 由 64 条增至 **66 条**（新增两个 JSON 键名钉死测试；`TestNewActuallyAppliesPragmas` 扩了断言但仍是 1 条）。按包：apperr 6 / config 3 / service 12（11→12）/ store 44（43→44）/ store-model 1；带子测试的全量 `-v` 计数 78（与旧基线同为顶层口径 64→66，子测试数未变）。gofmt/vet/`go build .` 保持干净。