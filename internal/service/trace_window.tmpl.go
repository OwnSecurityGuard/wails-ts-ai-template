package service

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"{{.ModulePath}}/internal/apperr"
)

// TraceWindowName 是观察窗的具名标识。重复点入口时按名字找回同一个窗口，
// 不去维护"已打开"布尔——用户手关窗口后布尔会过期，窗口管理器才是事实源。
const TraceWindowName = "ai-trace"

// TraceWindowService 只负责窗口生命周期，不碰 trace 数据：
// 读数据仍走 ChatService.WorkspaceTraces，窗口只是另一块屏幕。
type TraceWindowService struct{}

func NewTraceWindowService() *TraceWindowService { return &TraceWindowService{} }

// Open 打开或聚焦 AI trace 观察窗。
//
// binding 方法在 WebView 的调用线程上执行，Wails 的 NewWithOptions 内部用
// InvokeSync 切主线程建窗，所以这里不需要自己 dispatch。
func (svc *TraceWindowService) Open() error {
	app := application.Get()
	if app == nil || app.Window == nil {
		return apperr.New(apperr.DialogUnavailable, "application window is not available")
	}
	if win, ok := app.Window.GetByName(TraceWindowName); ok {
		win.Show()
		win.Focus()
		return nil
	}

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             TraceWindowName,
		Title:            "AI Trace",
		URL:              "/#/trace",
		Width:            1100,
		Height:           760,
		MinWidth:         640,
		MinHeight:        480,
		Frameless:        true,
		Hidden:           true, // 等前端首帧画完再 Show，避免浅/深主题启动时闪色。
		BackgroundColour: application.NewRGB(10, 13, 20),
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})

	// 前端 bootstrap 挂掉时不能让窗口永远藏在后面。2s 兜底与主窗口同口径；
	// 先查窗口是否还在——用户在这 2s 内关掉的话，Show() 会把已销毁的窗口重新拉起来。
	go func() {
		time.Sleep(2 * time.Second)
		if _, ok := app.Window.GetByID(win.ID()); ok {
			win.Show()
		}
	}()
	return nil
}
