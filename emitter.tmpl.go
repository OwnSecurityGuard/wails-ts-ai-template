package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"{{.ModulePath}}/internal/ai"
)

// lazyEmitter 实现 ai.Emitter。
//
// 惰性是必须的，不是风格：application.Get() 在 application.New() 之前返回 nil
// （Get 就是 return globalApplication，而它到 New() 里才赋值），
// 而组合根在 New() 之前就把服务构造好了（main.go 的顺序 config → store → services → application）。
// 构造时抓引用等于把一个 nil 存进服务里，用到时已经是运行期。
type lazyEmitter struct {
	// 错误事件先落盘再转发：运行期的原始 Msg 在 GUI 构建里没有别的落点。
	log *runtimeLogger
}

func (e lazyEmitter) Emit(name string, data any) {
	if ee, ok := data.(ai.ErrorEvent); ok && name == ai.EventError {
		e.log.aiError(ee)
	}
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
