package service

import (
	"testing"

	"{{.ModulePath}}/internal/apperr"
)

// 没有 application 实例时（单测、server 模式）不能 panic，也不能静默什么都不做：
// 返回稳定的 dialog.unavailable，前端才有可显示的失败提示。
func TestTraceWindowOpenWithoutApplication(t *testing.T) {
	err := NewTraceWindowService().Open()
	if apperr.Code(err) != apperr.DialogUnavailable {
		t.Fatalf("Code(err) = %q, want %q (err=%v)", apperr.Code(err), apperr.DialogUnavailable, err)
	}
}
