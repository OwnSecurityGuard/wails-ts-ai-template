package main

import (
	"context"
	"embed"
	"log"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"{{.ModulePath}}/internal/ai"
	"{{.ModulePath}}/internal/config"
	"{{.ModulePath}}/internal/service"
	"{{.ModulePath}}/internal/store"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
// See https://pkg.go.dev/embed for more information.

//go:embed all:frontend/dist
var assets embed.FS

// 版本号的唯一来源是根目录 VERSION（scripts/sync-version.mjs 再把镜像同步到
// build/config.yml 和 package.json）。Wails v3 没有运行时读版本的 API，
// 直接 embed 是让二进制自带正确版本、又不引入第二份事实源的最短路径。
//
//go:embed VERSION
var versionText string

func init() {
	// 五类 AI 事件。名字常量来自 internal/ai，冒号会翻成前端常量：
	// ai:token → AiToken、ai:tool → AiTool、ai:error → AiError、ai:done → AiDone、
	// ai:trace → AiTrace。事件都带 sessionId（P3）：token/done 从裸 string / Void 改成结构体，
	// 所以下面几行的泛型参数与 runner.go 的发送点必须成对改，否则运行时类型校验挡掉事件。
	application.RegisterEvent[ai.TokenEvent](ai.EventToken)
	application.RegisterEvent[ai.ToolEvent](ai.EventTool)
	application.RegisterEvent[ai.ErrorEvent](ai.EventError)
	application.RegisterEvent[ai.DoneEvent](ai.EventDone)
	application.RegisterEvent[ai.ConfirmEvent](ai.EventConfirm)
	application.RegisterEvent[ai.TraceEvent](ai.EventTrace)

	// 本地观测：全局注册一次 callbacks.Handler。必须在任何一轮开始之前，
	// 因为 callbacks.AppendGlobalHandlers 不并发安全（eino callbacks/interface.go 注释），
	// 一次轮询里再注册会写坏 handler 列表。trace 归属靠 runCtx 传，不靠这里。
	ai.RegisterTraceHandler()
}

// main 是组合根：外部输入只在 config.Load() 处进一次，往下全部是参数。
// 顺序固定为 config → store → services → application，任何一步失败都在窗口出现前退出。
func main() {
	version := strings.TrimSpace(versionText)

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

	settings := service.NewSettingsService(db)
	workspaces := service.NewWorkspaceService(db)
	demo := service.NewDemoService(db)
	stats := service.NewStatsService(db, cfg.DataDir)
	// cfg.AIAPIKey 以值传进 ChatService，只作构造参数：
	// 它不能成为任何导出字段（Wails 会把导出字段序列化给前端）。
	// runner 由组合根持有：关窗时对它 Shutdown（取消 + 等 drive 收尾），
	// 再把同一个实例交给 ChatService 跑对话。不把 Shutdown 暴露成 Wails 服务方法。
	runner := ai.NewRunner()
	emitter := lazyEmitter{log: newRuntimeLogger(cfg.DataDir)}
	// ModelFactory 就是 provider 缝：接新后端时在这里换实现，不必动 service/ai。
	// 目前只有 OpenAI 兼容一种实现，所以不搞 provider 注册表；retry 是通用装饰器。
	// 工具是另一条缝：组合根注册 provider，service 只按 workspace 开关解析。
	// 加外部工具（例如 MCP client）时在这里 Register 一个新 ToolProvider 即可。
	confirmer := ai.NewConfirmGate(emitter)
	registry := ai.NewToolRegistry(ai.DefaultToolTimeout, confirmer)
	if err := registry.Register(ai.BuiltinToolProvider{}); err != nil {
		exitFail(cfg.DataDir, "tool registry", err)
	}
	chat := service.NewChatService(db, settings, cfg.AIAPIKey, ai.WithRetry(ai.NewOpenAIModel), emitter, runner, registry, confirmer)
	// trace 观察窗只管建窗/聚焦，数据仍由 ChatService 提供；不持有 DB，也不碰凭据。
	traceWindow := service.NewTraceWindowService()
	// 更新策略服务在 application.New 之前构造：启动时同步读一次缓存，让
	// 前端首帧就知道是否已被有效策略判定为强制更新，不必等网络往返。
	updateSvc := service.NewUpdateService(version, cfg.DataDir, cfg.Update.PolicyURL)

	// 前端放行失败时的 2s 兜底显示由这个 channel 取消：应用退出后不该再有 goroutine
	// 去 Show 一个已销毁的窗口。close 幂等由 OnShutdown 只调一次保证。
	stopShowFallback := make(chan struct{})

	app := application.New(application.Options{
		Name:        "{{.ProductName}}",
		Description: "Wails3 + React + shadcn 模板",
		Services: []application.Service{
			application.NewService(settings),
			application.NewService(workspaces),
			application.NewService(demo),
			application.NewService(stats),
			application.NewService(chat),
			application.NewService(traceWindow),
			application.NewService(updateSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// 顺序不能反：正在流式生成时关窗，drive 可能还在 AppendMessage。
		// 先取消并等它收尾（含 Finish 落库），再关库；否则会写已关闭的 SQLite。
		// 后台会话被模型卡住时最多等 2s——OnShutdown 签名没有 ctx，这里自己造一个。
		OnShutdown: func() {
			close(stopShowFallback)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := runner.Shutdown(ctx); err != nil {
				log.Printf("shutdown ai runner: %v", err)
			}
			// WAL 库必须显式关：不关的话异常退出会留下 -wal/-shm 文件，checkpoint 也没跑完。
			if err := db.Close(); err != nil {
				log.Printf("close db: %v", err)
			}
			if err := emitter.log.Close(); err != nil {
				log.Printf("close runtime log: %v", err)
			}
		},
	})

	// app.Updater 要等 application.New 之后才存在；这一步失败只让更新功能不可用，
	// 不影响主程序启动（比如版本被配坏时不应该把用户锁在门外）。
	if err := service.SetupUpdater(updateSvc, app.Updater, version, service.UpdateChannels{
		Repository:    cfg.Update.Repository,
		ManifestURL:   cfg.Update.ManifestURL,
		Token:         cfg.Update.Token,
		PublicKeyB64:  cfg.Update.PublicKey,
		ChecksumAsset: cfg.Update.ChecksumAsset,
	}); err != nil {
		log.Printf("update: setup failed: %v", err)
	}

	// 'Hidden' 是启动防闪的正解（2026-11-07 真机实测：浅色主题启动先闪一下深色）。
	// 窗口创建到 WebView 首帧之间露出来的是 BackgroundColour；把深色底换成浅色底
	// 只是把闪色甩给深色用户，两头都堵不住。v3.1.0 的 Hidden 会去掉 WS_VISIBLE
	// （webview_window_windows.go:584 的注释直指 issue #4611 的白闪），
	// 前端在首帧绘制完两帧后调 Window.Show() 放行，两种主题都不闪。
	// BackgroundColour 仍留深色：它只是隐藏期的 WebView 底衬，运行时由
	// frontend/src/lib/window-theme.ts 按实际生效主题同步（含运行时切主题）。
	// 'URL' 是 "/" —— 资源都由 Asset handler 从根提供，写别的等于自己切断回退。
	// 工作区不是窗口：单窗口内切换当前区，前端启动读 Current() 校正 workspaceId。
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "{{.ProductName}}",
		Frameless: true,
		Hidden:    true,
		Width:     1200,
		Height:    800,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(10, 13, 20),
		URL:              "/",
	})

	// 兜底：前端 bootstrap 若因资源缺失/JS 异常没跑起来，窗口不能永远藏住。
	// win.Show() 内部自己 InvokeSync，从 goroutine 调是安全的；与前端那次 Show 重复也幂等。
	// 2s 已经远长于本地资源加载 + 一次语言读取；隐藏窗口下 WebView 的 rAF/timer 可能被
	// 节流到 1s，这条兜底是"前端完全没跑"之外的最后一道，不能设得太长。
	go func() {
		select {
		case <-time.After(2 * time.Second):
			win.Show()
		case <-stopShowFallback:
		}
	}()

	// Run the application. This blocks until the application has been exited.
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
