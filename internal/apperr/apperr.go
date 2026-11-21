// Package apperr 定义跨语言边界稳定传递的错误码。Go 侧只产码，
// 文案由前端按 t('errors:<code>') 取，未命中时回退 Msg，
// 这样新增错误不会被静默吞掉，双语也不会各写各的。
package apperr

import "errors"

// 码表固定，前端 locales 的 errors.* 必须逐项对齐（计划二有校验用例）。
const (
	DBInitFailed      = "db.init_failed"
	DBNotFound        = "db.not_found"
	SettingsInvalid   = "settings.invalid_key"
	ValidationFailed  = "validation.failed"
	AIKeyMissing      = "ai.key_missing"
	AIModelCall       = "ai.model_call_failed"
	AICancelled       = "ai.run_cancelled"
	AIToolFailed      = "ai.tool_failed"
	DialogUnavailable = "dialog.unavailable"
)

func AllCodes() []string {
	return []string{
		DBInitFailed, DBNotFound, SettingsInvalid, ValidationFailed,
		AIKeyMissing, AIModelCall, AICancelled, AIToolFailed, DialogUnavailable,
	}
}

type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

// 注意：Wails 绑定经 json.Marshal(&err)（见 bindings.go 的 defaultMarshalError）把 error 传给 JS。
// 直接返回 *Error 本体会序列化为 {"Code":...,"Msg":...}；若用 fmt.Errorf("...: %w", New(...)) 包裹，
// 动态类型是非导出的 wrapError，序列化为 {}，错误码在边界丢失（Go 侧 Code(err) 仍能解包）。故对外服务方法须返回 *Error 本体，不要用 %w 包裹。
func New(code, msg string) *Error { return &Error{Code: code, Msg: msg} }

// Code 解包到第一个 *Error 取码；普通 error 返回空串。
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
