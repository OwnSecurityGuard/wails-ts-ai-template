package ai

import (
	"errors"
	"testing"

	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/apperr"
)

// 一帧里两个工具都在 calling，整轮因工具错误中断时，两枚芯片都必须补成 failed。
// 旧实现只有一个 pending 字段，第二枚永远停在 calling（README 曾把它当"纸上的情况"）。
func TestClassifyFailsAllPendingTools(t *testing.T) {
	c := &collector{emitter: &recEmitter{}, pendingByID: map[string]ToolEvent{}}
	c.pendingByID["call-a"] = ToolEvent{CallId: "call-a", Name: "first", Status: ToolStatusCalling}
	c.pendingByID["call-b"] = ToolEvent{CallId: "call-b", Name: "second", Status: ToolStatusCalling}

	var failed []*ToolEvent
	for _, pending := range c.pendingByID {
		_, chip := classify(errors.Join(
			apperr.New(apperr.AIModelCall, "boom"),
		), pending)
		if chip != nil {
			failed = append(failed, chip)
		}
	}
	if len(failed) != 2 {
		t.Fatalf("补了 %d 枚 failed，want 2", len(failed))
	}
}

func TestHandleTracksEachToolCallByID(t *testing.T) {
	c := &collector{emitter: &recEmitter{}, pendingByID: map[string]ToolEvent{}}
	// 直接调 handle 送两个 tool_calls（同帧）。
	c.handle(&schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{
			{ID: "call-a", Function: schema.FunctionCall{Name: "first"}},
			{ID: "call-b", Function: schema.FunctionCall{Name: "second"}},
		},
	})
	if len(c.pendingByID) != 2 {
		t.Fatalf("pendingByID 有 %d 条，want 2", len(c.pendingByID))
	}
}
